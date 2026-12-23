package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"gaus/api/internal/app"
	"gaus/api/internal/auth"
	"gaus/api/internal/config"
	"gaus/api/internal/db"
	"gaus/api/internal/media"
	"gaus/api/internal/model"
	"gaus/api/internal/seed"
	"gaus/api/internal/store"
	"gaus/api/internal/validate"
)

const testSite = "http://site.test"

type env struct {
	t      *testing.T
	ctx    context.Context
	cfg    *config.Config
	st     *store.Store
	app    *app.App
	srv    *httptest.Server
	mediaD string
}

func newEnv(t *testing.T, mode string, shared *store.Store, mediaDir string) *env {
	// every server gets its own Store (own mode and cache version) over the same pool
	st := store.New(shared.Pool, store.Env{}, shared.Media)
	cfg := &config.Config{SiteURL: testSite, SiteMode: mode, SiteIndexable: true, SessionSecret: strings.Repeat("s", 40),
		PreviewSecret: strings.Repeat("p", 32), MediaDir: mediaDir, AllowedOrigins: []string{"http://127.0.0.1:4321"}}
	st.Env = store.Env{SiteURL: testSite, Mode: mode, Indexable: cfg.Indexable(), PreviewSecret: cfg.PreviewSecret}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := app.New(cfg, st, log)
	a.API.LeadLimit = apiLimiter(100000, 100000)
	e := &env{t: t, ctx: context.Background(), cfg: cfg, st: st, app: a, mediaD: mediaDir}
	e.srv = httptest.NewServer(a.Handler)
	t.Cleanup(e.srv.Close)
	return e
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func dsn(t *testing.T) string {
	u := os.Getenv("TEST_DATABASE_URL")
	if u == "" {
		t.Skip("TEST_DATABASE_URL не задан")
	}
	return u
}

func resetDB(t *testing.T, url string) {
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
}

// ---------- tiny HTTP helpers

func (e *env) do(method, path string, body io.Reader, hdr map[string]string) (*http.Response, []byte) {
	req, _ := http.NewRequest(method, e.srv.URL+path, body)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

func (e *env) getJSON(path string, v any) int {
	res, b := e.do("GET", path, nil, nil)
	if v != nil && res.StatusCode == 200 {
		if err := json.Unmarshal(b, v); err != nil {
			e.t.Fatalf("%s: %v\n%s", path, err, b)
		}
	}
	return res.StatusCode
}

func (e *env) postLead(body any, hdr map[string]string) (*http.Response, map[string]any) {
	var b []byte
	switch x := body.(type) {
	case string:
		b = []byte(x)
	default:
		b, _ = json.Marshal(x)
	}
	h := map[string]string{"Content-Type": "application/json", "Origin": testSite}
	for k, v := range hdr {
		h[k] = v
	}
	res, rb := e.do("POST", "/api/v1/leads", bytes.NewReader(b), h)
	var out map[string]any
	json.Unmarshal(rb, &out)
	return res, out
}

type adminClient struct {
	e    *env
	c    *http.Client
	csrf string
}

var csrfRe = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (e *env) login(email, pass string) *adminClient {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ac := &adminClient{e: e, c: c}
	res, body := ac.req("GET", "/admin/login", nil, "")
	if res.StatusCode != 200 {
		e.t.Fatalf("login page %d", res.StatusCode)
	}
	m := csrfRe.FindSubmatch(body)
	if m == nil {
		e.t.Fatal("no csrf on login")
	}
	res, _ = ac.req("POST", "/admin/login", strings.NewReader(url.Values{"csrf": {string(m[1])}, "email": {email}, "password": {pass}}.Encode()), "application/x-www-form-urlencoded")
	if res.StatusCode != 303 {
		e.t.Fatalf("login status %d", res.StatusCode)
	}
	_, body = ac.req("GET", "/admin/products", nil, "")
	m = csrfRe.FindSubmatch(body)
	_, body2 := ac.req("GET", "/admin/products/new", nil, "")
	if m2 := csrfRe.FindSubmatch(body2); m2 != nil {
		ac.csrf = string(m2[1])
	} else {
		e.t.Fatal("no csrf after login")
	}
	return ac
}

func (a *adminClient) req(method, path string, body io.Reader, ct string) (*http.Response, []byte) {
	req, _ := http.NewRequest(method, a.e.srv.URL+path, body)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	res, err := a.c.Do(req)
	if err != nil {
		a.e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

func (a *adminClient) post(path string, v url.Values) (*http.Response, []byte) {
	return a.req("POST", path, strings.NewReader(v.Encode()), "application/x-www-form-urlencoded")
}

// ---------- the test

func TestIntegration(t *testing.T) {
	dbURL := dsn(t)
	resetDB(t, dbURL)
	ctx := context.Background()
	pool, err := db.Open(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	mediaDir := t.TempDir()
	st := store.New(pool, store.Env{}, &media.Processor{Dir: mediaDir})

	t.Run("migrations from scratch are idempotent", func(t *testing.T) {
		applied, err := db.Migrate(ctx, pool)
		if err != nil || len(applied) == 0 {
			t.Fatalf("applied=%v err=%v", applied, err)
		}
		again, err := db.Migrate(ctx, pool)
		if err != nil || len(again) != 0 {
			t.Fatalf("second run applied=%v err=%v", again, err)
		}
	})

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Run("seed base and demo twice", func(t *testing.T) {
		st.Env.Mode = "demo"
		for i := 0; i < 2; i++ {
			if err := seed.Base(ctx, st, "../../../seed/base.json", log); err != nil {
				t.Fatal(err)
			}
			if err := seed.Demo(ctx, st, "../../../demo/seed.json", "../../../demo/media", log); err != nil {
				t.Fatal(err)
			}
		}
		var n, m int
		pool.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&n)
		pool.QueryRow(ctx, `SELECT count(*) FROM media`).Scan(&m)
		if n != 13 || m != 6 {
			t.Fatalf("products=%d media=%d (seed not idempotent?)", n, m)
		}
	})

	demo := newEnv(t, "demo", st, mediaDir)

	t.Run("catalog and Gran shape", func(t *testing.T) {
		var cat model.CatalogResponse
		if demo.getJSON("/api/v1/catalog", &cat) != 200 {
			t.Fatal("catalog")
		}
		if len(cat.Products) != 12 {
			t.Fatalf("products %d (archived must be hidden)", len(cat.Products))
		}
		for i := 1; i < len(cat.Products); i++ {
			if cat.Products[i-1].SortOrder > cat.Products[i].SortOrder {
				t.Fatal("not sorted by sortOrder")
			}
		}
		if cat.LinePriceFromSom == nil || *cat.LinePriceFromSom != 19000 || len(cat.Categories) != 2 || len(cat.Facets) != 5 {
			t.Fatalf("catalog meta: %+v", cat)
		}
		var raw map[string]any
		demo.getJSON("/api/v1/products/gran-g01", &raw)
		if raw["price"] != nil {
			t.Fatalf("Gran price must be null, got %v", raw["price"])
		}
		for _, k := range []string{"kind", "lead", "story", "gallery", "finishes", "variants", "hardware", "specs", "sizes", "priceIncludes", "priceExtras", "priceFactors", "orderTerms", "warranty", "faq", "projects", "alternatives", "seo", "updatedAt", "categorySlugs", "defaultExterior", "facets", "elevation", "cover", "coverInterior"} {
			if _, ok := raw[k]; !ok {
				t.Errorf("missing key %s", k)
			}
		}
		var gran model.Product
		demo.getJSON("/api/v1/products/gran-g01", &gran)
		if len(gran.Variants) != 3 || !gran.Variants[0].IsDefault || gran.Variants[0].Price != nil {
			t.Fatalf("variants: %+v", gran.Variants)
		}
		if len(gran.Gallery.Exterior) != 1 || len(gran.Gallery.Interior) != 1 || len(gran.Gallery.Detail) != 1 {
			t.Fatalf("gallery: %d/%d/%d", len(gran.Gallery.Exterior), len(gran.Gallery.Interior), len(gran.Gallery.Detail))
		}
		if gran.DefaultExterior == nil || *gran.DefaultInterior != "Светлый дуб" || len(gran.CategorySlugs) != 2 || gran.Cover == nil || gran.Cover.Frame == nil {
			t.Fatalf("card fields: %+v", gran.ProductCard)
		}
		if len(gran.Alternatives) != 2 || len(gran.Projects) != 1 || gran.Projects[0].ProductName == nil {
			t.Fatalf("alternatives=%d projects=%d", len(gran.Alternatives), len(gran.Projects))
		}
		for _, v := range gran.Cover.Variants {
			res, _ := demo.do("GET", v.URL, nil, nil)
			if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
				t.Fatalf("media %s: %d %q", v.URL, res.StatusCode, res.Header.Get("Cache-Control"))
			}
		}
		// ETag round trip
		res, _ := demo.do("GET", "/api/v1/catalog", nil, nil)
		etag := res.Header.Get("ETag")
		if etag == "" || res.Header.Get("Cache-Control") != "public, max-age=0, must-revalidate" {
			t.Fatalf("headers: %v", res.Header)
		}
		res, _ = demo.do("GET", "/api/v1/catalog", nil, map[string]string{"If-None-Match": etag})
		if res.StatusCode != 304 {
			t.Fatalf("etag status %d", res.StatusCode)
		}
		// originals and path traversal are not served
		for _, p := range []string{"/media/_orig/x.jpg", "/media/../etc/passwd", "/media/zzzz/320.webp"} {
			if res, _ := demo.do("GET", p, nil, nil); res.StatusCode != 404 && res.StatusCode != 301 {
				t.Fatalf("%s → %d", p, res.StatusCode)
			}
		}
	})

	t.Run("archived, unknown, slugs list", func(t *testing.T) {
		var p model.Product
		if demo.getJSON("/api/v1/products/staryj-dvor-a13", &p) != 200 || p.Status != "archived" {
			t.Fatal("archived must be returned as archived")
		}
		for _, a := range p.Alternatives {
			if a.Product.Status != "published" {
				t.Fatal("alternatives must be published only")
			}
		}
		if demo.getJSON("/api/v1/products/nope", nil) != 404 {
			t.Fatal("unknown must be 404")
		}
		var cards []model.ProductCard
		demo.getJSON("/api/v1/products?slugs=gran-g01,staryj-dvor-a13,nope,gran-g01", &cards)
		if len(cards) != 2 || cards[1].Status != "archived" {
			t.Fatalf("slugs list: %+v", cards)
		}
	})

	t.Run("public mode hides demo, unconfirmed services, unverified reviews", func(t *testing.T) {
		pub := newEnv(t, "public", st, mediaDir)
		var cat model.CatalogResponse
		pub.getJSON("/api/v1/catalog", &cat)
		if len(cat.Products) != 0 {
			t.Fatalf("public catalog has %d demo products", len(cat.Products))
		}
		if len(cat.Categories) != 2 || len(cat.Facets) != 5 {
			t.Fatal("real categories/facets must stay")
		}
		if pub.getJSON("/api/v1/products/gran-g01", nil) != 404 {
			t.Fatal("demo product visible in public")
		}
		var svcs []model.Service
		pub.getJSON("/api/v1/services", &svcs)
		if len(svcs) != 1 || svcs[0].Slug != "na-zakaz" || !svcs[0].Confirmed {
			t.Fatalf("services: %+v", svcs)
		}
		if pub.getJSON("/api/v1/services/zamer", nil) != 404 {
			t.Fatal("unconfirmed demo service visible")
		}
		var rv []model.Review
		pub.getJSON("/api/v1/reviews", &rv)
		var pr []model.ProjectCard
		var ar []model.ArticleCard
		pub.getJSON("/api/v1/projects", &pr)
		pub.getJSON("/api/v1/articles", &ar)
		if len(rv)+len(pr)+len(ar) != 0 {
			t.Fatal("demo content visible in public")
		}
		var set model.SiteSettings
		pub.getJSON("/api/v1/settings", &set)
		if set.Mode != "public" || !set.Indexable || set.SiteURL != testSite || len(set.Managers) != 3 {
			t.Fatalf("settings: %+v", set)
		}
		var sm []model.SitemapEntry
		pub.getJSON("/api/v1/sitemap", &sm)
		paths := map[string]bool{}
		for _, e := range sm {
			paths[e.Path] = true
		}
		if !paths["/"] || !paths["/uslugi/na-zakaz/"] || !paths["/raboty/"] || paths["/raboty/dveri/gran-g01/"] || paths["/catalog/"] {
			t.Fatalf("sitemap: %v", paths)
		}
		// demo is never indexable
		var dset model.SiteSettings
		demo.getJSON("/api/v1/settings", &dset)
		var dsm []model.SitemapEntry
		demo.getJSON("/api/v1/sitemap", &dsm)
		if dset.Indexable || len(dsm) != 0 {
			t.Fatalf("demo indexable=%v sitemap=%d", dset.Indexable, len(dsm))
		}
	})

	// ---- admin
	hash, _ := auth.Hash("correct horse battery staple")
	if err := st.CreateAdmin(ctx, "boss@example.com", hash); err != nil {
		t.Fatal(err)
	}

	t.Run("guest is redirected, bad login fails, security headers", func(t *testing.T) {
		for _, p := range []string{"/admin/", "/admin", "/admin/products", "/admin/leads", "/admin/media", "/admin/settings", "/admin/anything"} {
			res, _ := demo.do("GET", p, nil, nil)
			loc := res.Header.Get("Location")
			if p == "/admin" {
				if res.StatusCode != 303 || loc != "/admin/" {
					t.Fatalf("%s → %d %s", p, res.StatusCode, loc)
				}
				continue
			}
			if res.StatusCode != 303 || loc != "/admin/login" {
				t.Fatalf("%s → %d %s", p, res.StatusCode, loc)
			}
		}
		res, _ := demo.do("POST", "/admin/products", strings.NewReader("name=x"), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if res.StatusCode != 303 {
			t.Fatalf("guest POST → %d", res.StatusCode)
		}
		res, body := demo.do("GET", "/admin/login", nil, nil)
		h := res.Header
		if h.Get("X-Frame-Options") != "DENY" || h.Get("Cache-Control") != "no-store" || !strings.Contains(h.Get("X-Robots-Tag"), "noindex") {
			t.Fatalf("headers: %v", h)
		}
		m := csrfRe.FindSubmatch(body)
		// login without csrf → 403; wrong password → 401
		res, _ = demo.do("POST", "/admin/login", strings.NewReader(url.Values{"email": {"boss@example.com"}, "password": {"x"}}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if res.StatusCode != 403 {
			t.Fatalf("login without csrf → %d", res.StatusCode)
		}
		res, _ = demo.do("POST", "/admin/login", strings.NewReader(url.Values{"csrf": {string(m[1])}, "email": {"boss@example.com"}, "password": {"wrong-wrong-wrong"}}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if res.StatusCode != 401 || res.Header.Get("Set-Cookie") != "" {
			t.Fatalf("wrong password → %d", res.StatusCode)
		}
	})

	ac := demo.login("boss@example.com", "correct horse battery staple")

	t.Run("session cookie flags and CSRF", func(t *testing.T) {
		jar := ac.c.Jar.Cookies(mustURL(demo.srv.URL + "/admin/"))
		if len(jar) != 1 || jar[0].Name != "gaus_admin" {
			t.Fatalf("cookies: %v", jar)
		}
		// raw Set-Cookie flags from a fresh login
		jar2, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar2, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, _ := c.Get(demo.srv.URL + "/admin/login")
		m := csrfRe.FindSubmatch(readAll(res))
		res, _ = c.PostForm(demo.srv.URL+"/admin/login", url.Values{"csrf": {string(m[1])}, "email": {"boss@example.com"}, "password": {"correct horse battery staple"}})
		sc := res.Header.Get("Set-Cookie")
		for _, want := range []string{"gaus_admin=", "HttpOnly", "SameSite=Strict", "Path=/admin"} {
			if !strings.Contains(sc, want) {
				t.Fatalf("cookie %q lacks %s", sc, want)
			}
		}
		// tokens are stored hashed
		var n int
		pool.QueryRow(ctx, `SELECT count(*) FROM admin_sessions WHERE token_hash IS NOT NULL AND length(token_hash)=32`).Scan(&n)
		if n < 1 {
			t.Fatal("session hash missing")
		}
		// POST without CSRF → 403, with wrong CSRF → 403
		res, _ = ac.post("/admin/products", url.Values{"name": {"X"}, "slug": {"xx"}})
		if res.StatusCode != 403 {
			t.Fatalf("no csrf → %d", res.StatusCode)
		}
		res, _ = ac.post("/admin/products", url.Values{"csrf": {"nope"}, "name": {"X"}, "slug": {"xx"}})
		if res.StatusCode != 403 {
			t.Fatalf("bad csrf → %d", res.StatusCode)
		}
		res, _ = ac.post("/admin/logout", url.Values{})
		if res.StatusCode != 403 {
			t.Fatalf("logout without csrf → %d", res.StatusCode)
		}
		var cnt int
		pool.QueryRow(ctx, `SELECT count(*) FROM products WHERE slug='xx'`).Scan(&cnt)
		if cnt != 0 {
			t.Fatal("product created without csrf")
		}
	})

	t.Run("product lifecycle: draft → preview → publish → price → unpublish", func(t *testing.T) {
		form := func(extra url.Values) url.Values {
			v := url.Values{"csrf": {ac.csrf}, "slug": {"test-door-t99"}, "name": {"Тест"}, "sku": {"T-99"}, "lead": {"Описание тестовой модели"},
				"price": {""}, "price_kind": {"from"}, "sort_order": {"999"},
				"fin_id": {"graphite", "oak", ""}, "fin_side": {"exterior", "interior", "exterior"}, "fin_name": {"Графит", "Дуб", ""}, "fin_swatch": {"#2B2E2C", "#C9A26C", ""},
				"fin_material": {"", "", ""}, "fin_desc": {"", "", ""}, "fin_media": {"", "", ""},
				"var_id": {"graphite-oak"}, "var_ext": {"graphite"}, "var_int": {"oak"}, "var_sku": {""}, "var_price": {""}, "var_kind": {"from"},
				"purposes": {"apartment"}, "facet_purpose": {"kvartira"}}
			for k, x := range extra {
				v[k] = x
			}
			return v
		}
		res, body := ac.post("/admin/products", form(url.Values{"action": {"draft"}}))
		if res.StatusCode != 303 {
			t.Fatalf("create → %d\n%s", res.StatusCode, firstErr(body))
		}
		loc := res.Header.Get("Location")
		id := regexp.MustCompile(`/admin/products/(\d+)`).FindStringSubmatch(loc)[1]
		edit := "/admin/products/" + id

		if demo.getJSON("/api/v1/products/test-door-t99", nil) != 404 {
			t.Fatal("draft visible")
		}
		var cat model.CatalogResponse
		demo.getJSON("/api/v1/catalog", &cat)
		if len(cat.Products) != 12 {
			t.Fatal("draft in catalog")
		}
		// preview link from the edit page works; garbage token does not
		_, page := ac.req("GET", edit, nil, "")
		m := regexp.MustCompile(`/raboty/dveri/test-door-t99/\?preview=([0-9a-f.]+)`).FindSubmatch(page)
		if m == nil {
			t.Fatal("no preview link on edit page")
		}
		var pv model.Product
		if demo.getJSON("/api/v1/products/test-door-t99?preview="+string(m[1]), &pv) != 200 || pv.Status != "draft" || pv.Name != "Тест" {
			t.Fatalf("preview of a draft: %+v", pv.ProductCard)
		}
		if demo.getJSON("/api/v1/products/test-door-t99?preview=1.deadbeef", nil) != 404 {
			t.Fatal("bad preview token accepted")
		}
		if demo.getJSON("/api/v1/products/gran-g01?preview="+string(m[1]), nil) != 200 {
			t.Fatal("published product must stay readable")
		}
		// token is bound to the slug
		if demo.getJSON("/api/v1/products/staryj-dvor-a13?preview="+string(m[1]), nil) != 200 {
			t.Fatal("archived readable")
		}

		// publish
		res, _ = ac.post(edit, form(url.Values{"action": {"publish"}}))
		if res.StatusCode != 303 {
			t.Fatalf("publish → %d", res.StatusCode)
		}
		demo.getJSON("/api/v1/catalog", &cat)
		found := false
		for _, p := range cat.Products {
			found = found || p.Slug == "test-door-t99"
		}
		if !found || len(cat.Products) != 13 {
			t.Fatal("published product missing from catalog")
		}
		var got model.Product
		demo.getJSON("/api/v1/products/test-door-t99", &got)
		if got.Price != nil || len(got.Variants) != 1 || got.Status != "published" || got.PublishedAt == nil {
			t.Fatalf("published product: %+v", got)
		}

		// price change is visible
		res, _ = ac.post(edit, form(url.Values{"action": {"save"}, "price": {"27 500"}, "price_kind": {"exact"}, "var_price": {"27500"}, "var_kind": {"exact"}}))
		if res.StatusCode != 303 {
			t.Fatalf("price save → %d", res.StatusCode)
		}
		demo.getJSON("/api/v1/products/test-door-t99", &got)
		if got.Price == nil || got.Price.AmountSom != 27500 || got.Price.Kind != "exact" || got.Variants[0].Price == nil || got.Variants[0].Price.AmountSom != 27500 {
			t.Fatalf("price not updated: %+v / %+v", got.Price, got.Variants[0].Price)
		}
		if got.Status != "published" {
			t.Fatal("plain save must keep status")
		}
		// invalid price rejected, nothing changed
		res, body = ac.post(edit, form(url.Values{"action": {"save"}, "price": {"0"}}))
		if res.StatusCode != 422 || !strings.Contains(string(body), "больше нуля") {
			t.Fatalf("price 0 → %d", res.StatusCode)
		}
		demo.getJSON("/api/v1/products/test-door-t99", &got)
		if got.Price.AmountSom != 27500 {
			t.Fatal("rejected save changed data")
		}
		// incompatible variant rejected
		res, _ = ac.post(edit, form(url.Values{"action": {"save"}, "var_int": {"graphite"}}))
		if res.StatusCode != 422 {
			t.Fatalf("variant with wrong side → %d", res.StatusCode)
		}

		// unpublish removes from catalog
		res, _ = ac.post(edit, form(url.Values{"action": {"unpublish"}, "price": {"27500"}, "var_price": {"27500"}}))
		if res.StatusCode != 303 {
			t.Fatalf("unpublish → %d", res.StatusCode)
		}
		demo.getJSON("/api/v1/catalog", &cat)
		if len(cat.Products) != 12 || demo.getJSON("/api/v1/products/test-door-t99", nil) != 404 {
			t.Fatal("unpublished product still public")
		}
		// archive → served as archived
		res, _ = ac.post(edit, form(url.Values{"action": {"archive"}, "price": {"27500"}}))
		var arch model.Product
		if res.StatusCode != 303 || demo.getJSON("/api/v1/products/test-door-t99", &arch) != 200 || arch.Status != "archived" {
			t.Fatal("archive")
		}
	})

	t.Run("slug namespace is shared between products and categories", func(t *testing.T) {
		for _, bad := range []string{"dlya-doma", "page", "sravnenie", "izbrannoe", "bronirovannye", "gran-g01", "Bad Slug"} {
			res, _ := ac.post("/admin/products", url.Values{"csrf": {ac.csrf}, "slug": {bad}, "name": {"Коллизия"}, "action": {"draft"}})
			if res.StatusCode != 422 {
				t.Errorf("product slug %q → %d", bad, res.StatusCode)
			}
		}
		for _, bad := range []string{"gran-g01", "page", "dlya-doma"} {
			res, _ := ac.post("/admin/categories", url.Values{"csrf": {ac.csrf}, "slug": {bad}, "name": {"Кат"}, "h1": {"Кат"}, "action": {"draft"}})
			if res.StatusCode != 422 {
				t.Errorf("category slug %q → %d", bad, res.StatusCode)
			}
		}
		// the DB itself refuses too
		if _, err := pool.Exec(ctx, `INSERT INTO categories (slug,name,h1) VALUES ('gran-g01','x','x')`); err == nil {
			t.Fatal("db accepted category with product slug")
		}
		if _, err := pool.Exec(ctx, `INSERT INTO products (slug,name) VALUES ('dlya-kvartiry','x')`); err == nil {
			t.Fatal("db accepted product with category slug")
		}
		if _, err := pool.Exec(ctx, `INSERT INTO products (slug,name) VALUES ('page','x')`); err == nil {
			t.Fatal("db accepted reserved slug")
		}
		if _, err := pool.Exec(ctx, `INSERT INTO products (slug,name,price_som) VALUES ('zero-price','x',0)`); err == nil {
			t.Fatal("db accepted price 0")
		}
	})

	t.Run("article, service, review, settings via admin", func(t *testing.T) {
		res, body := ac.post("/admin/articles", url.Values{"csrf": {ac.csrf}, "slug": {"test-article"}, "title": {"Тест"}, "lead": {"Лид"},
			"body": {"Абзац\n\n## Заголовок\n\n- а\n- б\n\n> Совет"}, "action": {"publish"}})
		if res.StatusCode != 303 {
			t.Fatalf("article → %d %s", res.StatusCode, firstErr(body))
		}
		var art model.Article
		if demo.getJSON("/api/v1/articles/test-article", &art) != 200 || len(art.Body) != 4 || art.Body[2].Type != "list" || art.Body[3].Type != "tip" {
			t.Fatalf("article body: %+v", art.Body)
		}
		res, _ = ac.post("/admin/articles", url.Values{"csrf": {ac.csrf}, "slug": {"bad-fig"}, "title": {"Тест"}, "body": {"![x](media:00000000-0000-0000-0000-000000000000)"}, "action": {"publish"}})
		if res.StatusCode != 422 {
			t.Fatalf("figure with unknown media → %d", res.StatusCode)
		}
		res, _ = ac.post("/admin/services", url.Values{"csrf": {ac.csrf}, "slug": {"test-service"}, "name": {"Тест"}, "h1": {"Тест"}, "sections": {"## Раздел\n\nТекст\n\n- пункт"}, "action": {"publish"}})
		if res.StatusCode != 303 {
			t.Fatalf("service → %d", res.StatusCode)
		}
		var sv model.Service
		demo.getJSON("/api/v1/services/test-service", &sv)
		if sv.Confirmed || len(sv.Sections) != 1 || sv.Sections[0].List[0] != "пункт" {
			t.Fatalf("service: %+v", sv)
		}
		res, _ = ac.post("/admin/reviews", url.Values{"csrf": {ac.csrf}, "author": {"Тест"}, "text": {"Отзыв"}, "source": {"2ГИС"}, "verified": {"1"}})
		if res.StatusCode != 303 {
			t.Fatalf("review → %d", res.StatusCode)
		}
		res, _ = ac.post("/admin/settings", url.Values{"csrf": {ac.csrf}, "brand": {"GAUS"}, "city": {"Бишкек"}, "tagline": {"Входные двери на заказ"}, "line_price": {"19000"},
			"address_text": {"Бишкек, ул. Кулатова, 12/4"}, "whatsapp": {"+996 555 513 503"}, "mgr_name": {"Вероника"}, "mgr_phone": {"0551 75 45 43"}, "faq_q": {"Q?"}, "faq_a": {"A."}})
		if res.StatusCode != 303 {
			t.Fatalf("settings → %d", res.StatusCode)
		}
		var set model.SiteSettings
		demo.getJSON("/api/v1/settings", &set)
		if set.WhatsApp == nil || *set.WhatsApp != "996555513503" || len(set.Managers) != 1 || set.Managers[0].Phone != "+996551754543" || set.Managers[0].Display != "+996 551 75 45 43" || len(set.HomeFaq) != 1 {
			t.Fatalf("settings: %+v", set)
		}
		res, _ = ac.post("/admin/settings", url.Values{"csrf": {ac.csrf}, "brand": {"GAUS"}, "whatsapp": {"abc"}})
		if res.StatusCode != 422 {
			t.Fatalf("bad whatsapp → %d", res.StatusCode)
		}
	})

	t.Run("media upload: wrong type rejected, real photo processed", func(t *testing.T) {
		upload := func(name string, data []byte) (*http.Response, []byte) {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			w.WriteField("csrf", ac.csrf)
			w.WriteField("alt", "Тестовое фото")
			fw, _ := w.CreateFormFile("files", name)
			fw.Write(data)
			w.Close()
			return ac.req("POST", "/admin/media", &buf, w.FormDataContentType())
		}
		var before int
		pool.QueryRow(ctx, `SELECT count(*) FROM media`).Scan(&before)
		res, _ := upload("evil.jpg", []byte("<?php system($_GET['c']); ?>"))
		loc := res.Header.Get("Location")
		if res.StatusCode != 303 || !strings.Contains(loc, "err=") {
			t.Fatalf("text as jpg → %d %s", res.StatusCode, loc)
		}
		res, _ = upload("x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
		if !strings.Contains(res.Header.Get("Location"), "err=") {
			t.Fatal("svg accepted")
		}
		var after int
		pool.QueryRow(ctx, `SELECT count(*) FROM media`).Scan(&after)
		if after != before {
			t.Fatal("rejected file created a media row")
		}
		photo, err := os.ReadFile("../../../demo/media/workshop-measure.jpg")
		if err != nil {
			t.Skip(err)
		}
		// a different image (re-encoded) so it creates a new row
		res, _ = upload("photo.jpg", append(photo[:len(photo):len(photo)], 0))
		if res.StatusCode != 303 || strings.Contains(res.Header.Get("Location"), "err=") {
			t.Fatalf("photo → %d %s", res.StatusCode, res.Header.Get("Location"))
		}
		_, page := ac.req("GET", "/admin/media", nil, "")
		if !strings.Contains(string(page), "Тестовое фото") {
			t.Fatal("uploaded photo not listed")
		}
		var dir string
		pool.QueryRow(ctx, `SELECT dir FROM media WHERE alt='Тестовое фото'`).Scan(&dir)
		if _, err := os.Stat(filepath.Join(mediaDir, dir, "320.avif")); err != nil {
			t.Fatal("avif missing", err)
		}
	})

	t.Run("every admin page renders for a logged-in user", func(t *testing.T) {
		for _, p := range []string{"/admin/", "/admin/products", "/admin/products/new", "/admin/categories", "/admin/categories/new", "/admin/services", "/admin/services/new",
			"/admin/projects", "/admin/projects/new", "/admin/articles", "/admin/articles/new", "/admin/reviews", "/admin/reviews/new", "/admin/settings", "/admin/leads", "/admin/media"} {
			res, body := ac.req("GET", p, nil, "")
			if res.StatusCode != 200 || !strings.Contains(string(body), "<html") {
				t.Errorf("%s → %d", p, res.StatusCode)
			}
		}
		var id int64
		pool.QueryRow(ctx, `SELECT id FROM products WHERE slug='gran-g01'`).Scan(&id)
		for _, tbl := range []string{"products", "categories", "services", "projects", "articles"} {
			var i int64
			pool.QueryRow(ctx, `SELECT id FROM `+tbl+` ORDER BY id LIMIT 1`).Scan(&i)
			res, body := ac.req("GET", "/admin/"+tbl+"/"+itoa(i), nil, "")
			if res.StatusCode != 200 {
				t.Errorf("%s/%d → %d %s", tbl, i, res.StatusCode, firstErr(body))
			}
		}
		res, _ := ac.req("GET", "/admin/products/999999", nil, "")
		if res.StatusCode != 404 {
			t.Errorf("missing product → %d", res.StatusCode)
		}
	})

	validLead := func(key string) map[string]any {
		return map[string]any{"idempotencyKey": key, "kind": "calc", "objectType": "house", "widthMm": 1000, "heightMm": 2100, "sizeUnknown": false,
			"productSlug": "gran-g01", "exteriorFinishId": "grafit-relef", "interiorFinishId": "dub-svetlyj", "projectSlug": nil,
			"name": "Иван", "phone": "0551 75 45 43", "comment": "Позвоните после 18:00", "consent": true, "pagePath": "/raschet/", "website": ""}
	}

	t.Run("leads", func(t *testing.T) {
		key := "3f2b8a1e-5c6d-4e7f-8a9b-0c1d2e3f4a5b"
		res, out := demo.postLead(validLead(key), nil)
		if res.StatusCode != 201 || out["status"] != "received" || out["duplicate"] != false || out["id"] == "" {
			t.Fatalf("create → %d %v", res.StatusCode, out)
		}
		id := out["id"]
		res, out = demo.postLead(validLead(key), nil)
		if res.StatusCode != 200 || out["duplicate"] != true || out["id"] != id {
			t.Fatalf("duplicate → %d %v", res.StatusCode, out)
		}
		var phone string
		var n int
		pool.QueryRow(ctx, `SELECT phone FROM leads WHERE id::text=$1`, id).Scan(&phone)
		pool.QueryRow(ctx, `SELECT count(*) FROM leads WHERE idempotency_key=$1::uuid`, key).Scan(&n)
		if phone != "+996551754543" || n != 1 {
			t.Fatalf("phone=%s n=%d", phone, n)
		}
		// phone variants
		for i, ph := range []string{"551754543", "996551754543", "+996 551 75 45 43", "+7 999 123-45-67"} {
			l := validLead("aaaaaaaa-0000-4000-8000-00000000000" + itoa(int64(i)))
			l["phone"] = ph
			if res, out := demo.postLead(l, nil); res.StatusCode != 201 {
				t.Fatalf("%s → %d %v", ph, res.StatusCode, out)
			}
		}
		// invalid bodies → 422 with fields
		cases := map[string]func(m map[string]any){
			"phone":            func(m map[string]any) { m["phone"] = "123" },
			"consent":          func(m map[string]any) { m["consent"] = false },
			"widthMm":          func(m map[string]any) { m["widthMm"] = 100 },
			"heightMm":         func(m map[string]any) { m["heightMm"] = 5000 },
			"kind":             func(m map[string]any) { m["kind"] = "spam" },
			"objectType":       func(m map[string]any) { m["objectType"] = "castle" },
			"idempotencyKey":   func(m map[string]any) { m["idempotencyKey"] = "not-a-uuid" },
			"productSlug":      func(m map[string]any) { m["productSlug"] = "no-such-model" },
			"interiorFinishId": func(m map[string]any) { m["exteriorFinishId"] = "grafit-relef"; m["interiorFinishId"] = "orekh-orekh" },
			"comment":          func(m map[string]any) { m["comment"] = strings.Repeat("я", 1001) },
			"name":             func(m map[string]any) { m["name"] = strings.Repeat("я", 81) },
			"pagePath":         func(m map[string]any) { m["pagePath"] = "no-slash" },
			"projectSlug":      func(m map[string]any) { m["projectSlug"] = "ghost" },
		}
		i := 0
		for field, mut := range cases {
			i++
			l := validLead("bbbbbbbb-0000-4000-8000-0000000000" + pad2(i))
			mut(l)
			res, out := demo.postLead(l, nil)
			fields, _ := out["fields"].(map[string]any)
			if res.StatusCode != 422 || out["error"] != "validation_failed" || fields[field] == nil {
				t.Errorf("%s → %d %v", field, res.StatusCode, out)
			}
		}
		// unknown field, broken JSON, trailing data → 422
		l := validLead("cccccccc-0000-4000-8000-000000000001")
		l["extra"] = 1
		if res, _ := demo.postLead(l, nil); res.StatusCode != 422 {
			t.Errorf("unknown field → %d", res.StatusCode)
		}
		for _, body := range []string{"{", "[]", `{"phone":"1"} {"x":1}`, ""} {
			if res, _ := demo.postLead(body, nil); res.StatusCode != 422 {
				t.Errorf("body %q → %d", body, res.StatusCode)
			}
		}
		// sizeUnknown drops sizes
		l = validLead("dddddddd-0000-4000-8000-000000000001")
		l["sizeUnknown"], l["widthMm"], l["heightMm"] = true, nil, nil
		if res, out := demo.postLead(l, nil); res.StatusCode != 201 {
			t.Errorf("sizeUnknown → %d %v", res.StatusCode, out)
		}
		// not JSON → 415
		res, _ = demo.postLead("a=b", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if res.StatusCode != 415 {
			t.Errorf("form → %d", res.StatusCode)
		}
		res, _ = demo.postLead(validLead("eeeeeeee-0000-4000-8000-000000000001"), map[string]string{"Content-Type": "text/plain"})
		if res.StatusCode != 415 {
			t.Errorf("text/plain → %d", res.StatusCode)
		}
		// foreign / missing origin → 403
		res, _ = demo.postLead(validLead("ffffffff-0000-4000-8000-000000000001"), map[string]string{"Origin": "https://evil.example"})
		if res.StatusCode != 403 {
			t.Errorf("foreign origin → %d", res.StatusCode)
		}
		res, _ = demo.postLead(validLead("ffffffff-0000-4000-8000-000000000002"), map[string]string{"Origin": ""})
		if res.StatusCode != 403 {
			t.Errorf("no origin → %d", res.StatusCode)
		}
		res, _ = demo.postLead(validLead("ffffffff-0000-4000-8000-000000000003"), map[string]string{"Origin": "http://127.0.0.1:4321"})
		if res.StatusCode != 201 {
			t.Errorf("allowed dev origin → %d", res.StatusCode)
		}
		// too large → 413
		big := validLead("99999999-0000-4000-8000-000000000001")
		big["comment"] = strings.Repeat("x", 20000)
		if res, _ := demo.postLead(big, nil); res.StatusCode != 413 {
			t.Errorf("big body → %d", res.StatusCode)
		}
		// honeypot: 201 without a record
		var before, after int
		pool.QueryRow(ctx, `SELECT count(*) FROM leads`).Scan(&before)
		hp := validLead("88888888-0000-4000-8000-000000000001")
		hp["website"] = "http://spam.example"
		res, out = demo.postLead(hp, nil)
		pool.QueryRow(ctx, `SELECT count(*) FROM leads`).Scan(&after)
		if res.StatusCode != 201 || out["status"] != "received" || before != after {
			t.Errorf("honeypot → %d, leads %d→%d", res.StatusCode, before, after)
		}
		// events
		ev := func(b string) int {
			res, _ := demo.do("POST", "/api/v1/events", strings.NewReader(b), map[string]string{"Content-Type": "application/json", "Origin": testSite})
			return res.StatusCode
		}
		if ev(`{"type":"whatsapp_click","productSlug":"gran-g01","pagePath":"/catalog/gran-g01/"}`) != 204 || ev(`{"type":"calc_start","productSlug":null,"pagePath":"/raschet/"}`) != 204 {
			t.Error("events not accepted")
		}
		if ev(`{"type":"hack","productSlug":null,"pagePath":"/"}`) != 422 || ev(`{"type":"phone_click","phone":"+996551754543","productSlug":null,"pagePath":"/"}`) != 422 {
			t.Error("bad events accepted")
		}
		var cnt int
		pool.QueryRow(ctx, `SELECT count FROM events WHERE type='whatsapp_click' AND product_slug='gran-g01'`).Scan(&cnt)
		if cnt != 1 {
			t.Errorf("event count %d", cnt)
		}
	})

	t.Run("leads: rate limit 5/min per ip and phones only in admin", func(t *testing.T) {
		fresh := newEnv(t, "demo", st, mediaDir)
		fresh.app.API.LeadLimit = apiLimiter(5, 30)
		codes := []int{}
		for i := 0; i < 7; i++ {
			l := validLead("12121212-0000-4000-8000-0000000000" + pad2(i))
			res, _ := fresh.postLead(l, nil)
			codes = append(codes, res.StatusCode)
		}
		want := []int{201, 201, 201, 201, 201, 429, 429}
		for i := range want {
			if codes[i] != want[i] {
				t.Fatalf("codes %v", codes)
			}
		}
		// daily cap
		daily := newEnv(t, "demo", st, mediaDir)
		daily.app.API.LeadLimit = apiLimiter(1000, 30)
		last := 0
		for i := 0; i < 31; i++ {
			res, _ := daily.postLead(validLead("34343434-0000-4000-8000-0000000000"+pad2(i)), nil)
			last = res.StatusCode
		}
		if last != 429 {
			t.Fatalf("31st lead of the day → %d", last)
		}
		// X-Forwarded-For is ignored unless TRUST_PROXY
		fresh.app.API.LeadLimit = apiLimiter(1, 30)
		a, _ := fresh.postLead(validLead("56565656-0000-4000-8000-000000000001"), map[string]string{"X-Forwarded-For": "1.1.1.1"})
		b, _ := fresh.postLead(validLead("56565656-0000-4000-8000-000000000002"), map[string]string{"X-Forwarded-For": "2.2.2.2"})
		if a.StatusCode != 201 || b.StatusCode != 429 {
			t.Fatalf("xff spoof: %d %d", a.StatusCode, b.StatusCode)
		}
		// admin list shows phones; public API never does
		lres, page := ac.req("GET", "/admin/leads", nil, "")
		if !strings.Contains(string(page), "996551754543") {
			t.Fatalf("admin must show phones (status %d): %.600s", lres.StatusCode, page)
		}
		for _, p := range []string{"/api/v1/catalog", "/api/v1/settings", "/api/v1/reviews"} {
			_, b := demo.do("GET", p, nil, nil)
			if strings.Contains(string(b), "+996551754543\"") && strings.Contains(string(b), "Иван") {
				t.Fatalf("%s leaks lead data", p)
			}
		}
		// status change
		var lid string
		pool.QueryRow(ctx, `SELECT id::text FROM leads ORDER BY created_at LIMIT 1`).Scan(&lid)
		res, _ := ac.post("/admin/leads/"+lid, url.Values{"csrf": {ac.csrf}, "status": {"in_progress"}, "admin_note": {"перезвонить"}})
		var s string
		pool.QueryRow(ctx, `SELECT status FROM leads WHERE id::text=$1`, lid).Scan(&s)
		if res.StatusCode != 303 || s != "in_progress" {
			t.Fatalf("status → %d %s", res.StatusCode, s)
		}
		res, _ = ac.post("/admin/leads/"+lid, url.Values{"csrf": {ac.csrf}, "status": {"bogus"}})
		if res.StatusCode == 303 {
			t.Fatal("bogus status accepted")
		}
		_, page = ac.req("GET", "/admin/leads?status=in_progress", nil, "")
		if !strings.Contains(string(page), "/admin/leads/"+lid) {
			t.Fatal("status filter")
		}
	})

	t.Run("login attempts are limited", func(t *testing.T) {
		e := newEnv(t, "demo", st, mediaDir)
		jar, _ := cookiejar.New(nil)
		c := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		res, _ := c.Get(e.srv.URL + "/admin/login")
		m := csrfRe.FindSubmatch(readAll(res))
		codes := []int{}
		for i := 0; i < 7; i++ {
			res, _ = c.PostForm(e.srv.URL+"/admin/login", url.Values{"csrf": {string(m[1])}, "email": {"victim@example.com"}, "password": {"guess-guess-" + itoa(int64(i))}})
			codes = append(codes, res.StatusCode)
		}
		if codes[0] != 401 || codes[6] != 429 {
			t.Fatalf("codes %v", codes)
		}
		// the correct password is locked out too while blocked
		res, _ = c.PostForm(e.srv.URL+"/admin/login", url.Values{"csrf": {string(m[1])}, "email": {"boss@example.com"}, "password": {"correct horse battery staple"}})
		if res.StatusCode != 429 {
			t.Fatalf("lockout by ip → %d", res.StatusCode)
		}
	})

	t.Run("product form: photo upload, frame and alt are saved", func(t *testing.T) {
		photo, err := os.ReadFile("../../../demo/media/kontur-exterior.jpg")
		if err != nil {
			t.Skip(err)
		}
		var id int64
		pool.QueryRow(ctx, `SELECT id FROM products WHERE slug='test-door-t99'`).Scan(&id)
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for k, v := range map[string]string{"csrf": ac.csrf, "name": "Тест", "lead": "Описание тестовой модели", "action": "publish", "price_kind": "from", "sort_order": "999",
			"upload_angle": "interior", "upload_alt": "Тест изнутри"} {
			w.WriteField(k, v)
		}
		for k, v := range map[string][]string{"fin_id": {"graphite", "oak"}, "fin_side": {"exterior", "interior"}, "fin_name": {"Графит", "Дуб"}, "fin_swatch": {"#2B2E2C", "#C9A26C"},
			"var_id": {"graphite-oak"}, "var_ext": {"graphite"}, "var_int": {"oak"}, "var_kind": {"from"}} {
			for _, x := range v {
				w.WriteField(k, x)
			}
		}
		fw, _ := w.CreateFormFile("upload_files", "p.jpg")
		fw.Write(photo)
		fw, _ = w.CreateFormFile("upload_files", "bad.jpg")
		fw.Write([]byte("not an image"))
		w.Close()
		res, body := ac.req("POST", "/admin/products/"+itoa(id), &buf, w.FormDataContentType())
		// the bad file is reported and nothing is saved
		if res.StatusCode != 422 || !strings.Contains(string(body), "Допустимы только JPEG") {
			t.Fatalf("bad file in form → %d %s", res.StatusCode, firstErr(body))
		}
		buf.Reset()
		w = multipart.NewWriter(&buf)
		for k, v := range map[string]string{"csrf": ac.csrf, "name": "Тест", "lead": "Описание тестовой модели", "action": "publish", "price_kind": "from", "sort_order": "999",
			"upload_angle": "interior", "upload_alt": "Тест изнутри"} {
			w.WriteField(k, v)
		}
		for k, v := range map[string][]string{"fin_id": {"graphite", "oak"}, "fin_side": {"exterior", "interior"}, "fin_name": {"Графит", "Дуб"}, "fin_swatch": {"#2B2E2C", "#C9A26C"},
			"var_id": {"graphite-oak"}, "var_ext": {"graphite"}, "var_int": {"oak"}, "var_kind": {"from"}} {
			for _, x := range v {
				w.WriteField(k, x)
			}
		}
		fw, _ = w.CreateFormFile("upload_files", "p.jpg")
		fw.Write(photo)
		w.Close()
		res, body = ac.req("POST", "/admin/products/"+itoa(id), &buf, w.FormDataContentType())
		if res.StatusCode != 303 {
			t.Fatalf("upload via form → %d %s", res.StatusCode, firstErr(body))
		}
		var got model.Product
		demo.getJSON("/api/v1/products/test-door-t99", &got)
		if len(got.Gallery.Interior) != 1 || got.Gallery.Interior[0].Alt != "Тест изнутри" || len(got.Gallery.Interior[0].Variants) == 0 {
			t.Fatalf("gallery: %+v", got.Gallery)
		}
		mid := got.Gallery.Interior[0].ID
		// edit frame + alt + order through the photo rows
		res, _ = ac.post("/admin/products/"+itoa(id), url.Values{"csrf": {ac.csrf}, "name": {"Тест"}, "lead": {"Описание тестовой модели"}, "action": {"save"}, "price_kind": {"from"},
			"fin_id": {"graphite", "oak"}, "fin_side": {"exterior", "interior"}, "fin_name": {"Графит", "Дуб"}, "fin_swatch": {"#2B2E2C", "#C9A26C"},
			"var_id": {"graphite-oak"}, "var_ext": {"graphite"}, "var_int": {"oak"}, "var_kind": {"from"},
			"ph_media": {mid}, "ph_angle": {"interior"}, "ph_alt": {"Новое описание"}, "ph_fx": {"0.2"}, "ph_fy": {"0.1"}, "ph_fw": {"0.5"}, "ph_fh": {"0.7"}, "ph_sort": {"0"}})
		if res.StatusCode != 303 {
			t.Fatalf("photo edit → %d", res.StatusCode)
		}
		demo.getJSON("/api/v1/products/test-door-t99", &got)
		m0 := got.Gallery.Interior[0]
		if m0.Alt != "Новое описание" || m0.Frame == nil || m0.Frame.W != 0.5 {
			t.Fatalf("media meta: %+v", m0)
		}
		// frame outside the photo is refused
		res, _ = ac.post("/admin/products/"+itoa(id), url.Values{"csrf": {ac.csrf}, "name": {"Тест"}, "lead": {"x"}, "action": {"save"}, "price_kind": {"from"},
			"fin_id": {"graphite", "oak"}, "fin_side": {"exterior", "interior"}, "fin_name": {"Графит", "Дуб"}, "fin_swatch": {"#2B2E2C", "#C9A26C"},
			"var_id": {"graphite-oak"}, "var_ext": {"graphite"}, "var_int": {"oak"}, "var_kind": {"from"},
			"ph_media": {mid}, "ph_angle": {"interior"}, "ph_alt": {"x"}, "ph_fx": {"0.9"}, "ph_fy": {"0.1"}, "ph_fw": {"0.5"}, "ph_fh": {"0.7"}})
		if res.StatusCode != 422 {
			t.Fatalf("bad frame → %d", res.StatusCode)
		}
		// a used photo cannot be deleted from the library
		res, _ = ac.post("/admin/media/"+mid+"/delete", url.Values{"csrf": {ac.csrf}})
		var still int
		pool.QueryRow(ctx, `SELECT count(*) FROM media WHERE id::text=$1`, mid).Scan(&still)
		if still != 1 {
			t.Fatal("used media deleted")
		}
	})

	t.Run("logs contain only id and kind for leads", func(t *testing.T) {
		var logs bytes.Buffer
		cfg := &config.Config{SiteURL: testSite, SiteMode: "demo", SessionSecret: strings.Repeat("s", 40), PreviewSecret: strings.Repeat("p", 32), MediaDir: mediaDir}
		s2 := store.New(pool, store.Env{SiteURL: testSite, Mode: "demo", PreviewSecret: cfg.PreviewSecret}, &media.Processor{Dir: mediaDir})
		a := app.New(cfg, s2, slog.New(slog.NewTextHandler(&logs, nil)))
		srv := httptest.NewServer(a.Handler)
		defer srv.Close()
		l := validLead("77777777-0000-4000-8000-000000000001")
		l["name"], l["comment"], l["phone"] = "СекретноеИмя", "СекретныйКомментарий", "0705 75 45 43"
		b, _ := json.Marshal(l)
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1/leads?x=1", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", testSite)
		res, err := http.DefaultClient.Do(req)
		if err != nil || res.StatusCode != 201 {
			t.Fatalf("lead: %v %v", err, res)
		}
		out := logs.String()
		for _, secret := range []string{"СекретноеИмя", "СекретныйКомментарий", "705", "75 45 43", "996705754543"} {
			if strings.Contains(out, secret) {
				t.Fatalf("log leaks %q:\n%s", secret, out)
			}
		}
		if !strings.Contains(out, "kind=calc") || !strings.Contains(out, "id=") {
			t.Fatalf("lead log line missing: %s", out)
		}
	})

	t.Run("data survives a pool restart", func(t *testing.T) {
		pool.Close()
		pool2, err := db.Open(ctx, dbURL)
		if err != nil {
			t.Fatal(err)
		}
		defer pool2.Close()
		st2 := store.New(pool2, store.Env{SiteURL: testSite, Mode: "demo"}, &media.Processor{Dir: mediaDir})
		cat, err := st2.Catalog(ctx)
		if err != nil || len(cat.Products) != 13 {
			t.Fatalf("catalog after restart: %v %v", len(cat.Products), err)
		}
		g, err := st2.Product(ctx, "gran-g01", false)
		if err != nil || g.Cover == nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(mediaDir, strings.TrimPrefix(g.Cover.Variants[0].URL, "/media/"))); err != nil {
			t.Fatalf("media file lost: %v", err)
		}
		var leads int
		pool2.QueryRow(ctx, `SELECT count(*) FROM leads`).Scan(&leads)
		if leads < 5 {
			t.Fatalf("leads lost: %d", leads)
		}
		if applied, err := db.Migrate(ctx, pool2); err != nil || len(applied) != 0 {
			t.Fatalf("migrate after restart: %v %v", applied, err)
		}
	})
}

// ---------- small utilities

func mustURL(s string) *url.URL { u, _ := url.Parse(s); return u }

func readAll(res *http.Response) []byte {
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return b
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func pad2(i int) string {
	s := itoa(int64(i))
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}

var errBox = regexp.MustCompile(`class="(?:err|fe)">([^<]+)<`)

func firstErr(b []byte) string {
	var out []string
	for _, m := range errBox.FindAllSubmatch(b, 5) {
		out = append(out, string(m[1]))
	}
	return strings.Join(out, " | ")
}

var _ = time.Second
var _ = validate.CheckSlug
