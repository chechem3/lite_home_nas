import { describe, expect, it } from 'vitest'
import { filesHash, parseHash } from '../index'

describe('parseHash', () => {
  it('空 hash 与未知路由都落到文件页根目录', () => {
    expect(parseHash('')).toEqual({ name: 'files', path: '' })
    expect(parseHash('#')).toEqual({ name: 'files', path: '' })
    expect(parseHash('#/whatever')).toEqual({ name: 'files', path: '' })
  })

  it('解析各固定路由', () => {
    expect(parseHash('#/login')).toEqual({ name: 'login', path: '' })
    expect(parseHash('#/settings')).toEqual({ name: 'settings', path: '' })
    expect(parseHash('#/install')).toEqual({ name: 'install', path: '' })
  })

  it('去掉的“最近”“回收站”的老地址落到文件页根目录', () => {
    for (const hash of ['#/recent', '#/trash', '#/recent/x', '#/TRASH']) {
      expect(parseHash(hash)).toEqual({ name: 'files', path: '' })
    }
  })

  it('解析文件页路径（逐段解码）', () => {
    const hash = '#/files/' + encodeURIComponent('照片') + '/' + encodeURIComponent('2026')
    expect(parseHash(hash)).toEqual({ name: 'files', path: '照片/2026' })
  })

  it('解析含空格的路径', () => {
    expect(parseHash('#/files/my%20docs')).toEqual({ name: 'files', path: 'my docs' })
  })

  it('解析名字里带斜杠（%2F）的路径', () => {
    expect(parseHash('#/files/weird%2Fname.jpg')).toEqual({ name: 'files', path: 'weird/name.jpg' })
  })

  it('#/files 本身表示根目录', () => {
    expect(parseHash('#/files')).toEqual({ name: 'files', path: '' })
    expect(parseHash('#/files/')).toEqual({ name: 'files', path: '' })
  })
})

describe('filesHash', () => {
  it('根目录生成 #/files', () => {
    expect(filesHash('')).toBe('#/files')
  })

  it('多级中文路径逐段编码', () => {
    expect(filesHash('照片/2026')).toBe('#/files/%E7%85%A7%E7%89%87/2026')
  })

  it('与 parseHash 构成往返', () => {
    const paths = ['', 'a', '照片/2026/旅行', 'my docs/a&b.jpg', '音乐/周杰伦 - 晴天.mp3']
    for (const p of paths) {
      expect(parseHash(filesHash(p)).path).toBe(p)
      expect(parseHash(filesHash(p)).name).toBe('files')
    }
  })
})
