// @ts-check
import { defineConfig } from 'astro/config';
import node from '@astrojs/node';

const API = process.env.API_INTERNAL_URL || 'http://127.0.0.1:8081';

// GAUS public site. Server-rendered so catalog data from the Go API is always
// present in the first HTML response and managers never need a rebuild.
export default defineConfig({
  output: 'server',
  adapter: node({ mode: 'standalone' }),
  site: process.env.SITE_URL || 'http://localhost:8080',
  trailingSlash: 'always',
  // Astro 7 defaults to 'jsx' whitespace rules, which drop spaces between inline
  // elements written on separate lines. Russian copy relies on them.
  compressHTML: true,
  build: { inlineStylesheets: 'always', format: 'directory' },
  devToolbar: { enabled: false },
  server: { host: '0.0.0.0', port: 4321 },
  vite: {
    server: {
      proxy: {
        '/api/': { target: API, changeOrigin: false },
        '/admin': { target: API, changeOrigin: false },
        '/media/': { target: API, changeOrigin: false },
      },
    },
    build: { assetsInlineLimit: 0 },
  },
});
