/**
 * Local favourites & compare lists (no account, no personal data). Owner: lead.
 * localStorage keys: gaus:favorites (≤24 slugs), gaus:compare (≤3 slugs).
 * Fires window events gaus:favorites-change / gaus:compare-change with detail = slugs.
 */
type ListName = 'favorites' | 'compare';
const LIMIT: Record<ListName, number> = { favorites: 24, compare: 3 };
const SLUG = /^[a-z0-9-]{1,80}$/;

function key(name: ListName) { return `gaus:${name}`; }

export function read(name: ListName): string[] {
  try {
    const raw = JSON.parse(localStorage.getItem(key(name)) ?? '[]');
    return Array.isArray(raw) ? raw.filter((s): s is string => typeof s === 'string' && SLUG.test(s)).slice(0, LIMIT[name]) : [];
  } catch {
    return [];
  }
}

function write(name: ListName, list: string[]): void {
  try { localStorage.setItem(key(name), JSON.stringify(list)); } catch { /* private mode: keep in memory only */ }
  window.dispatchEvent(new CustomEvent(`gaus:${name}-change`, { detail: list }));
}

export function has(name: ListName, slug: string): boolean { return read(name).includes(slug); }

/** Returns the new state: true = now in the list. For compare, false + full=true when the 3-slot limit is hit. */
export function toggle(name: ListName, slug: string): { on: boolean; full: boolean } {
  const list = read(name);
  if (list.includes(slug)) { write(name, list.filter((s) => s !== slug)); return { on: false, full: false }; }
  if (list.length >= LIMIT[name]) return { on: false, full: true };
  write(name, [...list, slug]);
  return { on: true, full: false };
}

export function remove(name: ListName, slug: string): void { write(name, read(name).filter((s) => s !== slug)); }
export function replaceAll(name: ListName, slugs: string[]): void { write(name, slugs.filter((s) => SLUG.test(s)).slice(0, LIMIT[name])); }

/** Keeps every [data-count-of="favorites|compare"] element in sync (header badges). */
export function initCountBadges(): void {
  const update = () => {
    document.querySelectorAll<HTMLElement>('[data-count-of]').forEach((el) => {
      const n = read(el.dataset.countOf as ListName).length;
      el.textContent = n ? String(n) : '';
      el.hidden = n === 0;
    });
  };
  update();
  window.addEventListener('gaus:favorites-change', update);
  window.addEventListener('gaus:compare-change', update);
  window.addEventListener('storage', update);
  window.addEventListener('pageshow', update);
}
