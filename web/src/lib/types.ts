/**
 * GAUS data contract — the single shape shared by the Go API (api/internal/model),
 * the Astro site, catalog cards, product pages, comparison, SEO and the calculation flow.
 * Field names are camelCase in JSON. Change this file only together with docs/CONTRACT.md
 * and the Go structs. Owner: lead.
 */

// ---------- primitives ----------

/** ISO-8601 timestamp string. */
export type ISODate = string;

/** Publication state of any editable entity. Public endpoints only return `published`
 *  (and `archived` for products requested by slug, so old links can explain the removal). */
export type Status = 'draft' | 'published' | 'archived';

/** Where the door goes. Drives category pages, filters and the first calc step. */
export type Purpose = 'apartment' | 'house' | 'other';

/** Price of a whole model or of one variant, in Kyrgyz som (KGS), whole som, exact integer.
 *  `null` everywhere means "price on request" and is never the same as 0 (0 is rejected by the API). */
export interface Price {
  kind: 'exact' | 'from';
  amountSom: number;
}

// ---------- media ----------

export type MediaAngle = 'exterior' | 'interior' | 'detail' | 'installed' | 'before' | 'after' | 'workshop' | 'cover';

export interface MediaVariant {
  width: number;
  height: number;
  format: 'avif' | 'webp' | 'jpeg';
  url: string; // absolute path on the site origin, e.g. /media/9f2c…/640.avif (immutable)
}

export interface Media {
  id: string;
  alt: string;
  width: number; // intrinsic size of the processed original
  height: number;
  /** Average colour, used as the placeholder background while the photo loads. */
  color: string | null;
  /** Largest WebP (or the original during local fixture development). */
  src: string;
  variants: MediaVariant[];
  /** Normalised box (0..1) of the door frame inside the photo: lets two sides of a door
   *  be aligned by frame and threshold. null when not measured. */
  frame: { x: number; y: number; w: number; h: number } | null;
  isDemo: boolean;
}

// ---------- catalog ----------

/** Schematic elevation used for the technical scheme and, in the demo, for models
 *  that have no photo yet. Rendered by components/catalog/DoorElevation.astro. */
export interface Elevation {
  leaf: 'flat' | 'fluted' | 'grooves-h' | 'grooves-v' | 'panels-2' | 'panels-4' | 'glass-strip' | 'frame-inset';
  leafColor: string; // hex
  frameColor: string; // hex
  handle: 'bar-long' | 'bar-short' | 'lever';
  handleColor: string; // hex
  /** Side of the hinges as seen from outside. */
  hinge: 'left' | 'right';
  /** Optional accent colour for inlays/strips. */
  accentColor?: string | null;
}

export interface FacetValue {
  slug: string; // latin, URL-safe
  label: string; // Russian
  /** Optional colour chip for colour facets. Text label is always shown as well. */
  swatch?: string | null;
}

export type FacetKey = 'purpose' | 'color' | 'material' | 'construction' | 'opening';

export interface FacetDefinition {
  key: FacetKey;
  label: string;
  values: FacetValue[];
}

export interface Finish {
  id: string; // stable slug within the product, e.g. "grafit-relef"
  side: 'exterior' | 'interior';
  name: string; // "Графит и вертикальный рельеф"
  swatch: string; // hex
  material: string | null; // "Порошковая окраска, МДФ 16 мм"
  description: string | null;
  /** Photo of this finish if it exists. When null, show the swatch with a caption and keep the base photo. */
  media: Media | null;
}

/** One compatible exterior × interior combination. Only combinations listed here may be selected. */
export interface Variant {
  id: string;
  exteriorFinishId: string;
  interiorFinishId: string;
  /** Variant article suffix if GAUS uses one, else null. */
  sku: string | null;
  price: Price | null;
  isDefault: boolean;
}

export interface Hardware {
  name: string;
  description: string | null;
  media: Media | null;
}

export interface Spec {
  group: string; // "Полотно", "Коробка", "Замки", "Уплотнение", "Открывание", "Размеры"
  label: string;
  value: string;
}

export interface SizeRange {
  widthMinMm: number;
  widthMaxMm: number;
  heightMinMm: number;
  heightMaxMm: number;
}

export interface Faq {
  q: string;
  a: string;
}

/** Everything a catalog card, the favourites list and the compare table need. */
export interface ProductCard {
  slug: string; // unique across products AND categories; URL is /raboty/dveri/{slug}/
  sku: string; // "G-01"
  name: string; // "Грань"
  status: Exclude<Status, 'draft'>;
  /** Short finish line for cards: "Графит / Рельеф". */
  tagline: string;
  purposes: Purpose[];
  categorySlugs: string[];
  /** Base price of the default configuration, or null = "Цена по запросу". */
  price: Price | null;
  /** Exterior photo in the shared catalog scale (whole leaf, frame and threshold visible). */
  cover: Media | null;
  /** Interior photo of the same door when it exists. */
  coverInterior: Media | null;
  elevation: Elevation | null;
  /** Facet value slugs this model matches. Keys are FacetKey. */
  facets: Record<FacetKey, string[]>;
  /** Exterior/interior names of the default variant, for cards and compare. */
  defaultExterior: string | null;
  defaultInterior: string | null;
  sortOrder: number;
  publishedAt: ISODate | null;
  isDemo: boolean;
}

export interface ProductAlternative {
  product: ProductCard;
  /** One sentence explaining the clear difference, e.g. "Светлый орех вместо графита, та же коробка". */
  difference: string;
}

export interface Product extends ProductCard {
  /** "Входная дверь" — kind line under the article. */
  kind: string;
  lead: string; // one-paragraph description
  story: string[]; // extra paragraphs
  gallery: {
    exterior: Media[];
    interior: Media[];
    detail: Media[];
  };
  finishes: Finish[];
  variants: Variant[];
  hardware: Hardware[];
  specs: Spec[];
  sizes: SizeRange | null;
  priceIncludes: string[]; // "В базовой цене"
  priceExtras: string[]; // "Оплачивается отдельно"
  priceFactors: string[]; // how opening/finish/works change the estimate
  orderTerms: { label: string; value: string }[]; // only confirmed terms; empty → section hidden
  warranty: string | null;
  faq: Faq[];
  projects: ProjectCard[];
  alternatives: ProductAlternative[];
  seo: Seo;
  updatedAt: ISODate;
}

export interface Category {
  slug: string; // /raboty/dveri/{slug}/
  name: string; // "Для квартиры"
  h1: string; // "Входные двери в квартиру"
  lead: string;
  advice: string[]; // short paragraphs with category-specific advice
  purpose: Purpose | null; // products matching this purpose belong to the category
  cover: Media | null;
  sortOrder: number;
  seo: Seo;
  isDemo: boolean;
}

export interface CatalogResponse {
  products: ProductCard[]; // all published products, sorted by sortOrder
  categories: Category[];
  facets: FacetDefinition[];
  /** Line-wide starting offer, e.g. 19000 → "от 19 000 сом". Not the price of any one model. */
  linePriceFromSom: number | null;
}

// ---------- services, projects, articles, reviews ----------

export interface Service {
  slug: string; // /uslugi/{slug}/
  name: string;
  h1: string;
  lead: string;
  sections: { title: string; body: string[]; list?: string[] }[];
  territory: string | null;
  priceNote: string | null;
  includes: string[];
  prepare: string[];
  /** Confirmed by GAUS. Unconfirmed services exist only in demo/admin. */
  confirmed: boolean;
  cover: Media | null;
  sortOrder: number;
  seo: Seo;
  isDemo: boolean;
}

export interface ProjectCard {
  slug: string; // /raboty/{slug}/
  title: string;
  objectType: Purpose;
  /** Public area only, never a street address: "Бишкек, частный сектор". */
  area: string | null;
  cover: Media | null;
  productSlug: string | null;
  productName: string | null;
  year: number | null;
  isDemo: boolean;
}

export interface Project extends ProjectCard {
  task: string;
  solution: string;
  finishes: string | null; // "Снаружи графит, внутри светлый дуб"
  before: Media[];
  after: Media[];
  product: ProductCard | null;
  seo: Seo;
}

export type ArticleBlock =
  | { type: 'p'; text: string }
  | { type: 'h2'; text: string }
  | { type: 'list'; items: string[]; ordered?: boolean }
  | { type: 'tip'; text: string }
  | { type: 'figure'; media: Media; caption: string | null };

export interface ArticleCard {
  slug: string; // /stati/{slug}/
  title: string;
  lead: string;
  cover: Media | null;
  publishedAt: ISODate;
  readingMinutes: number;
  isDemo: boolean;
}

export interface Article extends ArticleCard {
  body: ArticleBlock[];
  updatedAt: ISODate;
  relatedProducts: ProductCard[];
  seo: Seo;
}

export interface Review {
  id: string;
  author: string;
  text: string;
  source: string; // "Instagram", "2ГИС"
  sourceUrl: string | null;
  date: ISODate | null;
  /** Only verified reviews are returned in public mode. */
  verified: boolean;
  isDemo: boolean;
}

// ---------- site settings ----------

export interface Manager {
  name: string;
  phone: string; // E.164 without spaces: +996551754543 → tel: link
  display: string; // "+996 551 75 45 43"
}

export interface SiteSettings {
  mode: 'demo' | 'public';
  /** false → every page gets noindex, robots.txt disallows all, sitemap is empty. */
  indexable: boolean;
  siteUrl: string; // canonical origin without trailing slash
  brand: string; // "GAUS"
  city: string; // "Бишкек"
  tagline: string; // "Входные двери на заказ"
  linePriceFromSom: number | null; // 19000
  address: {
    text: string; // "Бишкек, ул. Кулатова, 12/4"
    /** false until GAUS confirms entrance/sign; UI shows "адрес уточняйте у менеджера" note, no map route. */
    confirmed: boolean;
    note: string | null;
  };
  managers: Manager[];
  /** Digits only, e.g. "996555000000". null → WhatsApp is not offered anywhere. */
  whatsapp: string | null;
  hours: string | null; // null until confirmed
  geo: { lat: number; lng: number } | null; // null until confirmed
  instagram: string | null;
  twoGis: string | null;
  homeFaq: Faq[];
}

export interface Seo {
  title: string | null; // overrides default "<name> — GAUS"
  description: string | null;
}

// ---------- leads & events (POST) ----------

export interface LeadInput {
  /** Client-generated UUID v4; the same key never creates a second lead. */
  idempotencyKey: string;
  kind: 'calc' | 'help' | 'similar' | 'callback';
  objectType: Purpose | null;
  widthMm: number | null; // 300..4000 when present
  heightMm: number | null; // 300..4000 when present
  sizeUnknown: boolean;
  productSlug: string | null;
  exteriorFinishId: string | null;
  interiorFinishId: string | null;
  projectSlug: string | null;
  name: string | null; // ≤ 80 chars
  phone: string; // required; normalised by the server to +996XXXXXXXXX or E.164
  comment: string | null; // ≤ 1000 chars
  consent: true;
  pagePath: string; // path only, no query, e.g. /raboty/dveri/gran-g01/
  /** Honeypot: must be empty. */
  website: string;
}

export interface LeadCreated {
  id: string;
  status: 'received';
  duplicate: boolean; // true when the idempotency key was already stored
}

export interface ApiError {
  error: string; // machine code: validation_failed | rate_limited | not_found | internal
  message: string; // Russian, safe to show
  fields?: Record<string, string>; // field → Russian message
}

/** Anonymous interaction counters. Never include names, phones or free text. */
export interface EventInput {
  type: 'whatsapp_click' | 'phone_click' | 'copy_text' | 'calc_start' | 'calc_step';
  productSlug: string | null;
  pagePath: string;
}
