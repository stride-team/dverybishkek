import type { APIRoute } from 'astro';
import { getSettings } from '~/lib/api';

export const GET: APIRoute = async () => {
  const s = await getSettings();
  const body = s.indexable
    ? [
        'User-agent: *',
        'Allow: /',
        // Service pages, filters and sorting stay crawlable: they carry meta noindex and canonical,
        // which a crawler can only read if the URL is not blocked here.
        'Disallow: /admin',
        'Disallow: /api/',
        '',
        `Sitemap: ${s.siteUrl}/sitemap.xml`,
        '',
      ].join('\n')
    : ['# Demo / preview environment: closed for indexing', 'User-agent: *', 'Disallow: /', ''].join('\n');
  return new Response(body, { headers: { 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'public, max-age=300' } });
};
