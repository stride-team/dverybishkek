/**
 * Response headers for every Astro response. Owner: lead.
 * Security headers, HTML caching policy and permanent redirects.
 */
import { defineMiddleware } from 'astro:middleware';

const REDIRECTS: Record<string, string> = {
  // Every GAUS door is armoured: the query lives on the main catalog, no duplicate page.
  '/catalog/bronirovannye/': '/catalog/',
};

export const onRequest = defineMiddleware(async (ctx, next) => {
  const to = REDIRECTS[ctx.url.pathname];
  if (to) return ctx.redirect(to + ctx.url.search, 301);

  const res = await next();
  const h = res.headers;
  h.set('X-Content-Type-Options', 'nosniff');
  h.set('Referrer-Policy', 'strict-origin-when-cross-origin');
  h.set('X-Frame-Options', 'SAMEORIGIN');
  h.set('Permissions-Policy', 'camera=(), microphone=(), geolocation=(), payment=(), usb=()');
  h.set('Cross-Origin-Opener-Policy', 'same-origin');
  h.set(
    'Content-Security-Policy',
    [
      "default-src 'self'",
      "img-src 'self' data: blob:",
      "style-src 'self' 'unsafe-inline'",
      "script-src 'self' 'unsafe-inline'",
      "font-src 'self'",
      "connect-src 'self'",
      "frame-ancestors 'self'",
      "base-uri 'self'",
      "form-action 'self'",
      "object-src 'none'",
    ].join('; '),
  );
  const type = h.get('content-type') ?? '';
  if (type.includes('text/html') && !h.has('Cache-Control')) {
    h.set('Cache-Control', 'public, max-age=0, must-revalidate');
  }
  return res;
});
