import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// In development, /api calls go to the local Go server. In production,
// vercel.json rewrites /api to Render, so the browser always sees one origin
// and the session cookie can stay httpOnly + SameSite=Lax.
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
