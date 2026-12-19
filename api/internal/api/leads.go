package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gaus/api/internal/model"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

const (
	leadBodyMax  = 16 << 10
	eventBodyMax = 4 << 10
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// guard performs the checks shared by POST endpoints: content type, origin, rate limit. Returns false after replying.
func (s *Server) guard(w http.ResponseWriter, r *http.Request, lim *Limiter) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		s.writeErr(w, 415, "unsupported_media_type", "Данные нужно отправлять в формате JSON", nil)
		return false
	}
	o, ok := s.originAllowed(r)
	if !ok {
		s.writeErr(w, 403, "forbidden", "Запрос с этого адреса не принимается", nil)
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", o)
	h.Add("Vary", "Origin")
	if ok, retry := lim.Allow(s.clientIP(r)); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		s.writeErr(w, 429, "rate_limited", "Слишком много заявок. Попробуйте чуть позже или позвоните менеджеру", nil)
		return false
	}
	return true
}

func (s *Server) readJSON(w http.ResponseWriter, r *http.Request, max int64, dst any) bool {
	if r.ContentLength > max {
		s.writeErr(w, 413, "payload_too_large", "Слишком большой запрос", nil)
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			s.writeErr(w, 413, "payload_too_large", "Слишком большой запрос", nil)
		} else {
			s.writeErr(w, 422, "validation_failed", "Не удалось прочитать данные", nil)
		}
		return false
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		s.writeErr(w, 422, "validation_failed", "Данные заявки не распознаны. Проверьте форму и повторите", nil)
		return false
	}
	if dec.More() {
		s.writeErr(w, 422, "validation_failed", "Данные заявки не распознаны. Проверьте форму и повторите", nil)
		return false
	}
	return true
}

func cleanText(p *string, max int, field string, bad map[string]string, msg string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil
	}
	if utf8.RuneCountInString(t) > max {
		bad[field] = msg
		return nil
	}
	for _, r := range t {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			bad[field] = "Недопустимые символы"
			return nil
		}
	}
	return &t
}

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (s *Server) postLead(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r, s.LeadLimit) {
		return
	}
	var in model.LeadInput
	if !s.readJSON(w, r, leadBodyMax, &in) {
		return
	}
	// Honeypot: pretend success, store nothing.
	if strings.TrimSpace(in.Website) != "" {
		s.writeJSONStatus(w, 201, model.LeadCreated{ID: newUUID(), Status: "received"})
		return
	}
	bad := map[string]string{}
	key := strings.ToLower(strings.TrimSpace(in.IdempotencyKey))
	if !uuidRe.MatchString(key) {
		bad["idempotencyKey"] = "Некорректный ключ запроса"
	}
	switch in.Kind {
	case "calc", "help", "similar", "callback":
	default:
		bad["kind"] = "Неизвестный тип заявки"
	}
	if in.ObjectType != nil {
		switch *in.ObjectType {
		case "apartment", "house", "other":
		default:
			bad["objectType"] = "Выберите тип объекта из списка"
		}
	}
	w0, h0 := in.WidthMm, in.HeightMm
	if in.SizeUnknown {
		w0, h0 = nil, nil
	}
	if w0 != nil && (*w0 < 300 || *w0 > 4000) {
		bad["widthMm"] = "Ширина — от 300 до 4000 мм"
	}
	if h0 != nil && (*h0 < 300 || *h0 > 4000) {
		bad["heightMm"] = "Высота — от 300 до 4000 мм"
	}
	idField := func(p *string, field string) *string {
		if p == nil || strings.TrimSpace(*p) == "" {
			return nil
		}
		v := strings.TrimSpace(*p)
		if !slugParam.MatchString(v) {
			bad[field] = "Недопустимое значение"
			return nil
		}
		return &v
	}
	product := idField(in.ProductSlug, "productSlug")
	ext := idField(in.ExteriorFinishID, "exteriorFinishId")
	intr := idField(in.InteriorFinishID, "interiorFinishId")
	project := idField(in.ProjectSlug, "projectSlug")
	name := cleanText(in.Name, 80, "name", bad, "Имя — не длиннее 80 символов")
	comment := cleanText(in.Comment, 1000, "comment", bad, "Комментарий — не длиннее 1000 символов")
	phone, perr := validate.NormalizePhone(in.Phone)
	if perr != nil {
		bad["phone"] = perr.Error()
	}
	if !in.Consent {
		bad["consent"] = "Нужно согласие на обработку персональных данных"
	}
	path := strings.TrimSpace(in.PagePath)
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if path == "" || !strings.HasPrefix(path, "/") || len(path) > 200 || strings.ContainsAny(path, " \t\r\n") {
		bad["pagePath"] = "Некорректный путь страницы"
	}
	ctx := r.Context()
	if len(bad) == 0 {
		vb, err := s.Store.VariantCheck(ctx, product, ext, intr)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		for k, v := range vb {
			bad[k] = v
		}
		if project != nil {
			if ok, err := s.Store.ProjectExists(ctx, *project); err != nil {
				s.internal(w, r, err)
				return
			} else if !ok {
				bad["projectSlug"] = "Такой работы нет"
			}
		}
	}
	if len(bad) > 0 {
		s.writeErr(w, 422, "validation_failed", "Проверьте поля формы", bad)
		return
	}
	id, dup, err := s.Store.CreateLead(ctx, store.LeadRecord{
		Key: key, Kind: in.Kind, ObjectType: in.ObjectType, WidthMm: w0, HeightMm: h0, SizeUnknown: in.SizeUnknown,
		ProductSlug: product, ExteriorFinish: ext, InteriorFin: intr, ProjectSlug: project, Name: name, Phone: phone,
		Comment: comment, PagePath: path,
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.Log.Info("lead", "id", id, "kind", in.Kind, "duplicate", dup) // never log phone or name
	st := 201
	if dup {
		st = 200
	}
	s.writeJSONStatus(w, st, model.LeadCreated{ID: id, Status: "received", Duplicate: dup})
}

func (s *Server) writeJSONStatus(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(b)
}

func (s *Server) postEvent(w http.ResponseWriter, r *http.Request) {
	if !s.guard(w, r, s.EvLimit) {
		return
	}
	var in model.EventInput
	if !s.readJSON(w, r, eventBodyMax, &in) {
		return
	}
	bad := map[string]string{}
	switch in.Type {
	case "whatsapp_click", "phone_click", "copy_text", "calc_start", "calc_step":
	default:
		bad["type"] = "Неизвестное событие"
	}
	var slug *string
	if in.ProductSlug != nil && *in.ProductSlug != "" {
		if !slugParam.MatchString(*in.ProductSlug) {
			bad["productSlug"] = "Недопустимое значение"
		} else {
			slug = in.ProductSlug
		}
	}
	if len(bad) > 0 {
		s.writeErr(w, 422, "validation_failed", "Событие не распознано", bad)
		return
	}
	if err := s.Store.RecordEvent(r.Context(), in.Type, slug); err != nil {
		s.internal(w, r, err)
		return
	}
	w.WriteHeader(204)
}
