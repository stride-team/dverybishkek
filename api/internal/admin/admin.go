// Package admin is the closed, server-rendered back office under /admin (html/template, Russian UI).
package admin

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"gaus/api/internal/config"
	"gaus/api/internal/model"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

//go:embed templates/*.html
var tplFS embed.FS

const cookieName = "gaus_admin"

type Admin struct {
	cfg   *config.Config
	st    *store.Store
	log   *slog.Logger
	tpl   map[string]*template.Template
	fails *failLimiter
	now   func() time.Time
}

type Session struct {
	User  store.AdminUser
	CSRF  string
	Token string
}

func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Admin {
	a := &Admin{cfg: cfg, st: st, log: log, fails: newFailLimiter(5, 15*time.Minute), now: time.Now}
	a.tpl = map[string]*template.Template{}
	entries, _ := tplFS.ReadDir("templates")
	for _, e := range entries {
		if e.Name() == "layout.html" {
			continue
		}
		t := template.Must(template.New(e.Name()).Funcs(a.funcs()).ParseFS(tplFS, "templates/layout.html", "templates/"+e.Name()))
		a.tpl[e.Name()] = t
	}
	return a
}

// ---------- routing

func (a *Admin) Register(mux *http.ServeMux) {
	h := func(pattern string, fn func(http.ResponseWriter, *http.Request, *Session)) {
		mux.HandleFunc(pattern, a.secure(a.auth(fn)))
	}
	pub := func(pattern string, fn http.HandlerFunc) { mux.HandleFunc(pattern, a.secure(fn)) }

	pub("GET /admin/login", a.loginForm)
	pub("POST /admin/login", a.loginPost)
	pub("GET /admin", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/admin/", http.StatusSeeOther) })
	h("GET /admin/{$}", a.dashboard)
	h("POST /admin/logout", a.logout)

	h("GET /admin/products", a.productList)
	h("GET /admin/products/new", a.productNew)
	h("POST /admin/products", a.productSave)
	h("GET /admin/products/{id}", a.productEdit)
	h("POST /admin/products/{id}", a.productSave)
	h("POST /admin/products/{id}/delete", a.productDelete)

	h("GET /admin/categories", a.categoryList)
	h("GET /admin/categories/new", a.categoryNew)
	h("POST /admin/categories", a.categorySave)
	h("GET /admin/categories/{id}", a.categoryEdit)
	h("POST /admin/categories/{id}", a.categorySave)
	h("POST /admin/categories/{id}/delete", a.categoryDelete)

	h("GET /admin/services", a.serviceList)
	h("GET /admin/services/new", a.serviceNew)
	h("POST /admin/services", a.serviceSave)
	h("GET /admin/services/{id}", a.serviceEdit)
	h("POST /admin/services/{id}", a.serviceSave)
	h("POST /admin/services/{id}/delete", a.serviceDelete)

	h("GET /admin/projects", a.projectList)
	h("GET /admin/projects/new", a.projectNew)
	h("POST /admin/projects", a.projectSave)
	h("GET /admin/projects/{id}", a.projectEdit)
	h("POST /admin/projects/{id}", a.projectSave)
	h("POST /admin/projects/{id}/delete", a.projectDelete)

	h("GET /admin/articles", a.articleList)
	h("GET /admin/articles/new", a.articleNew)
	h("POST /admin/articles", a.articleSave)
	h("GET /admin/articles/{id}", a.articleEdit)
	h("POST /admin/articles/{id}", a.articleSave)
	h("POST /admin/articles/{id}/delete", a.articleDelete)

	h("GET /admin/reviews", a.reviewList)
	h("GET /admin/reviews/new", a.reviewNew)
	h("POST /admin/reviews", a.reviewSave)
	h("GET /admin/reviews/{id}", a.reviewEdit)
	h("POST /admin/reviews/{id}", a.reviewSave)
	h("POST /admin/reviews/{id}/delete", a.reviewDelete)

	h("GET /admin/settings", a.settingsForm)
	h("POST /admin/settings", a.settingsSave)

	h("GET /admin/leads", a.leadList)
	h("GET /admin/leads/{id}", a.leadView)
	h("POST /admin/leads/{id}", a.leadUpdate)

	h("GET /admin/media", a.mediaList)
	h("POST /admin/media", a.mediaUpload)
	h("POST /admin/media/{id}", a.mediaUpdate)
	h("POST /admin/media/{id}/delete", a.mediaDelete)

	// anything else under /admin: guests go to login, users get 404
	mux.HandleFunc("/admin/", a.secure(a.auth(func(w http.ResponseWriter, r *http.Request, s *Session) {
		a.notFound(w, r, s)
	})))
}

// secure adds the headers every admin response carries.
func (a *Admin) secure(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		next(w, r)
	}
}

const maxFormBytes = 80 << 20

// auth requires a valid session and, for POST, a valid CSRF token.
func (a *Admin) auth(fn func(http.ResponseWriter, *http.Request, *Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || c.Value == "" {
			a.toLogin(w, r)
			return
		}
		u, csrf, err := a.st.SessionByToken(r.Context(), c.Value)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				a.log.Error("session lookup", "err", err.Error())
			}
			a.clearCookie(w, r)
			a.toLogin(w, r)
			return
		}
		s := &Session{User: *u, CSRF: csrf, Token: c.Value}
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
			var perr error
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				perr = r.ParseMultipartForm(8 << 20)
			} else {
				perr = r.ParseForm()
			}
			got := r.PostFormValue("csrf")
			if perr != nil && got == "" {
				a.forbid(w, "Не удалось прочитать форму (возможно, файл слишком большой)")
				return
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(csrf)) != 1 {
				a.forbid(w, "Форма устарела или подделана. Обновите страницу и повторите")
				return
			}
		}
		fn(w, r, s)
	}
}

func (a *Admin) forbid(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	fmt.Fprintln(w, msg)
}

func (a *Admin) toLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (a *Admin) isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.HasPrefix(a.cfg.SiteURL, "https://") ||
		(a.cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
}

func (a *Admin) setCookie(w http.ResponseWriter, r *http.Request, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/admin", Expires: exp, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: a.isHTTPS(r)})
}

func (a *Admin) clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/admin", MaxAge: -1, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: a.isHTTPS(r)})
}

func (a *Admin) clientIP(r *http.Request) string {
	if a.cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// ---------- rendering

type Page struct {
	Title   string
	Section string
	User    string
	CSRF    string
	Flash   string
	Error   string
	Errors  map[string]string
	Data    any
}

func (a *Admin) render(w http.ResponseWriter, name string, status int, p Page) {
	t, ok := a.tpl[name]
	if !ok {
		http.Error(w, "template "+name, 500)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout", p); err != nil {
		a.log.Error("template", "name", name, "err", err.Error())
		http.Error(w, "Ошибка шаблона", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

func (a *Admin) page(s *Session, section, title string, data any) Page {
	p := Page{Title: title, Section: section, Data: data, Errors: map[string]string{}}
	if s != nil {
		p.User, p.CSRF = s.User.Email, s.CSRF
	}
	return p
}

func (a *Admin) notFound(w http.ResponseWriter, r *http.Request, s *Session) {
	a.render(w, "message.html", 404, a.page(s, "", "Не найдено", "Такой страницы нет"))
}

func (a *Admin) serverError(w http.ResponseWriter, s *Session, err error) {
	a.log.Error("admin error", "err", err.Error())
	a.render(w, "message.html", 500, a.page(s, "", "Ошибка", "Внутренняя ошибка. Подробности — в журнале сервера"))
}

// redirect with a one-time flash passed in the query (no personal data).
func (a *Admin) redirect(w http.ResponseWriter, r *http.Request, path, flash string) {
	if flash != "" {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + "ok=" + url.QueryEscape(flash)
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}

func flash(r *http.Request) string { return r.URL.Query().Get("ok") }

func (a *Admin) pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// ---------- login

func (a *Admin) loginToken(exp int64) string {
	m := hmac.New(sha256.New, []byte(a.cfg.SessionSecret))
	fmt.Fprintf(m, "login:%d", exp)
	return fmt.Sprintf("%d.%s", exp, hex.EncodeToString(m.Sum(nil)))
}

func (a *Admin) loginTokenOK(tok string) bool {
	p, sig, ok := strings.Cut(tok, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(p, 10, 64)
	if err != nil || a.now().Unix() > exp {
		return false
	}
	want := a.loginToken(exp)
	return hmac.Equal([]byte(want), []byte(p+"."+sig))
}

func (a *Admin) loginForm(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if _, _, err := a.st.SessionByToken(r.Context(), c.Value); err == nil {
			http.Redirect(w, r, "/admin/", http.StatusSeeOther)
			return
		}
	}
	a.renderLogin(w, "", 200)
}

func (a *Admin) renderLogin(w http.ResponseWriter, errMsg string, status int) {
	p := Page{Title: "Вход", Error: errMsg, CSRF: a.loginToken(a.now().Add(2 * time.Hour).Unix())}
	a.render(w, "login.html", status, p)
}

func (a *Admin) loginPost(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil || !a.loginTokenOK(r.PostFormValue("csrf")) {
		a.forbid(w, "Форма устарела. Обновите страницу и повторите")
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.PostFormValue("email")))
	pass := r.PostFormValue("password")
	ipKey, emKey := "ip:"+a.clientIP(r), "em:"+email
	if a.fails.blocked(ipKey) || a.fails.blocked(emKey) {
		a.renderLogin(w, "Слишком много попыток входа. Подождите 15 минут", http.StatusTooManyRequests)
		return
	}
	u, hash, err := a.st.AdminByEmail(r.Context(), email)
	ok := false
	if err == nil {
		ok = verifyPassword(pass, hash)
	} else {
		dummyVerify(pass)
	}
	if !ok {
		a.fails.fail(ipKey)
		a.fails.fail(emKey)
		a.renderLogin(w, "Неверная почта или пароль", http.StatusUnauthorized)
		return
	}
	a.fails.reset(emKey)
	tok, _, exp, err := a.st.CreateSession(r.Context(), u.ID)
	if err != nil {
		a.log.Error("create session", "err", err.Error())
		a.renderLogin(w, "Не удалось войти. Попробуйте позже", 500)
		return
	}
	a.setCookie(w, r, tok, exp)
	a.st.Audit(r.Context(), u.Email, "login", "session", "")
	http.Redirect(w, r, "/admin/", http.StatusSeeOther)
}

func (a *Admin) logout(w http.ResponseWriter, r *http.Request, s *Session) {
	_ = a.st.DeleteSession(r.Context(), s.Token)
	a.clearCookie(w, r)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

// ---------- failed-login limiter

type failLimiter struct {
	max  int
	win  time.Duration
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newFailLimiter(max int, win time.Duration) *failLimiter {
	return &failLimiter{max: max, win: win, hits: map[string][]time.Time{}}
}

func (f *failLimiter) prune(k string) []time.Time {
	var keep []time.Time
	for _, t := range f.hits[k] {
		if time.Since(t) < f.win {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		delete(f.hits, k)
	} else {
		f.hits[k] = keep
	}
	return keep
}
func (f *failLimiter) blocked(k string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.prune(k)) >= f.max
}
func (f *failLimiter) fail(k string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prune(k)
	f.hits[k] = append(f.hits[k], time.Now())
}
func (f *failLimiter) reset(k string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.hits, k)
}

// ---------- dashboard

type dashData struct {
	LeadCounts map[string]int
	Products   map[string]int
	Events     []store.EventTotal
	Audit      []store.AuditRow
	Mode       string
	Indexable  bool
}

func (a *Admin) dashboard(w http.ResponseWriter, r *http.Request, s *Session) {
	ctx := r.Context()
	lc, err := a.st.LeadCounts(ctx)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	prods, err := a.st.ListProducts(ctx)
	if err != nil {
		a.serverError(w, s, err)
		return
	}
	pc := map[string]int{}
	for _, p := range prods {
		pc[p.Status]++
	}
	ev, _ := a.st.EventTotals(ctx, 30)
	au, _ := a.st.RecentAudit(ctx, 12)
	a.render(w, "dashboard.html", 200, a.page(s, "dashboard", "Обзор", dashData{lc, pc, ev, au, a.cfg.SiteMode, a.cfg.Indexable()}))
}

// previewURL builds the site preview link for a draft.
func (a *Admin) previewURL(kind, slug, path string) string {
	return a.cfg.SiteURL + path + "?preview=" + validate.PreviewToken(a.cfg.PreviewSecret, kind, slug, a.now())
}

var _ = model.Price{}
