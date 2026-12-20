/// <reference types="vitest/config" />
import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'

// 开发联调：/api 与 /ca.crt 转发到本机跑的后端（默认 18080，和 webapp/e2e/serve.sh 的默认端口一致）。
// 端到端测试不经过这里，直接测编译好的后端程序，见 webapp/e2e。
const apiTarget = 'http://127.0.0.1:' + (process.env.NASWEB_API_PORT ?? '18080')

export default defineConfig({
  plugins: [vue()],
  server: {
    host: true,
    port: 5173,
    proxy: {
      '/api': apiTarget,
      '/ca.crt': apiTarget,
    },
  },
  test: {
    environment: 'happy-dom',
  },
})
