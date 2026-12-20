/**
 * 极简 hash 路由：
 *   #/login  #/files/<逐段编码路径>  #/settings  #/install
 * 路径逐段 encodeURIComponent 后用 / 连接；根目录没有附加段。
 * 以前的 #/recent、#/trash 两个页面出于隐私去掉了；老地址打开时落到文件页。
 */
import { reactive } from 'vue'
import { decodePath, encodePath } from '../utils/path'
import { closeAllOverlays, historySettled, initOverlayHistory, overlayDepth } from '../utils/overlayHistory'
import { setNavKind } from '../utils/scrollMemory'

export type RouteName = 'login' | 'files' | 'settings' | 'install'

export interface AppState {
  name: RouteName
  /** 仅 files 路由使用：当前目录路径（已解码） */
  path: string
}

/** 解析 location.hash；无法识别（包括去掉的老地址）时落到文件页根目录 */
export function parseHash(hash: string): AppState {
  let h = hash.startsWith('#') ? hash.slice(1) : hash
  if (h !== '' && !h.startsWith('/')) h = '/' + h
  const rest = h.slice(1) // 形如 'files/a/b' 或 'login'
  const head = rest.split('/')[0] ?? ''
  switch (head) {
    case 'login':
      return { name: 'login', path: '' }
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

/**
 * 这次 hashchange 是不是 navigate 自己改地址引起的。
 * 它和浏览器的后退、前进走的是同一个事件（hashchange），要分开：后者才需要恢复滚动位置。
 */
let selfNav = false

function sync(): void {
  setNavKind(selfNav ? 'push' : 'traverse')
  selfNav = false
  applyHash(location.hash)
}

window.addEventListener('hashchange', sync)
initOverlayHistory()

function go(hash: string): void {
  setNavKind('push')
  applyHash(hash)
  if (location.hash !== hash) {
    selfNav = true
    location.hash = hash
  }
}

/**
 * 跳转（产生历史记录）。
 * 有浮层（预览、对话框、菜单、搜索）开着时，先把它们关干净、等它们的历史记录退掉，再改地址。
 * 不这样的话，新页面会压在浮层的记录后面，以后按返回会先回到一条“页面没变”的记录上。
 * 先同步更新 route 再改 hash：hashchange 是异步事件，若只依赖它，
 * 跳转后立刻挂载的视图会拿到旧路由（登录跳转时会导致列表不加载）。
 */
export function navigate(hash: string): void {
  if (overlayDepth() === 0 && historySettled()) {
    go(hash)
    return
  }
  void closeAllOverlays().then(() => go(hash))
}

/**
 * 替换当前记录（不产生历史记录），用于登录守卫重定向。同样先把浮层关干净。
 * 没有浮层时必须同步改掉 route：登录成功的那一下，文件页在路由更新之后才挂载，列表才会加载。
 */
export function replaceHash(hash: string): void {
  if (overlayDepth() === 0 && historySettled()) {
    doReplace(hash)
    return
  }
  void closeAllOverlays().then(() => doReplace(hash))
}

function doReplace(hash: string): void {
  setNavKind('push')
  applyHash(hash)
  if (location.hash === hash) return
  const url = new URL(location.href)
  url.hash = hash
  location.replace(url.toString())
}
