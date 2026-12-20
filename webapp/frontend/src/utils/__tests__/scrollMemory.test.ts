import { beforeEach, describe, expect, it } from 'vitest'
import { rememberScroll, resetScrollMemoryForTest, restoreY, setNavKind } from '../scrollMemory'

describe('scrollMemory', () => {
  beforeEach(() => resetScrollMemoryForTest())

  it('新进入一个文件夹时从顶部开始，哪怕它以前看过', () => {
    rememberScroll('照片', 800)
    setNavKind('push')
    expect(restoreY('照片')).toBeNull()
  })

  it('返回或前进时回到离开时的位置；没记过的从顶部开始', () => {
    rememberScroll('照片', 800)
    setNavKind('traverse')
    expect(restoreY('照片')).toBe(800)
    expect(restoreY('文档')).toBeNull()
  })

  it('以最后一次离开时的位置为准', () => {
    setNavKind('traverse')
    rememberScroll('a', 100)
    rememberScroll('a', 450)
    expect(restoreY('a')).toBe(450)
  })

  it('不合法的位置不记', () => {
    rememberScroll('a', -5)
    rememberScroll('b', Number.NaN)
    expect(restoreY('a')).toBeNull()
    expect(restoreY('b')).toBeNull()
  })

  it('最多记 200 个文件夹，超了丢掉最久没碰过的', () => {
    setNavKind('traverse')
    for (let i = 0; i < 200; i++) rememberScroll('dir-' + i, i)
    rememberScroll('one-more', 1)
    expect(restoreY('dir-0')).toBeNull()
    expect(restoreY('dir-1')).toBe(1)
    expect(restoreY('one-more')).toBe(1)
  })
})
