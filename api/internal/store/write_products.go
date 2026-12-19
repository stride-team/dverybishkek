package store

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"gaus/api/internal/model"
	"gaus/api/internal/validate"
)

type FinishInput struct {
	ID, Side, Name, Swatch string
	Material, Description  *string
	MediaID                *string
}
type VariantInput struct {
	ID, Ext, Int string
	SKU          *string
	PriceSom     *int64
	PriceKind    string
	IsDefault    bool
}
type HardwareInput struct {
	Name        string
	Description *string
	MediaID     *string
}
type PMInput struct{ MediaID, Angle string }
type AltInput struct{ Slug, Difference string }

type ProductInput struct {
	ID                                       int64 // 0 = create
	Slug, SKU, Name, Kind, Tagline, Lead     string
	Story, Purposes                          []string
	PriceSom                                 *int64
	PriceKind                                string
	CoverMedia, CoverInteriorMedia           *string
	Elevation                                *model.Elevation
	Facets                                   map[string][]string
	Sizes                                    *model.SizeRange
	PriceIncludes, PriceExtras, PriceFactors []string
	OrderTerms                               []model.OrderTerm
	Warranty, SeoTitle, SeoDescription       *string
	SortOrder                                int
	Status                                   string
	IsDemo                                   bool
	PublishedAt                              *time.Time
	Finishes                                 []FinishInput
	Variants                                 []VariantInput
	Hardware                                 []HardwareInput
	Specs                                    []model.Spec
	Faq                                      []model.Faq
	Media                                    []PMInput
	Alternatives                             []AltInput
}

var hexRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

var (
	leafSet   = set("flat", "fluted", "grooves-h", "grooves-v", "panels-2", "panels-4", "glass-strip", "frame-inset")
	handleSet = set("bar-long", "bar-short", "lever")
)

func set(v ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range v {
		m[x] = true
	}
	return m
}

func validStatus(s string) bool { return s == "draft" || s == "published" || s == "archived" }

// ValidateProduct returns field → Russian message. Keys are form field names used by the admin.
func ValidateProduct(in *ProductInput, creating bool) map[string]string {
	bad := map[string]string{}
	if creating {
		if err := validate.CheckCatalogSlug(in.Slug); err != nil {
			bad["slug"] = err.Error()
		}
	}
	if strings.TrimSpace(in.Name) == "" {
		bad["name"] = "Укажите название"
	}
	if !validStatus(in.Status) {
		bad["status"] = "Недопустимый статус"
	}
	if err := validate.CheckPrice(in.PriceSom); err != nil {
		bad["price"] = err.Error()
	}
	if !validate.CheckPriceKind(in.PriceKind) {
		in.PriceKind = "from"
	}
	for _, p := range in.Purposes {
		if p != "apartment" && p != "house" && p != "other" {
			bad["purposes"] = "Недопустимое назначение"
		}
	}
	if e := in.Elevation; e != nil {
		if !leafSet[e.Leaf] || !handleSet[e.Handle] || (e.Hinge != "left" && e.Hinge != "right") {
			bad["elevation"] = "Недопустимые параметры схемы двери"
		}
		for _, c := range []string{e.LeafColor, e.FrameColor, e.HandleColor} {
			if !hexRe.MatchString(c) {
				bad["elevation"] = "Цвета схемы — в формате #RRGGBB"
			}
		}
		if e.AccentColor != nil && !hexRe.MatchString(*e.AccentColor) {
			bad["elevation"] = "Цвета схемы — в формате #RRGGBB"
		}
	}
	if sz := in.Sizes; sz != nil {
		if sz.WidthMinMm < 300 || sz.WidthMaxMm > 4000 || sz.HeightMinMm < 300 || sz.HeightMaxMm > 4000 ||
			sz.WidthMinMm > sz.WidthMaxMm || sz.HeightMinMm > sz.HeightMaxMm {
			bad["sizes"] = "Размеры — от 300 до 4000 мм, минимум не больше максимума"
		}
	}
	fin := map[string]string{}
	for i, f := range in.Finishes {
		k := fmt.Sprintf("finish.%d", i)
		if err := validate.CheckSlug(f.ID); err != nil {
			bad[k] = "Код отделки: латиница, цифры, дефисы"
		} else if _, dup := fin[f.ID]; dup {
			bad[k] = "Код отделки повторяется"
		}
		if f.Side != "exterior" && f.Side != "interior" {
			bad[k] = "Сторона: снаружи или изнутри"
		}
		if strings.TrimSpace(f.Name) == "" {
			bad[k] = "У отделки нет названия"
		}
		if !hexRe.MatchString(f.Swatch) {
			bad[k] = "Цвет образца — в формате #RRGGBB"
		}
		fin[f.ID] = f.Side
	}
	pairs := map[string]bool{}
	ids := map[string]bool{}
	defaults := 0
	for i, v := range in.Variants {
		k := fmt.Sprintf("variant.%d", i)
		if err := validate.CheckSlug(v.ID); err != nil {
			bad[k] = "Код варианта: латиница, цифры, дефисы"
		} else if ids[v.ID] {
			bad[k] = "Код варианта повторяется"
		}
		ids[v.ID] = true
		if fin[v.Ext] != "exterior" {
			bad[k] = "Отделка снаружи должна быть среди отделок «снаружи»"
		}
		if fin[v.Int] != "interior" {
			bad[k] = "Отделка изнутри должна быть среди отделок «изнутри»"
		}
		if pairs[v.Ext+"|"+v.Int] {
			bad[k] = "Такое сочетание уже есть"
		}
		pairs[v.Ext+"|"+v.Int] = true
		if err := validate.CheckPrice(v.PriceSom); err != nil {
			bad[k] = err.Error()
		}
		if v.IsDefault {
			defaults++
		}
	}
	if defaults > 1 {
		bad["variants"] = "Основным может быть только один вариант"
	}
	for i, p := range in.Media {
		if p.Angle != "exterior" && p.Angle != "interior" && p.Angle != "detail" && p.Angle != "installed" {
			bad[fmt.Sprintf("photo.%d", i)] = "Недопустимый ракурс"
		}
	}
	if in.Status == "published" {
		if len(in.Variants) == 0 {
			bad["variants"] = "Для публикации добавьте хотя бы один вариант отделки"
		}
		if strings.TrimSpace(in.Lead) == "" {
			bad["lead"] = "Для публикации заполните описание"
		}
	}
	return bad
}

func jsonOrNil(v any, isNil bool) any {
	if isNil {
		return nil
	}
	b, _ := json.Marshal(v)
	return b
}

func emptyIfNilStrs(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func facetsJSON(f map[string][]string) []byte {
	m := map[string][]string{}
	for _, k := range []string{"purpose", "color", "material", "construction", "opening"} {
		m[k] = emptyIfNilStrs(f[k])
	}
	b, _ := json.Marshal(m)
	return b
}

// SaveProduct creates (in.ID==0) or replaces the product with all its children in one transaction.
func (s *Store) SaveProduct(ctx context.Context, in *ProductInput) (int64, error) {
	if in.PriceKind == "" {
		in.PriceKind = "from"
	}
	if in.Kind == "" {
		in.Kind = "Входная дверь"
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var order any
	_ = order
	var id int64
	args := []any{in.SKU, in.Name, in.Kind, in.Tagline, in.Lead, emptyIfNilStrs(in.Story), emptyIfNilStrs(in.Purposes), in.PriceSom, in.PriceKind,
		in.CoverMedia, in.CoverInteriorMedia, jsonOrNil(in.Elevation, in.Elevation == nil), facetsJSON(in.Facets),
		jsonOrNil(in.Sizes, in.Sizes == nil), emptyIfNilStrs(in.PriceIncludes), emptyIfNilStrs(in.PriceExtras), emptyIfNilStrs(in.PriceFactors),
		jsonOrNil(nzTerms(in.OrderTerms), false), in.Warranty, in.SeoTitle, in.SeoDescription, in.SortOrder, in.Status, in.IsDemo, in.PublishedAt}
	if in.ID == 0 {
		err = tx.QueryRow(ctx, `INSERT INTO products (sku, name, kind, tagline, lead, story, purposes, price_som, price_kind, cover_media, cover_interior_media,
 elevation, facets, sizes, price_includes, price_extras, price_factors, order_terms, warranty, seo_title, seo_description, sort_order, status, is_demo, published_at, slug)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::uuid,$11::uuid,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,
 CASE WHEN $23='published' THEN COALESCE($25, now()) ELSE $25 END, $26) RETURNING id`, append(args, in.Slug)...).Scan(&id)
	} else {
		id = in.ID
		var n int64
		err = tx.QueryRow(ctx, `UPDATE products SET sku=$1, name=$2, kind=$3, tagline=$4, lead=$5, story=$6, purposes=$7, price_som=$8, price_kind=$9,
 cover_media=$10::uuid, cover_interior_media=$11::uuid, elevation=$12, facets=$13, sizes=$14, price_includes=$15, price_extras=$16, price_factors=$17,
 order_terms=$18, warranty=$19, seo_title=$20, seo_description=$21, sort_order=$22, status=$23, is_demo=$24,
 published_at = CASE WHEN $23='published' THEN COALESCE($25, published_at, now()) ELSE COALESCE($25, published_at) END, updated_at=now()
 WHERE id=$26 RETURNING id`, append(args, id)...).Scan(&n)
		if err == pgx.ErrNoRows {
			return 0, ErrNotFound
		}
	}
	if err != nil {
		return 0, MapErr(err)
	}
	for _, t := range []string{"variants", "finishes", "specs", "hardware", "product_media", "product_faq"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+t+` WHERE product_id=$1`, id); err != nil {
			return 0, err
		}
	}
	for i, f := range in.Finishes {
		if _, err := tx.Exec(ctx, `INSERT INTO finishes (product_id, fid, side, name, swatch, material, description, media_id, sort_order) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::uuid,$9)`,
			id, f.ID, f.Side, f.Name, f.Swatch, f.Material, f.Description, f.MediaID, i); err != nil {
			return 0, MapErr(err)
		}
	}
	hasDefault := false
	for _, v := range in.Variants {
		hasDefault = hasDefault || v.IsDefault
	}
	for i, v := range in.Variants {
		k := v.PriceKind
		if !validate.CheckPriceKind(k) {
			k = "from"
		}
		def := v.IsDefault || (!hasDefault && i == 0)
		if _, err := tx.Exec(ctx, `INSERT INTO variants (product_id, vid, exterior_fid, interior_fid, sku, price_som, price_kind, is_default, sort_order) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			id, v.ID, v.Ext, v.Int, v.SKU, v.PriceSom, k, def, i); err != nil {
			return 0, MapErr(err)
		}
	}
	for i, sp := range in.Specs {
		if _, err := tx.Exec(ctx, `INSERT INTO specs (product_id, grp, label, value, sort_order) VALUES ($1,$2,$3,$4,$5)`, id, sp.Group, sp.Label, sp.Value, i); err != nil {
			return 0, err
		}
	}
	for i, h := range in.Hardware {
		if _, err := tx.Exec(ctx, `INSERT INTO hardware (product_id, name, description, media_id, sort_order) VALUES ($1,$2,$3,$4::uuid,$5)`, id, h.Name, h.Description, h.MediaID, i); err != nil {
			return 0, MapErr(err)
		}
	}
	for i, m := range in.Media {
		if _, err := tx.Exec(ctx, `INSERT INTO product_media (product_id, media_id, angle, sort_order) VALUES ($1,$2::uuid,$3,$4) ON CONFLICT DO NOTHING`, id, m.MediaID, m.Angle, i); err != nil {
			return 0, MapErr(err)
		}
	}
	for i, f := range in.Faq {
		if _, err := tx.Exec(ctx, `INSERT INTO product_faq (product_id, q, a, sort_order) VALUES ($1,$2,$3,$4)`, id, f.Q, f.A, i); err != nil {
			return 0, err
		}
	}
	if in.Alternatives != nil {
		if err := setAlternatives(ctx, tx, id, in.Alternatives, true); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, MapErr(err)
	}
	s.Touch()
	return id, nil
}

func nzTerms(t []model.OrderTerm) []model.OrderTerm {
	if t == nil {
		return []model.OrderTerm{}
	}
	return t
}

// setAlternatives replaces the list; unknown slugs are an error when strict, skipped otherwise.
func setAlternatives(ctx context.Context, db q, id int64, alts []AltInput, strict bool) error {
	if _, err := db.Exec(ctx, `DELETE FROM product_alternatives WHERE product_id=$1`, id); err != nil {
		return err
	}
	for i, a := range alts {
		var aid int64
		err := db.QueryRow(ctx, `SELECT id FROM products WHERE slug=$1 AND id<>$2`, a.Slug, id).Scan(&aid)
		if err == pgx.ErrNoRows {
			if strict {
				return ErrConflict{"Альтернатива «" + a.Slug + "»: такой модели нет"}
			}
			continue
		}
		if err != nil {
			return err
		}
		if _, err := db.Exec(ctx, `INSERT INTO product_alternatives (product_id, alt_product_id, difference, sort_order) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, id, aid, a.Difference, i); err != nil {
			return err
		}
	}
	return nil
}

// SetAlternatives is used by the seed after all products exist.
func (s *Store) SetAlternatives(ctx context.Context, id int64, alts []AltInput) error {
	if err := setAlternatives(ctx, s.Pool, id, alts, false); err != nil {
		return err
	}
	s.Touch()
	return nil
}

// SetProductStatus changes only the status (publish needs a variant and a description).
func (s *Store) SetProductStatus(ctx context.Context, id int64, status string) error {
	if !validStatus(status) {
		return ErrConflict{"Недопустимый статус"}
	}
	if status == "published" {
		var nv int
		var lead string
		if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM variants WHERE product_id=p.id)::int, p.lead FROM products p WHERE p.id=$1`, id).Scan(&nv, &lead); err != nil {
			if err == pgx.ErrNoRows {
				return ErrNotFound
			}
			return err
		}
		if nv == 0 || strings.TrimSpace(lead) == "" {
			return ErrConflict{"Для публикации нужны описание и хотя бы один вариант отделки"}
		}
	}
	ct, err := s.Pool.Exec(ctx, `UPDATE products SET status=$2, published_at = CASE WHEN $2='published' THEN COALESCE(published_at, now()) ELSE published_at END, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.Touch()
	return nil
}

func (s *Store) DeleteProduct(ctx context.Context, id int64) error {
	ct, err := s.Pool.Exec(ctx, `DELETE FROM products WHERE id=$1`, id)
	if err != nil {
		return MapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.Touch()
	return nil
}

func (s *Store) ProductIDBySlug(ctx context.Context, slug string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `SELECT id FROM products WHERE slug=$1`, slug).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, ErrNotFound
	}
	return id, err
}

// ---- loading for the admin form

func (s *Store) LoadProductInput(ctx context.Context, id int64) (*ProductInput, error) {
	rows, err := s.queryProds(ctx, s.Pool, `p.id=$1`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	r := rows[0]
	in := &ProductInput{ID: r.ID, Slug: r.Slug, SKU: r.SKU, Name: r.Name, Kind: r.Kind, Tagline: r.Tagline, Lead: r.Lead, Story: r.Story,
		Purposes: r.Purposes, PriceSom: r.PriceSom, PriceKind: r.PriceKind, CoverMedia: r.Cover, CoverInteriorMedia: r.CoverI,
		Elevation: r.Elevation, Facets: r.Facets, Sizes: r.Sizes, PriceIncludes: r.Includes, PriceExtras: r.Extras, PriceFactors: r.Factors,
		OrderTerms: r.Terms, Warranty: r.Warranty, SeoTitle: r.SeoTitle, SeoDescription: r.SeoDesc, SortOrder: r.SortOrder,
		Status: r.Status, IsDemo: r.IsDemo, PublishedAt: r.PublishedAt}
	fr, err := s.Pool.Query(ctx, `SELECT fid, side, name, swatch, material, description, media_id::text FROM finishes WHERE product_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	for fr.Next() {
		var f FinishInput
		if err := fr.Scan(&f.ID, &f.Side, &f.Name, &f.Swatch, &f.Material, &f.Description, &f.MediaID); err != nil {
			fr.Close()
			return nil, err
		}
		in.Finishes = append(in.Finishes, f)
	}
	fr.Close()
	vr, err := s.Pool.Query(ctx, `SELECT vid, exterior_fid, interior_fid, sku, price_som, price_kind, is_default FROM variants WHERE product_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	for vr.Next() {
		var v VariantInput
		if err := vr.Scan(&v.ID, &v.Ext, &v.Int, &v.SKU, &v.PriceSom, &v.PriceKind, &v.IsDefault); err != nil {
			vr.Close()
			return nil, err
		}
		in.Variants = append(in.Variants, v)
	}
	vr.Close()
	hr, err := s.Pool.Query(ctx, `SELECT name, description, media_id::text FROM hardware WHERE product_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	for hr.Next() {
		var h HardwareInput
		if err := hr.Scan(&h.Name, &h.Description, &h.MediaID); err != nil {
			hr.Close()
			return nil, err
		}
		in.Hardware = append(in.Hardware, h)
	}
	hr.Close()
	sr, err := s.Pool.Query(ctx, `SELECT grp, label, value FROM specs WHERE product_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	for sr.Next() {
		var sp model.Spec
		if err := sr.Scan(&sp.Group, &sp.Label, &sp.Value); err != nil {
			sr.Close()
			return nil, err
		}
		in.Specs = append(in.Specs, sp)
	}
	sr.Close()
	qr, err := s.Pool.Query(ctx, `SELECT q, a FROM product_faq WHERE product_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	for qr.Next() {
		var f model.Faq
		if err := qr.Scan(&f.Q, &f.A); err != nil {
			qr.Close()
			return nil, err
		}
		in.Faq = append(in.Faq, f)
	}
	qr.Close()
	mr, err := s.Pool.Query(ctx, `SELECT media_id::text, angle FROM product_media WHERE product_id=$1 ORDER BY sort_order, id`, id)
	if err != nil {
		return nil, err
	}
	for mr.Next() {
		var m PMInput
		if err := mr.Scan(&m.MediaID, &m.Angle); err != nil {
			mr.Close()
			return nil, err
		}
		in.Media = append(in.Media, m)
	}
	mr.Close()
	ar, err := s.Pool.Query(ctx, `SELECT t.slug, a.difference FROM product_alternatives a JOIN products t ON t.id=a.alt_product_id WHERE a.product_id=$1 ORDER BY a.sort_order, t.id`, id)
	if err != nil {
		return nil, err
	}
	for ar.Next() {
		var a AltInput
		if err := ar.Scan(&a.Slug, &a.Difference); err != nil {
			ar.Close()
			return nil, err
		}
		in.Alternatives = append(in.Alternatives, a)
	}
	ar.Close()
	if in.Alternatives == nil {
		in.Alternatives = []AltInput{}
	}
	return in, nil
}

type ListItem struct {
	ID        int64
	Slug      string
	Title     string
	Sub       string
	Status    string
	IsDemo    bool
	UpdatedAt time.Time
	Flag      bool
}

func (s *Store) ListProducts(ctx context.Context) ([]ListItem, error) {
	return s.listItems(ctx, `SELECT id, slug, name, sku, status, is_demo, updated_at, false FROM products ORDER BY sort_order, id`)
}

func (s *Store) listItems(ctx context.Context, sql string) ([]ListItem, error) {
	rows, err := s.Pool.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ListItem
	for rows.Next() {
		var l ListItem
		if err := rows.Scan(&l.ID, &l.Slug, &l.Title, &l.Sub, &l.Status, &l.IsDemo, &l.UpdatedAt, &l.Flag); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
