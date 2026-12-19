import type { APIRoute } from 'astro';

// Dev-only: serves demo photos while API_MODE=fixtures. 404 in every other mode.
export const GET: APIRoute = async ({ params }) => {
  if ((process.env.API_MODE ?? 'http') !== 'fixtures') return new Response(null, { status: 404 });
  const file = `${params.file ?? ''}.jpg`;
  if (!/^[a-z0-9-]+\.jpg$/.test(file)) return new Response(null, { status: 404 });
  const { readFile } = await import('node:fs/promises');
  const { resolve } = await import('node:path');
  const root = resolve(process.env.GAUS_ROOT ?? resolve(process.cwd(), '..'));
  try {
    const body = await readFile(resolve(root, 'demo/media', file));
    return new Response(body, { headers: { 'content-type': 'image/jpeg', 'cache-control': 'no-store' } });
  } catch {
    return new Response(null, { status: 404 });
  }
};
