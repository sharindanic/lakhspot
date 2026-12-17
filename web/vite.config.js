import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Dev: run the Go server (https://localhost:8443) and `npm run dev`; the
// dev server forwards /api to it so cookies stay same-origin.
export default defineConfig({
  plugins: [svelte()],
  build: { target: 'es2022', assetsInlineLimit: 0 },
  optimizeDeps: { exclude: ['onnxruntime-web'] },
  server: {
    port: 5173,
    proxy: { '/api': { target: 'https://localhost:8443', secure: false, changeOrigin: false } },
  },
});
