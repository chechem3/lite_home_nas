/**
 * 视频播放器在这台设备的浏览器里记住的两样东西：每个视频看到哪里（续播）、上次选的倍速。
 * 只存在浏览器里，不进网盘、不上传。清除网站数据就没了。
 */

const POS_KEY = 'nasweb.video.pos'
const SPEED_KEY = 'nasweb.video.speed'
/** 最多记多少个视频的位置，超了丢掉最久没看的 */
const MAX_ITEMS = 500

/** 倍速的六档 */
export const SPEEDS = [0.5, 0.75, 1, 1.25, 1.5, 2] as const

interface PosItem {
  /** 看到第几秒 */
  t: number
  /** 最后一次记它的时间，用来决定丢掉谁 */
  at: number
}
type PosMap = Record<string, PosItem>

function readJSON(key: string): unknown {
  try {
    return JSON.parse(localStorage.getItem(key) ?? 'null')
  } catch {
    return null
  }
}

function write(key: string, value: string): void {
  try {
    localStorage.setItem(key, value)
  } catch {
    /* 浏览器不让存（隐私模式、空间满了）：续播不了而已，不碍事 */
  }
}

function loadPositions(): PosMap {
  const v = readJSON(POS_KEY)
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as PosMap) : {}
}

/**
 * 路径的“指纹”：16 位十六进制。存储里只写指纹、不写路径和文件名，
 * 和去掉“最近”是同一个考虑——别人拿到这台手机，也看不出看过什么。
 * 不是为了防篡改，只求不同的路径几乎不会撞在一起。
 */
export function fingerprint(path: string): string {
  let h1 = 0x811c9dc5
  let h2 = 0x01000193
  for (let i = 0; i < path.length; i++) {
    const c = path.charCodeAt(i)
    h1 = Math.imul(h1 ^ c, 0x01000193) >>> 0
    h2 = Math.imul(h2 ^ ((c + i * 131) & 0xffff), 0x5bd1e995) >>> 0
  }
  return h1.toString(16).padStart(8, '0') + h2.toString(16).padStart(8, '0')
}

/** 这个视频上次看到第几秒；没记过是 null */
export function getPosition(path: string): number | null {
  const item = loadPositions()[fingerprint(path)]
  return typeof item?.t === 'number' && item.t > 0 ? item.t : null
}

export function savePosition(path: string, seconds: number): void {
  const map = loadPositions()
  map[fingerprint(path)] = { t: seconds, at: Date.now() }
  const keys = Object.keys(map)
  if (keys.length > MAX_ITEMS) {
    keys.sort((a, b) => map[a].at - map[b].at)
    for (const k of keys.slice(0, keys.length - MAX_ITEMS)) delete map[k]
  }
  write(POS_KEY, JSON.stringify(map))
}

export function clearPosition(path: string): void {
  const map = loadPositions()
  delete map[fingerprint(path)]
  write(POS_KEY, JSON.stringify(map))
}

/** 上次选的倍速；没选过、或者存的值不在六档里，都是 1 倍 */
export function getSpeed(): number {
  const v = Number(readJSON(SPEED_KEY) ?? localStorage.getItem(SPEED_KEY))
  return (SPEEDS as readonly number[]).includes(v) ? v : 1
}

export function setSpeed(speed: number): void {
  write(SPEED_KEY, String(speed))
}
