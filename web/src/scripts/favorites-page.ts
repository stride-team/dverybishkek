/** /izbrannoe/: restore from storage when opened without ?ids=, live removal, compare shortcut, share link. */
import { read } from './store';
import { copyText, toast } from './catalog';

export function initFavoritesPage(): void {
  const q = new URLSearchParams(location.search);
  const stored = read('favorites');
  if (!q.get('ids') && stored.length) { location.replace(`/izbrannoe/?ids=${stored.join(',')}`); return; }

  const page = document.querySelector<HTMLElement>('[data-fav-page]');
  if (!page) return;
  const grid = page.querySelector<HTMLElement>('[data-grid]')!;
  const empty = page.querySelector<HTMLElement>('[data-empty]')!;
  const tools = page.querySelector<HTMLElement>('[data-tools]')!;
  const hint = page.querySelector<HTMLElement>('[data-hint]')!;
  const go = page.querySelector<HTMLAnchorElement>('[data-compare-go]')!;
  const label = page.querySelector<HTMLElement>('[data-compare-label]')!;
  const shown = () => [...grid.querySelectorAll<HTMLElement>('li[data-slug]')].map((li) => li.dataset.slug!);
  const shared = JSON.stringify([...read('favorites')].sort()) !== JSON.stringify(shown().sort()); // someone else's list: do not edit it

  function syncCompare(): void {
    const n = read('compare').length;
    label.textContent = n ? `Сравнить выбранные (${n})` : 'Сравнить выбранные';
    const ok = n >= 2;
    go.setAttribute('aria-disabled', String(!ok));
    go.tabIndex = ok ? 0 : -1;
    go.href = ok ? `/sravnenie/?ids=${read('compare').join(',')}` : '/sravnenie/';
  }
  go.addEventListener('click', (e) => { if (go.getAttribute('aria-disabled') === 'true') { e.preventDefault(); toast('Отметьте «Сравнить» минимум у двух моделей'); } });
  syncCompare();
  ['gaus:compare-change', 'storage', 'pageshow'].forEach((ev) => addEventListener(ev, syncCompare));

  // un-bookmarking removes the card from the list at once (only for the visitor's own list)
  addEventListener('gaus:favorites-change', () => {
    if (shared) return;
    const keep = new Set(read('favorites'));
    grid.querySelectorAll<HTMLElement>('li[data-slug]').forEach((li) => { if (!keep.has(li.dataset.slug!)) li.remove(); });
    const left = shown();
    history.replaceState(null, '', left.length ? `/izbrannoe/?ids=${left.join(',')}` : '/izbrannoe/');
    if (!left.length) { grid.hidden = true; tools.hidden = true; hint.hidden = true; empty.hidden = false; }
  });

  page.querySelector('[data-share-favs]')?.addEventListener('click', async () => {
    const ok = await copyText(`${location.origin}/izbrannoe/?ids=${shown().join(',')}`);
    toast(ok ? 'Ссылка на подборку скопирована' : 'Не удалось скопировать — возьмите адрес из строки браузера');
  });
}
