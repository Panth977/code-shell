import { svelte } from '@sveltejs/vite-plugin-svelte';
import { defineConfig } from 'vite';

// `CODESHELL_URL=http://127.0.0.1:8080 npm run dev` proxies the API (and terminal websockets) to a running backend.
const backend = process.env.CODESHELL_URL ?? 'http://127.0.0.1:8080';

export default defineConfig({
  // relative asset URLs: the UI works at / and under any path prefix a proxy adds (e.g. /x/codeshell/); the API and
  // websocket URLs are relative too (src/lib/api.ts)
  base: './',
  plugins: [svelte()],
  build: {
    outDir: '../internal/web/dist',
    emptyOutDir: true,
    target: 'es2022',
    chunkSizeWarningLimit: 1000,
  },
  server: { proxy: { '/api': { target: backend, ws: true, changeOrigin: true } } },
});
