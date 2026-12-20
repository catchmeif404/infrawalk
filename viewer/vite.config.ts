import { defineConfig } from 'vite';

// The built viewer is embedded in the Go binary (internal/serve/dist).
// `npm run dev` proxies the API to a running `infrawalk serve`.
export default defineConfig({
  base: './',
  build: {
    rollupOptions: { input: ['index.html', 'world/index.html'] },
    outDir: '../internal/serve/dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 900,
  },
  server: {
    proxy: { '/api': 'http://127.0.0.1:4310' },
  },
});
