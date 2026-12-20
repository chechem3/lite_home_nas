import { describe, expect, it } from 'vitest'
import { detectEol, fromLf, toLf } from '../text'

describe('换行符', () => {
  it('读进来时统一成 \\n，保存时能原样换回去', () => {
    const windows = '第一行\r\n第二行\r\n'
    expect(toLf(windows)).toBe('第一行\n第二行\n')
    expect(fromLf(toLf(windows), detectEol(windows))).toBe(windows)
  })

  it('按出现得多的那种判断文件用的换行符', () => {
    expect(detectEol('a\r\nb\r\nc')).toBe('\r\n')
    expect(detectEol('a\nb\nc')).toBe('\n')
    expect(detectEol('a\r\nb\nc\nd')).toBe('\n')
    expect(detectEol('没有换行符')).toBe('\n')
    // 孤立的 \r（老式 Mac 的写法）不算在内，也不动它
    expect(detectEol('a\rb')).toBe('\n')
    expect(toLf('a\rb\r\nc')).toBe('a\rb\nc')
  })

  it('改动以后再换回去：新增的行也跟着文件的换行符走', () => {
    const eol = detectEol('a\r\nb\r\n')
    expect(fromLf('a\nb\n新加的一行\n', eol)).toBe('a\r\nb\r\n新加的一行\r\n')
  })
})
