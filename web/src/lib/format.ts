/** Formatting helpers shared by every page. Owner: lead. */
import type { Price, Purpose } from './types';

const nf = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 0 });

/** 19000 → "19 000" with a narrow no-break space, tabular in CSS via .num */
export function som(amount: number): string {
  return nf.format(amount).replace(/\u00a0|\u202f| /g, '\u202f');
}

/** Price → "от 19 000 сом" | "19 000 сом" | "Цена по запросу" */
export function priceLabel(price: Price | null, onRequest = 'Цена по запросу'): string {
  if (!price) return onRequest;
  return `${price.kind === 'from' ? 'от ' : ''}${som(price.amountSom)}\u00a0сом`;
}

/** Short form for cards: "от 19 000 сом" | "По запросу" */
export function priceShort(price: Price | null): string {
  return priceLabel(price, 'По запросу');
}

export const purposeLabel: Record<Purpose, string> = {
  apartment: 'Квартира',
  house: 'Частный дом',
  other: 'Другое помещение',
};

/** Russian plural: plural(5, ['модель', 'модели', 'моделей']) */
export function plural(n: number, forms: [string, string, string]): string {
  const a = Math.abs(n) % 100;
  const b = a % 10;
  if (a > 10 && a < 20) return forms[2];
  if (b > 1 && b < 5) return forms[1];
  if (b === 1) return forms[0];
  return forms[2];
}

/** "G-01" → "G–01" (en dash, as in the PDF) for display only; URLs and data keep the hyphen. */
export function skuDisplay(sku: string): string {
  return sku.replace('-', '\u2013');
}

/** tel: href from E.164 */
export function telHref(e164: string): string {
  return `tel:${e164.replace(/[^+\d]/g, '')}`;
}

export function dateRu(iso: string): string {
  return new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(iso));
}
