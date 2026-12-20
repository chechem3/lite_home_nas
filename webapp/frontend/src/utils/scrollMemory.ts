/**
 * 每个文件夹离开时的滚动位置。回到看过的文件夹（返回、前进）时回到离开的位置；新进入一个文件夹时从顶部开始。
 * 只记在内存里：关掉页面就没了，不占存储，也不会把浏览痕迹留在手机上。
 */

export type NavKind = 'push' | 'traverse'

/** 最多记这么多 个文件夹，超了丢掉最早记的 */
const LIMIT = 200

const positions = new Map<string, number>()
let lastKind: NavKind = 'traverse'

/** 记下 path 这个文件夹离开时的滚动位置 */
export function rememberScroll(path: string, y: number): void {
  if (!Number.isFinite(y) || y < 0) return
  // 重新设置时排到最后：丢的时候先丢最久没碰过的
  positions.delete(path)
  positions.set(path, y)
  if (positions.size > LIMIT) {
    const oldest = positions.keys().next().value
    if (oldest !== undefined) positions.delete(oldest)
  }
}

/** 路由每跳转一次就更新：push 是点开了新的地方，traverse 是返回或前进 */
export function setNavKind(kind: NavKind): void {
  lastKind = kind
}

export function navKind(): NavKind {
  return lastKind
}

/**
 * 进入 path 这个文件夹时该滚到哪里：回到看过的文件夹用离开时的位置，否则返回 null（从顶部开始）。
 */
export function restoreY(path: string, kind: NavKind = lastKind): number | null {
  if (kind !== 'traverse') return null
  const y = positions.get(path)
  return y === undefined ? null : y
}

export function forgetScroll(path: string): void {
  positions.delete(path)
}

/** 测试用 */
export function resetScrollMemoryForTest(): void {
  positions.clear()
  lastKind = 'traverse'
}
