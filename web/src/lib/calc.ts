/**
 * Calculation request: size checks, the WhatsApp/clipboard message and the wa.me link.
 * Pure functions, no DOM. The message never contains the customer's phone or name. Owner: gaus-catalog.
 */
import { skuDisplay } from './format.ts';
import { routes } from './routes.ts';

export type ObjectType = 'apartment' | 'house' | 'other';

export interface CalcDraft {
  objectType: ObjectType | null;
  widthMm: number | null;
  heightMm: number | null;
  sizeUnknown: boolean;
  model: { name: string; sku: string } | null;
  /** Names of the chosen finishes (not ids). */
  exterior: string | null;
  interior: string | null;
  /** Absolute model URL with ?ext=&int= when chosen. */
  modelUrl: string | null;
  projectTitle: string | null;
  example?: { name: string; url: string } | null;
  help: boolean;
  /** Free-text task from the "help me choose" mode. */
  task: string | null;
}

export const SIZE_MIN = 500;
export const SIZE_MAX = 3000;

const FOR_OBJECT: Record<ObjectType, string> = {
  apartment: 'для квартиры',
  house: 'для частного дома',
  other: 'для другого помещения',
};

const lowerFirst = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
const trimDot = (s: string) => s.trim().replace(/[.\s]+$/u, '');

/** "980" → 980; "" / garbage → null. */
export function parseMm(value: string): number | null {
  const digits = value.replace(/[^\d]/g, '');
  if (!digits) return null;
  const n = Number.parseInt(digits, 10);
  return Number.isFinite(n) && n > 0 ? n : null;
}

/** Soft check: returns a hint for sizes outside 500–3000 mm, never blocks. */
export function sizeWarning(widthMm: number | null, heightMm: number | null): string | null {
  const bad = (n: number | null) => n !== null && (n < SIZE_MIN || n > SIZE_MAX);
  if (!bad(widthMm) && !bad(heightMm)) return null;
  return 'Похоже на ошибку: обычно проём от 500 до 3000 мм. Например, 960 × 2050. Можно продолжить и уточнить размеры позже.';
}

export function sizeLine(d: Pick<CalcDraft, 'widthMm' | 'heightMm' | 'sizeUnknown'>): string | null {
  if (d.widthMm && d.heightMm) return `${d.widthMm} × ${d.heightMm} мм`;
  if (d.widthMm) return `ширина ${d.widthMm} мм`;
  if (d.heightMm) return `высота ${d.heightMm} мм`;
  return null;
}

/** Text for WhatsApp and «Скопировать текст». Example: PDF page 12. */
export function buildMessage(d: CalcDraft): string {
  const where = d.objectType ? ` ${FOR_OBJECT[d.objectType]}` : '';
  let head: string;
  if (d.help) {
    head = `Здравствуйте! Помогите подобрать входную дверь${where}.`;
  } else if (d.projectTitle) {
    head = `Здравствуйте! Хочу такую же дверь, как в проекте «${d.projectTitle}»${where}.`;
  } else if (d.model) {
    head = `Здравствуйте! Хочу узнать стоимость двери «${d.model.name}» ${skuDisplay(d.model.sku)}${where}.`;
  } else if (d.example) {
    head = `Здравствуйте! Хочу узнать стоимость двери «${d.example.name}»${where}.`;
  } else {
    head = `Здравствуйте! Хочу узнать стоимость входной двери${where}.`;
  }

  const lines: string[] = [head];
  const size = sizeLine(d);
  if (size) lines[0] += ` Проём примерно ${size}.`;
  else if (d.sizeUnknown) lines[0] += ' Размеры проёма пока не знаю.';

  const finishes: string[] = [];
  if (d.exterior) finishes.push(`снаружи ${lowerFirst(trimDot(d.exterior))}`);
  if (d.interior) finishes.push(`внутри ${lowerFirst(trimDot(d.interior))}`);
  if (finishes.length) {
    const t = finishes.join(', ');
    lines[0] += ` ${t.charAt(0).toUpperCase()}${t.slice(1)}.`;
  }

  const paragraphs = [lines[0]!];
  if (d.help && d.task && d.task.trim()) paragraphs.push(`Задача: ${d.task.trim()}`);
  paragraphs.push('Подскажите, что входит в цену и сколько времени займёт изготовление?');
  if (d.modelUrl) paragraphs.push(`Ссылка на модель: ${d.modelUrl}`);
  else if (d.example) paragraphs.push(`Пример двери ${d.example.url}`);
  return paragraphs.join('\n\n');
}

/** https://wa.me/<digits>?text=<encoded>. Returns null when the number has no digits. */
export function whatsappLink(whatsapp: string | null, text: string): string | null {
  const digits = (whatsapp ?? '').replace(/\D/g, '');
  if (!digits) return null;
  return `https://wa.me/${digits}?text=${encodeURIComponent(text)}`;
}

/** Absolute model URL carrying only the chosen finishes. Never any personal data. */
export function modelUrl(siteUrl: string, slug: string, extId?: string | null, intId?: string | null): string {
  const q = new URLSearchParams();
  if (extId) q.set('ext', extId);
  if (intId) q.set('int', intId);
  const s = q.toString();
  return `${siteUrl.replace(/\/$/, '')}${routes.doorExample(slug)}${s ? `?${s}` : ''}`;
}

/** Digits in a phone field. A soft client check only: the API normalises and validates. */
export function phoneLooksValid(value: string): boolean {
  const digits = value.replace(/\D/g, '');
  return digits.length >= 9 && digits.length <= 15;
}
