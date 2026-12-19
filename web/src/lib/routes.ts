/** Public route map. Owner: lead. Every internal link is built from here. */
export const routes = {
  home: '/',
  catalog: '/catalog/',
  catalogItem: (slug: string) => `/catalog/${slug}/`, // product OR category (shared, collision-checked namespace)
  compare: '/sravnenie/',
  favorites: '/izbrannoe/',
  calc: '/raschet/',
  services: '/uslugi/',
  service: (slug: string) => `/uslugi/${slug}/`,
  custom: '/uslugi/na-zakaz/',
  projects: '/raboty/',
  project: (slug: string) => `/raboty/${slug}/`,
  about: '/o-kompanii/',
  warranty: '/garantiya/',
  contacts: '/kontakty/',
  articles: '/stati/',
  article: (slug: string) => `/stati/${slug}/`,
  privacy: '/politika-konfidencialnosti/',
} as const;

/** Main navigation (PDF page 2): Каталог, Услуги, Наши работы, О GAUS, Контакты. */
export const mainNav = [
  { href: routes.catalog, label: 'Каталог' },
  { href: routes.services, label: 'Услуги' },
  { href: routes.projects, label: 'Наши работы' },
  { href: routes.about, label: 'О GAUS' },
  { href: routes.contacts, label: 'Контакты' },
] as const;

/** Build a calc URL that carries the selected configuration (no personal data). */
export function calcHref(p: { model?: string | null; ext?: string | null; int?: string | null; project?: string | null; help?: boolean } = {}): string {
  const q = new URLSearchParams();
  if (p.model) q.set('model', p.model);
  if (p.ext) q.set('ext', p.ext);
  if (p.int) q.set('int', p.int);
  if (p.project) q.set('project', p.project);
  if (p.help) q.set('help', '1');
  const s = q.toString();
  return s ? `${routes.calc}?${s}` : routes.calc;
}
