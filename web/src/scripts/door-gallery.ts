/**
 * Door gallery controller. Owner: gaus-motion.
 * Contract: roots [data-door-gallery], stage [data-dg-stage] with frames [data-dg-frame=key];
 * controls [data-dg-target=key]; captions [data-dg-caption=key]; followers [data-dg-label-for=key].
 * Dispatches `door:change` {key} on the root.
 * Change of frame: target image is loaded + decoded first (current frame stays, aria-busy), then the new
 * frame opens with a clip-path mask over --d-reveal while a 1px brass line travels along the mask edge.
 * Photos are aligned by the door frame box (data-dg-box) so opening and threshold stay put.
 */
type Box = [number, number, number, number];
const WAIT = 2000;
/** CSS time token ("420ms", ".42s", "0s") to ms; invalid -> fallback */
function cssTime(v: string, fallback: number): number {
  const m = /^\s*(-?[\d.]+)\s*(ms|s)\s*$/i.exec(v);
  if (!m) return fallback;
  const n = parseFloat(m[1]!) * (m[2]!.toLowerCase() === 's' ? 1000 : 1);
  return isFinite(n) && n >= 0 ? n : fallback;
}
const NOTE_MS = 3500;
const clamp = (v: number, a: number, b: number) => Math.min(b, Math.max(a, v));

export function initDoorGalleries(scope: ParentNode = document): void {
  scope.querySelectorAll<HTMLElement>('[data-door-gallery]:not([data-dg-ready])').forEach(setup);
}

function setup(root: HTMLElement): void {
  root.dataset.dgReady = '';
  const stage = root.querySelector<HTMLElement>('[data-dg-stage]');
  if (!stage) return;
  const edge = stage.querySelector<HTMLElement>('.door-stage__edge');
  const frames = [...stage.querySelectorAll<HTMLElement>('[data-dg-frame]')];
  const keys = frames.map((f) => f.dataset.dgFrame!);
  const frameOf = (k: string) => frames.find((f) => f.dataset.dgFrame === k);
  const imgOf = (f?: HTMLElement) => f?.querySelector('img') ?? null;
  const current = () => frames.find((f) => f.hasAttribute('data-active'))?.dataset.dgFrame ?? '';
  const morph = stage.hasAttribute('data-dg-morph');
  const cs = getComputedStyle(document.documentElement);
  const reduce = matchMedia('(prefers-reduced-motion: reduce)');
  const note = stage.querySelector<HTMLElement>('[data-dg-note]');
  let noteTimer = 0;
  function say(msg: string): void {
    if (!note) return;
    clearTimeout(noteTimer);
    note.textContent = msg;
    note.toggleAttribute('data-show', !!msg);
    if (msg) noteTimer = window.setTimeout(() => say(''), NOTE_MS);
  }
  let token = 0;
  let want = '';
  let hoverReturn = '';
  let run: { anims: Animation[]; from: HTMLElement; to: HTMLElement } | null = null;

  const vtName = (k: string) => `door-${k.split(':')[0]}`;
  function putName(k: string): void {
    for (const f of frames) {
      const img = imgOf(f);
      if (!img) continue;
      if (morph && f.dataset.dgFrame === k) img.style.setProperty('view-transition-name', vtName(k));
      else if (img.style.getPropertyValue('view-transition-name')) img.style.removeProperty('view-transition-name');
    }
  }
  /** Keep the single view-transition-name (set by DoorStage for the initial frame) on the visible frame. */
  function moveName(from: HTMLElement, to: HTMLElement, k: string): void {
    if (morph) return putName(k);
    const a = imgOf(from), b = imgOf(to);
    const n = a?.style.getPropertyValue('view-transition-name');
    if (a && b && n) { a.style.removeProperty('view-transition-name'); b.style.setProperty('view-transition-name', n); }
  }

  /* ---------- state sync ---------- */
  function syncControls(key: string, focusTab = false): void {
    root.querySelectorAll<HTMLElement>('[data-dg-target]').forEach((c) => {
      const on = c.dataset.dgModelControl
        ? c.dataset.dgModelControl === key.split(':')[0]
        : c.dataset.dgTarget === key;
      if (c.getAttribute('role') === 'tab') {
        c.setAttribute('aria-selected', String(on));
        c.tabIndex = on ? 0 : -1;
        if (on && focusTab) c.focus();
      } else if (c.hasAttribute('aria-pressed')) c.setAttribute('aria-pressed', String(on));
      else if (c.hasAttribute('aria-current')) c.setAttribute('aria-current', on ? 'true' : 'false');
    });
  }
  function syncText(key: string): void {
    root.querySelectorAll<HTMLElement>('[data-dg-caption]').forEach((c) => { c.hidden = c.dataset.dgCaption !== key; });
    root.querySelectorAll<HTMLElement>('[data-dg-label-for]').forEach((c) => { c.hidden = c.dataset.dgLabelFor !== key; });
    const model = key.split(':')[0];
    root.querySelectorAll<HTMLElement>('[data-dg-model]').forEach((c) => { c.hidden = c.dataset.dgModel !== model; });
  }
  function busy(key: string | null): void {
    if (key) stage!.setAttribute('aria-busy', 'true'); else stage!.removeAttribute('aria-busy');
    root.querySelectorAll<HTMLElement>('[data-dg-target]').forEach((c) => {
      if (key && c.dataset.dgTarget === key) c.setAttribute('aria-busy', 'true'); else c.removeAttribute('aria-busy');
    });
  }

  /* ---------- loading on intent ---------- */
  function warm(key: string | undefined): void {
    const img = imgOf(key ? frameOf(key) : undefined);
    if (img && !img.complete && img.loading === 'lazy') img.loading = 'eager';
  }
  /** Resolves true when the frame image is loaded and decoded; false on error or after WAIT ms. */
  function ready(f: HTMLElement): Promise<boolean> {
    const img = imgOf(f);
    if (!img) return Promise.resolve(true);
    warm(f.dataset.dgFrame);
    const loaded = new Promise<boolean>((res) => {
      const done = () => { img.removeEventListener('load', done); img.removeEventListener('error', done); res(img.complete && img.naturalWidth > 0); };
      if (img.complete) return done();
      img.addEventListener('load', done);
      img.addEventListener('error', done);
    }).then((ok) => (ok ? img.decode().then(() => true, () => true) : false));
    const timeout = new Promise<boolean>((res) => setTimeout(() => res(false), WAIT));
    return Promise.race([loaded, timeout]);
  }

  /* ---------- the mask reveal ---------- */
  function rect(f: HTMLElement, W: number, H: number) {
    const img = imgOf(f);
    const b = f.dataset.dgBox?.split(',').map(Number) as Box | undefined;
    if (!img || !b || b.length !== 4 || b.some((n) => !isFinite(n)) || stage!.dataset.fit === 'contain') return null;
    const iw = img.naturalWidth || Number(img.getAttribute('width')), ih = img.naturalHeight || Number(img.getAttribute('height'));
    if (!iw || !ih) return null;
    const s = Math.max(W / iw, H / ih), rw = iw * s, rh = ih * s;
    const ox = (W - rw) * clamp(b[0] + b[2] / 2, 0, 1), oy = (H - rh) * clamp(b[1] + b[3] / 2, 0, 1);
    return { cx: ox + (b[0] + b[2] / 2) * rw, cy: oy + (b[1] + b[3] / 2) * rh, w: b[2] * rw, h: b[3] * rh, ox, oy, rw, rh };
  }
  /** transform that puts the incoming door frame exactly over the outgoing one (covering the stage) */
  function align(from: HTMLElement, to: HTMLElement, W: number, H: number): string | null {
    const a = rect(from, W, H), b = rect(to, W, H);
    if (!a || !b) return null;
    const k = clamp((a.w / b.w + a.h / b.h) / 2, 1, 1.2);
    const fit = (t: number, o: number, size: number, c: number, L: number) => {
      const left = c + k * (o - c), right = c + k * (o + size - c);
      return clamp(t, L - right, -left);
    };
    const tx = fit(a.cx - b.cx, b.ox, b.rw, b.cx, W), ty = fit(a.cy - b.cy, b.oy, b.rh, b.cy, H);
    if (Math.abs(tx) < 0.5 && Math.abs(ty) < 0.5 && k < 1.002) return null;
    imgOf(to)!.style.transformOrigin = `${b.cx}px ${b.cy}px`;
    return `translate(${tx}px, ${ty}px) scale(${k})`;
  }

  function cleanup(): void {
    if (!run) return;
    const r = run;
    run = null;
    r.anims.forEach((a) => { a.oncancel = a.onfinish = null; a.cancel(); });
    r.from.hidden = true;
    r.to.style.zIndex = '';
    const img = imgOf(r.to);
    if (img) img.style.transformOrigin = '';
  }

  function swap(from: HTMLElement, to: HTMLElement, dir: 1 | -1): void {
    const W = stage!.clientWidth, H = stage!.clientHeight;
    to.hidden = false;
    if (reduce.matches || !W || !H || typeof to.animate !== 'function') { from.hidden = true; return; }
    const duration = cssTime(cs.getPropertyValue('--d-reveal'), 420);
    const easing = cs.getPropertyValue('--ease').trim() || 'cubic-bezier(0.22,0.7,0.12,1)';
    const opts = { duration, easing, fill: 'backwards' as const };
    const anims: Animation[] = [];
    to.style.zIndex = '1';
    // forward: new frame opens from the right edge to the left; back: mirrored
    anims.push(to.animate(
      [{ clipPath: dir > 0 ? 'inset(0 0 0 100%)' : 'inset(0 100% 0 0)' }, { clipPath: 'inset(0 0 0 0)' }], opts));
    const tf = align(from, to, W, H);
    const img = imgOf(to);
    if (tf && img) anims.push(img.animate([{ transform: tf }, { transform: 'none' }], opts));
    if (edge) {
      const x = dir > 0 ? [W, 0] : [0, W - 1];
      anims.push(edge.animate([{ transform: `translateX(${x[0]}px)` }, { transform: `translateX(${x[1]}px)` }], opts));
      anims.push(edge.animate(
        [{ opacity: 0 }, { opacity: 1, offset: 0.08 }, { opacity: 1, offset: 0.8 }, { opacity: 0 }],
        { duration, easing: 'linear', fill: 'backwards' }));
    }
    run = { anims, from, to };
    anims[0]!.onfinish = cleanup;
    anims[0]!.oncancel = cleanup;
  }

  /* ---------- request: ready first, then animate; the last request wins ---------- */
  function request(key: string, focusTab = false): void {
    const target = frameOf(key);
    if (!target) return;
    const my = ++token;
    want = key;
    cleanup(); // finish an unfinished reveal: final state of the previous request
    syncControls(key, focusTab);
    if (key === current()) { busy(null); return; }
    busy(key);
    void ready(target).then((ok) => {
      if (my !== token) return;
      busy(null);
      if (!ok) { want = current(); syncControls(want); say('Фото не загрузилось. Попробуйте ещё раз'); return; }
      say(''); // keep the current frame, hand control back
      const from = frameOf(current())!;
      const dir = keys.indexOf(key) > keys.indexOf(from.dataset.dgFrame!) ? 1 : -1;
      from.removeAttribute('data-active');
      target.setAttribute('data-active', '');
      moveName(from, target, key);
      syncText(key);
      swap(from, target, dir);
      root.dispatchEvent(new CustomEvent('door:change', { detail: { key }, bubbles: true }));
    });
  }

  /* ---------- input ---------- */
  const ctl = (e: Event) => (e.target as Element | null)?.closest<HTMLElement>('[data-dg-target]') ?? null;
  root.addEventListener('click', (e) => {
    const t = ctl(e);
    if (!t || !root.contains(t)) return;
    e.preventDefault();
    hoverReturn = '';
    request(t.dataset.dgTarget!);
  });
  const intent = (e: Event) => warm(ctl(e)?.dataset.dgTarget);
  root.addEventListener('pointerover', intent);
  root.addEventListener('pointerdown', intent);
  root.addEventListener('focusin', intent);

  root.addEventListener('keydown', (e) => {
    const t = (e.target as Element).closest<HTMLElement>('[role="tab"][data-dg-target]');
    const list = t?.closest('[role="tablist"]');
    if (!t || !list) return;
    const tabs = [...list.querySelectorAll<HTMLElement>('[role="tab"][data-dg-target]')];
    const i = tabs.indexOf(t);
    let next = -1;
    if (e.key === 'ArrowRight' || e.key === 'ArrowDown') next = (i + 1) % tabs.length;
    else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') next = (i - 1 + tabs.length) % tabs.length;
    else if (e.key === 'Home') next = 0;
    else if (e.key === 'End') next = tabs.length - 1;
    if (next < 0) return;
    e.preventDefault();
    request(tabs[next]!.dataset.dgTarget!, true);
  });

  if (stage.hasAttribute('data-dg-preview')) {
    stage.addEventListener('pointerenter', (event) => {
      if (event.pointerType !== 'mouse' || event.buttons) return;
      const from = current();
      const other = from.replace(/(^|:)exterior$/, '$1interior');
      if (other === from || !frameOf(other)) return;
      hoverReturn = from;
      request(other);
    });
    stage.addEventListener('pointerleave', () => {
      const restore = hoverReturn;
      hoverReturn = '';
      if (restore) request(restore);
    });
  }

  // horizontal swipe by finger/pen on the stage; vertical pan and link taps stay native (touch-action: pan-y)
  let sx = 0, sy = 0, st = 0, id = -1;
  stage.addEventListener('pointerdown', (e) => {
    if (e.pointerType === 'mouse' || !e.isPrimary) return;
    sx = e.clientX; sy = e.clientY; st = e.timeStamp; id = e.pointerId;
  });
  stage.addEventListener('pointerup', (e) => {
    if (e.pointerId !== id) return;
    id = -1;
    const dx = e.clientX - sx, dy = e.clientY - sy;
    if (e.timeStamp - st > 900 || Math.abs(dx) < 44 || Math.abs(dx) < Math.abs(dy) * 1.6) return;
    const next = keys[clamp(keys.indexOf(want || current()) + (dx < 0 ? 1 : -1), 0, keys.length - 1)];
    if (next) request(next);
  });
  stage.addEventListener('pointercancel', () => { id = -1; });

  want = current();
  syncControls(want);
  syncText(current());
  if (morph) putName(current());
}
