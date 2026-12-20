import { reactive } from 'vue'

/** PWA 安装与 Service Worker 注册 */

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>
  userChoice?: Promise<{ outcome: string }>
}

export const install = reactive({
  /** 浏览器已触发 beforeinstallprompt，可以直接弹安装框 */
  available: false,
  installed: false,
})

let deferredPrompt: BeforeInstallPromptEvent | null = null

/** 在应用入口尽早调用，捕获安装事件 */
export function initInstallCapture(): void {
  window.addEventListener('beforeinstallprompt', (e: Event) => {
    e.preventDefault()
    deferredPrompt = e as BeforeInstallPromptEvent
    install.available = true
  })
  window.addEventListener('appinstalled', () => {
    deferredPrompt = null
    install.available = false
    install.installed = true
  })
}

/** 弹出浏览器安装框；成功触发返回 true */
export async function promptInstall(): Promise<boolean> {
  if (!deferredPrompt) return false
  try {
    await deferredPrompt.prompt()
    return true
  } catch {
    return false
  } finally {
    deferredPrompt = null
    install.available = false
  }
}

/** 是否以独立应用（主屏幕图标）方式运行 */
export function isStandalone(): boolean {
  const nav = navigator as Navigator & { standalone?: boolean }
  return window.matchMedia?.('(display-mode: standalone)').matches === true || nav.standalone === true
}

/** 是否 iOS / iPadOS（iPhone、iPad、iPod；含桌面形态的 iPad） */
export function isIos(): boolean {
  const ua = navigator.userAgent
  const iosLike = /iphone|ipad|ipod/i.test(ua)
  const ipadDesktop = navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1
  return iosLike || ipadDesktop
}

/** 仅在 HTTPS 或 localhost 环境注册 Service Worker */
export function registerSW(): void {
  if (!('serviceWorker' in navigator)) return
  const host = location.hostname
  const allowed = location.protocol === 'https:' || host === 'localhost' || host === '127.0.0.1'
  if (!allowed) return
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => {
      /* 注册失败不影响使用 */
    })
  })
}
