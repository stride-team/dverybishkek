package admin

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gaus/api/internal/media"
	"gaus/api/internal/model"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

// ---------- settings

type settingsView struct {
	S         model.StoredSettings
	Managers  []model.Manager
	Faq       []model.Faq
	LatLng    [2]string
	LinePrice string
}

func (a *Admin) settingsRender(w http.ResponseWriter, r *http.Request, s *Session, st model.StoredSettings, errs map[string]string, status int) {
	v := settingsView{S: st, Managers: padN(st.Managers, 2), Faq: padN(st.HomeFaq, 2)}
	if st.Geo != nil {
		v.LatLng = [2]string{strconv.FormatFloat(st.Geo.Lat, 'f', -1, 64), strconv.FormatFloat(st.Geo.Lng, 'f', -1, 64)}
	}
	if st.LinePriceFromSom != nil {
		v.LinePrice = strconv.FormatInt(*st.LinePriceFromSom, 10)
	}
	pg := a.page(s, "settings", "Настройки", v)
	pg.Flash = flash(r)
	pg.Errors = errs
	if len(errs) > 0 {
		pg.Error = "Проверьте поля формы — изменения не сохранены"
	}
	a.render(w, "settings.html", status, pg)
}

func (a *Admin) settingsForm(w http.ResponseWriter, r *http.Request, s *Session) {
	st, err := a.st.StoredSettings(r.Context())
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.settingsRender(w, r, s, st, nil, 200)
}

var digitsRe = regexp.MustCompile(`^[0-9]{9,15}$`)

func displayPhone(p string) string {
	if strings.HasPrefix(p, "+996") && len(p) == 13 {
		d := p[4:]
		return "+996 " + d[:3] + " " + d[3:5] + " " + d[5:7] + " " + d[7:]
	}
	return p
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

func (a *Admin) settingsSave(w http.ResponseWriter, r *http.Request, s *Session) {
	errs := map[string]string{}
	st := model.StoredSettings{Brand: fv(r, "brand"), City: fv(r, "city"), Tagline: fv(r, "tagline"),
		Address:  model.Address{Text: fv(r, "address_text"), Confirmed: fv(r, "address_confirmed") == "1", Note: optStr(fv(r, "address_note"))},
		WhatsApp: optStr(strings.NewReplacer("+", "", " ", "", "-", "").Replace(fv(r, "whatsapp"))), Hours: optStr(fv(r, "hours")),
		Instagram: optStr(fv(r, "instagram")), TwoGis: optStr(fv(r, "two_gis")), Managers: []model.Manager{}, HomeFaq: []model.Faq{}}
	if st.Brand == "" {
		errs["brand"] = "Укажите название"
	}
	if p, err := validate.ParsePrice(fv(r, "line_price")); err != nil {
		errs["line_price"] = err.Error()
	} else {
		st.LinePriceFromSom = p
	}
	if st.WhatsApp != nil && !digitsRe.MatchString(*st.WhatsApp) {
		errs["whatsapp"] = "WhatsApp — только цифры с кодом страны, например 996555000000"
	}
	for _, f := range []struct {
		name string
		v    *string
	}{{"instagram", st.Instagram}, {"two_gis", st.TwoGis}} {
		if f.v != nil && !httpsURL(*f.v) {
			errs[f.name] = "Ссылка должна начинаться с https://"
		}
	}
	lat, lng := fv(r, "lat"), fv(r, "lng")
	if lat != "" || lng != "" {
		la, ok1 := parseFloat(lat)
		ln, ok2 := parseFloat(lng)
		if !ok1 || !ok2 || la < -90 || la > 90 || ln < -180 || ln > 180 {
			errs["geo"] = "Широта и долгота — два числа"
		} else {
			st.Geo = &model.Geo{Lat: la, Lng: ln}
		}
	}
	mn := col(r, "mgr_name")
	for i := range mn {
		if at(mn, i) == "" && at(col(r, "mgr_phone"), i) == "" {
			continue
		}
		ph, err := validate.NormalizePhone(at(col(r, "mgr_phone"), i))
		if err != nil || at(mn, i) == "" {
			errs["managers"] = "У каждого менеджера нужны имя и корректный телефон"
			continue
		}
		disp := at(col(r, "mgr_display"), i)
		if disp == "" {
			disp = displayPhone(ph)
		}
		st.Managers = append(st.Managers, model.Manager{Name: at(mn, i), Phone: ph, Display: disp})
	}
	fq := col(r, "faq_q")
	for i := range fq {
		if at(fq, i) != "" && at(col(r, "faq_a"), i) != "" {
			st.HomeFaq = append(st.HomeFaq, model.Faq{Q: at(fq, i), A: at(col(r, "faq_a"), i)})
		}
	}
	if len(errs) > 0 {
		a.settingsRender(w, r, s, st, errs, http.StatusUnprocessableEntity)
		return
	}
	if err := a.st.SaveSettings(r.Context(), st); err != nil {
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "save", "settings", "")
	a.redirect(w, r, "/admin/settings", "Настройки сохранены")
}

// ---------- leads

type leadsView struct {
	Items  []store.LeadRow
	Status string
	Counts map[string]int
	Total  int
	Page   int
	Pages  int
}

const leadsPerPage = 50

func validLeadStatus(s string) bool {
	return s == "new" || s == "in_progress" || s == "done" || s == "spam"
}

func (a *Admin) leadList(w http.ResponseWriter, r *http.Request, s *Session) {
	status := r.URL.Query().Get("status")
	if !validLeadStatus(status) {
		status = ""
	}
	pageNo := atoiDef(r.URL.Query().Get("page"), 1)
	if pageNo < 1 {
		pageNo = 1
	}
	items, total, err := a.st.ListLeads(r.Context(), status, leadsPerPage, (pageNo-1)*leadsPerPage)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	counts, _ := a.st.LeadCounts(r.Context())
	pages := (total + leadsPerPage - 1) / leadsPerPage
	a.render(w, "leads.html", 200, a.page(s, "leads", "Заявки", leadsView{items, status, counts, total, pageNo, pages}))
}

func (a *Admin) leadView(w http.ResponseWriter, r *http.Request, s *Session) {
	l, err := a.st.GetLead(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	pg := a.page(s, "leads", "Заявка", l)
	pg.Flash = flash(r)
	a.render(w, "lead.html", 200, pg)
}

func (a *Admin) leadUpdate(w http.ResponseWriter, r *http.Request, s *Session) {
	id := r.PathValue("id")
	st := fv(r, "status")
	if !validLeadStatus(st) {
		a.forbid(w, "Недопустимый статус")
		return
	}
	note := fv(r, "admin_note")
	if len([]rune(note)) > 2000 {
		note = string([]rune(note)[:2000])
	}
	if err := a.st.UpdateLead(r.Context(), id, st, note); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "status:"+st, "lead", id)
	a.redirect(w, r, "/admin/leads/"+id, "Заявка обновлена")
}

// ---------- media library

type mediaView struct {
	Items []store.MediaItem
	Total int
	Page  int
	Pages int
}

const mediaPerPage = 48

func (a *Admin) mediaList(w http.ResponseWriter, r *http.Request, s *Session) {
	pageNo := atoiDef(r.URL.Query().Get("page"), 1)
	if pageNo < 1 {
		pageNo = 1
	}
	items, total, err := a.st.ListMedia(r.Context(), mediaPerPage, (pageNo-1)*mediaPerPage)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	pg := a.page(s, "media", "Медиатека", mediaView{items, total, pageNo, (total + mediaPerPage - 1) / mediaPerPage})
	pg.Flash = flash(r)
	if e := r.URL.Query().Get("err"); e != "" {
		pg.Error = e
	}
	a.render(w, "media.html", 200, pg)
}

func (a *Admin) mediaUpload(w http.ResponseWriter, r *http.Request, s *Session) {
	if r.MultipartForm == nil {
		a.redirect(w, r, "/admin/media?err="+url.QueryEscape("Выберите файлы"), "")
		return
	}
	n := 0
	var problems []string
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			problems = append(problems, fh.Filename+": не удалось прочитать")
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, media.MaxBytes+1))
		f.Close()
		if err != nil {
			problems = append(problems, fh.Filename+": не удалось прочитать")
			continue
		}
		m, _, err := a.st.SaveUpload(r.Context(), data, fv(r, "alt"), false, "", nil)
		if err != nil {
			problems = append(problems, fh.Filename+": "+uploadErrMsg(err))
			continue
		}
		a.st.Audit(r.Context(), s.User.Email, "upload", "media", m.ID)
		n++
	}
	if len(problems) > 0 {
		a.redirect(w, r, "/admin/media?err="+url.QueryEscape(strings.Join(problems, "; ")), "")
		return
	}
	if n == 0 {
		a.redirect(w, r, "/admin/media?err="+url.QueryEscape("Выберите файлы"), "")
		return
	}
	a.redirect(w, r, "/admin/media", "Загружено файлов: "+strconv.Itoa(n))
}

func (a *Admin) mediaUpdate(w http.ResponseWriter, r *http.Request, s *Session) {
	id := r.PathValue("id")
	fr, ok := frameFromForm(fv(r, "fx"), fv(r, "fy"), fv(r, "fw"), fv(r, "fh"))
	if !ok {
		a.redirect(w, r, "/admin/media?err="+url.QueryEscape("Рамка: четыре числа от 0 до 1, внутри кадра"), "")
		return
	}
	if err := a.st.UpdateMediaMeta(r.Context(), id, fv(r, "alt"), fr); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "save", "media", id)
	a.redirect(w, r, "/admin/media", "Сохранено")
}

func (a *Admin) mediaDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	id := r.PathValue("id")
	if err := a.st.DeleteMedia(r.Context(), id); err != nil {
		var ce store.ErrConflict
		if errors.As(err, &ce) {
			a.redirect(w, r, "/admin/media?err="+url.QueryEscape(ce.Msg), "")
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "delete", "media", id)
	a.redirect(w, r, "/admin/media", "Файл удалён")
}
