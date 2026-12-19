package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"gaus/api/internal/model"
)

type prow struct {
	ID            int64
	Slug, SKU     string
	Name, Kind    string
	Tagline, Lead string
	Story         []string
	Purposes      []string
	PriceSom      *int64
	PriceKind     string
	Cover, CoverI *string
	Elevation     *model.Elevation
	Facets        map[string][]string
	Sizes         *model.SizeRange
	Includes      []string
	Extras        []string
	Factors       []string
	Terms         []model.OrderTerm
	Warranty      *string
	SeoTitle      *string
	SeoDesc       *string
	SortOrder     int
	PublishedAt   *time.Time
	IsDemo        bool
	Status        string
	UpdatedAt     time.Time
}

const prodCols = `p.id, p.slug, p.sku, p.name, p.kind, p.tagline, p.lead, p.story, p.purposes, p.price_som, p.price_kind,
 p.cover_media::text, p.cover_interior_media::text, p.elevation, p.facets, p.sizes, p.price_includes, p.price_extras, p.price_factors,
 p.order_terms, p.warranty, p.seo_title, p.seo_description, p.sort_order, p.published_at, p.is_demo, p.status, p.updated_at`

func scanProd(r pgx.Row) (prow, error) {
	var p prow
	err := r.Scan(&p.ID, &p.Slug, &p.SKU, &p.Name, &p.Kind, &p.Tagline, &p.Lead, &p.Story, &p.Purposes, &p.PriceSom, &p.PriceKind,
		&p.Cover, &p.CoverI, &p.Elevation, &p.Facets, &p.Sizes, &p.Includes, &p.Extras, &p.Factors,
		&p.Terms, &p.Warranty, &p.SeoTitle, &p.SeoDesc, &p.SortOrder, &p.PublishedAt, &p.IsDemo, &p.Status, &p.UpdatedAt)
	return p, err
}

func (s *Store) queryProds(ctx context.Context, db q, where string, args ...any) ([]prow, error) {
	rows, err := db.Query(ctx, `SELECT `+prodCols+` FROM products p WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []prow
	for rows.Next() {
		p, err := scanProd(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type finRow struct {
	PID     int64
	Fin     model.Finish
	MediaID *string
}
type varRow struct {
	PID int64
	V   model.Variant
}

// buildProducts converts rows to API products. full=false fills only card fields.
func (s *Store) buildProducts(ctx context.Context, db q, rows []prow, full bool, hideDemo bool) ([]model.Product, error) {
	if len(rows) == 0 {
		return []model.Product{}, nil
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	mediaIDs := []string{}
	for _, r := range rows {
		if r.Cover != nil {
			mediaIDs = append(mediaIDs, *r.Cover)
		}
		if r.CoverI != nil {
			mediaIDs = append(mediaIDs, *r.CoverI)
		}
	}

	// finishes
	finByP := map[int64][]finRow{}
	fr, err := db.Query(ctx, `SELECT product_id, fid, side, name, swatch, material, description, media_id::text FROM finishes WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
	if err != nil {
		return nil, err
	}
	for fr.Next() {
		var x finRow
		if err := fr.Scan(&x.PID, &x.Fin.ID, &x.Fin.Side, &x.Fin.Name, &x.Fin.Swatch, &x.Fin.Material, &x.Fin.Description, &x.MediaID); err != nil {
			fr.Close()
			return nil, err
		}
		if x.MediaID != nil {
			mediaIDs = append(mediaIDs, *x.MediaID)
		}
		finByP[x.PID] = append(finByP[x.PID], x)
	}
	fr.Close()
	if fr.Err() != nil {
		return nil, fr.Err()
	}
	// variants
	varByP := map[int64][]model.Variant{}
	vr, err := db.Query(ctx, `SELECT product_id, vid, exterior_fid, interior_fid, sku, price_som, price_kind, is_default FROM variants WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
	if err != nil {
		return nil, err
	}
	for vr.Next() {
		var pid int64
		var v model.Variant
		var ps *int64
		var pk string
		if err := vr.Scan(&pid, &v.ID, &v.ExteriorFinishID, &v.InteriorFinishID, &v.SKU, &ps, &pk, &v.IsDefault); err != nil {
			vr.Close()
			return nil, err
		}
		v.Price = priceOf(ps, pk)
		varByP[pid] = append(varByP[pid], v)
	}
	vr.Close()
	if vr.Err() != nil {
		return nil, vr.Err()
	}
	// categories → slugs by purpose
	cr, err := db.Query(ctx, `SELECT slug, purpose FROM categories WHERE status='published' AND purpose IS NOT NULL AND ($1 = false OR NOT is_demo) ORDER BY sort_order, id`, hideDemo)
	if err != nil {
		return nil, err
	}
	catByPurpose := map[string][]string{}
	for cr.Next() {
		var sl, pu string
		if err := cr.Scan(&sl, &pu); err != nil {
			cr.Close()
			return nil, err
		}
		catByPurpose[pu] = append(catByPurpose[pu], sl)
	}
	cr.Close()

	// full-only children
	type hwRow struct {
		h model.Hardware
		m *string
	}
	hwByP := map[int64][]hwRow{}
	specByP := map[int64][]model.Spec{}
	faqByP := map[int64][]model.Faq{}
	type pmRow struct {
		angle string
		mid   string
	}
	pmByP := map[int64][]pmRow{}
	altByP := map[int64][]struct {
		id   int64
		diff string
	}{}
	projByP := map[int64][]model.ProjectCard{}
	var altCards map[int64]model.ProductCard
	if full {
		hr, err := db.Query(ctx, `SELECT product_id, name, description, media_id::text FROM hardware WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
		if err != nil {
			return nil, err
		}
		for hr.Next() {
			var pid int64
			var x hwRow
			if err := hr.Scan(&pid, &x.h.Name, &x.h.Description, &x.m); err != nil {
				hr.Close()
				return nil, err
			}
			if x.m != nil {
				mediaIDs = append(mediaIDs, *x.m)
			}
			hwByP[pid] = append(hwByP[pid], x)
		}
		hr.Close()
		sr, err := db.Query(ctx, `SELECT product_id, grp, label, value FROM specs WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
		if err != nil {
			return nil, err
		}
		for sr.Next() {
			var pid int64
			var x model.Spec
			if err := sr.Scan(&pid, &x.Group, &x.Label, &x.Value); err != nil {
				sr.Close()
				return nil, err
			}
			specByP[pid] = append(specByP[pid], x)
		}
		sr.Close()
		qr, err := db.Query(ctx, `SELECT product_id, q, a FROM product_faq WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
		if err != nil {
			return nil, err
		}
		for qr.Next() {
			var pid int64
			var x model.Faq
			if err := qr.Scan(&pid, &x.Q, &x.A); err != nil {
				qr.Close()
				return nil, err
			}
			faqByP[pid] = append(faqByP[pid], x)
		}
		qr.Close()
		mr, err := db.Query(ctx, `SELECT product_id, angle, media_id::text FROM product_media WHERE product_id = ANY($1) ORDER BY product_id, sort_order, id`, ids)
		if err != nil {
			return nil, err
		}
		for mr.Next() {
			var pid int64
			var x pmRow
			if err := mr.Scan(&pid, &x.angle, &x.mid); err != nil {
				mr.Close()
				return nil, err
			}
			mediaIDs = append(mediaIDs, x.mid)
			pmByP[pid] = append(pmByP[pid], x)
		}
		mr.Close()
		// alternatives (published, visible only)
		ar, err := db.Query(ctx, `SELECT a.product_id, a.alt_product_id, a.difference FROM product_alternatives a
 JOIN products t ON t.id = a.alt_product_id AND t.status='published' AND ($2 = false OR NOT t.is_demo)
 WHERE a.product_id = ANY($1) ORDER BY a.product_id, a.sort_order, a.alt_product_id`, ids, hideDemo)
		if err != nil {
			return nil, err
		}
		var altIDs []int64
		for ar.Next() {
			var pid, aid int64
			var d string
			if err := ar.Scan(&pid, &aid, &d); err != nil {
				ar.Close()
				return nil, err
			}
			altByP[pid] = append(altByP[pid], struct {
				id   int64
				diff string
			}{aid, d})
			altIDs = append(altIDs, aid)
		}
		ar.Close()
		altCards = map[int64]model.ProductCard{}
		if len(altIDs) > 0 {
			arows, err := s.queryProds(ctx, db, `p.id = ANY($1)`, altIDs)
			if err != nil {
				return nil, err
			}
			cards, err := s.buildProducts(ctx, db, arows, false, hideDemo)
			if err != nil {
				return nil, err
			}
			for i, c := range cards {
				altCards[arows[i].ID] = c.ProductCard
			}
		}
		// projects
		projRows, err := s.projectCardRows(ctx, db, `pr.status='published' AND pr.product_id = ANY($1) AND ($2 = false OR NOT pr.is_demo)`, ids, hideDemo)
		if err != nil {
			return nil, err
		}
		for _, pr := range projRows {
			mediaIDs = append(mediaIDs, ptrStr(pr.cover)...)
			projByP[pr.productID] = append(projByP[pr.productID], pr.card)
		}
	}
	mm, err := mediaMap(ctx, db, mediaIDs)
	if err != nil {
		return nil, err
	}
	// attach project covers
	for pid, cs := range projByP {
		for i := range cs {
			if cs[i].Cover != nil {
				cs[i].Cover = mm[cs[i].Cover.ID]
			}
		}
		projByP[pid] = cs
	}
	getM := func(id *string) *model.Media {
		if id == nil {
			return nil
		}
		return mm[*id]
	}

	out := make([]model.Product, 0, len(rows))
	for _, r := range rows {
		var pub *time.Time
		if r.PublishedAt != nil {
			pub = r.PublishedAt
		}
		facets := map[string][]string{}
		for _, k := range []string{"purpose", "color", "material", "construction", "opening"} {
			facets[k] = nz(r.Facets[k])
		}
		cats := []string{}
		seen := map[string]bool{}
		for _, pu := range r.Purposes {
			for _, c := range catByPurpose[pu] {
				if !seen[c] {
					seen[c] = true
					cats = append(cats, c)
				}
			}
		}
		fins := finByP[r.ID]
		vars := varByP[r.ID]
		finName := func(id string) *string {
			for _, f := range fins {
				if f.Fin.ID == id {
					n := f.Fin.Name
					return &n
				}
			}
			return nil
		}
		var defExt, defInt *string
		if len(vars) > 0 {
			d := vars[0]
			for _, v := range vars {
				if v.IsDefault {
					d = v
					break
				}
			}
			defExt, defInt = finName(d.ExteriorFinishID), finName(d.InteriorFinishID)
		}
		card := model.ProductCard{
			Slug: r.Slug, SKU: r.SKU, Name: r.Name, Status: r.Status, Tagline: r.Tagline, Purposes: nz(r.Purposes),
			CategorySlugs: cats, Price: priceOf(r.PriceSom, r.PriceKind), Cover: getM(r.Cover), CoverInterior: getM(r.CoverI),
			Elevation: r.Elevation, Facets: facets, DefaultExterior: defExt, DefaultInterior: defInt,
			SortOrder: r.SortOrder, PublishedAt: pub, IsDemo: r.IsDemo,
		}
		p := model.Product{ProductCard: card}
		if full {
			p.Kind, p.Lead, p.Story = r.Kind, r.Lead, nz(r.Story)
			p.Gallery = model.Gallery{Exterior: []model.Media{}, Interior: []model.Media{}, Detail: []model.Media{}}
			for _, pm := range pmByP[r.ID] {
				m := mm[pm.mid]
				if m == nil {
					continue
				}
				switch pm.angle {
				case "exterior":
					p.Gallery.Exterior = append(p.Gallery.Exterior, *m)
				case "interior":
					p.Gallery.Interior = append(p.Gallery.Interior, *m)
				case "detail":
					p.Gallery.Detail = append(p.Gallery.Detail, *m)
				}
			}
			p.Finishes = []model.Finish{}
			for _, f := range fins {
				f.Fin.Media = getM(f.MediaID)
				p.Finishes = append(p.Finishes, f.Fin)
			}
			p.Variants = nz(vars)
			p.Hardware = []model.Hardware{}
			for _, h := range hwByP[r.ID] {
				h.h.Media = getM(h.m)
				p.Hardware = append(p.Hardware, h.h)
			}
			p.Specs, p.Sizes = nz(specByP[r.ID]), r.Sizes
			p.PriceIncl, p.PriceExtras, p.PriceFactors = nz(r.Includes), nz(r.Extras), nz(r.Factors)
			p.OrderTerms, p.Warranty = nz(r.Terms), r.Warranty
			p.Faq = nz(faqByP[r.ID])
			p.Projects = nz(projByP[r.ID])
			p.Alternatives = []model.ProductAlternative{}
			for _, a := range altByP[r.ID] {
				if c, ok := altCards[a.id]; ok {
					p.Alternatives = append(p.Alternatives, model.ProductAlternative{Product: c, Difference: a.diff})
				}
			}
			p.Seo = model.Seo{Title: r.SeoTitle, Description: r.SeoDesc}
			p.UpdatedAt = r.UpdatedAt
		}
		out = append(out, p)
	}
	return out, nil
}

func ptrStr(p *string) []string {
	if p == nil {
		return nil
	}
	return []string{*p}
}

// ---- public reads

// Catalog returns published products, categories, facets.
func (s *Store) Catalog(ctx context.Context) (*model.CatalogResponse, error) {
	hide := s.HidesDemo()
	rows, err := s.queryProds(ctx, s.Pool, `p.status='published' AND ($1 = false OR NOT p.is_demo) ORDER BY p.sort_order, p.id`, hide)
	if err != nil {
		return nil, err
	}
	prods, err := s.buildProducts(ctx, s.Pool, rows, false, hide)
	if err != nil {
		return nil, err
	}
	cards := make([]model.ProductCard, len(prods))
	for i, p := range prods {
		cards[i] = p.ProductCard
	}
	cats, err := s.categories(ctx, hide)
	if err != nil {
		return nil, err
	}
	facets, err := s.facets(ctx)
	if err != nil {
		return nil, err
	}
	st, err := s.StoredSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &model.CatalogResponse{Products: cards, Categories: cats, Facets: facets, LinePriceFromSom: st.LinePriceFromSom}, nil
}

func (s *Store) facets(ctx context.Context) ([]model.FacetDefinition, error) {
	rows, err := s.Pool.Query(ctx, `SELECT key, label, "values" FROM facets ORDER BY sort_order, key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.FacetDefinition{}
	for rows.Next() {
		var f model.FacetDefinition
		if err := rows.Scan(&f.Key, &f.Label, &f.Values); err != nil {
			return nil, err
		}
		f.Values = nz(f.Values)
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) categories(ctx context.Context, hide bool) ([]model.Category, error) {
	rows, err := s.Pool.Query(ctx, `SELECT slug, name, h1, lead, advice, purpose, cover_media::text, sort_order, seo_title, seo_description, is_demo
 FROM categories WHERE status='published' AND ($1 = false OR NOT is_demo) ORDER BY sort_order, id`, hide)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Category
	var cov []*string
	for rows.Next() {
		var c model.Category
		var cm *string
		if err := rows.Scan(&c.Slug, &c.Name, &c.H1, &c.Lead, &c.Advice, &c.Purpose, &cm, &c.SortOrder, &c.Seo.Title, &c.Seo.Description, &c.IsDemo); err != nil {
			return nil, err
		}
		c.Advice = nz(c.Advice)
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

// Product returns a product by slug. Drafts only when preview is true; archived are returned as archived.
func (s *Store) Product(ctx context.Context, slug string, preview bool) (*model.Product, error) {
	hide := s.HidesDemo() && !preview
	rows, err := s.queryProds(ctx, s.Pool, `p.slug=$1 AND ($2 OR p.status IN ('published','archived')) AND ($3 = false OR NOT p.is_demo)`, slug, preview, hide)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	ps, err := s.buildProducts(ctx, s.Pool, rows, true, s.HidesDemo())
	if err != nil {
		return nil, err
	}
	return &ps[0], nil
}

// ProductCards by slugs, published and archived, in the requested order.
func (s *Store) ProductCards(ctx context.Context, slugs []string) ([]model.ProductCard, error) {
	hide := s.HidesDemo()
	rows, err := s.queryProds(ctx, s.Pool, `p.slug = ANY($1) AND p.status IN ('published','archived') AND ($2 = false OR NOT p.is_demo)`, slugs, hide)
	if err != nil {
		return nil, err
	}
	ps, err := s.buildProducts(ctx, s.Pool, rows, false, hide)
	if err != nil {
		return nil, err
	}
	by := map[string]model.ProductCard{}
	for _, p := range ps {
		by[p.Slug] = p.ProductCard
	}
	out := []model.ProductCard{}
	seen := map[string]bool{}
	for _, sl := range slugs {
		if c, ok := by[sl]; ok && !seen[sl] {
			seen[sl] = true
			out = append(out, c)
		}
	}
	return out, nil
}
