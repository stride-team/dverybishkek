package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"gaus/api/internal/model"
)

type projCardRow struct {
	productID int64
	card      model.ProjectCard
	cover     *string
}

// projectCardRows: where uses alias pr, args bind from $1. Cover is a placeholder Media{ID} to be resolved.
func (s *Store) projectCardRows(ctx context.Context, db q, where string, args ...any) ([]projCardRow, error) {
	rows, err := db.Query(ctx, `SELECT pr.id, COALESCE(pr.product_id,0), pr.slug, pr.title, pr.object_type, pr.area, pr.cover_media::text,
 p.slug, p.name, pr.year, pr.is_demo
 FROM projects pr LEFT JOIN products p ON p.id = pr.product_id WHERE `+where+` ORDER BY pr.sort_order, pr.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []projCardRow
	for rows.Next() {
		var x projCardRow
		var id int64
		if err := rows.Scan(&id, &x.productID, &x.card.Slug, &x.card.Title, &x.card.ObjectType, &x.card.Area, &x.cover,
			&x.card.ProductSlug, &x.card.ProductName, &x.card.Year, &x.card.IsDemo); err != nil {
			return nil, err
		}
		if x.cover != nil {
			x.card.Cover = &model.Media{ID: *x.cover}
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) resolveCards(ctx context.Context, rows []projCardRow) ([]model.ProjectCard, error) {
	var ids []string
	for _, r := range rows {
		ids = append(ids, ptrStr(r.cover)...)
	}
	mm, err := mediaMap(ctx, s.Pool, ids)
	if err != nil {
		return nil, err
	}
	out := make([]model.ProjectCard, 0, len(rows))
	for _, r := range rows {
		c := r.card
		if r.cover != nil {
			c.Cover = mm[*r.cover]
		}
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) Projects(ctx context.Context) ([]model.ProjectCard, error) {
	rows, err := s.projectCardRows(ctx, s.Pool, `pr.status='published' AND ($1 = false OR NOT pr.is_demo)`, s.HidesDemo())
	if err != nil {
		return nil, err
	}
	return s.resolveCards(ctx, rows)
}

func (s *Store) Project(ctx context.Context, slug string, preview bool) (*model.Project, error) {
	hide := s.HidesDemo() && !preview
	rows, err := s.projectCardRows(ctx, s.Pool, `pr.slug=$1 AND ($2 OR pr.status='published') AND ($3 = false OR NOT pr.is_demo)`, slug, preview, hide)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	cards, err := s.resolveCards(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := &model.Project{ProjectCard: cards[0], Before: []model.Media{}, After: []model.Media{}}
	var pid int64
	var prodID *int64
	err = s.Pool.QueryRow(ctx, `SELECT id, product_id, task, solution, finishes, seo_title, seo_description FROM projects WHERE slug=$1`, slug).
		Scan(&pid, &prodID, &out.Task, &out.Solution, &out.Finishes, &out.Seo.Title, &out.Seo.Description)
	if err != nil {
		return nil, err
	}
	mr, err := s.Pool.Query(ctx, `SELECT kind, media_id::text FROM project_media WHERE project_id=$1 ORDER BY kind, sort_order, id`, pid)
	if err != nil {
		return nil, err
	}
	type km struct{ kind, id string }
	var kms []km
	var ids []string
	for mr.Next() {
		var x km
		if err := mr.Scan(&x.kind, &x.id); err != nil {
			mr.Close()
			return nil, err
		}
		kms = append(kms, x)
		ids = append(ids, x.id)
	}
	mr.Close()
	mm, err := mediaMap(ctx, s.Pool, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range kms {
		if m := mm[x.id]; m != nil {
			if x.kind == "before" {
				out.Before = append(out.Before, *m)
			} else {
				out.After = append(out.After, *m)
			}
		}
	}
	if prodID != nil {
		prow, err := s.queryProds(ctx, s.Pool, `p.id=$1 AND p.status='published' AND ($2 = false OR NOT p.is_demo)`, *prodID, s.HidesDemo())
		if err != nil {
			return nil, err
		}
		if len(prow) > 0 {
			ps, err := s.buildProducts(ctx, s.Pool, prow, false, s.HidesDemo())
			if err != nil {
				return nil, err
			}
			out.Product = &ps[0].ProductCard
		}
	}
	return out, nil
}

// ---- services

const svcCols = `slug, name, h1, lead, sections, territory, price_note, includes, prepare, confirmed, cover_media::text, sort_order, seo_title, seo_description, is_demo`

func (s *Store) svcVisible() string {
	if s.HidesDemo() {
		return `(status='published' AND confirmed AND NOT is_demo)`
	}
	return `(status='published')`
}

func (s *Store) scanServices(ctx context.Context, rows pgx.Rows) ([]model.Service, error) {
	defer rows.Close()
	var out []model.Service
	var cov []*string
	for rows.Next() {
		var v model.Service
		var cm *string
		if err := rows.Scan(&v.Slug, &v.Name, &v.H1, &v.Lead, &v.Sections, &v.Territory, &v.PriceNote, &v.Includes, &v.Prepare,
			&v.Confirmed, &cm, &v.SortOrder, &v.Seo.Title, &v.Seo.Description, &v.IsDemo); err != nil {
			return nil, err
		}
		v.Sections, v.Includes, v.Prepare = nz(v.Sections), nz(v.Includes), nz(v.Prepare)
		for i := range v.Sections {
			v.Sections[i].Body = nz(v.Sections[i].Body)
		}
		out = append(out, v)
		cov = append(cov, cm)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ids []string
	for _, c := range cov {
		ids = append(ids, ptrStr(c)...)
	}
	mm, err := mediaMap(ctx, s.Pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if cov[i] != nil {
			out[i].Cover = mm[*cov[i]]
		}
	}
	return nz(out), nil
}

func (s *Store) Services(ctx context.Context) ([]model.Service, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+svcCols+` FROM services WHERE `+s.svcVisible()+` ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	return s.scanServices(ctx, rows)
}

func (s *Store) Service(ctx context.Context, slug string, preview bool) (*model.Service, error) {
	where := s.svcVisible()
	if preview {
		where = `true`
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+svcCols+` FROM services WHERE slug=$1 AND `+where, slug)
	if err != nil {
		return nil, err
	}
	l, err := s.scanServices(ctx, rows)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrNotFound
	}
	return &l[0], nil
}

// ---- articles

type StoredBlock struct {
	Type    string   `json:"type"`
	Text    string   `json:"text,omitempty"`
	Items   []string `json:"items,omitempty"`
	Ordered bool     `json:"ordered,omitempty"`
	MediaID string   `json:"mediaId,omitempty"`
	Caption *string  `json:"caption,omitempty"`
}

func toStored(b []model.ArticleBlock) []StoredBlock {
	out := make([]StoredBlock, 0, len(b))
	for _, x := range b {
		sb := StoredBlock{Type: x.Type, Text: x.Text, Items: x.Items, Ordered: x.Ordered, Caption: x.Caption}
		if x.Type == "figure" {
			sb.MediaID, sb.Text = x.Text, ""
			if x.Media != nil {
				sb.MediaID = x.Media.ID
			}
		}
		out = append(out, sb)
	}
	return out
}

func (s *Store) artVisible() string {
	if s.HidesDemo() {
		return `(a.status='published' AND NOT a.is_demo AND a.published_at <= now())`
	}
	return `(a.status='published')`
}

func (s *Store) Articles(ctx context.Context) ([]model.ArticleCard, error) {
	rows, err := s.Pool.Query(ctx, `SELECT a.slug, a.title, a.lead, a.cover_media::text, a.published_at, a.reading_minutes, a.is_demo
 FROM articles a WHERE `+s.artVisible()+` ORDER BY a.published_at DESC, a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ArticleCard
	var cov []*string
	for rows.Next() {
		var c model.ArticleCard
		var cm *string
		if err := rows.Scan(&c.Slug, &c.Title, &c.Lead, &cm, &c.PublishedAt, &c.ReadingMinutes, &c.IsDemo); err != nil {
			return nil, err
		}
		out = append(out, c)
		cov = append(cov, cm)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var ids []string
	for _, c := range cov {
		ids = append(ids, ptrStr(c)...)
	}
	mm, err := mediaMap(ctx, s.Pool, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if cov[i] != nil {
			out[i].Cover = mm[*cov[i]]
		}
	}
	return nz(out), nil
}

func (s *Store) Article(ctx context.Context, slug string, preview bool) (*model.Article, error) {
	where := s.artVisible()
	if preview {
		where = `true`
	}
	var a model.Article
	var cm *string
	var body []byte
	var related []string
	err := s.Pool.QueryRow(ctx, `SELECT a.slug, a.title, a.lead, a.cover_media::text, a.published_at, a.reading_minutes, a.is_demo,
 a.body, a.updated_at, a.related_slugs, a.seo_title, a.seo_description FROM articles a WHERE a.slug=$1 AND `+where, slug).
		Scan(&a.Slug, &a.Title, &a.Lead, &cm, &a.PublishedAt, &a.ReadingMinutes, &a.IsDemo, &body, &a.UpdatedAt, &related, &a.Seo.Title, &a.Seo.Description)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var stored []StoredBlock
	_ = json.Unmarshal(body, &stored)
	ids := ptrStr(cm)
	for _, b := range stored {
		if b.MediaID != "" {
			ids = append(ids, b.MediaID)
		}
	}
	mm, err := mediaMap(ctx, s.Pool, ids)
	if err != nil {
		return nil, err
	}
	if cm != nil {
		a.Cover = mm[*cm]
	}
	a.Body = []model.ArticleBlock{}
	for _, b := range stored {
		blk := model.ArticleBlock{Type: b.Type, Text: b.Text, Items: b.Items, Ordered: b.Ordered, Caption: b.Caption}
		if b.Type == "figure" {
			if blk.Media = mm[b.MediaID]; blk.Media == nil {
				continue
			}
		}
		a.Body = append(a.Body, blk)
	}
	cards, err := s.ProductCards(ctx, related)
	if err != nil {
		return nil, err
	}
	a.RelatedProducts = []model.ProductCard{}
	for _, c := range cards {
		if c.Status == "published" {
			a.RelatedProducts = append(a.RelatedProducts, c)
		}
	}
	return &a, nil
}

// ---- reviews

func (s *Store) Reviews(ctx context.Context) ([]model.Review, error) {
	where := `status='published'`
	if s.HidesDemo() {
		where += ` AND verified AND NOT is_demo`
	}
	rows, err := s.Pool.Query(ctx, `SELECT id::text, author, text, source, source_url, review_date, verified, is_demo FROM reviews WHERE `+where+` ORDER BY sort_order, created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Review{}
	for rows.Next() {
		var r model.Review
		var d *time.Time
		if err := rows.Scan(&r.ID, &r.Author, &r.Text, &r.Source, &r.SourceURL, &d, &r.Verified, &r.IsDemo); err != nil {
			return nil, err
		}
		if d != nil {
			t := d.UTC()
			r.Date = &t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- settings

func defaultSettings() model.StoredSettings {
	return model.StoredSettings{Brand: "GAUS", City: "Бишкек", Tagline: "Входные двери на заказ",
		Managers: []model.Manager{}, HomeFaq: []model.Faq{}}
}

func (s *Store) StoredSettings(ctx context.Context) (model.StoredSettings, error) {
	st := defaultSettings()
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key='site'`).Scan(&raw)
	if err == pgx.ErrNoRows {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, err
	}
	st.Managers, st.HomeFaq = nz(st.Managers), nz(st.HomeFaq)
	return st, nil
}

func (s *Store) SaveSettings(ctx context.Context, st model.StoredSettings) error {
	b, _ := json.Marshal(st)
	_, err := s.Pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ('site', $1) ON CONFLICT (key) DO UPDATE SET value=$1, updated_at=now()`, b)
	if err == nil {
		s.Touch()
	}
	return err
}

func (s *Store) Settings(ctx context.Context) (*model.SiteSettings, error) {
	st, err := s.StoredSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &model.SiteSettings{Mode: s.Env.Mode, Indexable: s.Env.Mode == "public" && s.Env.Indexable, SiteURL: s.Env.SiteURL, StoredSettings: st}, nil
}

// ---- sitemap

func (s *Store) Sitemap(ctx context.Context) ([]model.SitemapEntry, error) {
	out := []model.SitemapEntry{}
	if !(s.Env.Mode == "public" && s.Env.Indexable) {
		return out, nil
	}
	var site time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT updated_at FROM settings WHERE key='site'), now())`).Scan(&site)
	var lastProd, lastSvc, lastProj, lastArt *time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT max(updated_at) FROM products WHERE status='published' AND NOT is_demo`).Scan(&lastProd)
	_ = s.Pool.QueryRow(ctx, `SELECT max(updated_at) FROM services WHERE status='published' AND confirmed AND NOT is_demo`).Scan(&lastSvc)
	_ = s.Pool.QueryRow(ctx, `SELECT max(updated_at) FROM projects WHERE status='published' AND NOT is_demo`).Scan(&lastProj)
	_ = s.Pool.QueryRow(ctx, `SELECT max(updated_at) FROM articles WHERE status='published' AND NOT is_demo`).Scan(&lastArt)
	pick := func(t *time.Time) time.Time {
		if t == nil {
			return site
		}
		return *t
	}
	add := func(p string, t time.Time) { out = append(out, model.SitemapEntry{Path: p, Lastmod: t.UTC()}) }

	add("/", site)
	for _, p := range []string{"/o-kompanii/", "/garantiya/", "/kontakty/", "/politika-konfidencialnosti/"} {
		add(p, site)
	}
	lastWorks := site
	for _, updated := range []*time.Time{lastProd, lastProj} {
		if updated != nil && updated.After(lastWorks) {
			lastWorks = *updated
		}
	}
	add("/raboty/", lastWorks)
	pr, err := s.Pool.Query(ctx, `SELECT slug, updated_at FROM products WHERE status='published' AND NOT is_demo ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	var prods []model.SitemapEntry
	for pr.Next() {
		var sl string
		var t time.Time
		if err := pr.Scan(&sl, &t); err != nil {
			pr.Close()
			return nil, err
		}
		prods = append(prods, model.SitemapEntry{Path: "/raboty/dveri/" + sl + "/", Lastmod: t.UTC()})
	}
	pr.Close()
	if len(prods) > 0 {
		cr, err := s.Pool.Query(ctx, `SELECT c.slug, c.updated_at FROM categories c WHERE c.status='published' AND NOT c.is_demo
 AND EXISTS (SELECT 1 FROM products p WHERE p.status='published' AND NOT p.is_demo AND c.purpose = ANY(p.purposes)) ORDER BY c.sort_order, c.id`)
		if err != nil {
			return nil, err
		}
		for cr.Next() {
			var sl string
			var t time.Time
			if err := cr.Scan(&sl, &t); err != nil {
				cr.Close()
				return nil, err
			}
			add("/raboty/dveri/"+sl+"/", t)
		}
		cr.Close()
		out = append(out, prods...)
	}
	for _, g := range []struct {
		list, item, table, where string
		last                     *time.Time
	}{
		{"/uslugi/", "/uslugi/", "services", `status='published' AND confirmed AND NOT is_demo`, lastSvc},
		{"", "/raboty/", "projects", `status='published' AND NOT is_demo`, nil},
		{"/stati/", "/stati/", "articles", `status='published' AND NOT is_demo AND published_at <= now()`, lastArt},
	} {
		r, err := s.Pool.Query(ctx, `SELECT slug, updated_at FROM `+g.table+` WHERE `+g.where+` ORDER BY id`)
		if err != nil {
			return nil, err
		}
		var items []model.SitemapEntry
		for r.Next() {
			var sl string
			var t time.Time
			if err := r.Scan(&sl, &t); err != nil {
				r.Close()
				return nil, err
			}
			items = append(items, model.SitemapEntry{Path: g.item + sl + "/", Lastmod: t.UTC()})
		}
		r.Close()
		if len(items) > 0 {
			if g.list != "" {
				add(g.list, pick(g.last))
			}
			out = append(out, items...)
		}
	}
	return out, nil
}

// Ping for /health.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.Pool.QueryRow(ctx, `SELECT 1`).Scan(&one)
}

var _ = strings.TrimSpace
