import { reactive } from 'vue'
import type { SortKey, SortOrder } from '../utils/sort'

export type ThemeMode = 'system' | 'light' | 'dark'
export type ViewMode = 'list' | 'grid'

const THEME_KEY = 'nasweb.theme'
const VIEW_KEY = 'nasweb.view'
const SORT_KEY = 'nasweb.sort'
const ORDER_KEY = 'nasweb.order'

function lsGet(key: string, allowed: readonly string[], dflt: string): string {
  try {
    const v = localStorage.getItem(key)
    return v !== null && allowed.includes(v) ? v : dflt
  } catch {
    return dflt
  }
}

function lsSet(key: string, v: string): void {
  try {
    localStorage.setItem(key, v)
  } catch {
    /* 忽略存储失败（隐私模式等） */
  }
}

/** 需要持久化的界面设置：主题、视图、排序 */
export const settings = reactive({
  theme: lsGet(THEME_KEY, ['system', 'light', 'dark'], 'system') as ThemeMode,
  view: lsGet(VIEW_KEY, ['list', 'grid'], 'list') as ViewMode,
  sort: lsGet(SORT_KEY, ['name', 'mtime', 'size'], 'name') as SortKey,
  order: lsGet(ORDER_KEY, ['asc', 'desc'], 'asc') as SortOrder,
})

const darkMq = typeof window !== 'undefined' && typeof window.matchMedia === 'function'
  ? window.matchMedia('(prefers-color-scheme: dark)')
  : null

/** 把当前主题落到 <html data-theme> 与 theme-color meta 上 */
export function applyTheme(): void {
  const resolved = settings.theme === 'system' ? (darkMq?.matches ? 'dark' : 'light') : settings.theme
  document.documentElement.dataset.theme = resolved
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) meta.setAttribute('content', resolved === 'dark' ? '#0f1115' : '#2f6fed')
}

export function setTheme(t: ThemeMode): void {
  settings.theme = t
  lsSet(THEME_KEY, t)
  applyTheme()
}

export function setView(v: ViewMode): void {
  settings.view = v
  lsSet(VIEW_KEY, v)
}

export function setSort(k: SortKey): void {
  settings.sort = k
  lsSet(SORT_KEY, k)
}

export function setOrder(o: SortOrder): void {
  settings.order = o
  lsSet(ORDER_KEY, o)
}

/** 应用启动时调用：应用主题并监听系统深色模式变化 */
export function initTheme(): void {
  applyTheme()
  darkMq?.addEventListener?.('change', () => {
    if (settings.theme === 'system') applyTheme()
  })
}
