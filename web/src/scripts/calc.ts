/**
 * /raschet/ — three-step request. Draft (without phone and name) lives in sessionStorage['gaus:calc'].
 * Success is shown only after the API confirms the record. Owner: gaus-catalog.
 */
import { buildMessage, parseMm, phoneLooksValid, sizeLine, sizeWarning, whatsappLink, type CalcDraft, type ObjectType } from '../lib/calc';
import { calcHref } from '../lib/routes';
import { copyText, toast } from './catalog';
import { resetDraftKey, sendLead, showFieldErrors, trackEvent } from './lead';

interface Ctx {
  siteUrl: string; whatsapp: string | null; help: boolean;
  model: { slug: string; name: string; sku: string; ext: string | null; int: string | null; extName: string | null; intName: string | null; url: string } | null;
  project: { slug: string; title: string } | null;
  example: { slug: string; name: string; url: string } | null;
  phones: { name: string; phone: string; display: string }[];
}
interface Draft { step: number; objectType: ObjectType | null; width: string; height: string; sizeUnknown: boolean; task: string; model: string | null; ext: string | null; int: string | null; project: string | null; example: string | null; help: boolean }

const KEY = 'gaus:calc';
const OBJ: Record<ObjectType, string> = { apartment: 'Квартира', house: 'Частный дом', other: 'Другое помещение' };

export function initCalc(): void {
  const root = document.querySelector<HTMLElement>('[data-calc]');
  const dataEl = document.getElementById('calc-data');
  if (!root || !dataEl) return;
  const ctx = JSON.parse(dataEl.textContent || '{}') as Ctx;
  const form = root.querySelector<HTMLFormElement>('[data-calc-form]')!;
  const steps = [...root.querySelectorAll<HTMLElement>('[data-step]')];
  const q = new URLSearchParams(location.search);

  // ---- draft
  let draft: Draft = { step: 1, objectType: null, width: '', height: '', sizeUnknown: false, task: '', model: null, ext: null, int: null, project: null, example: null, help: false };
  try { draft = { ...draft, ...(JSON.parse(sessionStorage.getItem(KEY) || '{}') as Partial<Draft>) }; } catch { /* ignore */ }
  const urlHas = q.has('model') || q.has('project') || q.has('example') || q.get('help') === '1';
  if (!urlHas && (draft.model || draft.project || draft.example || draft.help)) {
    // bring the stored choice back into the URL so the server can render the model summary
    location.replace(calcHref({ model: draft.model, ext: draft.ext, int: draft.int, project: draft.project, example: draft.example, help: draft.help }));
    return;
  }
  if (urlHas) {
    draft.model = ctx.model?.slug ?? null;
    draft.ext = ctx.model?.ext ?? null;
    draft.int = ctx.model?.int ?? null;
    draft.project = ctx.project?.slug ?? null;
    draft.example = ctx.example?.slug ?? null;
    draft.help = ctx.help;
  }
  const save = () => { try { sessionStorage.setItem(KEY, JSON.stringify(draft)); } catch { /* ignore */ } };

  const el = <T extends HTMLElement>(sel: string) => root.querySelector<T>(sel)!;
  const input = (name: string) => form.elements.namedItem(name) as HTMLInputElement;
  const radios = [...form.querySelectorAll<HTMLInputElement>('input[name=objectType]')];
  const warn = el('[data-size-warn]');
  const status = el('[data-status]');
  const fail = el('[data-fail]');
  const done = el('[data-done]');
  const sizeErr = el('[data-error-for="width"]');
  sizeErr.id = 'size-err'; sizeErr.setAttribute('role', 'alert');
  const submitBtn = root.querySelector<HTMLButtonElement>('[data-submit]');

  // restore fields
  radios.forEach((r) => { r.checked = r.value === draft.objectType; });
  input('width').value = draft.width;
  input('height').value = draft.height;
  const task = form.elements.namedItem('task') as HTMLTextAreaElement | null;
  if (task) task.value = draft.task;

  const toDraft = (): CalcDraft => ({
    objectType: draft.objectType,
    widthMm: parseMm(draft.width), heightMm: parseMm(draft.height),
    sizeUnknown: draft.sizeUnknown,
    model: ctx.model && { name: ctx.model.name, sku: ctx.model.sku },
    exterior: ctx.model?.extName ?? null, interior: ctx.model?.intName ?? null,
    modelUrl: ctx.model?.url ?? null,
    projectTitle: ctx.project?.title ?? null,
    example: ctx.example,
    help: ctx.help, task: draft.task || null,
  });

  // ---- steps
  let current = 1;
  function show(n: number, opts: { focus?: boolean; push?: boolean } = {}): void {
    current = Math.min(3, Math.max(1, n));
    steps.forEach((s) => { s.hidden = Number(s.dataset.step) !== current; });
    el('[data-step-n]').textContent = `0${current}`;
    el<HTMLElement>('[data-bar]').style.width = `${(current / 3) * 100}%`;
    draft.step = current; save();
    if (current === 3) renderReview();
    if (opts.push) history.pushState({ calcStep: current }, '');
    if (opts.focus) steps[current - 1]!.querySelector<HTMLElement>('.step__title')?.focus({ preventScroll: false });
  }

  function renderReview(): void {
    const d = toDraft();
    const rows: [string, string][] = [];
    if (ctx.model) rows.push(['Модель', `${ctx.model.name} / ${ctx.model.sku.replace('-', '\u2013')}`]);
    else if (ctx.project) rows.push(['Проект', ctx.project.title]);
    else if (ctx.example) rows.push(['Пример двери', ctx.example.name]);
    else if (ctx.help) rows.push(['Запрос', 'Помогите подобрать']);
    rows.push(['Объект', d.objectType ? OBJ[d.objectType] : 'Не указан']);
    rows.push(['Проём', sizeLine(d) ?? (d.sizeUnknown ? 'Размеры пока не знаю' : 'Не указан')]);
    if (ctx.model?.extName) rows.push(['Снаружи', ctx.model.extName]);
    if (ctx.model?.intName) rows.push(['Изнутри', ctx.model.intName]);
    if (ctx.help && d.task) rows.push(['Задача', d.task]);
    const dl = el('[data-review]');
    dl.replaceChildren();
    for (const [k, v] of rows) {
      const dt = document.createElement('dt'); dt.textContent = k;
      const dd = document.createElement('dd'); dd.textContent = v;
      dl.append(dt, dd);
    }
    const wa = root!.querySelector<HTMLAnchorElement>('[data-wa]');
    if (wa) { const l = whatsappLink(ctx.whatsapp, buildMessage(d)); if (l) wa.href = l; }
  }

  function readFields(): void {
    draft.objectType = (radios.find((r) => r.checked)?.value as ObjectType | undefined) ?? null;
    draft.width = input('width').value.trim();
    draft.height = input('height').value.trim();
    if (task) draft.task = task.value.trim();
    save();
  }

  function sizeHint(): void {
    const w = parseMm(input('width').value), h = parseMm(input('height').value);
    const t = sizeWarning(w, h);
    warn.hidden = !t; warn.textContent = t ?? '';
  }

  /** Client-side mirror of the server rule: integer mm in 300..4000. Empty field = not set. */
  function validateSize(): HTMLInputElement | null {
    let first: HTMLInputElement | null = null;
    const msgs: string[] = [];
    for (const [name, label] of [['width', 'Ширина'], ['height', 'Высота']] as const) {
      const f = input(name); const v = f.value.trim();
      const n = Number(v);
      const bad = v !== '' && !(Number.isInteger(n) && n >= 300 && n <= 4000);
      f.toggleAttribute('aria-invalid', bad);
      if (bad) { f.setAttribute('aria-invalid', 'true'); f.setAttribute('aria-describedby', 'size-err'); msgs.push(`${label}: от 300 до 4000 мм`); first ??= f; }
      else f.removeAttribute('aria-describedby');
    }
    sizeErr.textContent = msgs.join('. '); sizeErr.hidden = !msgs.length;
    if (msgs.length) warn.hidden = true; // one message at a time: the hard limit wins over the soft hint
    return first;
  }

  form.addEventListener('input', (e) => {
    const t = e.target as HTMLInputElement;
    if (t.name === 'width' || t.name === 'height') { t.value = t.value.replace(/[^\d]/g, ''); draft.sizeUnknown = false; sizeHint(); }
    if (t.name !== 'phone' && t.name !== 'name' && t.name !== 'consent' && t.name !== 'website') readFields();
  });
  form.addEventListener('change', (e) => {
    if ((e.target as HTMLInputElement).name === 'objectType') { showFieldErrors(form, {}); readFields(); }
  });

  root.addEventListener('click', (e) => {
    const t = e.target as Element;
    if (t.closest('[data-next]')) {
      readFields();
      if (current === 1 && !draft.objectType && !ctx.help) {
        showFieldErrors(form, { objectType: 'Выберите, где будет дверь' });
        radios[0]?.focus();
        return;
      }
      if (current === 2) {
        const bad = validateSize();
        if (bad) { bad.focus(); return; }
      }
      show(current + 1, { focus: true, push: true });
    } else if (t.closest('[data-back]')) {
      history.length > 1 && (history.state as { calcStep?: number } | null)?.calcStep ? history.back() : show(current - 1, { focus: true });
    } else if (t.closest('[data-edit]')) {
      show(1, { focus: true, push: true });
    } else if (t.closest('[data-unknown]')) {
      draft.sizeUnknown = true; draft.width = ''; draft.height = '';
      input('width').value = ''; input('height').value = ''; warn.hidden = true; validateSize();
      save();
      show(3, { focus: true, push: true });
    } else if (t.closest('[data-copy]')) {
      void copyText(buildMessage(toDraft())).then((ok) => {
        toast(ok ? 'Текст скопирован — вставьте его в мессенджер' : 'Не удалось скопировать текст');
        if (ok) trackEvent('copy_text', ctx.model?.slug ?? null);
      });
    } else if (t.closest('[data-wa]')) {
      trackEvent('whatsapp_click', ctx.model?.slug ?? null); // a click is an event, not a lead
    } else if (t.closest('[data-phone-link]')) {
      trackEvent('phone_click', ctx.model?.slug ?? null);
    }
  });
  addEventListener('popstate', (e) => {
    const s = (e.state as { calcStep?: number } | null)?.calcStep ?? 1;
    show(s, { focus: true });
  });

  // ---- submit
  let busy = false;
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (busy) return;
    readFields();
    fail.hidden = true; status.textContent = '';
    const phone = input('phone').value.trim();
    const errors: Record<string, string> = {};
    if (!phoneLooksValid(phone)) errors.phone = 'Укажите телефон, например +996 700 123 456';
    if (!input('consent').checked) errors.consent = 'Нужно согласие на обработку данных';
    if (Object.keys(errors).length) { showFieldErrors(form, errors)?.focus(); return; }
    showFieldErrors(form, {});
    busy = true;
    if (submitBtn) submitBtn.disabled = true;
    status.textContent = 'Отправляем…';
    const d = toDraft();
    const r = await sendLead('calc', {
      kind: ctx.help ? 'help' : ctx.project ? 'similar' : 'calc',
      objectType: d.objectType, widthMm: d.widthMm, heightMm: d.heightMm, sizeUnknown: d.sizeUnknown && !d.widthMm && !d.heightMm,
      productSlug: ctx.model?.slug ?? null, exteriorFinishId: ctx.model?.ext ?? null, interiorFinishId: ctx.model?.int ?? null,
      projectSlug: ctx.project?.slug ?? null,
      name: input('name').value.trim() || null, phone,
      comment: ctx.example ? `${ctx.example.name}\n${ctx.example.url}` : ctx.help ? d.task : null,
      consent: true, website: input('website').value, pagePath: '/raschet/',
    });
    busy = false;
    if (submitBtn) submitBtn.disabled = false;
    status.textContent = '';
    if (r.ok) {
      resetDraftKey('calc');
      try { sessionStorage.removeItem(KEY); } catch { /* ignore */ }
      steps[2]!.querySelectorAll<HTMLElement>('.review, .contact, .actions, .nav, [data-edit], .calc__wa-note, .calc__status, .calc__fail').forEach((n) => { n.hidden = true; n.style.display = 'none'; });
      steps[2]!.querySelector<HTMLElement>('[data-edit]')?.parentElement?.setAttribute('hidden', '');
      done.textContent = `Заявка принята. Менеджер свяжется с вами по номеру ${phone}.`;
      done.hidden = false;
      done.focus();
      return;
    }
    if (r.kind === 'validation') {
      const f = r.fields;
      if (f.widthMm || f.heightMm) {
        show(2, {}); status.textContent = ''; warn.hidden = false; warn.textContent = f.widthMm || f.heightMm || '';
        const bad = f.widthMm ? input('width') : input('height');
        for (const [k, nm] of [['widthMm', 'width'], ['heightMm', 'height']] as const) if (f[k]) { input(nm).setAttribute('aria-invalid', 'true'); input(nm).setAttribute('aria-describedby', 'size-err'); }
        sizeErr.textContent = f.widthMm || f.heightMm || ''; sizeErr.hidden = false;
        bad.focus(); return;
      }
      showFieldErrors(form, f)?.focus();
      status.textContent = r.message;
      return;
    }
    status.textContent = r.message;
    fail.hidden = false;
    fail.tabIndex = -1; fail.setAttribute('role', 'alert');
    fail.focus();
  });

  history.replaceState({ calcStep: draft.step >= 1 && draft.step <= 3 ? draft.step : 1 }, '');
  show(draft.step, {});
  sizeHint();
}
