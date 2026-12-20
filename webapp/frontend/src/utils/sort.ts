import type { Entry } from '../types'

export type SortKey = 'name' | 'mtime' | 'size'
export type SortOrder = 'asc' | 'desc'

const collator = new Intl.Collator(['zh-Hans-CN', 'en'], { numeric: true, sensitivity: 'base' })

/**
 * 排序条目：文件夹始终排在文件前面，之后按指定键、指定方向排序。
 * 同键时按名称稳定排序，中文按拼音/Unicode 归并处理。
 */
export function sortEntries(entries: Entry[], key: SortKey, order: SortOrder): Entry[] {
  const arr = entries.slice()
  const dirRank = (e: Entry): number => (e.type === 'dir' ? 0 : 1)
  const sign = order === 'desc' ? -1 : 1
  arr.sort((a, b) => {
    const d = dirRank(a) - dirRank(b)
    if (d !== 0) return d
    let c: number
    if (key === 'name') {
      c = collator.compare(a.name, b.name)
    } else if (key === 'mtime') {
      c = new Date(a.mtime).getTime() - new Date(b.mtime).getTime()
    } else {
      c = a.size - b.size
    }
    if (c !== 0) return sign * c
    return collator.compare(a.name, b.name)
  })
  return arr
}
