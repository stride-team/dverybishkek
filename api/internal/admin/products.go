package admin

import (
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"gaus/api/internal/media"
	"gaus/api/internal/model"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

type opt struct{ Value, Label string }

var (
	leafOpts    = []opt{{"flat", "Гладкое"}, {"fluted", "Рифлёная вставка"}, {"grooves-h", "Горизонтальные линии"}, {"grooves-v", "Вертикальные линии"}, {"panels-2", "Две филёнки"}, {"panels-4", "Четыре филёнки"}, {"glass-strip", "Узкое стекло"}, {"frame-inset", "Рамка"}}
	handleOpts  = []opt{{"bar-long", "Длинная скоба"}, {"bar-short", "Короткая скоба"}, {"lever", "Нажимная"}}
	angleOpts   = []opt{{"exterior", "Снаружи"}, {"interior", "Изнутри"}, {"detail", "Деталь"}, {"installed", "На объекте"}}
	purposeOpts = []opt{{"apartment", "Квартира"}, {"house", "Дом"}, {"other", "Другое"}}
)

type photoRow struct {
	store.PMInput
	Media *model.Media
}

type productView struct {
	P          *store.ProductInput
	IsNew      bool
	Facets     []model.FacetDefinition
	MediaOpts  []store.MediaOption
	Photos     []photoRow
	Others     []store.ListItem
	PreviewURL string
	Ev         model.Elevation
	EvOn       bool
	Fin        []store.FinishInput
	Var        []store.VariantInput
	HW         []store.HardwareInput
	Specs      []model.Spec
	Faq        []model.Faq
	Alts       []store.AltInput
	Terms      []model.OrderTerm
	Size       model.SizeRange
	Leafs      []opt
	Handles    []opt
	Angles     []opt
	Purposes   []opt
	StoryText  string
}

func (a *Admin) productList(w http.ResponseWriter, r *http.Request, s *Session) {
	items, err := a.st.ListProducts(r.Context())
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	pg := a.page(s, "products", "Модели", map[string]any{"Items": items, "Base": "/admin/products"})
	pg.Flash = flash(r)
	a.render(w, "list.html", 200, pg)
}

func (a *Admin) productNew(w http.ResponseWriter, r *http.Request, s *Session) {
	in := &store.ProductInput{Kind: "Входная дверь", Status: "draft", PriceKind: "from", Facets: map[string][]string{}, SortOrder: 100}
	a.renderProduct(w, r, s, in, nil, 200)
}

func (a *Admin) productEdit(w http.ResponseWriter, r *http.Request, s *Session) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	in, err := a.st.LoadProductInput(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.renderProduct(w, r, s, in, nil, 200)
}

func padN[T any](s []T, n int) []T {
	out := append([]T{}, s...)
	var z T
	for i := 0; i < n; i++ {
		out = append(out, z)
	}
	return out
}

func (a *Admin) renderProduct(w http.ResponseWriter, r *http.Request, s *Session, in *store.ProductInput, errs map[string]string, status int) {
	ctx := r.Context()
	v := productView{P: in, IsNew: in.ID == 0, Leafs: leafOpts, Handles: handleOpts, Angles: angleOpts, Purposes: purposeOpts}
	var err error
	if v.Facets, err = a.st.FacetDefinitions(ctx); err != nil {
		a.serverError(w, s, err)
		return
	}
	if v.MediaOpts, err = a.st.MediaOptions(ctx); err != nil {
		a.serverError(w, s, err)
		return
	}
	all, _ := a.st.ListProducts(ctx)
	for _, o := range all {
		if o.ID != in.ID {
			v.Others = append(v.Others, o)
		}
	}
	var ids []string
	for _, m := range in.Media {
		ids = append(ids, m.MediaID)
	}
	mm, _ := a.st.MediaByIDs(ctx, ids)
	for _, m := range in.Media {
		v.Photos = append(v.Photos, photoRow{PMInput: m, Media: mm[m.MediaID]})
	}
	if in.Elevation != nil {
		v.Ev, v.EvOn = *in.Elevation, true
	} else {
		v.Ev = model.Elevation{Leaf: "flat", LeafColor: "#2B2E2C", FrameColor: "#1B1D1C", Handle: "bar-long", HandleColor: "#C49A4C", Hinge: "left"}
	}
	if in.Sizes != nil {
		v.Size = *in.Sizes
	}
	v.Fin = padN(in.Finishes, 2)
	v.Var = padN(in.Variants, 2)
	v.HW = padN(in.Hardware, 1)
	v.Specs = padN(in.Specs, 3)
	v.Faq = padN(in.Faq, 2)
	v.Alts = padN(in.Alternatives, 1)
	v.Terms = padN(in.OrderTerms, 2)
	v.StoryText = strings.Join(in.Story, "\n\n")
	if in.ID != 0 && in.Slug != "" {
		v.PreviewURL = a.previewURL("product", in.Slug, "/raboty/dveri/"+in.Slug+"/")
	}
	title := "Новая модель"
	if in.ID != 0 {
		title = in.Name
	}
	pg := a.page(s, "products", title, v)
	pg.Flash = flash(r)
	pg.Errors = errs
	if len(errs) > 0 {
		pg.Error = "Проверьте поля формы — изменения не сохранены"
	}
	a.render(w, "product_form.html", status, pg)
}

func parseElevation(r *http.Request) *model.Elevation {
	if fv(r, "ev_on") == "" {
		return nil
	}
	e := &model.Elevation{Leaf: fv(r, "ev_leaf"), LeafColor: fv(r, "ev_leaf_color"), FrameColor: fv(r, "ev_frame_color"),
		Handle: fv(r, "ev_handle"), HandleColor: fv(r, "ev_handle_color"), Hinge: fv(r, "ev_hinge")}
	e.AccentColor = optStr(fv(r, "ev_accent"))
	return e
}

type metaUpdate struct {
	id, alt string
	frame   *model.Frame
}

// parseProduct builds the input from the posted form. Parse-level problems go to errs.
func (a *Admin) parseProduct(r *http.Request, existing *store.ProductInput) (*store.ProductInput, []metaUpdate, map[string]string) {
	errs := map[string]string{}
	in := &store.ProductInput{
		SKU: fv(r, "sku"), Name: fv(r, "name"), Kind: fv(r, "kind"), Tagline: fv(r, "tagline"), Lead: fv(r, "lead"),
		Story: paraList(r.PostFormValue("story")), Purposes: r.PostForm["purposes"], PriceKind: fv(r, "price_kind"),
		CoverMedia: orNilMedia(fv(r, "cover_media")), CoverInteriorMedia: orNilMedia(fv(r, "cover_interior_media")),
		Elevation: parseElevation(r), Facets: map[string][]string{},
		PriceIncludes: lineList(r.PostFormValue("price_includes")), PriceExtras: lineList(r.PostFormValue("price_extras")),
		PriceFactors: lineList(r.PostFormValue("price_factors")), Warranty: optStr(fv(r, "warranty")),
		SeoTitle: optStr(fv(r, "seo_title")), SeoDescription: optStr(fv(r, "seo_description")),
		SortOrder: atoiDef(fv(r, "sort_order"), 100), IsDemo: fv(r, "is_demo") == "1",
	}
	if existing != nil {
		in.ID, in.Slug, in.PublishedAt = existing.ID, existing.Slug, existing.PublishedAt
		in.Status = existing.Status
		in.IsDemo = existing.IsDemo
	} else {
		in.Slug = strings.ToLower(fv(r, "slug"))
		in.Status = "draft"
	}
	if p, err := validate.ParsePrice(fv(r, "price")); err != nil {
		errs["price"] = err.Error()
	} else {
		in.PriceSom = p
	}
	for _, k := range []string{"purpose", "color", "material", "construction", "opening"} {
		in.Facets[k] = r.PostForm["facet_"+k]
	}
	// sizes
	if strings.TrimSpace(fv(r, "w_min")+fv(r, "w_max")+fv(r, "h_min")+fv(r, "h_max")) != "" {
		in.Sizes = &model.SizeRange{WidthMinMm: atoiDef(fv(r, "w_min"), 0), WidthMaxMm: atoiDef(fv(r, "w_max"), 0),
			HeightMinMm: atoiDef(fv(r, "h_min"), 0), HeightMaxMm: atoiDef(fv(r, "h_max"), 0)}
	}
	// order terms
	tl, tv := col(r, "term_label"), col(r, "term_value")
	for i := range tl {
		if at(tl, i) != "" && at(tv, i) != "" {
			in.OrderTerms = append(in.OrderTerms, model.OrderTerm{Label: at(tl, i), Value: at(tv, i)})
		}
	}
	// finishes
	fid := col(r, "fin_id")
	for i := range fid {
		if at(fid, i) == "" && at(col(r, "fin_name"), i) == "" {
			continue
		}
		in.Finishes = append(in.Finishes, store.FinishInput{ID: strings.ToLower(at(fid, i)), Side: at(col(r, "fin_side"), i), Name: at(col(r, "fin_name"), i),
			Swatch: at(col(r, "fin_swatch"), i), Material: optStr(at(col(r, "fin_material"), i)), Description: optStr(at(col(r, "fin_desc"), i)),
			MediaID: optStr(at(col(r, "fin_media"), i))})
	}
	// variants
	vid, def := col(r, "var_id"), fv(r, "var_default")
	for i := range vid {
		if at(vid, i) == "" && at(col(r, "var_ext"), i) == "" && at(col(r, "var_int"), i) == "" {
			continue
		}
		p, err := validate.ParsePrice(at(col(r, "var_price"), i))
		if err != nil {
			errs["variant."+strconv.Itoa(len(in.Variants))] = err.Error()
		}
		id := strings.ToLower(at(vid, i))
		in.Variants = append(in.Variants, store.VariantInput{ID: id, Ext: at(col(r, "var_ext"), i), Int: at(col(r, "var_int"), i),
			SKU: optStr(at(col(r, "var_sku"), i)), PriceSom: p, PriceKind: at(col(r, "var_kind"), i), IsDefault: def != "" && def == id})
	}
	// hardware, specs, faq, alternatives
	hn := col(r, "hw_name")
	for i := range hn {
		if at(hn, i) != "" {
			in.Hardware = append(in.Hardware, store.HardwareInput{Name: at(hn, i), Description: optStr(at(col(r, "hw_desc"), i)), MediaID: optStr(at(col(r, "hw_media"), i))})
		}
	}
	sl := col(r, "spec_label")
	for i := range sl {
		if at(sl, i) != "" && at(col(r, "spec_value"), i) != "" {
			in.Specs = append(in.Specs, model.Spec{Group: at(col(r, "spec_group"), i), Label: at(sl, i), Value: at(col(r, "spec_value"), i)})
		}
	}
	fq := col(r, "faq_q")
	for i := range fq {
		if at(fq, i) != "" && at(col(r, "faq_a"), i) != "" {
			in.Faq = append(in.Faq, model.Faq{Q: at(fq, i), A: at(col(r, "faq_a"), i)})
		}
	}
	as := col(r, "alt_slug")
	in.Alternatives = []store.AltInput{}
	for i := range as {
		if at(as, i) != "" {
			in.Alternatives = append(in.Alternatives, store.AltInput{Slug: at(as, i), Difference: at(col(r, "alt_diff"), i)})
		}
	}
	// photos
	type ph struct {
		store.PMInput
		sort int
	}
	var phs []ph
	var metas []metaUpdate
	remove := map[string]bool{}
	for _, x := range r.PostForm["ph_remove"] {
		remove[x] = true
	}
	pm := col(r, "ph_media")
	for i := range pm {
		if remove[strconv.Itoa(i)] || at(pm, i) == "" {
			continue
		}
		phs = append(phs, ph{store.PMInput{MediaID: at(pm, i), Angle: at(col(r, "ph_angle"), i)}, atoiDef(at(col(r, "ph_sort"), i), i)})
		fr, ok := frameFromForm(at(col(r, "ph_fx"), i), at(col(r, "ph_fy"), i), at(col(r, "ph_fw"), i), at(col(r, "ph_fh"), i))
		if !ok {
			errs["photo."+strconv.Itoa(i)] = "Рамка: четыре числа от 0 до 1, рамка внутри кадра"
		}
		metas = append(metas, metaUpdate{id: at(pm, i), alt: at(col(r, "ph_alt"), i), frame: fr})
	}
	sort.SliceStable(phs, func(i, j int) bool { return phs[i].sort < phs[j].sort })
	for _, p := range phs {
		in.Media = append(in.Media, p.PMInput)
	}
	return in, metas, errs
}

// handleUploads processes files from field `upload_files`, appending them to in.Media.
func (a *Admin) handleUploads(r *http.Request, in *store.ProductInput, errs map[string]string) {
	if r.MultipartForm == nil {
		return
	}
	angle := fv(r, "upload_angle")
	if angle == "" {
		angle = "exterior"
	}
	for _, fh := range r.MultipartForm.File["upload_files"] {
		if fh.Size == 0 {
			continue
		}
		f, err := fh.Open()
		if err != nil {
			errs["upload"] = "Не удалось прочитать файл"
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, media.MaxBytes+1))
		f.Close()
		if err != nil {
			errs["upload"] = "Не удалось прочитать файл"
			continue
		}
		m, _, err := a.st.SaveUpload(r.Context(), data, fv(r, "upload_alt"), in.IsDemo, "", nil)
		if err != nil {
			errs["upload"] = "Файл «" + fh.Filename + "»: " + uploadErrMsg(err)
			continue
		}
		in.Media = append(in.Media, store.PMInput{MediaID: m.ID, Angle: angle})
	}
}

func uploadErrMsg(err error) string {
	switch {
	case errors.Is(err, media.ErrUnsupported), errors.Is(err, media.ErrTooBig), errors.Is(err, media.ErrTooManyPx), errors.Is(err, media.ErrCorrupt):
		return err.Error()
	}
	return "не удалось обработать изображение"
}

func (a *Admin) productSave(w http.ResponseWriter, r *http.Request, s *Session) {
	ctx := r.Context()
	var existing *store.ProductInput
	if r.PathValue("id") != "" {
		id, ok := a.pathID(r)
		if !ok {
			a.notFound(w, r, s)
			return
		}
		var err error
		existing, err = a.st.LoadProductInput(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		if err != nil {
			a.serverError(w, s, err)
			return
		}
	}
	in, metas, errs := a.parseProduct(r, existing)
	a.handleUploads(r, in, errs)
	switch fv(r, "action") {
	case "publish":
		in.Status = "published"
	case "unpublish":
		in.Status = "draft"
	case "archive":
		in.Status = "archived"
	case "draft":
		in.Status = "draft"
	}
	for k, v := range store.ValidateProduct(in, existing == nil) {
		errs[k] = v
	}
	if len(errs) > 0 {
		a.renderProduct(w, r, s, in, errs, http.StatusUnprocessableEntity)
		return
	}
	id, err := a.st.SaveProduct(ctx, in)
	if err != nil {
		var ce store.ErrConflict
		if errors.As(err, &ce) {
			k := "slug"
			if existing != nil {
				k = "_"
			}
			errs[k] = ce.Msg
			if existing != nil {
				a.renderProductWithError(w, r, s, in, errs, ce.Msg)
			} else {
				a.renderProduct(w, r, s, in, errs, http.StatusUnprocessableEntity)
			}
			return
		}
		a.serverError(w, s, err)
		return
	}
	for _, m := range metas {
		if err := a.st.UpdateMediaMeta(ctx, m.id, m.alt, m.frame); err != nil && !errors.Is(err, store.ErrNotFound) {
			a.log.Error("media meta", "err", err.Error())
		}
	}
	a.st.Audit(ctx, s.User.Email, "save:"+in.Status, "product", strconv.FormatInt(id, 10))
	msg := map[string]string{"publish": "Модель опубликована", "unpublish": "Модель снята с публикации", "archive": "Модель отправлена в архив"}[fv(r, "action")]
	if msg == "" {
		msg = "Сохранено"
	}
	a.redirect(w, r, "/admin/products/"+strconv.FormatInt(id, 10), msg)
}

func (a *Admin) renderProductWithError(w http.ResponseWriter, r *http.Request, s *Session, in *store.ProductInput, errs map[string]string, msg string) {
	a.renderProduct(w, r, s, in, errs, http.StatusUnprocessableEntity)
}

func (a *Admin) productDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	if err := a.st.DeleteProduct(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "delete", "product", strconv.FormatInt(id, 10))
	a.redirect(w, r, "/admin/products", "Модель удалена")
}
