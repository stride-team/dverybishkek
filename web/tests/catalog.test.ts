import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  buildQuery, facetCounts, filterProducts, hasRefinement, paginate, parseQuery, priceBand, priceGroups,
  sortProducts, visibleFacets, withoutValue, catalogHref, emptyState, PAGE_SIZE,
} from '../src/lib/catalog.ts';
import type { FacetDefinition, FacetKey } from '../src/lib/types.ts';

const facets: FacetDefinition[] = [
  { key: 'purpose', label: 'Назначение', values: [{ slug: 'kvartira', label: 'Для квартиры' }, { slug: 'dom', label: 'Для дома' }] },
  { key: 'color', label: 'Цвет', values: [{ slug: 'grafit', label: 'Графит' }, { slug: 'belyj', label: 'Белый' }, { slug: 'orekh', label: 'Орех' }] },
  { key: 'material', label: 'Отделка', values: [{ slug: 'mdf', label: 'МДФ' }] },
  { key: 'construction', label: 'Конструкция', values: [{ slug: 'ulichnaya', label: 'Уличная' }, { slug: 'kvartirnaya', label: 'Для подъезда' }] },
  { key: 'opening', label: 'Открывание', values: [{ slug: 'naruzhu', label: 'Наружу' }, { slug: 'vnutr', label: 'Внутрь' }] },
];

function p(slug: string, order: number, price: number | null, f: Partial<Record<FacetKey, string[]>>, published = '2026-12-01T00:00:00Z') {
  return {
    slug, sortOrder: order, publishedAt: published,
    price: price === null ? null : { kind: 'from' as const, amountSom: price },
    facets: { purpose: [], color: [], material: [], construction: [], opening: [], ...f },
  };
}
const products = [
  p('a', 1, null, { purpose: ['dom', 'kvartira'], color: ['grafit'], material: ['mdf'], construction: ['ulichnaya'], opening: ['naruzhu'] }, '2026-12-05T00:00:00Z'),
  p('b', 2, 19000, { purpose: ['kvartira'], color: ['belyj'], material: ['mdf'], construction: ['kvartirnaya'], opening: ['naruzhu'] }, '2026-12-03T00:00:00Z'),
  p('c', 3, 30000, { purpose: ['dom'], color: ['orekh'], material: ['mdf'], construction: ['ulichnaya'], opening: ['vnutr'] }, '2026-12-04T00:00:00Z'),
  p('d', 4, null, { purpose: ['dom'], color: ['grafit'], material: ['mdf'], construction: ['ulichnaya'], opening: ['vnutr'] }, '2026-12-02T00:00:00Z'),
  p('e', 5, 41500, { purpose: ['dom'], color: ['grafit'], material: ['mdf'], construction: ['ulichnaya'], opening: ['naruzhu'] }, '2026-12-01T00:00:00Z'),
];

test('parseQuery: берёт известные значения, отбрасывает мусор', () => {
  const s = parseQuery(new URLSearchParams('color=orekh,grafit,zzz&price=ot-35000&sort=price-asc&page=3&foo=1&opening=naruzhu,naruzhu'), facets);
  assert.deepEqual(s.color, ['grafit', 'orekh']);
  assert.deepEqual(s.opening, ['naruzhu']);
  assert.equal(s.price, 'ot-35000');
  assert.equal(s.sort, 'price-asc');
  assert.equal(s.page, 3);
});

test('parseQuery: повторяющиеся параметры обычной GET-формы тоже читаются', () => {
  const s = parseQuery(new URLSearchParams('color=orekh&color=grafit&purpose=dom'), facets);
  assert.deepEqual(s.color, ['grafit', 'orekh']);
  assert.deepEqual(s.purpose, ['dom']);
});

test('parseQuery: плохие price/sort/page → значения по умолчанию', () => {
  const s = parseQuery({ price: 'dorogo', sort: 'random', page: '-4' }, facets);
  assert.equal(s.price, null);
  assert.equal(s.sort, 'popular');
  assert.equal(s.page, 1);
  assert.equal(parseQuery({ page: 'abc' }, facets).page, 1);
});

test('filterProducts: ИЛИ внутри фасета, И между фасетами', () => {
  const s = emptyState();
  s.color = ['grafit', 'orekh'];
  assert.deepEqual(filterProducts(products, s).map((x) => x.slug), ['a', 'c', 'd', 'e']);
  s.opening = ['naruzhu'];
  assert.deepEqual(filterProducts(products, s).map((x) => x.slug), ['a', 'e']);
  s.price = 'po-zaprosu';
  assert.deepEqual(filterProducts(products, s).map((x) => x.slug), ['a']);
});

test('priceBand: границы', () => {
  assert.equal(priceBand(null), 'po-zaprosu');
  assert.equal(priceBand({ kind: 'from', amountSom: 25000 }), 'do-25000');
  assert.equal(priceBand({ kind: 'exact', amountSom: 25001 }), '25000-35000');
  assert.equal(priceBand({ kind: 'from', amountSom: 35000 }), 'ot-35000');
});

test('facetCounts: каждое значение считается с учётом остальных фильтров', () => {
  const s = emptyState();
  s.color = ['grafit'];
  const c = facetCounts(products, s, facets);
  // Цвет не ограничивает сам себя: считаются все цвета среди всех моделей.
  assert.deepEqual(c.color, { grafit: 3, belyj: 1, orekh: 1 });
  // Остальные фасеты видят только графитовые модели.
  assert.deepEqual(c.opening, { naruzhu: 2, vnutr: 1 });
  assert.deepEqual(c.purpose, { kvartira: 1, dom: 3 });
  assert.deepEqual(c.price, { 'do-25000': 0, '25000-35000': 0, 'ot-35000': 1, 'po-zaprosu': 2 });
});

test('facetCounts: цена не ограничивает сама себя', () => {
  const s = emptyState();
  s.price = 'do-25000';
  const c = facetCounts(products, s, facets);
  assert.equal(c.price['po-zaprosu'], 2);
  assert.equal(c.price['ot-35000'], 1);
  assert.equal(c.color.belyj, 1);
  assert.equal(c.color.grafit, 0);
});

test('visibleFacets: фасет с одним значением в данных скрыт', () => {
  const v = visibleFacets(products, facets);
  const keys = v.map((f) => f.key);
  assert.ok(!keys.includes('material'));
  assert.ok(keys.includes('color') && keys.includes('price'));
  const only = products.filter((x) => x.facets.opening.includes('naruzhu'));
  assert.ok(!visibleFacets(only.filter((x) => x.slug === 'a'), facets).some((f) => f.key === 'color'));
});

test('sortProducts: цены по возрастанию, без цены — отдельной группой в конце', () => {
  assert.deepEqual(sortProducts(products, 'price-asc').map((x) => x.slug), ['b', 'c', 'e', 'a', 'd']);
  assert.deepEqual(sortProducts(products, 'price-desc').map((x) => x.slug), ['e', 'c', 'b', 'a', 'd']);
});

test('sortProducts: популярные и новые', () => {
  assert.deepEqual(sortProducts(products, 'popular').map((x) => x.slug), ['a', 'b', 'c', 'd', 'e']);
  assert.deepEqual(sortProducts(products, 'new').map((x) => x.slug), ['a', 'c', 'b', 'd', 'e']);
});

test('priceGroups: подзаголовок только для моделей по запросу', () => {
  const g = priceGroups(sortProducts(products, 'price-asc'), 'price-asc');
  assert.equal(g.length, 2);
  assert.equal(g[0]!.title, null);
  assert.equal(g[1]!.title, 'Цена по запросу');
  assert.deepEqual(g[1]!.items.map((x) => x.slug), ['a', 'd']);
  assert.equal(priceGroups(products, 'popular').length, 1);
  assert.equal(priceGroups(products.filter((x) => !x.price), 'price-desc')[0]!.title, 'Цена по запросу');
});

test('paginate: по 9 на страницу, страница ограничивается диапазоном', () => {
  const items = Array.from({ length: 20 }, (_, i) => i);
  assert.equal(PAGE_SIZE, 9);
  const p1 = paginate(items, 1);
  assert.equal(p1.items.length, 9);
  assert.equal(p1.pages, 3);
  assert.deepEqual(paginate(items, 3).items, [18, 19]);
  assert.equal(paginate(items, 99).page, 3);
  assert.equal(paginate([], 1).pages, 1);
  assert.equal(paginate([], 1).items.length, 0);
});

test('buildQuery: стабильный порядок, значения через запятую, умолчания опущены', () => {
  const s = emptyState();
  s.page = 2;
  s.sort = 'price-desc';
  s.opening = ['vnutr'];
  s.color = ['orekh', 'grafit'];
  s.price = 'ot-35000';
  assert.equal(buildQuery(s), 'color=grafit,orekh&opening=vnutr&price=ot-35000&sort=price-desc&page=2');
  assert.equal(buildQuery(emptyState()), '');
  assert.equal(catalogHref(emptyState()), '/catalog/');
  assert.equal(catalogHref({ ...emptyState(), page: 2 }), '/catalog/?page=2');
});

test('parseQuery ∘ buildQuery: туда и обратно без потерь', () => {
  const q = 'purpose=dom&color=grafit,orekh&price=po-zaprosu&sort=new&page=2';
  const s = parseQuery(new URLSearchParams(q), facets);
  assert.equal(buildQuery(s), q);
});

test('hasRefinement и withoutValue', () => {
  assert.equal(hasRefinement(emptyState()), false);
  assert.equal(hasRefinement({ ...emptyState(), page: 2 }), false);
  assert.equal(hasRefinement({ ...emptyState(), sort: 'new' }), true);
  const s = { ...emptyState(), color: ['grafit', 'orekh'], price: 'ot-35000' as const, page: 3 };
  assert.deepEqual(withoutValue(s, 'color', 'grafit').color, ['orekh']);
  assert.equal(withoutValue(s, 'price', 'ot-35000').price, null);
  assert.equal(withoutValue(s, 'color', 'grafit').page, 1);
});
