import { describe, expect, it } from 'vitest'
import { splitExt, suggestName } from '../naming'

describe('splitExt', () => {
  it('按最后一个点拆成名字和扩展名', () => {
    expect(splitExt('照片.jpg')).toEqual({ base: '照片', ext: '.jpg' })
    expect(splitExt('a.b.c')).toEqual({ base: 'a.b', ext: '.c' })
    expect(splitExt('archive.tar.gz')).toEqual({ base: 'archive.tar', ext: '.gz' })
  })

  it('没有扩展名时 ext 是空串', () => {
    expect(splitExt('README')).toEqual({ base: 'README', ext: '' })
    // 点在开头（.gitignore）或结尾（name.）不算扩展名
    expect(splitExt('.gitignore')).toEqual({ base: '.gitignore', ext: '' })
    expect(splitExt('名字.')).toEqual({ base: '名字.', ext: '' })
  })
})

describe('suggestName', () => {
  it('同名时建议“名字 (1).扩展名”', () => {
    expect(suggestName('笔记.txt')).toBe('笔记 (1).txt')
    expect(suggestName('README')).toBe('README (1)')
    expect(suggestName('.gitignore')).toBe('.gitignore (1)')
  })

  it('已经是“名字 (n)”时接着往下数', () => {
    expect(suggestName('笔记 (1).txt')).toBe('笔记 (2).txt')
    expect(suggestName('a (3)')).toBe('a (4)')
    expect(suggestName('a (12).txt')).toBe('a (13).txt')
  })
})
