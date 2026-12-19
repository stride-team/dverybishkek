/** /sravnenie/: restore the list from storage when opened without ?ids=, «Только отличия», remove, copy link. */
import { read, remove } from './store';
import { copyText, toast } from './catalog';

export function initComparePage(): void {
  const q = new URLSearchParams(location.search);
  const stored = read('compare');
  if (!q.get('ids') && stored.length) { location.replace(`/sravnenie/?ids=${stored.join(',')}`); return; }

  const table = document.querySelector<HTMLElement>('[data-table]');
  const wrap = document.querySelector<HTMLElement>('[data-onlydiff-wrap]');
  const box = document.querySelector<HTMLInputElement>('[data-onlydiff]');
  if (wrap) wrap.hidden = false;
  box?.addEventListener('change', () => table?.toggleAttribute('data-diff', box.checked));

  document.querySelectorAll<HTMLAnchorElement>('[data-remove]').forEach((a) => {
    a.addEventListener('click', () => remove('compare', a.dataset.remove!));
  });
  document.querySelector<HTMLElement>('[data-copy-compare]')?.addEventListener('click', async (e) => {
    const ids = (e.currentTarget as HTMLElement).dataset.ids;
    const ok = await copyText(`${location.origin}/sravnenie/?ids=${ids}`);
    toast(ok ? 'Ссылка на сравнение скопирована' : 'Не удалось скопировать — возьмите адрес из строки браузера');
  });
}
