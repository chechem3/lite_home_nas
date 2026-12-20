/// <reference types="vitest/config" />
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    host: true,
    port: 5173,
    // 如需本地联调后端，可打开下面的代理并把 target 改成后端地址：
    // proxy: { '/api': 'http://192.168.1.10:8080', '/ca.crt': 'http://192.168.1.10:8080' },
  },
  test: {
    environment: 'happy-dom',
  },
})
