/** 文件大小 / 时间 / 速度 / 百分比格式化 */

/** 字节数 → '1.5 KB'、'2 MB' 等；非法输入返回 '—' */
export function formatSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '—'
  if (bytes < 1024) return bytes + ' B'
  const units = ['KB', 'MB', 'GB', 'TB', 'PB']
  let v = bytes
  let u = -1
  do {
    v = v / 1024
    u++
  } while (v >= 1024 && u < units.length - 1)
  const s = v.toFixed(1).replace(/\.0$/, '')
  return s + ' ' + units[u]
}

function pad2(n: number): string {
  return n < 10 ? '0' + n : String(n)
}

/** RFC3339 → 本地时区 'YYYY-MM-DD HH:mm'；无效返回 '—' */
export function formatDate(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return (
    d.getFullYear() + '-' + pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) +
    ' ' + pad2(d.getHours()) + ':' + pad2(d.getMinutes())
  )
}

/** 字节/秒 → '1.5 MB/s'；非法或 0 返回空串 */
export function formatSpeed(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec <= 0) return ''
  return formatSize(bytesPerSec) + '/s'
}

/** 0~1 比例 → '42%'；超界按 0/100 处理 */
export function formatPercent(ratio: number): string {
  if (!Number.isFinite(ratio) || ratio <= 0) return '0%'
  return Math.min(100, Math.round(ratio * 100)) + '%'
}

/** 秒数 → '1:05'；满一小时 → '1:05:09'（视频播放器的进度用）。负数、读不出来的都算 0:00 */
export function formatClock(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return '0:00'
  const total = Math.floor(seconds)
  const h = Math.floor(total / 3600)
  const m = Math.floor((total % 3600) / 60)
  const s = total % 60
  return h > 0 ? `${h}:${pad2(m)}:${pad2(s)}` : `${m}:${pad2(s)}`
}

/**
 * 视频放不了、而且认出了编码时的话：“这个视频是 H.265 编码……”，后面跟一句哪些设备能放。
 * iPhone 拍的视频多半是 H.265，iPhone 自己能放，很多安卓手机和电脑放不了。
 * 这种编码没有配说明时返回空串，界面照旧用笼统的提示。
 */
const CODEC_HINTS: Record<string, string> = {
  'H.265': 'iPhone 和较新的安卓手机可以直接放。',
  'H.264': '换一个浏览器试试，电脑上可以用 VLC。',
  AV1: '要有比较新的浏览器才放得了。',
}

export function codecFailure(name: string): string {
  const hint = CODEC_HINTS[name]
  return hint ? `这个视频是 ${name} 编码，这台设备的浏览器放不了。${hint}` : ''
}
