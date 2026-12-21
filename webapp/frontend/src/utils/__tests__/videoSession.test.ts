import { beforeEach, describe, expect, it, vi } from 'vitest'
import { clearPosition, getPosition, getSpeed, savePosition, setSpeed } from '../videoSession'

describe('videoSession：记住看到哪里', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.restoreAllMocks()
  })

  it('每个视频各记各的，按路径分开', () => {
    expect(getPosition('/电影/a.mp4')).toBeNull()
    savePosition('/电影/a.mp4', 123.4)
    savePosition('/电影/b.mp4', 5)
    expect(getPosition('/电影/a.mp4')).toBe(123.4)
    expect(getPosition('/电影/b.mp4')).toBe(5)
    clearPosition('/电影/a.mp4')
    expect(getPosition('/电影/a.mp4')).toBeNull()
    expect(getPosition('/电影/b.mp4')).toBe(5)
  })

  it('存储里不出现路径和文件名，只有算出来的指纹', () => {
    savePosition('/私密/不能让人看到的片子.mp4', 10)
    const dump = JSON.stringify(localStorage)
    expect(dump).not.toContain('私密')
    expect(dump).not.toContain('不能让人看到')
    expect(dump).not.toContain('mp4')
    expect(getPosition('/私密/不能让人看到的片子.mp4')).toBe(10)
    // 换一个字符就是另一个视频
    savePosition('/私密/不能让人看到的片子2.mp4', 20)
    expect(getPosition('/私密/不能让人看到的片子.mp4')).toBe(10)
    expect(getPosition('/私密/不能让人看到的片子2.mp4')).toBe(20)
  })

  it('最多记 500 个，超了丢掉最久没看的', () => {
    let now = 1_000_000
    vi.spyOn(Date, 'now').mockImplementation(() => now)
    for (let i = 0; i < 500; i++) savePosition(`/视频/${i}.mp4`, i)
    // 第 0 个又看了一遍：它成了最近看过的
    now += 1000
    savePosition('/视频/0.mp4', 0.5)
    now += 1000
    savePosition('/视频/新的.mp4', 1)
    expect(getPosition('/视频/0.mp4')).toBe(0.5)
    expect(getPosition('/视频/新的.mp4')).toBe(1)
    // 最久没看的第 1 个被挤掉了，别的还在
    expect(getPosition('/视频/1.mp4')).toBeNull()
    expect(getPosition('/视频/2.mp4')).toBe(2)
    expect(getPosition('/视频/499.mp4')).toBe(499)
  })

  it('存储坏了（以前版本留下的、或者被改过）也不报错，当没记过', () => {
    localStorage.setItem('nasweb.video.pos', '不是 JSON')
    expect(getPosition('/a.mp4')).toBeNull()
    savePosition('/a.mp4', 3)
    expect(getPosition('/a.mp4')).toBe(3)
  })
})

describe('videoSession：上次的倍速', () => {
  beforeEach(() => localStorage.clear())

  it('默认 1 倍；选过一次就记住，换一个视频也沿用', () => {
    expect(getSpeed()).toBe(1)
    setSpeed(1.5)
    expect(getSpeed()).toBe(1.5)
    setSpeed(0.75)
    expect(getSpeed()).toBe(0.75)
  })

  it('六档以外的值不认，回到 1 倍', () => {
    localStorage.setItem('nasweb.video.speed', '3')
    expect(getSpeed()).toBe(1)
    localStorage.setItem('nasweb.video.speed', '快')
    expect(getSpeed()).toBe(1)
  })
})
