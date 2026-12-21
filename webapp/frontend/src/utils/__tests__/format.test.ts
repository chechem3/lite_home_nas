import { describe, expect, it } from 'vitest'
import { codecFailure, formatClock, formatDate, formatPercent, formatSize, formatSpeed } from '../format'

describe('formatSize', () => {
  it('字节与边界', () => {
    expect(formatSize(0)).toBe('0 B')
    expect(formatSize(999)).toBe('999 B')
    expect(formatSize(1024)).toBe('1 KB')
    expect(formatSize(1536)).toBe('1.5 KB')
  })

  it('MB / GB / TB', () => {
    expect(formatSize(1024 * 1024)).toBe('1 MB')
    expect(formatSize(1.5 * 1024 * 1024)).toBe('1.5 MB')
    expect(formatSize(1024 ** 3)).toBe('1 GB')
    expect(formatSize(2.25 * 1024 ** 3)).toBe('2.3 GB')
    expect(formatSize(1024 ** 4)).toBe('1 TB')
  })

  it('非法输入', () => {
    expect(formatSize(-1)).toBe('—')
    expect(formatSize(NaN)).toBe('—')
  })
})

describe('formatDate', () => {
  it('按本地时区输出 YYYY-MM-DD HH:mm', () => {
    const iso = '2026-12-20T12:34:56+08:00'
    const d = new Date(iso)
    const expected =
      d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0') +
      ' ' + String(d.getHours()).padStart(2, '0') + ':' + String(d.getMinutes()).padStart(2, '0')
    expect(formatDate(iso)).toBe(expected)
  })

  it('无效时间返回 —', () => {
    expect(formatDate('not-a-date')).toBe('—')
  })
})

describe('formatSpeed / formatPercent', () => {
  it('速度带 /s 后缀', () => {
    expect(formatSpeed(1024 * 1024)).toBe('1 MB/s')
    expect(formatSpeed(0)).toBe('')
    expect(formatSpeed(-5)).toBe('')
  })

  it('百分比四舍五入并封顶', () => {
    expect(formatPercent(0)).toBe('0%')
    expect(formatPercent(0.423)).toBe('42%')
    expect(formatPercent(1)).toBe('100%')
    expect(formatPercent(2)).toBe('100%')
    expect(formatPercent(NaN)).toBe('0%')
  })
})

describe('formatClock', () => {
  it('秒数写成 m:ss，满一小时写成 h:mm:ss', () => {
    expect(formatClock(0)).toBe('0:00')
    expect(formatClock(65.9)).toBe('1:05')
    expect(formatClock(599)).toBe('9:59')
    expect(formatClock(600)).toBe('10:00')
    expect(formatClock(3909)).toBe('1:05:09')
  })

  it('读不出来时长（无穷大、负数）时是 0:00', () => {
    expect(formatClock(Infinity)).toBe('0:00')
    expect(formatClock(NaN)).toBe('0:00')
    expect(formatClock(-3)).toBe('0:00')
  })
})

describe('codecFailure', () => {
  it('认出的编码说清楚是哪种、哪些设备能放', () => {
    expect(codecFailure('H.265')).toBe('这个视频是 H.265 编码，这台设备的浏览器放不了。iPhone 和较新的安卓手机可以直接放。')
    expect(codecFailure('H.264')).toContain('H.264')
  })
  it('没配说明的、认不出的：交回空串，界面用笼统的提示', () => {
    expect(codecFailure('s263')).toBe('')
    expect(codecFailure('')).toBe('')
  })
})
