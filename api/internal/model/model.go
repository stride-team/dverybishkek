// Package model mirrors web/src/lib/types.ts field by field (camelCase JSON).
package model

import (
	"encoding/json"
	"time"
)

type Price struct {
	Kind      string `json:"kind"` // exact | from
	AmountSom int64  `json:"amountSom"`
}

type MediaVariant struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Format string `json:"format"`
	URL    string `json:"url"`
}

type Frame struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

type Media struct {
	ID       string         `json:"id"`
	Alt      string         `json:"alt"`
	Width    int            `json:"width"`
	Height   int            `json:"height"`
	Color    *string        `json:"color"`
	Src      string         `json:"src"`
	Variants []MediaVariant `json:"variants"`
	Frame    *Frame         `json:"frame"`
	IsDemo   bool           `json:"isDemo"`
}

type Elevation struct {
	Leaf        string  `json:"leaf"`
	LeafColor   string  `json:"leafColor"`
	FrameColor  string  `json:"frameColor"`
	Handle      string  `json:"handle"`
	HandleColor string  `json:"handleColor"`
	Hinge       string  `json:"hinge"`
	AccentColor *string `json:"accentColor,omitempty"`
}

type FacetValue struct {
	Slug   string  `json:"slug"`
	Label  string  `json:"label"`
	Swatch *string `json:"swatch,omitempty"`
}

type FacetDefinition struct {
	Key    string       `json:"key"`
	Label  string       `json:"label"`
	Values []FacetValue `json:"values"`
}

type Finish struct {
	ID          string  `json:"id"`
	Side        string  `json:"side"`
	Name        string  `json:"name"`
	Swatch      string  `json:"swatch"`
	Material    *string `json:"material"`
	Description *string `json:"description"`
	Media       *Media  `json:"media"`
}

type Variant struct {
	ID               string  `json:"id"`
	ExteriorFinishID string  `json:"exteriorFinishId"`
	InteriorFinishID string  `json:"interiorFinishId"`
	SKU              *string `json:"sku"`
	Price            *Price  `json:"price"`
	IsDefault        bool    `json:"isDefault"`
}

type Hardware struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Media       *Media  `json:"media"`
}

type Spec struct {
	Group string `json:"group"`
	Label string `json:"label"`
	Value string `json:"value"`
}

type SizeRange struct {
	WidthMinMm  int `json:"widthMinMm"`
	WidthMaxMm  int `json:"widthMaxMm"`
	HeightMinMm int `json:"heightMinMm"`
	HeightMaxMm int `json:"heightMaxMm"`
}

type Faq struct {
	Q string `json:"q"`
	A string `json:"a"`
}

type Seo struct {
	Title       *string `json:"title"`
	Description *string `json:"description"`
}

type ProductCard struct {
	Slug            string              `json:"slug"`
	SKU             string              `json:"sku"`
	Name            string              `json:"name"`
	Status          string              `json:"status"`
	Tagline         string              `json:"tagline"`
	Purposes        []string            `json:"purposes"`
	CategorySlugs   []string            `json:"categorySlugs"`
	Price           *Price              `json:"price"`
	Cover           *Media              `json:"cover"`
	CoverInterior   *Media              `json:"coverInterior"`
	Elevation       *Elevation          `json:"elevation"`
	Facets          map[string][]string `json:"facets"`
	DefaultExterior *string             `json:"defaultExterior"`
	DefaultInterior *string             `json:"defaultInterior"`
	SortOrder       int                 `json:"sortOrder"`
	PublishedAt     *time.Time          `json:"publishedAt"`
	IsDemo          bool                `json:"isDemo"`
}

type ProductAlternative struct {
	Product    ProductCard `json:"product"`
	Difference string      `json:"difference"`
}

type Gallery struct {
	Exterior []Media `json:"exterior"`
	Interior []Media `json:"interior"`
	Detail   []Media `json:"detail"`
}

type OrderTerm struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type Product struct {
	ProductCard
	Kind         string               `json:"kind"`
	Lead         string               `json:"lead"`
	Story        []string             `json:"story"`
	Gallery      Gallery              `json:"gallery"`
	Finishes     []Finish             `json:"finishes"`
	Variants     []Variant            `json:"variants"`
	Hardware     []Hardware           `json:"hardware"`
	Specs        []Spec               `json:"specs"`
	Sizes        *SizeRange           `json:"sizes"`
	PriceIncl    []string             `json:"priceIncludes"`
	PriceExtras  []string             `json:"priceExtras"`
	PriceFactors []string             `json:"priceFactors"`
	OrderTerms   []OrderTerm          `json:"orderTerms"`
	Warranty     *string              `json:"warranty"`
	Faq          []Faq                `json:"faq"`
	Projects     []ProjectCard        `json:"projects"`
	Alternatives []ProductAlternative `json:"alternatives"`
	Seo          Seo                  `json:"seo"`
	UpdatedAt    time.Time            `json:"updatedAt"`
}

type Category struct {
	Slug      string   `json:"slug"`
	Name      string   `json:"name"`
	H1        string   `json:"h1"`
	Lead      string   `json:"lead"`
	Advice    []string `json:"advice"`
	Purpose   *string  `json:"purpose"`
	Cover     *Media   `json:"cover"`
	SortOrder int      `json:"sortOrder"`
	Seo       Seo      `json:"seo"`
	IsDemo    bool     `json:"isDemo"`
}

type CatalogResponse struct {
	Products         []ProductCard     `json:"products"`
	Categories       []Category        `json:"categories"`
	Facets           []FacetDefinition `json:"facets"`
	LinePriceFromSom *int64            `json:"linePriceFromSom"`
}

type ServiceSection struct {
	Title string   `json:"title"`
	Body  []string `json:"body"`
	List  []string `json:"list,omitempty"`
}

type Service struct {
	Slug      string           `json:"slug"`
	Name      string           `json:"name"`
	H1        string           `json:"h1"`
	Lead      string           `json:"lead"`
	Sections  []ServiceSection `json:"sections"`
	Territory *string          `json:"territory"`
	PriceNote *string          `json:"priceNote"`
	Includes  []string         `json:"includes"`
	Prepare   []string         `json:"prepare"`
	Confirmed bool             `json:"confirmed"`
	Cover     *Media           `json:"cover"`
	SortOrder int              `json:"sortOrder"`
	Seo       Seo              `json:"seo"`
	IsDemo    bool             `json:"isDemo"`
}

type ProjectCard struct {
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	ObjectType  string  `json:"objectType"`
	Area        *string `json:"area"`
	Cover       *Media  `json:"cover"`
	ProductSlug *string `json:"productSlug"`
	ProductName *string `json:"productName"`
	Year        *int    `json:"year"`
	IsDemo      bool    `json:"isDemo"`
}

type Project struct {
	ProjectCard
	Task     string       `json:"task"`
	Solution string       `json:"solution"`
	Finishes *string      `json:"finishes"`
	Before   []Media      `json:"before"`
	After    []Media      `json:"after"`
	Product  *ProductCard `json:"product"`
	Seo      Seo          `json:"seo"`
}

// ArticleBlock is a union; unused fields are omitted.
type ArticleBlock struct {
	Type    string   `json:"type"`
	Text    string   `json:"text,omitempty"`
	Items   []string `json:"items,omitempty"`
	Ordered bool     `json:"ordered,omitempty"`
	Media   *Media   `json:"media,omitempty"`
	Caption *string  `json:"caption,omitempty"`
}

// MarshalJSON emits exactly the union member for Type (figure always carries caption, null allowed).
func (b ArticleBlock) MarshalJSON() ([]byte, error) {
	switch b.Type {
	case "list":
		items := b.Items
		if items == nil {
			items = []string{}
		}
		if b.Ordered {
			return json.Marshal(struct {
				Type    string   `json:"type"`
				Items   []string `json:"items"`
				Ordered bool     `json:"ordered"`
			}{b.Type, items, true})
		}
		return json.Marshal(struct {
			Type  string   `json:"type"`
			Items []string `json:"items"`
		}{b.Type, items})
	case "figure":
		return json.Marshal(struct {
			Type    string  `json:"type"`
			Media   *Media  `json:"media"`
			Caption *string `json:"caption"`
		}{b.Type, b.Media, b.Caption})
	default:
		return json.Marshal(struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}{b.Type, b.Text})
	}
}

type ArticleCard struct {
	Slug           string    `json:"slug"`
	Title          string    `json:"title"`
	Lead           string    `json:"lead"`
	Cover          *Media    `json:"cover"`
	PublishedAt    time.Time `json:"publishedAt"`
	ReadingMinutes int       `json:"readingMinutes"`
	IsDemo         bool      `json:"isDemo"`
}

type Article struct {
	ArticleCard
	Body            []ArticleBlock `json:"body"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	RelatedProducts []ProductCard  `json:"relatedProducts"`
	Seo             Seo            `json:"seo"`
}

type Review struct {
	ID        string     `json:"id"`
	Author    string     `json:"author"`
	Text      string     `json:"text"`
	Source    string     `json:"source"`
	SourceURL *string    `json:"sourceUrl"`
	Date      *time.Time `json:"date"`
	Verified  bool       `json:"verified"`
	IsDemo    bool       `json:"isDemo"`
}

type Manager struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Display string `json:"display"`
}

type Address struct {
	Text      string  `json:"text"`
	Confirmed bool    `json:"confirmed"`
	Note      *string `json:"note"`
}

type Geo struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// StoredSettings is what the DB keeps (settings.key='site'); mode/indexable/siteUrl come from env.
type StoredSettings struct {
	Brand            string    `json:"brand"`
	City             string    `json:"city"`
	Tagline          string    `json:"tagline"`
	LinePriceFromSom *int64    `json:"linePriceFromSom"`
	Address          Address   `json:"address"`
	Managers         []Manager `json:"managers"`
	WhatsApp         *string   `json:"whatsapp"`
	Hours            *string   `json:"hours"`
	Geo              *Geo      `json:"geo"`
	Instagram        *string   `json:"instagram"`
	TwoGis           *string   `json:"twoGis"`
	HomeFaq          []Faq     `json:"homeFaq"`
}

type SiteSettings struct {
	Mode      string `json:"mode"`
	Indexable bool   `json:"indexable"`
	SiteURL   string `json:"siteUrl"`
	StoredSettings
}

type LeadInput struct {
	IdempotencyKey   string  `json:"idempotencyKey"`
	Kind             string  `json:"kind"`
	ObjectType       *string `json:"objectType"`
	WidthMm          *int    `json:"widthMm"`
	HeightMm         *int    `json:"heightMm"`
	SizeUnknown      bool    `json:"sizeUnknown"`
	ProductSlug      *string `json:"productSlug"`
	ExteriorFinishID *string `json:"exteriorFinishId"`
	InteriorFinishID *string `json:"interiorFinishId"`
	ProjectSlug      *string `json:"projectSlug"`
	Name             *string `json:"name"`
	Phone            string  `json:"phone"`
	Comment          *string `json:"comment"`
	Consent          bool    `json:"consent"`
	PagePath         string  `json:"pagePath"`
	Website          string  `json:"website"`
}

type LeadCreated struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Duplicate bool   `json:"duplicate"`
}

type ApiError struct {
	Error   string            `json:"error"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

type EventInput struct {
	Type        string  `json:"type"`
	ProductSlug *string `json:"productSlug"`
	PagePath    string  `json:"pagePath"`
}

type SitemapEntry struct {
	Path    string    `json:"path"`
	Lastmod time.Time `json:"lastmod"`
}
