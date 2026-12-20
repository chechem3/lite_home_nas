import { createApp } from 'vue'
import App from './App.vue'
import { initInstallCapture, registerSW } from './utils/pwa'
import './styles/base.css'

// 尽早捕获 PWA 安装事件并注册 Service Worker（要在应用挂载前，避免事件丢失）
initInstallCapture()
registerSW()

createApp(App).mount('#app')
