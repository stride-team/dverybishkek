package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"gaus/api/internal/model"
	"gaus/api/internal/validate"
)

func (s *Store) idBySlug(ctx context.Context, table, slug string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `SELECT id FROM `+table+` WHERE slug=$1`, slug).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, ErrNotFound
	}
	return id, err
}
func (s *Store) CategoryIDBySlug(ctx context.Context, slug string) (int64, error) {
	return s.idBySlug(ctx, "categories", slug)
}
func (s *Store) ServiceIDBySlug(ctx context.Context, slug string) (int64, error) {
	return s.idBySlug(ctx, "services", slug)
}
func (s *Store) ProjectIDBySlug(ctx context.Context, slug string) (int64, error) {
	return s.idBySlug(ctx, "projects", slug)
}
func (s *Store) ArticleIDBySlug(ctx context.Context, slug string) (int64, error) {
	return s.idBySlug(ctx, "articles", slug)
}

func (s *Store) del(ctx context.Context, table string, id int64) error {
	ct, err := s.Pool.Exec(ctx, `DELETE FROM `+table+` WHERE id=$1`, id)
	if err != nil {
		return MapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.Touch()
	return nil
}
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	return s.del(ctx, "categories", id)
}
func (s *Store) DeleteService(ctx context.Context, id int64) error { return s.del(ctx, "services", id) }
func (s *Store) DeleteProject(ctx context.Context, id int64) error { return s.del(ctx, "projects", id) }
func (s *Store) DeleteArticle(ctx context.Context, id int64) error { return s.del(ctx, "articles", id) }

func (s *Store) setStatus(ctx context.Context, table string, id int64, status string) error {
	if !validStatus(status) {
		return ErrConflict{"Недопустимый статус"}
	}
	ct, err := s.Pool.Exec(ctx, `UPDATE `+table+` SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.Touch()
	return nil
}
func (s *Store) SetCategoryStatus(ctx context.Context, id int64, st string) error {
	return s.setStatus(ctx, "categories", id, st)
}
func (s *Store) SetServiceStatus(ctx context.Context, id int64, st string) error {
	return s.setStatus(ctx, "services", id, st)
}
func (s *Store) SetProjectStatus(ctx context.Context, id int64, st string) error {
	return s.setStatus(ctx, "projects", id, st)
}
func (s *Store) SetArticleStatus(ctx context.Context, id int64, st string) error {
	return s.setStatus(ctx, "articles", id, st)
}

// ---------------- categories

type CategoryInput struct {
	ID                       int64
	Slug, Name, H1, Lead     string
	Advice                   []string
	Purpose                  *string
	CoverMedia               *string
	SortOrder                int
	SeoTitle, SeoDescription *string
	Status                   string
	IsDemo                   bool
}

func ValidateCategory(in *CategoryInput, creating bool) map[string]string {
	bad := map[string]string{}
	if creating {
		if err := validate.CheckCatalogSlug(in.Slug); err != nil {
			bad["slug"] = err.Error()
		}
	}
	if strings.TrimSpace(in.Name) == "" {
		bad["name"] = "Укажите название"
	}
	if strings.TrimSpace(in.H1) == "" {
		bad["h1"] = "Укажите заголовок H1"
	}
	if in.Purpose != nil && *in.Purpose != "apartment" && *in.Purpose != "house" && *in.Purpose != "other" {
		bad["purpose"] = "Недопустимое назначение"
	}
	if !validStatus(in.Status) {
		bad["status"] = "Недопустимый статус"
	}
	return bad
}

func (s *Store) SaveCategory(ctx context.Context, in *CategoryInput) (int64, error) {
	var id int64
	var err error
	if in.ID == 0 {
		err = s.Pool.QueryRow(ctx, `INSERT INTO categories (name,h1,lead,advice,purpose,cover_media,sort_order,seo_title,seo_description,status,is_demo,slug)
 VALUES ($1,$2,$3,$4,$5,$6::uuid,$7,$8,$9,$10,$11,$12) RETURNING id`,
			in.Name, in.H1, in.Lead, emptyIfNilStrs(in.Advice), in.Purpose, in.CoverMedia, in.SortOrder, in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.Slug).Scan(&id)
	} else {
		err = s.Pool.QueryRow(ctx, `UPDATE categories SET name=$1,h1=$2,lead=$3,advice=$4,purpose=$5,cover_media=$6::uuid,sort_order=$7,seo_title=$8,seo_description=$9,status=$10,is_demo=$11,updated_at=now()
 WHERE id=$12 RETURNING id`,
			in.Name, in.H1, in.Lead, emptyIfNilStrs(in.Advice), in.Purpose, in.CoverMedia, in.SortOrder, in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.ID).Scan(&id)
		if err == pgx.ErrNoRows {
			return 0, ErrNotFound
		}
	}
	if err != nil {
		return 0, MapErr(err)
	}
	s.Touch()
	return id, nil
}

func (s *Store) LoadCategory(ctx context.Context, id int64) (*CategoryInput, error) {
	var c CategoryInput
	err := s.Pool.QueryRow(ctx, `SELECT id, slug, name, h1, lead, advice, purpose, cover_media::text, sort_order, seo_title, seo_description, status, is_demo FROM categories WHERE id=$1`, id).
		Scan(&c.ID, &c.Slug, &c.Name, &c.H1, &c.Lead, &c.Advice, &c.Purpose, &c.CoverMedia, &c.SortOrder, &c.SeoTitle, &c.SeoDescription, &c.Status, &c.IsDemo)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	return &c, err
}

func (s *Store) ListCategories(ctx context.Context) ([]ListItem, error) {
	return s.listItems(ctx, `SELECT id, slug, name, COALESCE(purpose,''), status, is_demo, updated_at, false FROM categories ORDER BY sort_order, id`)
}

// ---------------- services

type ServiceInput struct {
	ID                       int64
	Slug, Name, H1, Lead     string
	Sections                 []model.ServiceSection
	Territory, PriceNote     *string
	Includes, Prepare        []string
	Confirmed                bool
	CoverMedia               *string
	SortOrder                int
	SeoTitle, SeoDescription *string
	Status                   string
	IsDemo                   bool
}

func ValidateService(in *ServiceInput, creating bool) map[string]string {
	bad := map[string]string{}
	if creating {
		if err := validate.CheckSlug(in.Slug); err != nil {
			bad["slug"] = err.Error()
		}
	}
	if strings.TrimSpace(in.Name) == "" {
		bad["name"] = "Укажите название"
	}
	if strings.TrimSpace(in.H1) == "" {
		bad["h1"] = "Укажите заголовок H1"
	}
	if !validStatus(in.Status) {
		bad["status"] = "Недопустимый статус"
	}
	return bad
}

func (s *Store) SaveService(ctx context.Context, in *ServiceInput) (int64, error) {
	secs := in.Sections
	if secs == nil {
		secs = []model.ServiceSection{}
	}
	sj, _ := json.Marshal(secs)
	var id int64
	var err error
	if in.ID == 0 {
		err = s.Pool.QueryRow(ctx, `INSERT INTO services (name,h1,lead,sections,territory,price_note,includes,prepare,confirmed,cover_media,sort_order,seo_title,seo_description,status,is_demo,slug)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::uuid,$11,$12,$13,$14,$15,$16) RETURNING id`,
			in.Name, in.H1, in.Lead, sj, in.Territory, in.PriceNote, emptyIfNilStrs(in.Includes), emptyIfNilStrs(in.Prepare), in.Confirmed, in.CoverMedia, in.SortOrder, in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.Slug).Scan(&id)
	} else {
		err = s.Pool.QueryRow(ctx, `UPDATE services SET name=$1,h1=$2,lead=$3,sections=$4,territory=$5,price_note=$6,includes=$7,prepare=$8,confirmed=$9,cover_media=$10::uuid,sort_order=$11,seo_title=$12,seo_description=$13,status=$14,is_demo=$15,updated_at=now()
 WHERE id=$16 RETURNING id`,
			in.Name, in.H1, in.Lead, sj, in.Territory, in.PriceNote, emptyIfNilStrs(in.Includes), emptyIfNilStrs(in.Prepare), in.Confirmed, in.CoverMedia, in.SortOrder, in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.ID).Scan(&id)
		if err == pgx.ErrNoRows {
			return 0, ErrNotFound
		}
	}
	if err != nil {
		return 0, MapErr(err)
	}
	s.Touch()
	return id, nil
}

func (s *Store) LoadService(ctx context.Context, id int64) (*ServiceInput, error) {
	var v ServiceInput
	err := s.Pool.QueryRow(ctx, `SELECT id, slug, name, h1, lead, sections, territory, price_note, includes, prepare, confirmed, cover_media::text, sort_order, seo_title, seo_description, status, is_demo FROM services WHERE id=$1`, id).
		Scan(&v.ID, &v.Slug, &v.Name, &v.H1, &v.Lead, &v.Sections, &v.Territory, &v.PriceNote, &v.Includes, &v.Prepare, &v.Confirmed, &v.CoverMedia, &v.SortOrder, &v.SeoTitle, &v.SeoDescription, &v.Status, &v.IsDemo)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	return &v, err
}

func (s *Store) ListServices(ctx context.Context) ([]ListItem, error) {
	return s.listItems(ctx, `SELECT id, slug, name, '', status, is_demo, updated_at, confirmed FROM services ORDER BY sort_order, id`)
}

// ---------------- projects

type ProjectInput struct {
	ID                       int64
	Slug, Title, ObjectType  string
	Area                     *string
	CoverMedia               *string
	ProductSlug              *string
	Year                     *int
	Task, Solution           string
	Finishes                 *string
	Before, After            []string
	SortOrder                int
	SeoTitle, SeoDescription *string
	Status                   string
	IsDemo                   bool
}

func ValidateProject(in *ProjectInput, creating bool) map[string]string {
	bad := map[string]string{}
	if creating {
		if err := validate.CheckSlug(in.Slug); err != nil {
			bad["slug"] = err.Error()
		}
	}
	if strings.TrimSpace(in.Title) == "" {
		bad["title"] = "Укажите название"
	}
	if in.ObjectType != "apartment" && in.ObjectType != "house" && in.ObjectType != "other" {
		bad["objectType"] = "Недопустимый тип объекта"
	}
	if in.Year != nil && (*in.Year < 2000 || *in.Year > 2100) {
		bad["year"] = "Год — от 2000 до 2100"
	}
	if !validStatus(in.Status) {
		bad["status"] = "Недопустимый статус"
	}
	return bad
}

func (s *Store) SaveProject(ctx context.Context, in *ProjectInput) (int64, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var pid *int64
	if in.ProductSlug != nil && *in.ProductSlug != "" {
		var x int64
		if err := tx.QueryRow(ctx, `SELECT id FROM products WHERE slug=$1`, *in.ProductSlug).Scan(&x); err != nil {
			if err == pgx.ErrNoRows {
				return 0, ErrConflict{"Модель «" + *in.ProductSlug + "» не найдена"}
			}
			return 0, err
		}
		pid = &x
	}
	var id int64
	if in.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO projects (title,object_type,area,cover_media,product_id,year,task,solution,finishes,sort_order,seo_title,seo_description,status,is_demo,slug)
 VALUES ($1,$2,$3,$4::uuid,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`,
			in.Title, in.ObjectType, in.Area, in.CoverMedia, pid, in.Year, in.Task, in.Solution, in.Finishes, in.SortOrder, in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.Slug).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `UPDATE projects SET title=$1,object_type=$2,area=$3,cover_media=$4::uuid,product_id=$5,year=$6,task=$7,solution=$8,finishes=$9,sort_order=$10,seo_title=$11,seo_description=$12,status=$13,is_demo=$14,updated_at=now()
 WHERE id=$15 RETURNING id`,
			in.Title, in.ObjectType, in.Area, in.CoverMedia, pid, in.Year, in.Task, in.Solution, in.Finishes, in.SortOrder, in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.ID).Scan(&id)
		if err == pgx.ErrNoRows {
			return 0, ErrNotFound
		}
	}
	if err != nil {
		return 0, MapErr(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM project_media WHERE project_id=$1`, id); err != nil {
		return 0, err
	}
	for kind, list := range map[string][]string{"before": in.Before, "after": in.After} {
		for i, m := range list {
			if _, err := tx.Exec(ctx, `INSERT INTO project_media (project_id, media_id, kind, sort_order) VALUES ($1,$2::uuid,$3,$4) ON CONFLICT DO NOTHING`, id, m, kind, i); err != nil {
				return 0, MapErr(err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, MapErr(err)
	}
	s.Touch()
	return id, nil
}

func (s *Store) LoadProject(ctx context.Context, id int64) (*ProjectInput, error) {
	var v ProjectInput
	err := s.Pool.QueryRow(ctx, `SELECT pr.id, pr.slug, pr.title, pr.object_type, pr.area, pr.cover_media::text, p.slug, pr.year, pr.task, pr.solution, pr.finishes, pr.sort_order, pr.seo_title, pr.seo_description, pr.status, pr.is_demo
 FROM projects pr LEFT JOIN products p ON p.id=pr.product_id WHERE pr.id=$1`, id).
		Scan(&v.ID, &v.Slug, &v.Title, &v.ObjectType, &v.Area, &v.CoverMedia, &v.ProductSlug, &v.Year, &v.Task, &v.Solution, &v.Finishes, &v.SortOrder, &v.SeoTitle, &v.SeoDescription, &v.Status, &v.IsDemo)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT kind, media_id::text FROM project_media WHERE project_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, m string
		if err := rows.Scan(&k, &m); err != nil {
			return nil, err
		}
		if k == "before" {
			v.Before = append(v.Before, m)
		} else {
			v.After = append(v.After, m)
		}
	}
	return &v, rows.Err()
}

func (s *Store) ListProjects(ctx context.Context) ([]ListItem, error) {
	return s.listItems(ctx, `SELECT id, slug, title, COALESCE(area,''), status, is_demo, updated_at, false FROM projects ORDER BY sort_order, id`)
}

// ---------------- articles

type ArticleInput struct {
	ID                       int64
	Slug, Title, Lead        string
	CoverMedia               *string
	PublishedAt              time.Time
	Body                     []model.ArticleBlock // figure blocks carry the media id in Text
	RelatedSlugs             []string
	ReadingMinutes           int // 0 = computed from the body
	SeoTitle, SeoDescription *string
	Status                   string
	IsDemo                   bool
}

func ValidateArticle(in *ArticleInput, creating bool) map[string]string {
	bad := map[string]string{}
	if creating {
		if err := validate.CheckSlug(in.Slug); err != nil {
			bad["slug"] = err.Error()
		}
	}
	if strings.TrimSpace(in.Title) == "" {
		bad["title"] = "Укажите заголовок"
	}
	if !validStatus(in.Status) {
		bad["status"] = "Недопустимый статус"
	}
	return bad
}

func (s *Store) SaveArticle(ctx context.Context, in *ArticleInput) (int64, error) {
	bj, _ := json.Marshal(toStored(in.Body))
	mins := in.ReadingMinutes
	if mins <= 0 {
		mins = validate.ReadingMinutes(in.Body)
	}
	var id int64
	var err error
	if in.ID == 0 {
		err = s.Pool.QueryRow(ctx, `INSERT INTO articles (title,lead,cover_media,published_at,reading_minutes,body,related_slugs,seo_title,seo_description,status,is_demo,slug)
 VALUES ($1,$2,$3::uuid,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`,
			in.Title, in.Lead, in.CoverMedia, in.PublishedAt, mins, bj, emptyIfNilStrs(in.RelatedSlugs), in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.Slug).Scan(&id)
	} else {
		err = s.Pool.QueryRow(ctx, `UPDATE articles SET title=$1,lead=$2,cover_media=$3::uuid,published_at=$4,reading_minutes=$5,body=$6,related_slugs=$7,seo_title=$8,seo_description=$9,status=$10,is_demo=$11,updated_at=now()
 WHERE id=$12 RETURNING id`,
			in.Title, in.Lead, in.CoverMedia, in.PublishedAt, mins, bj, emptyIfNilStrs(in.RelatedSlugs), in.SeoTitle, in.SeoDescription, in.Status, in.IsDemo, in.ID).Scan(&id)
		if err == pgx.ErrNoRows {
			return 0, ErrNotFound
		}
	}
	if err != nil {
		return 0, MapErr(err)
	}
	s.Touch()
	return id, nil
}

func (s *Store) LoadArticle(ctx context.Context, id int64) (*ArticleInput, error) {
	var v ArticleInput
	var body []byte
	err := s.Pool.QueryRow(ctx, `SELECT id, slug, title, lead, cover_media::text, published_at, body, related_slugs, seo_title, seo_description, status, is_demo FROM articles WHERE id=$1`, id).
		Scan(&v.ID, &v.Slug, &v.Title, &v.Lead, &v.CoverMedia, &v.PublishedAt, &body, &v.RelatedSlugs, &v.SeoTitle, &v.SeoDescription, &v.Status, &v.IsDemo)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var st []StoredBlock
	_ = json.Unmarshal(body, &st)
	for _, b := range st {
		blk := model.ArticleBlock{Type: b.Type, Text: b.Text, Items: b.Items, Ordered: b.Ordered, Caption: b.Caption}
		if b.Type == "figure" {
			blk.Text = b.MediaID
		}
		v.Body = append(v.Body, blk)
	}
	return &v, nil
}

func (s *Store) ListArticles(ctx context.Context) ([]ListItem, error) {
	return s.listItems(ctx, `SELECT id, slug, title, to_char(published_at,'DD.MM.YYYY'), status, is_demo, updated_at, false FROM articles ORDER BY published_at DESC, id`)
}

// ---------------- reviews

type ReviewInput struct {
	ID        string // uuid, "" = create
	SeedKey   string
	Author    string
	Text      string
	Source    string
	SourceURL *string
	Date      *time.Time
	Verified  bool
	SortOrder int
	Status    string
	IsDemo    bool
}

func ValidateReview(in *ReviewInput) map[string]string {
	bad := map[string]string{}
	if strings.TrimSpace(in.Author) == "" {
		bad["author"] = "Укажите автора"
	}
	if strings.TrimSpace(in.Text) == "" {
		bad["text"] = "Введите текст отзыва"
	}
	if !validStatus(in.Status) {
		bad["status"] = "Недопустимый статус"
	}
	if in.SourceURL != nil && !strings.HasPrefix(*in.SourceURL, "https://") && !strings.HasPrefix(*in.SourceURL, "http://") {
		bad["sourceUrl"] = "Ссылка должна начинаться с https://"
	}
	return bad
}

func (s *Store) SaveReview(ctx context.Context, in *ReviewInput) (string, error) {
	var id string
	var err error
	if in.ID == "" {
		err = s.Pool.QueryRow(ctx, `INSERT INTO reviews (seed_key,author,text,source,source_url,review_date,verified,sort_order,status,is_demo)
 VALUES (NULLIF($1,''),$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ON CONFLICT (seed_key) DO UPDATE SET author=$2,text=$3,source=$4,source_url=$5,review_date=$6,verified=$7,sort_order=$8,status=$9,is_demo=$10,updated_at=now()
 RETURNING id::text`,
			in.SeedKey, in.Author, in.Text, in.Source, in.SourceURL, in.Date, in.Verified, in.SortOrder, in.Status, in.IsDemo).Scan(&id)
	} else {
		err = s.Pool.QueryRow(ctx, `UPDATE reviews SET author=$1,text=$2,source=$3,source_url=$4,review_date=$5,verified=$6,sort_order=$7,status=$8,is_demo=$9,updated_at=now() WHERE id::text=$10 RETURNING id::text`,
			in.Author, in.Text, in.Source, in.SourceURL, in.Date, in.Verified, in.SortOrder, in.Status, in.IsDemo, in.ID).Scan(&id)
		if err == pgx.ErrNoRows {
			return "", ErrNotFound
		}
	}
	if err != nil {
		return "", MapErr(err)
	}
	s.Touch()
	return id, nil
}

func (s *Store) LoadReview(ctx context.Context, id string) (*ReviewInput, error) {
	var v ReviewInput
	err := s.Pool.QueryRow(ctx, `SELECT id::text, COALESCE(seed_key,''), author, text, source, source_url, review_date::timestamptz, verified, sort_order, status, is_demo FROM reviews WHERE id::text=$1`, id).
		Scan(&v.ID, &v.SeedKey, &v.Author, &v.Text, &v.Source, &v.SourceURL, &v.Date, &v.Verified, &v.SortOrder, &v.Status, &v.IsDemo)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	return &v, err
}

func (s *Store) ListReviews(ctx context.Context) ([]ReviewInput, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id::text, COALESCE(seed_key,''), author, text, source, source_url, review_date::timestamptz, verified, sort_order, status, is_demo FROM reviews ORDER BY sort_order, created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReviewInput
	for rows.Next() {
		var v ReviewInput
		if err := rows.Scan(&v.ID, &v.SeedKey, &v.Author, &v.Text, &v.Source, &v.SourceURL, &v.Date, &v.Verified, &v.SortOrder, &v.Status, &v.IsDemo); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) DeleteReview(ctx context.Context, id string) error {
	ct, err := s.Pool.Exec(ctx, `DELETE FROM reviews WHERE id::text=$1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.Touch()
	return nil
}

// ---------------- facets (seed)

func (s *Store) UpsertFacet(ctx context.Context, f model.FacetDefinition, order int) error {
	vj, _ := json.Marshal(f.Values)
	_, err := s.Pool.Exec(ctx, `INSERT INTO facets (key,label,sort_order,"values") VALUES ($1,$2,$3,$4)
 ON CONFLICT (key) DO UPDATE SET label=$2, sort_order=$3, "values"=$4`, f.Key, f.Label, order, vj)
	if err == nil {
		s.Touch()
	}
	return err
}
