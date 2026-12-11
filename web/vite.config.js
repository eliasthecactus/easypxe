import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'

// "npm run dev" proxies the API to a running easypxe (EASYPXE_DEV_API).
export default defineConfig({
  plugins: [svelte()],
  build: { outDir: 'dist', emptyOutDir: true, assetsInlineLimit: 0 },
  server: {
    proxy: {
      '/api': { target: process.env.EASYPXE_DEV_API || 'https://localhost:8443', secure: false, changeOrigin: false },
    },
  },
})
