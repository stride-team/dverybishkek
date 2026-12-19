/**
 * Lead submission shared by LeadForm and the calculation flow. Owner: gaus-catalog.
 * - one idempotency key per draft (sessionStorage), so retries and double clicks never create a second lead
 * - 10 s timeout, ApiError parsing, human messages for 422 / 429 / network / 5xx
 * - never writes phone or name anywhere except the POST body
 */
import type { ApiError, EventInput, LeadCreated, LeadInput } from '~/lib/types';

export type LeadPayload = Omit<LeadInput, 'idempotencyKey' | 'consent' | 'website' | 'pagePath'> & {
  consent: boolean;
  website?: string;
  pagePath?: string;
};

export type LeadResult =
  | { ok: true; data: LeadCreated }
  | { ok: false; kind: 'validation' | 'rate' | 'network' | 'server'; message: string; fields: Record<string, string> };

export const TIMEOUT_MS = 10_000;

const uuid = (): string =>
  typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
        const r = (Math.random() * 16) | 0;
        return (c === 'x' ? r : (r & 0x3) | 0x8).toString(16);
      });

/** Stable key of the current draft. `scope` separates independent drafts (calc, a form on the page). */
export function draftKey(scope: string): string {
  const k = `gaus:lead-key:${scope}`;
  try {
    let v = sessionStorage.getItem(k);
    if (!v) { v = uuid(); sessionStorage.setItem(k, v); }
    return v;
  } catch {
    const w = window as unknown as Record<string, string>;
    return (w[k] ??= uuid());
  }
}

/** Call after a confirmed success: the next request is a new lead. */
export function resetDraftKey(scope: string): void {
  try { sessionStorage.removeItem(`gaus:lead-key:${scope}`); } catch { /* ignore */ }
  delete (window as unknown as Record<string, string>)[`gaus:lead-key:${scope}`];
}

export async function sendLead(scope: string, p: LeadPayload): Promise<LeadResult> {
  const body: LeadInput = {
    idempotencyKey: draftKey(scope),
    kind: p.kind,
    objectType: p.objectType,
    widthMm: p.widthMm,
    heightMm: p.heightMm,
    sizeUnknown: p.sizeUnknown,
    productSlug: p.productSlug,
    exteriorFinishId: p.exteriorFinishId,
    interiorFinishId: p.interiorFinishId,
    projectSlug: p.projectSlug,
    name: p.name ? p.name.slice(0, 80) : null,
    phone: p.phone,
    comment: p.comment ? p.comment.slice(0, 1000) : null,
    consent: true,
    pagePath: p.pagePath ?? location.pathname,
    website: p.website ?? '',
  };
  const ctl = new AbortController();
  const timer = setTimeout(() => ctl.abort(), TIMEOUT_MS);
  try {
    const res = await fetch('/api/v1/leads', {
      method: 'POST',
      headers: { 'content-type': 'application/json', accept: 'application/json' },
      body: JSON.stringify(body),
      signal: ctl.signal,
    });
    if (res.status === 200 || res.status === 201) {
      const data = (await res.json().catch(() => null)) as LeadCreated | null;
      if (data && data.id) return { ok: true, data };
      return fail('server', 'Не удалось подтвердить запись заявки');
    }
    const err = (await res.json().catch(() => null)) as ApiError | null;
    if (res.status === 422) {
      return fail('validation', err?.message || 'Проверьте поля формы', err?.fields ?? {});
    }
    if (res.status === 429) {
      return fail('rate', 'Слишком много попыток. Подождите минуту и повторите или позвоните менеджеру');
    }
    return fail('server', err?.message || 'Сервер сейчас недоступен');
  } catch {
    return fail('network', 'Нет связи с сервером');
  } finally {
    clearTimeout(timer);
  }
}

function fail(kind: 'validation' | 'rate' | 'network' | 'server', message: string, fields: Record<string, string> = {}): LeadResult {
  return { ok: false, kind, message, fields };
}

/** Anonymous counter (WhatsApp click is NOT a lead). Fire-and-forget. */
export function trackEvent(type: EventInput['type'], productSlug: string | null): void {
  const body = JSON.stringify({ type, productSlug, pagePath: location.pathname } satisfies EventInput);
  try {
    if (navigator.sendBeacon?.('/api/v1/events', new Blob([body], { type: 'application/json' }))) return;
  } catch { /* fall through */ }
  fetch('/api/v1/events', { method: 'POST', headers: { 'content-type': 'application/json' }, body, keepalive: true }).catch(() => {});
}

/** Mark fields invalid and show messages next to them. Fields are matched by [name]. */
export function showFieldErrors(form: HTMLElement, fields: Record<string, string>): HTMLElement | null {
  let first: HTMLElement | null = null;
  const alias: Record<string, string> = { phone: 'phone', name: 'name', comment: 'comment', consent: 'consent', widthMm: 'width', heightMm: 'height' };
  form.querySelectorAll<HTMLElement>('[data-error-for]').forEach((el) => { el.textContent = ''; el.hidden = true; });
  form.querySelectorAll('[aria-invalid]').forEach((el) => el.removeAttribute('aria-invalid'));
  for (const [key, msg] of Object.entries(fields)) {
    const name = alias[key] ?? key;
    const input = form.querySelector<HTMLElement>(`[name="${name}"]`);
    const out = form.querySelector<HTMLElement>(`[data-error-for="${name}"]`);
    if (out) { out.textContent = msg; out.hidden = false; }
    if (input) { input.setAttribute('aria-invalid', 'true'); first ??= input; }
  }
  return first;
}
