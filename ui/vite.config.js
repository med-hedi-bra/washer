import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The browser calls /api/...; Vite forwards it to the API container
// (api:8080 on the Docker network) with the /api prefix removed.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    watch: { usePolling: true }, // file change detection inside Docker
    proxy: {
      '/api': {
        target: process.env.API_URL || 'http://api:8080',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/api/, ''),
      },
    },
  },
})
