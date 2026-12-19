/**
 * Product page: finish configurator (only compatible ext × int pairs), live price, calc links,
 * share link, and the compact sticky "Запросить расчёт" bar on phones. Owner: gaus-catalog.
 */
import { priceLabel } from '../lib/format';
import { calcHref } from '../lib/routes';
import { copyText, toast } from './catalog';

interface Media { src: string; alt: string; width: number; height: number; color: string | null; variants: { width: number; format: string; url: string }[] }
interface Finish { id: string; side: 'exterior' | 'interior'; name: string; swatch: string; description: string | null; media: Media | null }
interface V { id: string; e: string; i: string; price: { kind: 'exact' | 'from'; amountSom: number } | null; d: boolean }
interface Data { slug: string; price: V['price']; finishes: Finish[]; variants: V[] }

function buildPicture(m: Media, like: HTMLImageElement | null): HTMLPictureElement {
  const pic = document.createElement('picture');
  const sizes = like?.sizes ?? '(min-width: 1024px) 44vw, 100vw';
  for (const fmt of ['avif', 'webp']) {
    const set = m.variants.filter((v) => v.format === fmt).sort((a, b) => a.width - b.width).map((v) => `${v.url} ${v.width}w`).join(', ');
    if (!set) continue;
    const s = document.createElement('source');
    s.type = `image/${fmt}`; s.srcset = set; s.sizes = sizes;
    pic.append(s);
  }
  const img = document.createElement('img');
  img.src = m.src; img.alt = m.alt; img.width = m.width; img.height = m.height; img.sizes = sizes;
  img.decoding = 'async';
  img.style.cssText = `${m.color ? `background-color:${m.color};` : ''}object-fit:cover;object-position:${like?.style.objectPosition || 'center'}`;
  const vt = like?.style.getPropertyValue('view-transition-name');
  if (vt) img.style.setProperty('view-transition-name', vt);
  pic.append(img);
  return pic;
}

export function initConfigurator(): void {
  initSticky();
  const dataEl = document.getElementById('product-data');
  const form = document.querySelector<HTMLFormElement>('[data-configurator]');
  const root = document.querySelector<HTMLElement>('[data-door-gallery]');
  if (!dataEl || !root) return;
  const data = JSON.parse(dataEl.textContent || '{}') as Data;
  const fin = (id: string) => data.finishes.find((f) => f.id === id) ?? null;
  const base = new Map<string, string>();
  root.querySelectorAll<HTMLElement>('[data-dg-frame]').forEach((f) => { const p = f.querySelector('picture'); if (p) base.set(f.dataset.dgFrame!, p.outerHTML); });

  const live = form?.querySelector<HTMLElement>('[data-cfg-live]');
  const selected = (name: string) => form?.querySelector<HTMLInputElement>(`input[name=${name}]:checked`)?.value ?? '';

  function paintSide(key: 'exterior' | 'interior', f: Finish | null): void {
    if (!f) return;
    const sw = root!.querySelector<HTMLElement>(`[data-cap-sw=${key}]`);
    if (sw) sw.style.background = f.swatch;
    const n = root!.querySelector(`[data-cap-name=${key}]`); if (n) n.textContent = f.name;
    const t = root!.querySelector(`[data-cap-text=${key}]`); if (t) t.textContent = f.description ?? '';
    const frame = root!.querySelector<HTMLElement>(`[data-dg-frame=${key}]`);
    const cur = frame?.querySelector('picture');
    if (!frame || !cur) return;
    const like = cur.querySelector('img');
    if (f.media) cur.replaceWith(buildPicture(f.media, like));
    else if (base.get(key) && !like?.dataset.base) {
      const tpl = document.createElement('template'); tpl.innerHTML = base.get(key)!;
      cur.replaceWith(tpl.content.firstElementChild!);
    }
  }

  function apply(changed: 'ext' | 'int' | null): void {
    if (!form) return;
    let ext = selected('ext'), int = selected('int');
    const pairs = data.variants;
    const ok = (e: string, i: string) => pairs.some((v) => v.e === e && v.i === i);
    let switched = '';
    if (!ok(ext, int)) {
      const next = pairs.find((v) => v.e === ext && v.d) ?? pairs.find((v) => v.e === ext);
      if (next) { int = next.i; switched = fin(int)?.name ?? ''; }
    }
    form.querySelectorAll<HTMLInputElement>('input[name=int]').forEach((i) => {
      const allowed = ok(ext, i.value);
      i.disabled = !allowed;
      i.checked = i.value === int;
      i.closest('label')?.classList.toggle('is-off', !allowed);
    });
    form.querySelectorAll<HTMLInputElement>('input[name=ext]').forEach((i) => { i.checked = i.value === ext; });
    const why = form.querySelector<HTMLElement>('[data-why]');
    if (why) why.hidden = ![...form.querySelectorAll<HTMLInputElement>('input[name=int]')].some((i) => i.disabled);

    const v = pairs.find((x) => x.e === ext && x.i === int) ?? null;
    const price = v ? (v.price ?? (v.d ? data.price : null)) : null;
    document.querySelectorAll<HTMLElement>('[data-price-live]').forEach((el) => { el.textContent = priceLabel(price); el.classList.toggle('price--ask', !price); });
    document.querySelectorAll<HTMLAnchorElement>('[data-calc-link]').forEach((a) => { a.href = calcHref({ model: data.slug, ext, int }); });

    paintSide('exterior', fin(ext));
    paintSide('interior', fin(int));
    const note = document.querySelector<HTMLElement>('[data-photo-note]');
    if (note) note.hidden = !!(fin(ext)?.media && fin(int)?.media);

    const url = new URL(location.href);
    url.searchParams.set('ext', ext); url.searchParams.set('int', int);
    history.replaceState(history.state, '', url);
    if (live && changed) live.textContent = switched ? `Изнутри выбрано: ${switched}, прежнее сочетание недоступно` : '';
  }

  document.querySelector<HTMLElement>('[data-door-gallery]')?.addEventListener('door:change', (e) => {
    const key = (e as CustomEvent<{ key: string }>).detail.key;
    const url = new URL(location.href);
    if (key && key !== 'exterior') url.searchParams.set('view', key); else url.searchParams.delete('view');
    history.replaceState(history.state, '', url);
  });
  form?.addEventListener('change', (e) => apply((e.target as HTMLInputElement).name === 'ext' ? 'ext' : 'int'));
  form?.addEventListener('submit', (e) => e.preventDefault());
  document.querySelector('[data-share]')?.addEventListener('click', async () => {
    const ok = await copyText(location.origin + location.pathname + `?ext=${selected('ext')}&int=${selected('int')}`);
    toast(ok ? 'Ссылка на выбранную отделку скопирована' : 'Не удалось скопировать — возьмите адрес из строки браузера');
  });
  // keep calc links and price in sync with the URL-selected finishes after bfcache restores
  if (form) apply(null);
}

function initSticky(): void {
  const bar = document.querySelector<HTMLElement>('[data-sticky]');
  const cta = document.querySelector<HTMLElement>('[data-main-cta]');
  if (!bar || !cta || !('IntersectionObserver' in window)) return;
  const link = bar.querySelector<HTMLElement>('a');
  new IntersectionObserver(([en]) => {
    const on = !!en && !en.isIntersecting && en.boundingClientRect.top < 0;
    bar.classList.toggle('is-on', on);
    bar.setAttribute('aria-hidden', String(!on));
    bar.toggleAttribute('inert', !on);
    if (link) link.tabIndex = on ? 0 : -1;
  }).observe(cta);
}
