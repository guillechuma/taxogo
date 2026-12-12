import { svelte } from '@sveltejs/vite-plugin-svelte'
import { defineConfig } from 'vite'

const target = process.env.TAXOGO_DEV_ORIGIN
if (target && !/^http:\/\/127\.0\.0\.1:[0-9]+$/.test(target))
  throw Error('TAXOGO_DEV_ORIGIN must be the loopback origin printed by taxogo serve')

export default defineConfig({
  plugins: [svelte()],
  server: {
    host: '127.0.0.1',
    proxy: target ? { '/api/': { target, changeOrigin: true } } : undefined,
  },
  build: { outDir: '../internal/explorer/dist', emptyOutDir: true },
})
