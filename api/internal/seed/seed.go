// Package seed loads seed/base.json (real facts) and demo/seed.json (is_demo=true) idempotently.
package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gaus/api/internal/model"
	"gaus/api/internal/store"
)

type svcJSON struct {
	Slug      string                 `json:"slug"`
	Name      string                 `json:"name"`
	H1        string                 `json:"h1"`
	Lead      string                 `json:"lead"`
	Sections  []model.ServiceSection `json:"sections"`
	Territory *string                `json:"territory"`
	PriceNote *string                `json:"priceNote"`
	Includes  []string               `json:"includes"`
	Prepare   []string               `json:"prepare"`
	Confirmed bool                   `json:"confirmed"`
	Cover     *string                `json:"cover"`
	SortOrder int                    `json:"sortOrder"`
	Seo       model.Seo              `json:"seo"`
}

type catJSON struct {
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	H1        string    `json:"h1"`
	Lead      string    `json:"lead"`
	Advice    []string  `json:"advice"`
	Purpose   *string   `json:"purpose"`
	Cover     *string   `json:"cover"`
	SortOrder int       `json:"sortOrder"`
	Seo       model.Seo `json:"seo"`
}

type baseFile struct {
	Settings   model.StoredSettings    `json:"settings"`
	Facets     []model.FacetDefinition `json:"facets"`
	Categories []catJSON               `json:"categories"`
	Services   []svcJSON               `json:"services"`
}

type mediaJSON struct {
	Key   string       `json:"key"`
	File  string       `json:"file"`
	Angle string       `json:"angle"`
	Alt   string       `json:"alt"`
	Frame *model.Frame `json:"frame"`
}

type finJSON struct {
	ID          string  `json:"id"`
	Side        string  `json:"side"`
	Name        string  `json:"name"`
	Swatch      string  `json:"swatch"`
	Material    *string `json:"material"`
	Description *string `json:"description"`
	Media       *string `json:"media"`
}
type varJSON struct {
	ID        string       `json:"id"`
	Ext       string       `json:"exteriorFinishId"`
	Int       string       `json:"interiorFinishId"`
	SKU       *string      `json:"sku"`
	Price     *model.Price `json:"price"`
	IsDefault bool         `json:"isDefault"`
}
type hwJSON struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Media       *string `json:"media"`
}
type altJSON struct {
	Slug       string `json:"slug"`
	Difference string `json:"difference"`
}
type prodJSON struct {
	Slug          string              `json:"slug"`
	SKU           string              `json:"sku"`
	Name          string              `json:"name"`
	Kind          string              `json:"kind"`
	Status        string              `json:"status"`
	Tagline       string              `json:"tagline"`
	Purposes      []string            `json:"purposes"`
	Price         *model.Price        `json:"price"`
	Cover         *string             `json:"cover"`
	CoverInterior *string             `json:"coverInterior"`
	Elevation     *model.Elevation    `json:"elevation"`
	Facets        map[string][]string `json:"facets"`
	SortOrder     int                 `json:"sortOrder"`
	Lead          string              `json:"lead"`
	Story         []string            `json:"story"`
	Gallery       struct {
		Exterior []string `json:"exterior"`
		Interior []string `json:"interior"`
		Detail   []string `json:"detail"`
	} `json:"gallery"`
	Finishes     []finJSON         `json:"finishes"`
	Variants     []varJSON         `json:"variants"`
	Hardware     []hwJSON          `json:"hardware"`
	Specs        []model.Spec      `json:"specs"`
	Sizes        *model.SizeRange  `json:"sizes"`
	PriceIncl    []string          `json:"priceIncludes"`
	PriceExtras  []string          `json:"priceExtras"`
	PriceFactors []string          `json:"priceFactors"`
	OrderTerms   []model.OrderTerm `json:"orderTerms"`
	Warranty     *string           `json:"warranty"`
	Faq          []model.Faq       `json:"faq"`
	Alternatives []altJSON         `json:"alternatives"`
	Seo          model.Seo         `json:"seo"`
}
type projJSON struct {
	Slug        string    `json:"slug"`
	Title       string    `json:"title"`
	ObjectType  string    `json:"objectType"`
	Area        *string   `json:"area"`
	Cover       *string   `json:"cover"`
	ProductSlug *string   `json:"productSlug"`
	Year        *int      `json:"year"`
	Task        string    `json:"task"`
	Solution    string    `json:"solution"`
	Finishes    *string   `json:"finishes"`
	Before      []string  `json:"before"`
	After       []string  `json:"after"`
	Seo         model.Seo `json:"seo"`
}
type blockJSON struct {
	Type    string   `json:"type"`
	Text    string   `json:"text"`
	Items   []string `json:"items"`
	Ordered bool     `json:"ordered"`
	Media   *string  `json:"media"`
	Caption *string  `json:"caption"`
}
type artJSON struct {
	Slug           string      `json:"slug"`
	Title          string      `json:"title"`
	Lead           string      `json:"lead"`
	Cover          *string     `json:"cover"`
	PublishedAt    time.Time   `json:"publishedAt"`
	ReadingMinutes int         `json:"readingMinutes"`
	Body           []blockJSON `json:"body"`
	Related        []string    `json:"relatedProducts"`
	Seo            model.Seo   `json:"seo"`
}
type revJSON struct {
	ID        string     `json:"id"`
	Author    string     `json:"author"`
	Text      string     `json:"text"`
	Source    string     `json:"source"`
	SourceURL *string    `json:"sourceUrl"`
	Date      *time.Time `json:"date"`
	Verified  bool       `json:"verified"`
}
type demoFile struct {
	Media    []mediaJSON `json:"media"`
	Products []prodJSON  `json:"products"`
	Services []svcJSON   `json:"services"`
	Projects []projJSON  `json:"projects"`
	Articles []artJSON   `json:"articles"`
	Reviews  []revJSON   `json:"reviews"`
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// Base loads the real facts. Settings are written only when absent (the admin owns them afterwards).
func Base(ctx context.Context, st *store.Store, path string, log *slog.Logger) error {
	var b baseFile
	if err := readJSON(path, &b); err != nil {
		return fmt.Errorf("base: %w", err)
	}
	var exists bool
	if err := st.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM settings WHERE key='site')`).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		if err := st.SaveSettings(ctx, b.Settings); err != nil {
			return err
		}
	}
	for i, f := range b.Facets {
		if err := st.UpsertFacet(ctx, f, i); err != nil {
			return err
		}
	}
	for _, c := range b.Categories {
		id, err := st.CategoryIDBySlug(ctx, c.Slug)
		if err != nil && err != store.ErrNotFound {
			return err
		}
		in := &store.CategoryInput{ID: id, Slug: c.Slug, Name: c.Name, H1: c.H1, Lead: c.Lead, Advice: c.Advice, Purpose: c.Purpose,
			SortOrder: c.SortOrder, SeoTitle: c.Seo.Title, SeoDescription: c.Seo.Description, Status: "published"}
		if _, err := st.SaveCategory(ctx, in); err != nil {
			return fmt.Errorf("категория %s: %w", c.Slug, err)
		}
	}
	for _, sv := range b.Services {
		if err := saveService(ctx, st, sv, false, nil); err != nil {
			return err
		}
	}
	log.Info("base seed done", "categories", len(b.Categories), "services", len(b.Services))
	return nil
}

func saveService(ctx context.Context, st *store.Store, sv svcJSON, demo bool, mediaID func(*string) *string) error {
	id, err := st.ServiceIDBySlug(ctx, sv.Slug)
	if err != nil && err != store.ErrNotFound {
		return err
	}
	var cover *string
	if mediaID != nil {
		cover = mediaID(sv.Cover)
	}
	in := &store.ServiceInput{ID: id, Slug: sv.Slug, Name: sv.Name, H1: sv.H1, Lead: sv.Lead, Sections: sv.Sections,
		Territory: sv.Territory, PriceNote: sv.PriceNote, Includes: sv.Includes, Prepare: sv.Prepare, Confirmed: sv.Confirmed,
		CoverMedia: cover, SortOrder: sv.SortOrder, SeoTitle: sv.Seo.Title, SeoDescription: sv.Seo.Description, Status: "published", IsDemo: demo}
	if _, err := st.SaveService(ctx, in); err != nil {
		return fmt.Errorf("услуга %s: %w", sv.Slug, err)
	}
	return nil
}

// Demo loads the showcase content with is_demo=true. Photos go through the same pipeline as uploads.
func Demo(ctx context.Context, st *store.Store, path, mediaDir string, log *slog.Logger) error {
	var d demoFile
	if err := readJSON(path, &d); err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	ids := map[string]string{}
	for _, m := range d.Media {
		data, err := os.ReadFile(filepath.Join(mediaDir, m.File))
		if err != nil {
			return fmt.Errorf("демо-фото %s: %w", m.File, err)
		}
		start := time.Now()
		mm, _, err := st.SaveUpload(ctx, data, m.Alt, true, m.Key, m.Frame)
		if err != nil {
			return fmt.Errorf("демо-фото %s: %w", m.Key, err)
		}
		ids[m.Key] = mm.ID
		log.Info("demo media", "key", m.Key, "took", time.Since(start).Round(time.Millisecond).String())
	}
	mid := func(k *string) *string {
		if k == nil || *k == "" {
			return nil
		}
		id, ok := ids[*k]
		if !ok {
			log.Warn("demo media key missing", "key", *k)
			return nil
		}
		return &id
	}
	var pending []struct {
		id   int64
		alts []altJSON
	}
	for _, p := range d.Products {
		id, err := st.ProductIDBySlug(ctx, p.Slug)
		if err != nil && err != store.ErrNotFound {
			return err
		}
		pub := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		in := &store.ProductInput{ID: id, Slug: p.Slug, SKU: p.SKU, Name: p.Name, Kind: p.Kind, Tagline: p.Tagline, Lead: p.Lead, Story: p.Story,
			Purposes: p.Purposes, CoverMedia: mid(p.Cover), CoverInteriorMedia: mid(p.CoverInterior), Elevation: p.Elevation, Facets: p.Facets,
			Sizes: p.Sizes, PriceIncludes: p.PriceIncl, PriceExtras: p.PriceExtras, PriceFactors: p.PriceFactors, OrderTerms: p.OrderTerms,
			Warranty: p.Warranty, SeoTitle: p.Seo.Title, SeoDescription: p.Seo.Description, SortOrder: p.SortOrder, Status: p.Status,
			IsDemo: true, PublishedAt: &pub, Specs: p.Specs, Faq: p.Faq}
		if p.Price != nil {
			in.PriceSom, in.PriceKind = &p.Price.AmountSom, p.Price.Kind
		}
		for _, f := range p.Finishes {
			in.Finishes = append(in.Finishes, store.FinishInput{ID: f.ID, Side: f.Side, Name: f.Name, Swatch: f.Swatch, Material: f.Material, Description: f.Description, MediaID: mid(f.Media)})
		}
		for _, v := range p.Variants {
			vi := store.VariantInput{ID: v.ID, Ext: v.Ext, Int: v.Int, SKU: v.SKU, IsDefault: v.IsDefault, PriceKind: "from"}
			if v.Price != nil {
				vi.PriceSom, vi.PriceKind = &v.Price.AmountSom, v.Price.Kind
			}
			in.Variants = append(in.Variants, vi)
		}
		for _, h := range p.Hardware {
			in.Hardware = append(in.Hardware, store.HardwareInput{Name: h.Name, Description: h.Description, MediaID: mid(h.Media)})
		}
		for angle, keys := range map[string][]string{"exterior": p.Gallery.Exterior, "interior": p.Gallery.Interior, "detail": p.Gallery.Detail} {
			for _, k := range keys {
				k := k
				if m := mid(&k); m != nil {
					in.Media = append(in.Media, store.PMInput{MediaID: *m, Angle: angle})
				}
			}
		}
		if errs := store.ValidateProduct(in, id == 0); len(errs) > 0 {
			return fmt.Errorf("демо-модель %s не прошла проверку: %v", p.Slug, errs)
		}
		nid, err := st.SaveProduct(ctx, in)
		if err != nil {
			return fmt.Errorf("демо-модель %s: %w", p.Slug, err)
		}
		pending = append(pending, struct {
			id   int64
			alts []altJSON
		}{nid, p.Alternatives})
	}
	for _, x := range pending {
		var alts []store.AltInput
		for _, a := range x.alts {
			alts = append(alts, store.AltInput{Slug: a.Slug, Difference: a.Difference})
		}
		if err := st.SetAlternatives(ctx, x.id, alts); err != nil {
			return err
		}
	}
	for _, sv := range d.Services {
		if err := saveService(ctx, st, sv, true, mid); err != nil {
			return err
		}
	}
	for _, p := range d.Projects {
		id, err := st.ProjectIDBySlug(ctx, p.Slug)
		if err != nil && err != store.ErrNotFound {
			return err
		}
		in := &store.ProjectInput{ID: id, Slug: p.Slug, Title: p.Title, ObjectType: p.ObjectType, Area: p.Area, CoverMedia: mid(p.Cover),
			ProductSlug: p.ProductSlug, Year: p.Year, Task: p.Task, Solution: p.Solution, Finishes: p.Finishes,
			SeoTitle: p.Seo.Title, SeoDescription: p.Seo.Description, Status: "published", IsDemo: true}
		for _, k := range p.Before {
			k := k
			if m := mid(&k); m != nil {
				in.Before = append(in.Before, *m)
			}
		}
		for _, k := range p.After {
			k := k
			if m := mid(&k); m != nil {
				in.After = append(in.After, *m)
			}
		}
		if _, err := st.SaveProject(ctx, in); err != nil {
			return fmt.Errorf("проект %s: %w", p.Slug, err)
		}
	}
	for _, a := range d.Articles {
		id, err := st.ArticleIDBySlug(ctx, a.Slug)
		if err != nil && err != store.ErrNotFound {
			return err
		}
		in := &store.ArticleInput{ID: id, Slug: a.Slug, Title: a.Title, Lead: a.Lead, CoverMedia: mid(a.Cover), PublishedAt: a.PublishedAt,
			RelatedSlugs: a.Related, ReadingMinutes: a.ReadingMinutes, SeoTitle: a.Seo.Title, SeoDescription: a.Seo.Description, Status: "published", IsDemo: true}
		for _, b := range a.Body {
			blk := model.ArticleBlock{Type: b.Type, Text: b.Text, Items: b.Items, Ordered: b.Ordered, Caption: b.Caption}
			if b.Type == "figure" {
				m := mid(b.Media)
				if m == nil {
					continue
				}
				blk.Text = *m
			}
			in.Body = append(in.Body, blk)
		}
		if _, err := st.SaveArticle(ctx, in); err != nil {
			return fmt.Errorf("статья %s: %w", a.Slug, err)
		}
	}
	for i, r := range d.Reviews {
		in := &store.ReviewInput{SeedKey: r.ID, Author: r.Author, Text: r.Text, Source: r.Source, SourceURL: r.SourceURL, Date: r.Date,
			Verified: r.Verified, SortOrder: i, Status: "published", IsDemo: true}
		if _, err := st.SaveReview(ctx, in); err != nil {
			return fmt.Errorf("отзыв %s: %w", r.ID, err)
		}
	}
	log.Info("demo seed done", "media", len(d.Media), "products", len(d.Products), "projects", len(d.Projects), "articles", len(d.Articles))
	return nil
}
