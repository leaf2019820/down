import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url))
    }
  },
  build: {
    // 直接输出到后端静态目录，Docker 构建时无需额外拷贝
    outDir: '../public',
    emptyOutDir: true,
    assetsDir: 'assets',
    chunkSizeWarningLimit: 900
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:3000',
      '/dav': 'http://127.0.0.1:3000'
    }
  }
})
