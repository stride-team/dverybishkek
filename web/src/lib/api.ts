/**
 * Server-side data access for Astro pages. Owner: lead.
 *
 * API_MODE=http (default): reads the Go API at API_INTERNAL_URL (/api/v1/...).
 * API_MODE=fixtures: builds the same shapes from seed/base.json + demo/seed.json, so the
 * front end can be developed before the API is running. Never used in production images.
 *
 * Pages must only import from this module — never fetch the API directly.
 */
import type {
  Article, ArticleCard, CatalogResponse, Category, FacetDefinition, Media, Product, ProductCard,
  Project, ProjectCard, Review, Service, SiteSettings,
} from './types';

const MODE = (process.env.API_MODE ?? 'http') as 'http' | 'fixtures';
const API = (process.env.API_INTERNAL_URL ?? 'http://127.0.0.1:8081').replace(/\/$/, '');
const TTL_MS = 3000;

export class ApiUnavailableError extends Error {}

// The photo showcase uses the studio files. Keep the seeded examples usable
// as specs and schematics without attaching unrelated photos to them.
const isRealPhoto = (media: Media): boolean => !media.isDemo;
const photo = (media: Media | null): Media | null => media && isRealPhoto(media) ? media : null;
const withPublicCover = <T extends { cover: Media | null }>(item: T): T => ({ ...item, cover: photo(item.cover) });
const withPublicProductPhotos = <T extends ProductCard>(item: T): T => ({
  ...withPublicCover(item), coverInterior: photo(item.coverInterior),
});

// ---------------------------------------------------------------- http mode

const cache = new Map<string, { at: number; value: Promise<unknown> }>();
/** Last good answer per path. Served when the API is down (stale-if-error), so pages and the
 * 500 page keep rendering with the latest known data instead of failing together with the API. */
const lastGood = new Map<string, unknown>();
let warnedAt = 0;

async function get<T>(path: string, opts: { notFound?: 'null'; cache?: boolean } = {}): Promise<T | null> {
  const useCache = opts.cache !== false;
  const hit = useCache ? cache.get(path) : undefined;
  if (hit && Date.now() - hit.at < TTL_MS) return hit.value as Promise<T | null>;
  const p = (async () => {
    let res: Response;
    try {
      res = await fetch(API + path, { headers: { accept: 'application/json' }, signal: AbortSignal.timeout(4000) });
    } catch (e) {
      return stale<T>(path, new ApiUnavailableError(`API unreachable: ${path}`, { cause: e }));
    }
    if (res.status === 404 && opts.notFound === 'null') return null;
    if (!res.ok) {
      if (res.status >= 500) return stale<T>(path, new ApiUnavailableError(`API ${res.status} for ${path}`));
      throw new ApiUnavailableError(`API ${res.status} for ${path}`);
    }
    const value = (await res.json()) as T;
    if (useCache) lastGood.set(path, value);
    return value;
  })();
  if (useCache) {
    cache.set(path, { at: Date.now(), value: p });
    p.catch(() => cache.delete(path));
  }
  return p;
}

function stale<T>(path: string, err: ApiUnavailableError): T {
  if (Date.now() - warnedAt > 30_000) {
    warnedAt = Date.now();
    console.warn(`[api] ${err.message}; serving last known data where available`);
  }
  if (lastGood.has(path)) return lastGood.get(path) as T;
  throw err;
}

/** Minimal settings for the rare case when the API has never answered since start.
 * Closed for indexing; no contacts are invented here. */
function fallbackSettings(): SiteSettings {
  const mode: SiteSettings['mode'] = process.env.SITE_MODE === 'public' ? 'public' : 'demo';
  return {
    mode,
    indexable: false,
    siteUrl: (process.env.SITE_URL ?? 'http://localhost:8080').replace(/\/$/, ''),
    brand: 'GAUS',
    city: 'Бишкек',
    tagline: '',
    linePriceFromSom: null,
    address: { text: '', confirmed: false, note: null },
    managers: [],
    whatsapp: null,
    hours: null,
    geo: null,
    instagram: null,
    twoGis: null,
    homeFaq: [],
  };
}

// ---------------------------------------------------------------- public functions

export async function getSettings(): Promise<SiteSettings> {
  if (MODE === 'fixtures') return (await fx()).settings;
  try {
    return (await get<SiteSettings>('/api/v1/settings'))!;
  } catch (e) {
    if (e instanceof ApiUnavailableError) return fallbackSettings();
    throw e;
  }
}

export async function getCatalog(): Promise<CatalogResponse> {
  const catalog = MODE === 'fixtures' ? (await fx()).catalog : (await get<CatalogResponse>('/api/v1/catalog'))!;
  return { ...catalog, products: catalog.products.map(withPublicProductPhotos), categories: catalog.categories.map(withPublicCover) };
}

/** Published or archived product by slug; null when missing or draft (unless a valid preview token is passed). */
export async function getProduct(slug: string, preview?: string | null): Promise<Product | null> {
  const q = preview ? `?preview=${encodeURIComponent(preview)}` : '';
  const item = MODE === 'fixtures'
    ? (await fx()).products.get(slug) ?? null
    : await get<Product>(`/api/v1/products/${encodeURIComponent(slug)}${q}`, { notFound: 'null', cache: !preview });
  if (!item || preview) return item;
  return {
    ...withPublicProductPhotos(item),
    gallery: {
      exterior: item.gallery.exterior.filter(isRealPhoto),
      interior: item.gallery.interior.filter(isRealPhoto),
      detail: item.gallery.detail.filter(isRealPhoto),
    },
    finishes: item.finishes.map((finish) => ({ ...finish, media: photo(finish.media) })),
    hardware: item.hardware.map((hardware) => ({ ...hardware, media: photo(hardware.media) })),
    projects: item.projects.map(withPublicCover),
    alternatives: item.alternatives.map((a) => ({ ...a, product: withPublicProductPhotos(a.product) })),
  };
}

/** Cards for favourites / compare / shared lists. Unknown slugs are skipped; archived ones are returned with status "archived". */
export async function getProductsBySlugs(slugs: string[]): Promise<ProductCard[]> {
  const clean = [...new Set(slugs.filter((s) => /^[a-z0-9-]{1,80}$/.test(s)))].slice(0, 24);
  if (!clean.length) return [];
  if (MODE === 'fixtures') {
    const f = await fx();
    return clean.map((s) => f.products.get(s)).filter((p): p is Product => !!p).map(toCard).map(withPublicProductPhotos);
  }
  return ((await get<ProductCard[]>(`/api/v1/products?slugs=${clean.join(',')}`)) ?? []).map(withPublicProductPhotos);
}

export async function getCategory(slug: string): Promise<Category | null> {
  const c = await getCatalog();
  return c.categories.find((x) => x.slug === slug) ?? null;
}

export async function getServices(): Promise<Service[]> {
  const items = MODE === 'fixtures' ? (await fx()).services : (await get<Service[]>('/api/v1/services')) ?? [];
  return items.map(withPublicCover);
}

export async function getService(slug: string, preview?: string | null): Promise<Service | null> {
  const q = preview ? `?preview=${encodeURIComponent(preview)}` : '';
  const item = MODE === 'fixtures'
    ? (await fx()).services.find((s) => s.slug === slug) ?? null
    : await get<Service>(`/api/v1/services/${encodeURIComponent(slug)}${q}`, { notFound: 'null', cache: !preview });
  return item && !preview ? withPublicCover(item) : item;
}

export async function getProjects(): Promise<ProjectCard[]> {
  const items = MODE === 'fixtures' ? (await fx()).projects.map(toProjectCard) : (await get<ProjectCard[]>('/api/v1/projects')) ?? [];
  return items.map(withPublicCover);
}

export async function getProject(slug: string, preview?: string | null): Promise<Project | null> {
  const q = preview ? `?preview=${encodeURIComponent(preview)}` : '';
  const item = MODE === 'fixtures'
    ? (await fx()).projects.find((p) => p.slug === slug) ?? null
    : await get<Project>(`/api/v1/projects/${encodeURIComponent(slug)}${q}`, { notFound: 'null', cache: !preview });
  if (!item || preview) return item;
  return {
    ...withPublicCover(item),
    before: item.before.filter(isRealPhoto),
    after: item.after.filter(isRealPhoto),
    product: item.product && withPublicProductPhotos(item.product),
  };
}

export async function getArticles(): Promise<ArticleCard[]> {
  const items = MODE === 'fixtures' ? (await fx()).articles.map(toArticleCard) : (await get<ArticleCard[]>('/api/v1/articles')) ?? [];
  return items.map(withPublicCover);
}

export async function getArticle(slug: string, preview?: string | null): Promise<Article | null> {
  const q = preview ? `?preview=${encodeURIComponent(preview)}` : '';
  const item = MODE === 'fixtures'
    ? (await fx()).articles.find((a) => a.slug === slug) ?? null
    : await get<Article>(`/api/v1/articles/${encodeURIComponent(slug)}${q}`, { notFound: 'null', cache: !preview });
  if (!item || preview) return item;
  return {
    ...withPublicCover(item),
    body: item.body.filter((block) => block.type !== 'figure' || isRealPhoto(block.media)),
    relatedProducts: item.relatedProducts.map(withPublicProductPhotos),
  };
}

export async function getReviews(): Promise<Review[]> {
  if (MODE === 'fixtures') return (await fx()).reviews;
  return (await get<Review[]>('/api/v1/reviews')) ?? [];
}

export function toCard(p: Product): ProductCard {
  const {
    slug, sku, name, status, tagline, purposes, categorySlugs, price, cover, coverInterior, elevation,
    facets, defaultExterior, defaultInterior, sortOrder, publishedAt, isDemo,
  } = p;
  return {
    slug, sku, name, status, tagline, purposes, categorySlugs, price, cover, coverInterior, elevation,
    facets, defaultExterior, defaultInterior, sortOrder, publishedAt, isDemo,
  };
}

function toProjectCard(p: Project): ProjectCard {
  const { slug, title, objectType, area, cover, productSlug, productName, year, isDemo } = p;
  return { slug, title, objectType, area, cover, productSlug, productName, year, isDemo };
}

function toArticleCard(a: Article): ArticleCard {
  const { slug, title, lead, cover, publishedAt, readingMinutes, isDemo } = a;
  return { slug, title, lead, cover, publishedAt, readingMinutes, isDemo };
}

// ---------------------------------------------------------------- fixtures mode (dev only)

interface Fixtures {
  settings: SiteSettings;
  catalog: CatalogResponse;
  products: Map<string, Product>;
  services: Service[];
  projects: Project[];
  articles: Article[];
  reviews: Review[];
}

let fixturesPromise: Promise<Fixtures> | null = null;
function fx(): Promise<Fixtures> {
  fixturesPromise ??= buildFixtures();
  return fixturesPromise;
}

/* eslint-disable @typescript-eslint/no-explicit-any */
async function buildFixtures(): Promise<Fixtures> {
  const { readFile } = await import('node:fs/promises');
  const { resolve } = await import('node:path');
  const root = resolve(process.env.GAUS_ROOT ?? resolve(process.cwd(), '..'));
  const base = JSON.parse(await readFile(resolve(root, 'seed/base.json'), 'utf8'));
  const demo = JSON.parse(await readFile(resolve(root, 'demo/seed.json'), 'utf8'));
  const siteMode = (process.env.SITE_MODE ?? 'demo') as 'demo' | 'public';
  const includeDemo = siteMode === 'demo';

  const mediaByKey = new Map<string, Media>();
  for (const m of demo.media as any[]) {
    mediaByKey.set(m.key, {
      id: m.key, alt: m.alt, width: 583, height: 887, color: '#B49A7A',
      src: `/dev-media/${m.file}`, variants: [], frame: m.frame ?? null, isDemo: true,
    });
  }
  const media = (k: string | null | undefined): Media | null => (k ? mediaByKey.get(k) ?? null : null);

  const categories: Category[] = (base.categories as any[]).map((c) => ({ ...c, cover: media(c.cover), isDemo: false }));
  const facets: FacetDefinition[] = base.facets;

  const rawProducts: any[] = includeDemo ? demo.products : [];
  const rawProjects: any[] = includeDemo ? demo.projects : [];

  const cards = new Map<string, ProductCard>();
  for (const p of rawProducts) {
    const def = p.variants.find((v: any) => v.isDefault) ?? p.variants[0];
    const fin = (id: string | undefined) => p.finishes.find((f: any) => f.id === id)?.name ?? null;
    cards.set(p.slug, {
      slug: p.slug, sku: p.sku, name: p.name, status: p.status, tagline: p.tagline, purposes: p.purposes,
      categorySlugs: categories.filter((c) => c.purpose && p.purposes.includes(c.purpose)).map((c) => c.slug),
      price: p.price, cover: media(p.cover), coverInterior: media(p.coverInterior), elevation: p.elevation,
      facets: p.facets, defaultExterior: fin(def?.exteriorFinishId), defaultInterior: fin(def?.interiorFinishId),
      sortOrder: p.sortOrder, publishedAt: '2026-12-01T09:00:00Z', isDemo: true,
    });
  }

  const projectCards = (slug: string): ProjectCard[] =>
    rawProjects.filter((pr) => pr.productSlug === slug).map((pr) => ({
      slug: pr.slug, title: pr.title, objectType: pr.objectType, area: pr.area, cover: media(pr.cover),
      productSlug: pr.productSlug, productName: cards.get(pr.productSlug)?.name ?? null, year: pr.year, isDemo: true,
    }));

  const products = new Map<string, Product>();
  for (const p of rawProducts) {
    const card = cards.get(p.slug)!;
    products.set(p.slug, {
      ...card, kind: p.kind, lead: p.lead, story: p.story,
      gallery: {
        exterior: p.gallery.exterior.map(media).filter(Boolean),
        interior: p.gallery.interior.map(media).filter(Boolean),
        detail: p.gallery.detail.map(media).filter(Boolean),
      },
      finishes: p.finishes.map((f: any) => ({ ...f, media: media(f.media) })),
      variants: p.variants,
      hardware: p.hardware.map((h: any) => ({ ...h, media: media(h.media) })),
      specs: p.specs, sizes: p.sizes, priceIncludes: p.priceIncludes, priceExtras: p.priceExtras,
      priceFactors: p.priceFactors, orderTerms: p.orderTerms, warranty: p.warranty, faq: p.faq,
      projects: projectCards(p.slug),
      alternatives: p.alternatives
        .map((a: any) => ({ product: cards.get(a.slug), difference: a.difference }))
        .filter((a: any) => a.product && a.product.status === 'published'),
      seo: p.seo, updatedAt: '2026-12-15T09:00:00Z',
    });
  }

  const services: Service[] = [
    ...(base.services as any[]).map((s) => ({ ...s, cover: media(s.cover), isDemo: false })),
    ...(includeDemo ? (demo.services as any[]).map((s) => ({ ...s, cover: media(s.cover), isDemo: true })) : []),
  ];

  const projects: Project[] = rawProjects.map((pr) => ({
    slug: pr.slug, title: pr.title, objectType: pr.objectType, area: pr.area, cover: media(pr.cover),
    productSlug: pr.productSlug, productName: cards.get(pr.productSlug)?.name ?? null, year: pr.year, isDemo: true,
    task: pr.task, solution: pr.solution, finishes: pr.finishes,
    before: pr.before.map(media).filter(Boolean), after: pr.after.map(media).filter(Boolean),
    product: cards.get(pr.productSlug) ?? null, seo: pr.seo,
  }));

  const articles: Article[] = (includeDemo ? demo.articles : []).map((a: any) => ({
    ...a, cover: media(a.cover), isDemo: true,
    body: a.body.map((b: any) => (b.type === 'figure' ? { ...b, media: media(b.media) } : b)),
    relatedProducts: a.relatedProducts.map((s: string) => cards.get(s)).filter(Boolean),
  }));

  const reviews: Review[] = (includeDemo ? demo.reviews : []).map((r: any) => ({ ...r, isDemo: true }));

  const settings: SiteSettings = {
    ...base.settings,
    mode: siteMode,
    indexable: siteMode === 'public' && process.env.SITE_INDEXABLE === 'true',
    siteUrl: (process.env.SITE_URL ?? 'http://localhost:8080').replace(/\/$/, ''),
  };

  return {
    settings,
    catalog: {
      products: [...cards.values()].filter((c) => c.status === 'published').sort((a, b) => a.sortOrder - b.sortOrder),
      categories, facets, linePriceFromSom: base.settings.linePriceFromSom,
    },
    products, services, projects, articles, reviews,
  };
}
