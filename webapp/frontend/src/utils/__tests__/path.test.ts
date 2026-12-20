import { describe, expect, it } from 'vitest'
import { baseName, decodePath, encodePath, isInsideOrSelf, joinPath, parentOf, segmentsOf } from '../path'

describe('encodePath / decodePath', () => {
  it('根目录编码与解码都是空串', () => {
    expect(encodePath('')).toBe('')
    expect(decodePath('')).toBe('')
  })

  it('多级中文路径逐段编码并保留 / 分隔', () => {
    expect(encodePath('照片/2026/旅行')).toBe(
      encodeURIComponent('照片') + '/' + encodeURIComponent('2026') + '/' + encodeURIComponent('旅行')
    )
  })

  it('含空格与特殊字符的名字被正确编码', () => {
    expect(encodePath('my docs/a&b/c+d.jpg')).toBe('my%20docs/a%26b/c%2Bd.jpg')
    expect(encodePath('名字#1/100%.txt')).toBe('%E5%90%8D%E5%AD%97%231/100%25.txt')
  })

  it('按 / 分段编码：普通分隔符原样保留', () => {
    expect(encodePath('a/b')).toBe('a/b')
    expect(encodePath('weird/name.jpg')).toBe('weird/name.jpg')
  })

  it('解码为编码的逆操作', () => {
    const paths = ['', '照片', '照片/2026', 'my docs/a&b/c+d.jpg', '音乐/流行/周杰伦 - 晴天.mp3']
    for (const p of paths) {
      expect(decodePath(encodePath(p))).toBe(p)
    }
  })

  it('解码 %2F 得到名字里的斜杠', () => {
    expect(decodePath('weird%2Fname.jpg')).toBe('weird/name.jpg')
  })

  it('非法 % 序列解码失败时保留原样而不抛异常', () => {
    expect(decodePath('a%zz/b')).toBe('a%zz/b')
  })
})

describe('joinPath / parentOf / baseName / segmentsOf', () => {
  it('joinPath 处理根目录与多级目录', () => {
    expect(joinPath('', 'a.jpg')).toBe('a.jpg')
    expect(joinPath('照片', 'a.jpg')).toBe('照片/a.jpg')
    expect(joinPath('照片/2026', '旅行')).toBe('照片/2026/旅行')
  })

  it('parentOf 返回父目录', () => {
    expect(parentOf('a/b/c.jpg')).toBe('a/b')
    expect(parentOf('a.jpg')).toBe('')
    expect(parentOf('')).toBe('')
    expect(parentOf('照片/旅行')).toBe('照片')
  })

  it('baseName 返回最后一段', () => {
    expect(baseName('a/b/c.jpg')).toBe('c.jpg')
    expect(baseName('a.jpg')).toBe('a.jpg')
    expect(baseName('照片/旅行')).toBe('旅行')
  })

  it('segmentsOf 拆分段落', () => {
    expect(segmentsOf('')).toEqual([])
    expect(segmentsOf('a')).toEqual(['a'])
    expect(segmentsOf('照片/2026/01')).toEqual(['照片', '2026', '01'])
  })

  it('isInsideOrSelf 判断目标是否在目录内', () => {
    expect(isInsideOrSelf('照片', '照片/2026')).toBe(true)
    expect(isInsideOrSelf('照片', '照片')).toBe(true)
    expect(isInsideOrSelf('照片', '照片机')).toBe(false)
    expect(isInsideOrSelf('照片', '其他/a')).toBe(false)
  })
})
