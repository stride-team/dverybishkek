/**
 * Catalog page behaviour (filters without reload, bottom sheet, copy link, scroll memory)
 * and the small toast shared by FavoriteButton / CompareToggle. Owner: gaus-catalog.
 */
import {
  buildQuery, catalogHref, facetCounts, filterProducts, parseQuery, type CatalogState,
} from '../lib/catalog';
import type { FacetDefinition } from '../lib/types';
import { plural } from '../lib/format';

// ---------------------------------------------------------------- toast

let toastTimer = 0;
export function toast(text: string): void {
  let el = document.querySelector<HTMLElement>('[data-toast]');
  if (!el) {
    el = document.createElement('div');
    el.setAttribute('data-toast', '');
    el.setAttribute('role', 'status');
    el.setAttribute('aria-live', 'polite');
    el.style.cssText =
      'position:fixed;left:50%;transform:translateX(-50%);bottom:calc(24px + env(safe-area-inset-bottom));z-index:var(--z-toast);' +
      'max-width:min(92vw,440px);padding:12px 20px;border-radius:var(--r-1);background:var(--graphite);color:var(--on-dark);' +
      'font-size:var(--t-small);line-height:1.4';
    document.body.append(el);
  }
  el.textContent = text;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => { if (el) el.hidden = true; }, 4200);
}

export async function copyText(text: string): Promise<boolean> {
  try { await navigator.clipboard.writeText(text); return true; } catch { /* fall through */ }
  try {
    const t = document.createElement('textarea');
    t.value = text; t.setAttribute('readonly', ''); t.style.cssText = 'position:fixed;opacity:0';
    document.body.append(t); t.select();
    const ok = document.execCommand('copy');
    t.remove();
    return ok;
  } catch { return false; }
}

// ---------------------------------------------------------------- catalog page

const POS_KEY = 'gaus:catalog-pos';
const word = (n: number) => plural(n, ['модель', 'модели', 'моделей']);

interface ClientData { facets: FacetDefinition[]; products: Parameters<typeof filterProducts>[0] }

export function initCatalogPage(): void {
  const results = document.querySelector<HTMLElement>('[data-catalog-results]');
  const dataEl = document.getElementById('catalog-data');
  if (!results || !dataEl) return;
  const data = JSON.parse(dataEl.textContent || '{}') as ClientData;
  const form = document.querySelector<HTMLFormElement>('[data-filter-form]');
  const dialog = document.querySelector<HTMLDialogElement>('[data-filters]');
  const opener = document.querySelector<HTMLButtonElement>('[data-filters-open]');
  const live = document.querySelector<HTMLElement>('[data-live]');
  const countEl = document.querySelector<HTMLElement>('[data-count]');
  const countWord = document.querySelector<HTMLElement>('[data-count-word]');
  const sort = document.querySelector<HTMLSelectElement>('[data-sort]');
  const phone = window.matchMedia('(max-width: 759px)');
  let ctl: AbortController | null = null;

  const stateFromForm = (): CatalogState => parseQuery(new URLSearchParams(new FormData(form!) as unknown as Record<string, string>), data.facets);
  const hrefOf = (s: CatalogState) => catalogHref({ ...s, page: 1 });

  /** Instant counters from the embedded JSON: no request. */
  function recount(): void {
    if (!form) return;
    const s = stateFromForm();
    const n = filterProducts(data.products, s).length;
    const counts = facetCounts(data.products, s, data.facets);
    form.querySelectorAll<HTMLElement>('[data-count-for]').forEach((el) => {
      const [k, v] = el.dataset.countFor!.split(':') as [keyof typeof counts, string];
      const c = counts[k]?.[v] ?? 0;
      el.textContent = String(c);
      const input = el.closest('label')?.querySelector<HTMLInputElement>('input');
      if (input) {
        input.disabled = c === 0 && !input.checked;
        el.closest('label')?.classList.toggle('is-empty', input.disabled);
      }
    });
    const apply = form.querySelector<HTMLButtonElement>('[data-apply]');
    const label = form.querySelector('[data-apply-label]');
    if (apply && label) {
      apply.disabled = n === 0;
      label.textContent = n ? `Показать ${n} ${word(n)}` : 'Нет подходящих моделей';
      if (live && phone.matches) live.textContent = n ? `Найдено: ${n} ${word(n)}` : 'Моделей по этим фильтрам нет';
    }
  }

  function syncForm(s: CatalogState): void {
    if (!form) return;
    form.querySelectorAll<HTMLInputElement>('input[type=checkbox], input[type=radio]').forEach((i) => {
      if (i.name === 'price') i.checked = (i.value || null) === s.price;
      else i.checked = ((s as unknown as Record<string, string[]>)[i.name] ?? []).includes(i.value);
    });
    if (sort) sort.value = s.sort;
    recount();
  }

  async function load(url: string, mode: 'push' | 'replace' | 'none'): Promise<void> {
    ctl?.abort();
    ctl = new AbortController();
    results!.setAttribute('aria-busy', 'true');
    try {
      const res = await fetch(url, { signal: ctl.signal, headers: { accept: 'text/html' } });
      if (!res.ok) throw new Error(String(res.status));
      const doc = new DOMParser().parseFromString(await res.text(), 'text/html');
      const next = doc.querySelector<HTMLElement>('[data-catalog-results]');
      if (!next) throw new Error('no results');
      results!.replaceChildren(...next.childNodes);
      results!.dataset.total = next.dataset.total ?? '';
      const total = Number(next.dataset.total ?? 0);
      if (countEl) countEl.textContent = String(total);
      if (countWord) countWord.textContent = word(total);
      if (live) live.textContent = total ? `Найдено: ${total} ${word(total)}` : 'Моделей по этим фильтрам нет';
      if (mode === 'push') { history.replaceState({ y: scrollY }, ''); history.pushState({ y: 0 }, '', url); }
      else if (mode === 'replace') history.replaceState({ y: scrollY }, '', url);
      const badge = document.querySelector('[data-active-count]');
      const nb = doc.querySelector('[data-active-count]');
      if (badge && nb) badge.textContent = nb.textContent;
      else if (badge && !nb) badge.remove();
      else if (!badge && nb && opener) opener.append(nb.cloneNode(true));
      syncForm(parseQuery(new URL(url, location.href).searchParams, data.facets));
    } catch (e) {
      if ((e as Error).name === 'AbortError') return;
      location.href = url; // plain navigation as the fallback
    } finally {
      results!.removeAttribute('aria-busy');
    }
  }

  // ---- open / close the panel
  function setOpen(open: boolean): void {
    if (!dialog || !opener) return;
    opener.setAttribute('aria-expanded', String(open));
    if (phone.matches) {
      if (open && !dialog.open) { recount(); dialog.showModal(); }
      if (!open && dialog.open) dialog.close();
    } else {
      dialog.toggleAttribute('data-open', open);
    }
  }
  opener?.addEventListener('click', () => {
    const isOpen = phone.matches ? dialog!.open : dialog!.hasAttribute('data-open');
    setOpen(!isOpen);
  });
  dialog?.querySelector('[data-filters-close]')?.addEventListener('click', () => setOpen(false));
  dialog?.addEventListener('click', (e) => { if (e.target === dialog) setOpen(false); });
  dialog?.addEventListener('close', () => {
    opener?.setAttribute('aria-expanded', 'false');
    opener?.focus();
  });
  if (form && form.querySelector('input:checked:not([value=""])') && !phone.matches) dialog?.setAttribute('data-open', ''), opener?.setAttribute('aria-expanded', 'true');

  // ---- form: desktop applies at once, the sheet applies on «Показать»
  const onChange = () => {
    recount();
    if (!(phone.matches && dialog?.open)) void load(hrefOf(stateFromForm()), 'push');
  };
  form?.addEventListener('change', onChange);
  sort?.addEventListener('change', onChange); // the select sits outside the <form> element (form= attribute)
  form?.addEventListener('submit', (e) => {
    e.preventDefault();
    void load(hrefOf(stateFromForm()), 'push');
    if (dialog?.open) { dialog.close(); }
  });

  // ---- links inside the results (chips, reset, pagination, empty-state buttons)
  results.addEventListener('click', (e) => {
    const a = (e.target as Element).closest<HTMLAnchorElement>('a[href]');
    if (!a || e.defaultPrevented || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
    const u = new URL(a.href);
    if (u.pathname !== location.pathname || u.origin !== location.origin) return;
    e.preventDefault();
    void load(u.pathname + u.search, 'push').then(() => results.scrollIntoView({ block: 'start' }));
  });
  dialog?.querySelector('[data-reset]')?.addEventListener('click', (e) => {
    e.preventDefault();
    const s = stateFromForm();
    void load(catalogHref({ ...s, purpose: [], color: [], material: [], construction: [], opening: [], price: null, page: 1 }), 'push');
    if (dialog.open) dialog.close();
  });

  window.addEventListener('popstate', () => {
    const y = (history.state as { y?: number } | null)?.y ?? 0;
    void load(location.pathname + location.search, 'none').then(() => scrollTo(0, y));
  });

  // ---- copy link
  document.addEventListener('click', async (e) => {
    if (!(e.target as Element).closest('[data-copy-link]')) return;
    const ok = await copyText(location.origin + location.pathname + (buildQuery(parseQuery(new URLSearchParams(location.search), data.facets)) ? `?${buildQuery(parseQuery(new URLSearchParams(location.search), data.facets))}` : ''));
    toast(ok ? 'Ссылка на подборку скопирована' : 'Не удалось скопировать — возьмите адрес из строки браузера');
  });

  // ---- return to the same place after a card
  const save = () => { try { sessionStorage.setItem(POS_KEY, JSON.stringify({ href: location.pathname + location.search, y: scrollY })); } catch { /* ignore */ } };
  results.addEventListener('click', (e) => { if ((e.target as Element).closest('.pcard a')) save(); }, true);
  addEventListener('pagehide', save);
  const nav = performance.getEntriesByType('navigation')[0] as PerformanceNavigationTiming | undefined;
  if (nav?.type === 'back_forward') {
    try {
      const p = JSON.parse(sessionStorage.getItem(POS_KEY) || 'null') as { href: string; y: number } | null;
      if (p && p.href === location.pathname + location.search) requestAnimationFrame(() => scrollTo(0, p.y));
    } catch { /* ignore */ }
  }
  addEventListener('pageshow', (e) => { if ((e as PageTransitionEvent).persisted) recount(); });
  recount();
}
