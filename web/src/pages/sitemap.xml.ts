import type { APIRoute } from 'astro';
import { getSettings } from '~/lib/api';

interface Entry { path: string; lastmod: string | null }

export const GET: APIRoute = async () => {
  const s = await getSettings();
  let entries: Entry[] = [];
  if (s.indexable) {
    const api = (process.env.API_INTERNAL_URL ?? 'http://127.0.0.1:8081').replace(/\/$/, '');
    const res = await fetch(`${api}/api/v1/sitemap`, { signal: AbortSignal.timeout(4000) });
    if (!res.ok) return new Response('sitemap unavailable', { status: 503 });
    entries = (await res.json()) as Entry[];
  }
  const esc = (x: string) => x.replace(/&/g, '&amp;').replace(/</g, '&lt;');
  const xml = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...entries.map((e) => `  <url><loc>${esc(s.siteUrl + e.path)}</loc>${e.lastmod ? `<lastmod>${e.lastmod.slice(0, 10)}</lastmod>` : ''}</url>`),
    '</urlset>',
    '',
  ].join('\n');
  return new Response(xml, { headers: { 'content-type': 'application/xml; charset=utf-8', 'cache-control': 'public, max-age=300' } });
};
