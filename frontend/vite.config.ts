import tailwind from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react(), tailwind()],
  // WebKitGTK 2.40+ (Ubuntu 22.04 updates) and evergreen WebView2.
  build: { target: ['safari16.4', 'chrome111'], chunkSizeWarningLimit: 900 },
  test: { environment: 'jsdom', globals: false },
})
