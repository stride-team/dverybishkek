package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gaus/api/internal/model"
	"gaus/api/internal/store"
)

// ---------- shared bits

type formView struct {
	IsNew      bool
	MediaOpts  []store.MediaOption
	Products   []store.ListItem
	PreviewURL string
	Extra      map[string]string
	Item       any
}

func (a *Admin) listPage(w http.ResponseWriter, r *http.Request, s *Session, section, title, base string, items []store.ListItem, err error) {
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	pg := a.page(s, section, title, map[string]any{"Items": items, "Base": base})
	pg.Flash = flash(r)
	a.render(w, "list.html", 200, pg)
}

func (a *Admin) formBase(r *http.Request, isNew bool) (formView, error) {
	mo, err := a.st.MediaOptions(r.Context())
	return formView{IsNew: isNew, MediaOpts: mo, Extra: map[string]string{}}, err
}

// finish handles the common tail of a save: validation errors, conflicts, redirect.
func (a *Admin) finishSave(w http.ResponseWriter, r *http.Request, s *Session, errs map[string]string, err error, id string, base, entity, flashMsg string, rerender func(map[string]string, int)) {
	if len(errs) > 0 {
		rerender(errs, http.StatusUnprocessableEntity)
		return
	}
	if err != nil {
		var ce store.ErrConflict
		if errors.As(err, &ce) {
			rerender(map[string]string{"_": ce.Msg}, http.StatusUnprocessableEntity)
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "save", entity, id)
	a.redirect(w, r, base+"/"+id, flashMsg)
}

func statusFromAction(r *http.Request, cur string) string {
	switch fv(r, "action") {
	case "publish":
		return "published"
	case "unpublish", "draft":
		return "draft"
	case "archive":
		return "archived"
	}
	if cur == "" {
		return "draft"
	}
	return cur
}

func flashFor(r *http.Request) string {
	switch fv(r, "action") {
	case "publish":
		return "Опубликовано"
	case "unpublish":
		return "Снято с публикации"
	case "archive":
		return "Отправлено в архив"
	}
	return "Сохранено"
}

func (a *Admin) renderForm(w http.ResponseWriter, r *http.Request, s *Session, tpl, section, title string, v formView, errs map[string]string, status int) {
	pg := a.page(s, section, title, v)
	pg.Flash = flash(r)
	pg.Errors = errs
	if len(errs) > 0 {
		pg.Error = "Проверьте поля формы — изменения не сохранены"
	}
	a.render(w, tpl, status, pg)
}

// ---------- categories

func (a *Admin) categoryList(w http.ResponseWriter, r *http.Request, s *Session) {
	l, err := a.st.ListCategories(r.Context())
	a.listPage(w, r, s, "categories", "Категории", "/admin/categories", l, err)
}

func (a *Admin) categoryForm(w http.ResponseWriter, r *http.Request, s *Session, in *store.CategoryInput, errs map[string]string, status int) {
	v, err := a.formBase(r, in.ID == 0)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	v.Item = in
	v.Extra["advice"] = strings.Join(in.Advice, "\n\n")
	title := "Новая категория"
	if in.ID != 0 {
		title = in.Name
	}
	a.renderForm(w, r, s, "category_form.html", "categories", title, v, errs, status)
}

func (a *Admin) categoryNew(w http.ResponseWriter, r *http.Request, s *Session) {
	a.categoryForm(w, r, s, &store.CategoryInput{Status: "published", SortOrder: 100}, nil, 200)
}

func (a *Admin) categoryEdit(w http.ResponseWriter, r *http.Request, s *Session) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	in, err := a.st.LoadCategory(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.categoryForm(w, r, s, in, nil, 200)
}

func (a *Admin) categorySave(w http.ResponseWriter, r *http.Request, s *Session) {
	var cur *store.CategoryInput
	if r.PathValue("id") != "" {
		id, ok := a.pathID(r)
		if !ok {
			a.notFound(w, r, s)
			return
		}
		var err error
		if cur, err = a.st.LoadCategory(r.Context(), id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				a.notFound(w, r, s)
				return
			}
			a.serverError(w, s, err)
			return
		}
	}
	in := &store.CategoryInput{Name: fv(r, "name"), H1: fv(r, "h1"), Lead: fv(r, "lead"), Advice: paraList(r.PostFormValue("advice")),
		Purpose: optStr(fv(r, "purpose")), CoverMedia: optStr(fv(r, "cover_media")), SortOrder: atoiDef(fv(r, "sort_order"), 100),
		SeoTitle: optStr(fv(r, "seo_title")), SeoDescription: optStr(fv(r, "seo_description")), IsDemo: fv(r, "is_demo") == "1"}
	if cur != nil {
		in.ID, in.Slug, in.IsDemo = cur.ID, cur.Slug, cur.IsDemo
	} else {
		in.Slug = strings.ToLower(fv(r, "slug"))
	}
	in.Status = statusFromAction(r, "published")
	errs := store.ValidateCategory(in, cur == nil)
	var id int64
	var err error
	if len(errs) == 0 {
		id, err = a.st.SaveCategory(r.Context(), in)
	}
	a.finishSave(w, r, s, errs, err, strconv.FormatInt(id, 10), "/admin/categories", "category", flashFor(r),
		func(e map[string]string, st int) { a.categoryForm(w, r, s, in, e, st) })
}

func (a *Admin) categoryDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	a.deleteGeneric(w, r, s, "/admin/categories", "category", "Категория удалена", func(r *http.Request, id int64) error { return a.st.DeleteCategory(r.Context(), id) })
}

func (a *Admin) deleteGeneric(w http.ResponseWriter, r *http.Request, s *Session, base, entity, msg string, del func(r *http.Request, id int64) error) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	if err := del(r, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "delete", entity, strconv.FormatInt(id, 10))
	a.redirect(w, r, base, msg)
}

// ---------- services

func formatSections(sec []model.ServiceSection) string {
	var b strings.Builder
	for i, s := range sec {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("## " + s.Title)
		for _, p := range s.Body {
			b.WriteString("\n\n" + p)
		}
		if len(s.List) > 0 {
			b.WriteString("\n")
			for _, it := range s.List {
				b.WriteString("\n- " + it)
			}
		}
	}
	return b.String()
}

// parseSections: "## Title" starts a section; "- item" lines form its list; other blocks are paragraphs.
func parseSections(src string) []model.ServiceSection {
	var out []model.ServiceSection
	var cur *model.ServiceSection
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
		}
	}
	for _, blk := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n\n") {
		blk = strings.TrimSpace(blk)
		if blk == "" {
			continue
		}
		lines := strings.Split(blk, "\n")
		rest := lines
		if strings.HasPrefix(lines[0], "## ") {
			flush()
			cur = &model.ServiceSection{Title: strings.TrimSpace(lines[0][3:]), Body: []string{}}
			rest = lines[1:]
		} else if cur == nil {
			cur = &model.ServiceSection{Title: "", Body: []string{}}
		}
		var para []string
		for _, l := range rest {
			if t := strings.TrimSpace(l); strings.HasPrefix(t, "- ") {
				cur.List = append(cur.List, strings.TrimSpace(t[2:]))
			} else if t != "" {
				para = append(para, t)
			}
		}
		if len(para) > 0 {
			cur.Body = append(cur.Body, strings.Join(para, " "))
		}
	}
	flush()
	return out
}

func (a *Admin) serviceList(w http.ResponseWriter, r *http.Request, s *Session) {
	l, err := a.st.ListServices(r.Context())
	a.listPage(w, r, s, "services", "Услуги", "/admin/services", l, err)
}

func (a *Admin) serviceForm(w http.ResponseWriter, r *http.Request, s *Session, in *store.ServiceInput, errs map[string]string, status int) {
	v, err := a.formBase(r, in.ID == 0)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	v.Item = in
	v.Extra["sections"] = formatSections(in.Sections)
	if in.ID != 0 {
		v.PreviewURL = a.previewURL("service", in.Slug, "/uslugi/"+in.Slug+"/")
	}
	title := "Новая услуга"
	if in.ID != 0 {
		title = in.Name
	}
	a.renderForm(w, r, s, "service_form.html", "services", title, v, errs, status)
}

func (a *Admin) serviceNew(w http.ResponseWriter, r *http.Request, s *Session) {
	a.serviceForm(w, r, s, &store.ServiceInput{Status: "draft", SortOrder: 100}, nil, 200)
}

func (a *Admin) serviceEdit(w http.ResponseWriter, r *http.Request, s *Session) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	in, err := a.st.LoadService(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.serviceForm(w, r, s, in, nil, 200)
}

func (a *Admin) serviceSave(w http.ResponseWriter, r *http.Request, s *Session) {
	var cur *store.ServiceInput
	if r.PathValue("id") != "" {
		id, ok := a.pathID(r)
		if !ok {
			a.notFound(w, r, s)
			return
		}
		var err error
		if cur, err = a.st.LoadService(r.Context(), id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				a.notFound(w, r, s)
				return
			}
			a.serverError(w, s, err)
			return
		}
	}
	in := &store.ServiceInput{Name: fv(r, "name"), H1: fv(r, "h1"), Lead: fv(r, "lead"), Sections: parseSections(r.PostFormValue("sections")),
		Territory: optStr(fv(r, "territory")), PriceNote: optStr(fv(r, "price_note")), Includes: lineList(r.PostFormValue("includes")),
		Prepare: lineList(r.PostFormValue("prepare")), Confirmed: fv(r, "confirmed") == "1", CoverMedia: optStr(fv(r, "cover_media")),
		SortOrder: atoiDef(fv(r, "sort_order"), 100), SeoTitle: optStr(fv(r, "seo_title")), SeoDescription: optStr(fv(r, "seo_description")),
		IsDemo: fv(r, "is_demo") == "1"}
	curStatus := "draft"
	if cur != nil {
		in.ID, in.Slug, in.IsDemo, curStatus = cur.ID, cur.Slug, cur.IsDemo, cur.Status
	} else {
		in.Slug = strings.ToLower(fv(r, "slug"))
	}
	in.Status = statusFromAction(r, curStatus)
	errs := store.ValidateService(in, cur == nil)
	var id int64
	var err error
	if len(errs) == 0 {
		id, err = a.st.SaveService(r.Context(), in)
	}
	a.finishSave(w, r, s, errs, err, strconv.FormatInt(id, 10), "/admin/services", "service", flashFor(r),
		func(e map[string]string, st int) { a.serviceForm(w, r, s, in, e, st) })
}

func (a *Admin) serviceDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	a.deleteGeneric(w, r, s, "/admin/services", "service", "Услуга удалена", func(r *http.Request, id int64) error { return a.st.DeleteService(r.Context(), id) })
}

// ---------- projects

func (a *Admin) projectList(w http.ResponseWriter, r *http.Request, s *Session) {
	l, err := a.st.ListProjects(r.Context())
	a.listPage(w, r, s, "projects", "Работы", "/admin/projects", l, err)
}

func (a *Admin) projectForm(w http.ResponseWriter, r *http.Request, s *Session, in *store.ProjectInput, errs map[string]string, status int) {
	v, err := a.formBase(r, in.ID == 0)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	v.Item = in
	v.Products, _ = a.st.ListProducts(r.Context())
	v.Extra["before"], v.Extra["after"] = strings.Join(in.Before, "\n"), strings.Join(in.After, "\n")
	if in.ID != 0 {
		v.PreviewURL = a.previewURL("project", in.Slug, "/raboty/"+in.Slug+"/")
	}
	title := "Новая работа"
	if in.ID != 0 {
		title = in.Title
	}
	a.renderForm(w, r, s, "project_form.html", "projects", title, v, errs, status)
}

func (a *Admin) projectNew(w http.ResponseWriter, r *http.Request, s *Session) {
	a.projectForm(w, r, s, &store.ProjectInput{Status: "draft", ObjectType: "apartment", SortOrder: 100}, nil, 200)
}

func (a *Admin) projectEdit(w http.ResponseWriter, r *http.Request, s *Session) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	in, err := a.st.LoadProject(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.projectForm(w, r, s, in, nil, 200)
}

func (a *Admin) projectSave(w http.ResponseWriter, r *http.Request, s *Session) {
	var cur *store.ProjectInput
	if r.PathValue("id") != "" {
		id, ok := a.pathID(r)
		if !ok {
			a.notFound(w, r, s)
			return
		}
		var err error
		if cur, err = a.st.LoadProject(r.Context(), id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				a.notFound(w, r, s)
				return
			}
			a.serverError(w, s, err)
			return
		}
	}
	errs := map[string]string{}
	year, ok := optInt(fv(r, "year"))
	if !ok {
		errs["year"] = "Год — число"
	}
	in := &store.ProjectInput{Title: fv(r, "title"), ObjectType: fv(r, "object_type"), Area: optStr(fv(r, "area")), CoverMedia: optStr(fv(r, "cover_media")),
		ProductSlug: optStr(fv(r, "product_slug")), Year: year, Task: fv(r, "task"), Solution: fv(r, "solution"), Finishes: optStr(fv(r, "finishes")),
		Before: lineList(r.PostFormValue("before")), After: lineList(r.PostFormValue("after")), SortOrder: atoiDef(fv(r, "sort_order"), 100),
		SeoTitle: optStr(fv(r, "seo_title")), SeoDescription: optStr(fv(r, "seo_description")), IsDemo: fv(r, "is_demo") == "1"}
	curStatus := "draft"
	if cur != nil {
		in.ID, in.Slug, in.IsDemo, curStatus = cur.ID, cur.Slug, cur.IsDemo, cur.Status
	} else {
		in.Slug = strings.ToLower(fv(r, "slug"))
	}
	in.Status = statusFromAction(r, curStatus)
	for k, v := range store.ValidateProject(in, cur == nil) {
		errs[k] = v
	}
	var id int64
	var err error
	if len(errs) == 0 {
		id, err = a.st.SaveProject(r.Context(), in)
	}
	a.finishSave(w, r, s, errs, err, strconv.FormatInt(id, 10), "/admin/projects", "project", flashFor(r),
		func(e map[string]string, st int) { a.projectForm(w, r, s, in, e, st) })
}

func (a *Admin) projectDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	a.deleteGeneric(w, r, s, "/admin/projects", "project", "Работа удалена", func(r *http.Request, id int64) error { return a.st.DeleteProject(r.Context(), id) })
}

// ---------- articles

func (a *Admin) articleList(w http.ResponseWriter, r *http.Request, s *Session) {
	l, err := a.st.ListArticles(r.Context())
	a.listPage(w, r, s, "articles", "Статьи", "/admin/articles", l, err)
}

func (a *Admin) articleForm(w http.ResponseWriter, r *http.Request, s *Session, in *store.ArticleInput, body string, errs map[string]string, status int) {
	v, err := a.formBase(r, in.ID == 0)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	v.Item = in
	v.Products, _ = a.st.ListProducts(r.Context())
	v.Extra["body"] = body
	v.Extra["related"] = strings.Join(in.RelatedSlugs, ", ")
	v.Extra["date"] = in.PublishedAt.In(bishkek).Format("2006-01-02")
	if in.ID != 0 {
		v.PreviewURL = a.previewURL("article", in.Slug, "/stati/"+in.Slug+"/")
	}
	title := "Новая статья"
	if in.ID != 0 {
		title = in.Title
	}
	a.renderForm(w, r, s, "article_form.html", "articles", title, v, errs, status)
}

func (a *Admin) articleNew(w http.ResponseWriter, r *http.Request, s *Session) {
	a.articleForm(w, r, s, &store.ArticleInput{Status: "draft", PublishedAt: time.Now()}, "", nil, 200)
}

func (a *Admin) articleEdit(w http.ResponseWriter, r *http.Request, s *Session) {
	id, ok := a.pathID(r)
	if !ok {
		a.notFound(w, r, s)
		return
	}
	in, err := a.st.LoadArticle(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.articleForm(w, r, s, in, articleMarkup(in.Body), nil, 200)
}

func (a *Admin) articleSave(w http.ResponseWriter, r *http.Request, s *Session) {
	var cur *store.ArticleInput
	if r.PathValue("id") != "" {
		id, ok := a.pathID(r)
		if !ok {
			a.notFound(w, r, s)
			return
		}
		var err error
		if cur, err = a.st.LoadArticle(r.Context(), id); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				a.notFound(w, r, s)
				return
			}
			a.serverError(w, s, err)
			return
		}
	}
	errs := map[string]string{}
	bodySrc := r.PostFormValue("body")
	pub := time.Now()
	if d := fv(r, "published_at"); d != "" {
		t, err := time.ParseInLocation("2006-01-02", d, bishkek)
		if err != nil {
			errs["published_at"] = "Дата в формате ГГГГ-ММ-ДД"
		} else {
			pub = t.Add(9 * time.Hour)
		}
	}
	in := &store.ArticleInput{Title: fv(r, "title"), Lead: fv(r, "lead"), CoverMedia: optStr(fv(r, "cover_media")), PublishedAt: pub,
		Body: parseArticle(bodySrc), SeoTitle: optStr(fv(r, "seo_title")), SeoDescription: optStr(fv(r, "seo_description")), IsDemo: fv(r, "is_demo") == "1"}
	for _, x := range strings.Split(fv(r, "related"), ",") {
		if x = strings.TrimSpace(x); x != "" {
			in.RelatedSlugs = append(in.RelatedSlugs, x)
		}
	}
	curStatus := "draft"
	if cur != nil {
		in.ID, in.Slug, in.IsDemo, curStatus = cur.ID, cur.Slug, cur.IsDemo, cur.Status
	} else {
		in.Slug = strings.ToLower(fv(r, "slug"))
	}
	in.Status = statusFromAction(r, curStatus)
	for k, v := range store.ValidateArticle(in, cur == nil) {
		errs[k] = v
	}
	// every figure must reference an existing media item
	for _, b := range in.Body {
		if b.Type == "figure" {
			if _, err := a.st.GetMedia(r.Context(), b.Text); err != nil {
				errs["body"] = "В тексте есть фото, которого нет в медиатеке: " + b.Text
			}
		}
	}
	var id int64
	var err error
	if len(errs) == 0 {
		id, err = a.st.SaveArticle(r.Context(), in)
	}
	a.finishSave(w, r, s, errs, err, strconv.FormatInt(id, 10), "/admin/articles", "article", flashFor(r),
		func(e map[string]string, st int) { a.articleForm(w, r, s, in, bodySrc, e, st) })
}

func (a *Admin) articleDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	a.deleteGeneric(w, r, s, "/admin/articles", "article", "Статья удалена", func(r *http.Request, id int64) error { return a.st.DeleteArticle(r.Context(), id) })
}

// ---------- reviews

func (a *Admin) reviewList(w http.ResponseWriter, r *http.Request, s *Session) {
	l, err := a.st.ListReviews(r.Context())
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	pg := a.page(s, "reviews", "Отзывы", l)
	pg.Flash = flash(r)
	a.render(w, "reviews.html", 200, pg)
}

func (a *Admin) reviewForm(w http.ResponseWriter, r *http.Request, s *Session, in *store.ReviewInput, errs map[string]string, status int) {
	v := formView{IsNew: in.ID == "", Item: in, Extra: map[string]string{}}
	if in.Date != nil {
		v.Extra["date"] = in.Date.Format("2006-01-02")
	}
	title := "Новый отзыв"
	if in.ID != "" {
		title = "Отзыв: " + in.Author
	}
	a.renderForm(w, r, s, "review_form.html", "reviews", title, v, errs, status)
}

func (a *Admin) reviewNew(w http.ResponseWriter, r *http.Request, s *Session) {
	a.reviewForm(w, r, s, &store.ReviewInput{Status: "published"}, nil, 200)
}

func (a *Admin) reviewEdit(w http.ResponseWriter, r *http.Request, s *Session) {
	in, err := a.st.LoadReview(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		a.notFound(w, r, s)
		return
	}
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	a.reviewForm(w, r, s, in, nil, 200)
}

func (a *Admin) reviewSave(w http.ResponseWriter, r *http.Request, s *Session) {
	errs := map[string]string{}
	in := &store.ReviewInput{ID: r.PathValue("id"), Author: fv(r, "author"), Text: fv(r, "text"), Source: fv(r, "source"),
		SourceURL: optStr(fv(r, "source_url")), Verified: fv(r, "verified") == "1", SortOrder: atoiDef(fv(r, "sort_order"), 100),
		Status: fv(r, "status"), IsDemo: fv(r, "is_demo") == "1"}
	if in.ID != "" {
		if cur, err := a.st.LoadReview(r.Context(), in.ID); err == nil {
			in.IsDemo = cur.IsDemo
		}
	}
	if in.Status == "" {
		in.Status = "published"
	}
	if d := fv(r, "date"); d != "" {
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			errs["date"] = "Дата в формате ГГГГ-ММ-ДД"
		} else {
			in.Date = &t
		}
	}
	for k, v := range store.ValidateReview(in) {
		errs[k] = v
	}
	var id string
	var err error
	if len(errs) == 0 {
		id, err = a.st.SaveReview(r.Context(), in)
	}
	a.finishSave(w, r, s, errs, err, id, "/admin/reviews", "review", "Сохранено",
		func(e map[string]string, st int) { a.reviewForm(w, r, s, in, e, st) })
}

func (a *Admin) reviewDelete(w http.ResponseWriter, r *http.Request, s *Session) {
	id := r.PathValue("id")
	if err := a.st.DeleteReview(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.notFound(w, r, s)
			return
		}
		a.serverError(w, s, err)
		return
	}
	a.st.Audit(r.Context(), s.User.Email, "delete", "review", id)
	a.redirect(w, r, "/admin/reviews", "Отзыв удалён")
}
