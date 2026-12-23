/**
 * Structured data builders. Owner: lead. Facts only: no rating, availability, geo or address
 * unless confirmed in settings; Offer only for a confirmed exact price of a concrete variant.
 */
import type { Article, Media, Product, SiteSettings } from './types';
import { routes } from './routes';

export interface Crumb { label: string; href: string }

const abs = (s: SiteSettings, path: string) => (path.startsWith('http') ? path : s.siteUrl + path);

function bestImage(s: SiteSettings, m: Media | null | undefined): string | undefined {
  if (!m) return undefined;
  const jpeg = m.variants.filter((v) => v.format !== 'avif').sort((a, b) => b.width - a.width)[0];
  return abs(s, jpeg?.url ?? m.src);
}

export function localBusinessLd(s: SiteSettings) {
  const ld: Record<string, unknown> = {
    '@context': 'https://schema.org',
    '@type': 'LocalBusiness',
    '@id': `${s.siteUrl}/#business`,
    name: s.brand,
    description: `${s.tagline} в ${s.city === 'Бишкек' ? 'Бишкеке' : s.city}. Бронированные двери по размерам клиента.`,
    url: `${s.siteUrl}/`,
    logo: `${s.siteUrl}/brand/gaus-logo.svg`,
    telephone: s.managers[0]?.phone,
    areaServed: { '@type': 'City', name: s.city },
    sameAs: [s.instagram, s.twoGis].filter(Boolean),
  };
  if (s.address.confirmed) {
    ld.address = { '@type': 'PostalAddress', streetAddress: s.address.text.replace(/^Бишкек,\s*/, ''), addressLocality: s.city, addressCountry: 'KG' };
  }
  if (s.geo) ld.geo = { '@type': 'GeoCoordinates', latitude: s.geo.lat, longitude: s.geo.lng };
  if (s.hours) ld.openingHours = s.hours;
  return ld;
}

export function websiteLd(s: SiteSettings) {
  return { '@context': 'https://schema.org', '@type': 'WebSite', '@id': `${s.siteUrl}/#website`, name: s.brand, url: `${s.siteUrl}/`, inLanguage: 'ru' };
}

export function breadcrumbLd(s: SiteSettings, crumbs: Crumb[]) {
  return {
    '@context': 'https://schema.org',
    '@type': 'BreadcrumbList',
    itemListElement: crumbs.map((c, i) => ({ '@type': 'ListItem', position: i + 1, name: c.label, item: abs(s, c.href) })),
  };
}

export function productLd(s: SiteSettings, p: Product) {
  const images = [p.cover, p.coverInterior, ...p.gallery.detail].map((m) => bestImage(s, m)).filter(Boolean);
  const ld: Record<string, unknown> = {
    '@context': 'https://schema.org',
    '@type': 'Product',
    '@id': `${abs(s, routes.doorExample(p.slug))}#product`,
    name: `${p.kind} «${p.name}» ${p.sku}`,
    sku: p.sku,
    description: p.lead,
    brand: { '@type': 'Brand', name: s.brand },
    category: 'Входные двери',
    url: abs(s, routes.doorExample(p.slug)),
  };
  if (images.length) ld.image = images;
  // Offer only for confirmed exact prices of concrete variants (never "from", never null).
  const exact = p.variants.filter((v) => v.price?.kind === 'exact');
  if (exact.length && p.status === 'published') {
    ld.offers = exact.map((v) => ({
      '@type': 'Offer',
      sku: v.sku ?? `${p.sku}-${v.id}`,
      price: String(v.price!.amountSom),
      priceCurrency: 'KGS',
      url: `${abs(s, routes.doorExample(p.slug))}?ext=${v.exteriorFinishId}&int=${v.interiorFinishId}`,
      seller: { '@id': `${s.siteUrl}/#business` },
    }));
  }
  return ld;
}

export function articleLd(s: SiteSettings, a: Article) {
  return {
    '@context': 'https://schema.org',
    '@type': 'Article',
    headline: a.title,
    description: a.lead,
    datePublished: a.publishedAt,
    dateModified: a.updatedAt,
    inLanguage: 'ru',
    image: bestImage(s, a.cover),
    author: { '@type': 'Organization', name: s.brand, url: `${s.siteUrl}/` },
    publisher: { '@id': `${s.siteUrl}/#business` },
    mainEntityOfPage: `${s.siteUrl}/stati/${a.slug}/`,
  };
}

export function faqLd(items: { q: string; a: string }[]) {
  return {
    '@context': 'https://schema.org',
    '@type': 'FAQPage',
    mainEntity: items.map((f) => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
  };
}

/** Safe JSON for <script type="application/ld+json">. */
export function ldJson(data: unknown): string {
  return JSON.stringify(data).replace(/</g, '\\u003c');
}
