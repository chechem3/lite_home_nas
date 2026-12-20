/**
 * 极简 hash 路由：
 *   #/login  #/files/<逐段编码路径>  #/recent  #/trash  #/settings  #/install
 * 路径逐段 encodeURIComponent 后用 / 连接；根目录没有附加段。
 */
import { reactive } from 'vue'
import { decodePath, encodePath } from '../utils/path'

export type RouteName = 'login' | 'files' | 'recent' | 'trash' | 'settings' | 'install'

export interface AppState {
  name: RouteName
  /** 仅 files 路由使用：当前目录路径（已解码） */
  path: string
}

/** 解析 location.hash；无法识别时落到文件页根目录 */
export function parseHash(hash: string): AppState {
  let h = hash.startsWith('#') ? hash.slice(1) : hash
  if (h !== '' && !h.startsWith('/')) h = '/' + h
  const rest = h.slice(1) // 形如 'files/a/b' 或 'login'
  const head = rest.split('/')[0] ?? ''
  switch (head) {
    case 'login':
      return { name: 'login', path: '' }
    case 'recent':
      return { name: 'recent', path: '' }
    case 'trash':
      return { name: 'trash', path: '' }
    case 'settings':
      return { name: 'settings', path: '' }
    case 'install':
      return { name: 'install', path: '' }
    case 'files': {
      const sub = rest.slice('files'.length)
      const encoded = sub.startsWith('/') ? sub.slice(1) : sub
      return { name: 'files', path: decodePath(encoded) }
    }
    default:
      return { name: 'files', path: '' }
  }
}

/** 生成文件页的 hash；根目录不带附加段 */
export function filesHash(path: string): string {
  const e = encodePath(path)
  return e === '' ? '#/files' : '#/files/' + e
}

export const route = reactive<AppState>(parseHash(location.hash))

function applyHash(hash: string): void {
  Object.assign(route, parseHash(hash))
}

function sync(): void {
  applyHash(location.hash)
}

window.addEventListener('hashchange', sync)

/**
 * 跳转（产生历史记录）。
 * 先同步更新 route 再改 hash：hashchange 是异步事件，若只依赖它，
 * 跳转后立刻挂载的视图会拿到旧路由（登录跳转时会导致列表不加载）。
 */
export function navigate(hash: string): void {
  applyHash(hash)
  if (location.hash !== hash) location.hash = hash
}

/** 替换当前记录（不产生历史记录），用于登录守卫重定向 */
export function replaceHash(hash: string): void {
  applyHash(hash)
  if (location.hash === hash) return
  const url = new URL(location.href)
  url.hash = hash
  location.replace(url.toString())
}
