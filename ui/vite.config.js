import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The browser calls the Go API directly (see ui/src/api.js); no proxy.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    allowedHosts: ['.trycloudflare.com'], // HTTPS tunnels, to try notifications on a phone (README)
    watch: { usePolling: true }, // file change detection inside Docker
  },
})
