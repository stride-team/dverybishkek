// Package api serves the public JSON API (/api/v1), lead intake and /media.
package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gaus/api/internal/config"
	"gaus/api/internal/model"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

type Server struct {
	Cfg       *config.Config
	Store     *store.Store
	Log       *slog.Logger
	LeadLimit *Limiter
	EvLimit   *Limiter
	origins   map[string]bool
	now       func() time.Time

	cmu   sync.Mutex
	cache map[string]cached
}

type cached struct {
	ver  int64
	at   time.Time
	body []byte
	etag string
}

func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Server {
	s := &Server{Cfg: cfg, Store: st, Log: log, now: time.Now, cache: map[string]cached{},
		LeadLimit: NewLimiter(5, 30), EvLimit: NewLimiter(120, 5000), origins: map[string]bool{}}
	s.origins[strings.ToLower(cfg.SiteURL)] = true
	for _, o := range cfg.AllowedOrigins {
		s.origins[strings.ToLower(o)] = true
	}
	return s
}

// Register mounts the public routes on mux.
func (s *Server) Register(mux *http.ServeMux) {
	g := func(path string, h http.HandlerFunc) { mux.HandleFunc("GET "+path, h) }
	g("/api/v1/health", s.health)
	g("/api/v1/settings", s.settings)
	g("/api/v1/catalog", s.catalog)
	g("/api/v1/products", s.productsBySlugs)
	g("/api/v1/products/{slug}", s.product)
	g("/api/v1/services", s.services)
	g("/api/v1/services/{slug}", s.service)
	g("/api/v1/projects", s.projects)
	g("/api/v1/projects/{slug}", s.project)
	g("/api/v1/articles", s.articles)
	g("/api/v1/articles/{slug}", s.article)
	g("/api/v1/reviews", s.reviews)
	g("/api/v1/sitemap", s.sitemap)
	mux.HandleFunc("POST /api/v1/leads", s.postLead)
	mux.HandleFunc("POST /api/v1/events", s.postEvent)
	mux.HandleFunc("OPTIONS /api/v1/leads", s.preflight)
	mux.HandleFunc("OPTIONS /api/v1/events", s.preflight)
	mux.HandleFunc("GET /media/{path...}", s.serveMedia)
	mux.HandleFunc("HEAD /media/{path...}", s.serveMedia)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		s.writeErr(w, 404, "not_found", "Не найдено", nil)
	})
}

// ---------- helpers

func (s *Server) writeErr(w http.ResponseWriter, status int, code, msg string, fields map[string]string) {
	b, _ := json.Marshal(model.ApiError{Error: code, Message: msg, Fields: fields})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	w.Write(b)
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	s.Log.Error("internal error", "path", r.URL.Path, "err", err.Error())
	s.writeErr(w, 500, "internal", "Внутренняя ошибка. Попробуйте позже", nil)
}

// serveJSON renders (or reuses) the body, adds ETag and revalidation headers.
// key=="" disables caching (preview).
func (s *Server) serveJSON(w http.ResponseWriter, r *http.Request, key string, fn func() (any, error)) {
	var body []byte
	var etag string
	ver := s.Store.Version()
	if key != "" {
		s.cmu.Lock()
		c, ok := s.cache[key]
		s.cmu.Unlock()
		if ok && c.ver == ver && s.now().Sub(c.at) < 5*time.Second {
			body, etag = c.body, c.etag
		}
	}
	if body == nil {
		v, err := fn()
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				s.writeErr(w, 404, "not_found", "Не найдено", nil)
				return
			}
			s.internal(w, r, err)
			return
		}
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			s.internal(w, r, err)
			return
		}
		body = bytes.TrimRight(buf.Bytes(), "\n")
		sum := sha256.Sum256(body)
		etag = `"` + hex.EncodeToString(sum[:12]) + `"`
		if key != "" {
			s.cmu.Lock()
			if len(s.cache) > 400 {
				s.cache = map[string]cached{}
			}
			s.cache[key] = cached{ver: ver, at: s.now(), body: body, etag: etag}
			s.cmu.Unlock()
		}
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	if key == "" {
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Robots-Tag", "noindex")
	} else {
		h.Set("Cache-Control", "public, max-age=0, must-revalidate")
		h["ETag"] = []string{etag}
		if inm := r.Header.Get("If-None-Match"); inm != "" {
			for _, t := range strings.Split(inm, ",") {
				if strings.TrimPrefix(strings.TrimSpace(t), "W/") == etag {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
		}
	}
	w.Write(body)
}

func (s *Server) previewOK(r *http.Request, kind, slug string) bool {
	return validate.CheckPreviewToken(s.Cfg.PreviewSecret, kind, slug, r.URL.Query().Get("preview"), s.now())
}

// key is the cache key for endpoints that take no query parameters (a random query string must not fill the cache).
func key(r *http.Request) string { return r.URL.Path }

// ---------- read endpoints

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	ok := s.Store.Ping(ctx) == nil
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if !ok {
		w.WriteHeader(503)
	}
	json.NewEncoder(w).Encode(map[string]bool{"ok": ok, "db": ok})
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Settings(r.Context()) })
}

func (s *Server) catalog(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Catalog(r.Context()) })
}

var slugParam = regexp.MustCompile(`^[a-z0-9-]{1,80}$`)

func (s *Server) product(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	preview := r.URL.Query().Get("preview") != "" && s.previewOK(r, "product", slug)
	k := key(r)
	if preview {
		k = ""
	} else if r.URL.Query().Get("preview") != "" {
		k = r.URL.Path // invalid token behaves like no token; do not cache junk per token
	}
	s.serveJSON(w, r, k, func() (any, error) { return s.Store.Product(r.Context(), slug, preview) })
}

func (s *Server) productsBySlugs(w http.ResponseWriter, r *http.Request) {
	var slugs []string
	seen := map[string]bool{}
	for _, p := range strings.Split(r.URL.Query().Get("slugs"), ",") {
		p = strings.TrimSpace(p)
		if slugParam.MatchString(p) && !seen[p] {
			seen[p] = true
			slugs = append(slugs, p)
		}
		if len(slugs) == 24 {
			break
		}
	}
	if len(slugs) == 0 {
		s.serveJSON(w, r, "products:empty", func() (any, error) { return []model.ProductCard{}, nil })
		return
	}
	s.serveJSON(w, r, "products:"+strings.Join(slugs, ","), func() (any, error) { return s.Store.ProductCards(r.Context(), slugs) })
}

func (s *Server) services(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Services(r.Context()) })
}

func (s *Server) previewKey(r *http.Request, kind, slug string) (string, bool) {
	if r.URL.Query().Get("preview") == "" {
		return r.URL.Path, false
	}
	if s.previewOK(r, kind, slug) {
		return "", true
	}
	return r.URL.Path, false
}

func (s *Server) service(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	k, pv := s.previewKey(r, "service", slug)
	s.serveJSON(w, r, k, func() (any, error) { return s.Store.Service(r.Context(), slug, pv) })
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Projects(r.Context()) })
}

func (s *Server) project(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	k, pv := s.previewKey(r, "project", slug)
	s.serveJSON(w, r, k, func() (any, error) { return s.Store.Project(r.Context(), slug, pv) })
}

func (s *Server) articles(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Articles(r.Context()) })
}

func (s *Server) article(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	k, pv := s.previewKey(r, "article", slug)
	s.serveJSON(w, r, k, func() (any, error) { return s.Store.Article(r.Context(), slug, pv) })
}

func (s *Server) reviews(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Reviews(r.Context()) })
}

func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	s.serveJSON(w, r, key(r), func() (any, error) { return s.Store.Sitemap(r.Context()) })
}

// ---------- media files

var mediaPath = regexp.MustCompile(`^[0-9a-f]{32}/[0-9]{2,4}\.(avif|webp)$`)

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	p := r.PathValue("path")
	if !mediaPath.MatchString(p) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(s.Cfg.MediaDir, filepath.FromSlash(p)))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	ct := "image/webp"
	if strings.HasSuffix(p, ".avif") {
		ct = "image/avif"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// ---------- client ip / origin

func (s *Server) clientIP(r *http.Request) string {
	if s.Cfg.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) originAllowed(r *http.Request) (string, bool) {
	o := r.Header.Get("Origin")
	if o == "" {
		return "", false
	}
	return o, s.origins[strings.ToLower(strings.TrimRight(o, "/"))]
}

func (s *Server) preflight(w http.ResponseWriter, r *http.Request) {
	if o, ok := s.originAllowed(r); ok {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", o)
		h.Set("Access-Control-Allow-Methods", "POST")
		h.Set("Access-Control-Allow-Headers", "Content-Type")
		h.Set("Access-Control-Max-Age", "600")
		h.Add("Vary", "Origin")
	}
	w.WriteHeader(204)
}
