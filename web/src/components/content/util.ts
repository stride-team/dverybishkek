import type { Media, Purpose } from '~/lib/types';

/** object-position that keeps the whole door in view when a photo is cropped (centre of media.frame). */
export function framePos(m: Media | null | undefined): string | undefined {
  return m?.frame ? `${(m.frame.x + m.frame.w / 2) * 100}% ${(m.frame.y + m.frame.h / 2) * 100}%` : undefined;
}

/** AVIF srcset for the preload tag from Media.variants (empty string when no variants). */
export function avifSrcset(m: Media | null | undefined): string {
  if (!m) return '';
  return m.variants.filter((v) => v.format === 'avif').sort((a, b) => a.width - b.width).map((v) => `${v.url} ${v.width}w`).join(', ');
}

export const objectTypeLabel: Record<Purpose, string> = {
  apartment: 'Квартира',
  house: 'Частный дом',
  other: 'Другое помещение',
};

/** "19 000" with a no-break space that every font renders (lib/format.som uses U+202F). */
export function somNb(n: number): string {
  return new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 0 }).format(n).replace(/[\u202f\u00a0 ]/g, '\u00a0');
}
