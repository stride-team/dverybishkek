/**
 * Catalog filtering, counting, sorting, paging and query building. Pure functions, no DOM.
 * Used on the server (pages) and in the browser (instant "Показать N моделей").
 * Owner: gaus-catalog.
 */
import type { FacetDefinition, FacetKey, ProductCard } from './types';
import { routes } from './routes.ts';

export const PAGE_SIZE = 9;
export const FACET_KEYS: FacetKey[] = ['purpose', 'color', 'material', 'construction', 'opening'];

export type PriceBand = 'do-25000' | '25000-35000' | 'ot-35000' | 'po-zaprosu';
export type SortKey = 'popular' | 'price-asc' | 'price-desc' | 'new';

export const PRICE_BANDS: { slug: PriceBand; label: string }[] = [
  { slug: 'do-25000', label: 'До 25 000 сом' },
  { slug: '25000-35000', label: '25 000 – 35 000 сом' },
  { slug: 'ot-35000', label: 'От 35 000 сом' },
  { slug: 'po-zaprosu', label: 'Цена по запросу' },
];
const BAND_SLUGS = PRICE_BANDS.map((b) => b.slug) as string[];

export const SORTS: { slug: SortKey; label: string }[] = [
  { slug: 'popular', label: 'Сначала популярные' },
  { slug: 'price-asc', label: 'Сначала дешевле' },
  { slug: 'price-desc', label: 'Сначала дороже' },
  { slug: 'new', label: 'Сначала новые' },
];

export interface CatalogState {
  purpose: string[];
  color: string[];
  material: string[];
  construction: string[];
  opening: string[];
  price: PriceBand | null;
  sort: SortKey;
  page: number;
}

/** What the filters need from a product (ProductCard satisfies it). */
export type Filterable = Pick<ProductCard, 'slug' | 'facets' | 'price' | 'sortOrder' | 'publishedAt'>;

type ParamsLike = URLSearchParams | Record<string, string | string[] | undefined | null>;

/** First value of a key. */
function getParam(params: ParamsLike, key: string): string {
  if (params instanceof URLSearchParams) return params.get(key) ?? '';
  const v = params[key];
  return Array.isArray(v) ? (v[0] ?? '') : (v ?? '');
}

/** All values of a key joined by commas: accepts `color=a,b` (our URLs) and `color=a&color=b` (a plain GET form). */
function getList(params: ParamsLike, key: string): string {
  if (params instanceof URLSearchParams) return params.getAll(key).join(',');
  const v = params[key];
  return Array.isArray(v) ? v.join(',') : (v ?? '');
}

export function emptyState(): CatalogState {
  return { purpose: [], color: [], material: [], construction: [], opening: [], price: null, sort: 'popular', page: 1 };
}

/** Reads the query. Unknown facet values, unknown keys and garbage are dropped silently. */
export function parseQuery(params: ParamsLike, facets: FacetDefinition[]): CatalogState {
  const state = emptyState();
  for (const key of FACET_KEYS) {
    const def = facets.find((f) => f.key === key);
    if (!def) continue;
    const allowed = new Set(def.values.map((v) => v.slug));
    const seen = new Set<string>();
    for (const raw of getList(params, key).split(',')) {
      const v = raw.trim();
      if (v && allowed.has(v) && !seen.has(v)) seen.add(v);
    }
    state[key] = def.values.map((v) => v.slug).filter((s) => seen.has(s));
  }
  const price = getParam(params, 'price');
  state.price = BAND_SLUGS.includes(price) ? (price as PriceBand) : null;
  const sort = getParam(params, 'sort');
  state.sort = SORTS.some((s) => s.slug === sort) ? (sort as SortKey) : 'popular';
  const page = Number.parseInt(getParam(params, 'page'), 10);
  state.page = Number.isFinite(page) && page >= 1 ? Math.min(page, 999) : 1;
  return state;
}

export function priceBand(price: ProductCard['price']): PriceBand {
  if (!price) return 'po-zaprosu';
  const a = price.amountSom;
  if (a <= 25000) return 'do-25000';
  if (a < 35000) return '25000-35000';
  return 'ot-35000';
}

function matchesFacet(p: Filterable, key: FacetKey, selected: string[]): boolean {
  if (!selected.length) return true;
  const have = p.facets[key] ?? [];
  return selected.some((s) => have.includes(s));
}

/** Filters except one dimension (used for classic facet counters). */
function matchesAll(p: Filterable, s: CatalogState, skip?: FacetKey | 'price'): boolean {
  for (const key of FACET_KEYS) {
    if (key !== skip && !matchesFacet(p, key, s[key])) return false;
  }
  if (skip !== 'price' && s.price && priceBand(p.price) !== s.price) return false;
  return true;
}

/** OR inside one facet, AND between facets. */
export function filterProducts<T extends Filterable>(products: T[], s: CatalogState): T[] {
  return products.filter((p) => matchesAll(p, s));
}

export type FacetCounts = Record<FacetKey | 'price', Record<string, number>>;

/** Classic facet counters: each value counts models that match every OTHER active filter. */
export function facetCounts(products: Filterable[], s: CatalogState, facets: FacetDefinition[]): FacetCounts {
  const out = { purpose: {}, color: {}, material: {}, construction: {}, opening: {}, price: {} } as FacetCounts;
  for (const def of facets) {
    const counts: Record<string, number> = {};
    for (const v of def.values) counts[v.slug] = 0;
    for (const p of products) {
      if (!matchesAll(p, s, def.key)) continue;
      for (const slug of p.facets[def.key] ?? []) if (slug in counts) counts[slug] = (counts[slug] ?? 0) + 1;
    }
    out[def.key] = counts;
  }
  const bands: Record<string, number> = {};
  for (const b of PRICE_BANDS) bands[b.slug] = 0;
  for (const p of products) if (matchesAll(p, s, 'price')) bands[priceBand(p.price)] = (bands[priceBand(p.price)] ?? 0) + 1;
  out.price = bands;
  return out;
}

export interface VisibleFacet {
  key: FacetKey | 'price';
  label: string;
  values: { slug: string; label: string; swatch?: string | null }[];
}

/** A facet is shown only when the data holds at least two of its values. Values that no model has are dropped. */
export function visibleFacets(products: Filterable[], facets: FacetDefinition[]): VisibleFacet[] {
  const out: VisibleFacet[] = [];
  for (const def of facets) {
    const present = new Set<string>();
    for (const p of products) for (const v of p.facets[def.key] ?? []) present.add(v);
    const values = def.values.filter((v) => present.has(v.slug));
    if (values.length >= 2) out.push({ key: def.key, label: def.label, values });
  }
  const bands = new Set(products.map((p) => priceBand(p.price)));
  const bandValues = PRICE_BANDS.filter((b) => bands.has(b.slug));
  if (bandValues.length >= 2) out.push({ key: 'price', label: 'Цена', values: bandValues });
  return out;
}

/** Models without a price always form a separate group at the end for price sorts. */
export function sortProducts<T extends Filterable>(products: T[], sort: SortKey): T[] {
  const byOrder = (a: T, b: T) => a.sortOrder - b.sortOrder || a.slug.localeCompare(b.slug);
  const list = [...products];
  if (sort === 'popular') return list.sort(byOrder);
  if (sort === 'new') {
    return list.sort((a, b) => (b.publishedAt ?? '').localeCompare(a.publishedAt ?? '') || byOrder(a, b));
  }
  const priced = list.filter((p) => p.price).sort((a, b) => {
    const d = a.price!.amountSom - b.price!.amountSom;
    return (sort === 'price-asc' ? d : -d) || byOrder(a, b);
  });
  const unpriced = list.filter((p) => !p.price).sort(byOrder);
  return [...priced, ...unpriced];
}

export interface Paged<T> {
  items: T[];
  page: number;
  pages: number;
  total: number;
}

export function paginate<T>(items: T[], page: number, size = PAGE_SIZE): Paged<T> {
  const total = items.length;
  const pages = Math.max(1, Math.ceil(total / size));
  const p = Math.min(Math.max(1, Math.floor(page) || 1), pages);
  return { items: items.slice((p - 1) * size, p * size), page: p, pages, total };
}

/** Splits one page of a price-sorted list into «с ценой» and «по запросу» groups (title only for the second). */
export function priceGroups<T extends Filterable>(items: T[], sort: SortKey): { title: string | null; items: T[] }[] {
  if (sort !== 'price-asc' && sort !== 'price-desc') return [{ title: null, items }];
  const priced = items.filter((p) => p.price);
  const unpriced = items.filter((p) => !p.price);
  const groups: { title: string | null; items: T[] }[] = [];
  if (priced.length) groups.push({ title: null, items: priced });
  if (unpriced.length) groups.push({ title: 'Цена по запросу', items: unpriced });
  return groups;
}

export const QUERY_ORDER = ['purpose', 'color', 'material', 'construction', 'opening', 'price', 'sort', 'page'] as const;

/** Stable query string without the leading "?". Defaults (sort=popular, page=1) are omitted. */
export function buildQuery(s: CatalogState): string {
  const parts: string[] = [];
  for (const key of QUERY_ORDER) {
    let value = '';
    if (key === 'price') value = s.price ?? '';
    else if (key === 'sort') value = s.sort === 'popular' ? '' : s.sort;
    else if (key === 'page') value = s.page > 1 ? String(s.page) : '';
    else value = [...s[key]].sort().join(',');
    if (value) parts.push(`${key}=${encodeURIComponent(value).replace(/%2C/g, ',')}`);
  }
  return parts.join('&');
}

export function catalogHref(s: CatalogState, base: string = routes.projects): string {
  const q = buildQuery(s);
  return q ? `${base}?${q}` : base;
}

/** True when any filter or non-default sort is set. */
export function hasRefinement(s: CatalogState): boolean {
  return FACET_KEYS.some((k) => s[k].length > 0) || s.price !== null || s.sort !== 'popular';
}

export function activeFilterCount(s: CatalogState): number {
  return FACET_KEYS.reduce((n, k) => n + s[k].length, 0) + (s.price ? 1 : 0);
}

/** State with one filter value removed (chips, «Снять фильтр X»). */
export function withoutValue(s: CatalogState, key: FacetKey | 'price', slug: string): CatalogState {
  const next: CatalogState = { ...s, page: 1 };
  if (key === 'price') next.price = null;
  else next[key] = s[key].filter((v) => v !== slug);
  return next;
}

export function resetFilters(s: CatalogState): CatalogState {
  return { ...emptyState(), sort: s.sort };
}
