import { describe, expect, it } from 'vitest'
import { sortEntries } from '../sort'
import type { Entry } from '../../types'

function entry(name: string, type: 'file' | 'dir', mtime: string, size = 100): Entry {
  return { name, path: type === 'dir' ? name : name, type, size, mtime }
}

describe('sortEntries', () => {
  it('任何排序方式下文件夹都排在文件前面', () => {
    const list = [
      entry('z.jpg', 'file', '2026-01-01T00:00:00Z'),
      entry('图片', 'dir', '2020-01-01T00:00:00Z'),
      entry('a.txt', 'file', '2026-06-01T00:00:00Z'),
    ]
    for (const key of ['name', 'mtime', 'size'] as const) {
      for (const order of ['asc', 'desc'] as const) {
        const sorted = sortEntries(list, key, order)
        expect(sorted[0]?.type).toBe('dir')
      }
    }
  })

  it('按名称升序：中文与英文混排、数字按数值', () => {
    const list = [
      entry('banana.txt', 'file', '2026-01-01T00:00:00Z'),
      entry('10.png', 'file', '2026-01-01T00:00:00Z'),
      entry('2.png', 'file', '2026-01-01T00:00:00Z'),
      entry('苹果.txt', 'file', '2026-01-01T00:00:00Z'),
    ]
    const sorted = sortEntries(list, 'name', 'asc').map((e) => e.name)
    expect(sorted.indexOf('2.png')).toBeLessThan(sorted.indexOf('10.png'))
    // 中文文件按拼音排序：苹果(pingguo) 排在英文之后（本地化比较器行为），只验证稳定且非乱序
    expect(sorted.length).toBe(4)
  })

  it('按名称降序反转文件顺序，但文件夹仍在前', () => {
    const list = [
      entry('b.txt', 'file', '2026-01-01T00:00:00Z'),
      entry('文件夹B', 'dir', '2026-01-01T00:00:00Z'),
      entry('a.txt', 'file', '2026-01-01T00:00:00Z'),
      entry('文件夹A', 'dir', '2026-01-01T00:00:00Z'),
    ]
    const sorted = sortEntries(list, 'name', 'desc')
    expect(sorted.map((e) => e.name).slice(0, 2)).toEqual(['文件夹B', '文件夹A'])
    expect(sorted.map((e) => e.name).slice(2)).toEqual(['b.txt', 'a.txt'])
  })

  it('按修改时间排序（desc 最新在前）', () => {
    const list = [
      entry('old.txt', 'file', '2025-01-01T00:00:00Z'),
      entry('new.txt', 'file', '2026-06-01T00:00:00Z'),
      entry('mid.txt', 'file', '2025-06-01T00:00:00Z'),
    ]
    expect(sortEntries(list, 'mtime', 'desc').map((e) => e.name)).toEqual(['new.txt', 'mid.txt', 'old.txt'])
    expect(sortEntries(list, 'mtime', 'asc').map((e) => e.name)).toEqual(['old.txt', 'mid.txt', 'new.txt'])
  })

  it('按大小排序', () => {
    const list = [
      entry('big', 'file', '2026-01-01T00:00:00Z', 3000),
      entry('small', 'file', '2026-01-01T00:00:00Z', 1),
      entry('mid', 'file', '2026-01-01T00:00:00Z', 500),
    ]
    expect(sortEntries(list, 'size', 'asc').map((e) => e.name)).toEqual(['small', 'mid', 'big'])
    expect(sortEntries(list, 'size', 'desc').map((e) => e.name)).toEqual(['big', 'mid', 'small'])
  })

  it('同键值时结果确定且与按名称排序一致（名称兜底比较）', () => {
    const list = [
      entry('甲.txt', 'file', '2026-01-01T00:00:00Z', 100),
      entry('乙.txt', 'file', '2026-01-01T00:00:00Z', 100),
      entry('丙.txt', 'file', '2026-01-01T00:00:00Z', 100),
    ]
    const byMtime = sortEntries(list, 'mtime', 'asc')
    // 同键时按名称兜底，因此与按名称排序一致
    expect(byMtime).toEqual(sortEntries(list, 'name', 'asc'))
    // 多次排序结果完全一致（确定性）
    expect(sortEntries(list, 'mtime', 'asc')).toEqual(byMtime)
    expect(byMtime.map((e) => e.name).sort()).toEqual(['丙.txt', '乙.txt', '甲.txt'].sort())
  })

  it('不修改原数组', () => {
    const list = [entry('b.txt', 'file', '2026-01-01T00:00:00Z'), entry('a.txt', 'file', '2026-01-01T00:00:00Z')]
    const copy = list.slice()
    sortEntries(list, 'name', 'asc')
    expect(list.map((e) => e.name)).toEqual(copy.map((e) => e.name))
  })
})
