import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The backend embeds the build output, so build straight into its web package.
// In dev, /api is proxied to a real backend (default: the Compose stack on :8080).
const backend = process.env.BACKEND_URL ?? 'http://localhost:8080'

export default defineConfig({
  plugins: [react()],
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: false, // keep the tracked .gitkeep
  },
  server: {
    proxy: { '/api': { target: backend, changeOrigin: false } },
  },
})
