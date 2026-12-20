import { describe, expect, it } from 'vitest'
import { DEFAULT_PART_SIZE, planChunks } from '../uploadPlan'

const MB = 1024 * 1024

describe('planChunks', () => {
  it('空文件：一个空的 done 分片', () => {
    expect(planChunks(0, 0)).toEqual([{ start: 0, end: 0, done: true }])
  })

  it('小于一片：单分片即 done', () => {
    expect(planChunks(1024, 0)).toEqual([{ start: 0, end: 1024, done: true }])
  })

  it('正好整除 8MB：单分片', () => {
    expect(planChunks(8 * MB, 0)).toEqual([{ start: 0, end: 8 * MB, done: true }])
  })

  it('8MB+1：两片，最后一片 done', () => {
    expect(planChunks(8 * MB + 1, 0)).toEqual([
      { start: 0, end: 8 * MB, done: false },
      { start: 8 * MB, end: 8 * MB + 1, done: true },
    ])
  })

  it('多片覆盖整个文件且无缝', () => {
    const size = 20 * MB
    const chunks = planChunks(size, 0)
    expect(chunks.length).toBe(3)
    expect(chunks[0]).toEqual({ start: 0, end: 8 * MB, done: false })
    expect(chunks[1]).toEqual({ start: 8 * MB, end: 16 * MB, done: false })
    expect(chunks[2]).toEqual({ start: 16 * MB, end: 20 * MB, done: true })
  })

  it('续传：从已有偏移继续分片', () => {
    const chunks = planChunks(20 * MB, 5 * MB)
    expect(chunks[0]).toEqual({ start: 5 * MB, end: 13 * MB, done: false })
    expect(chunks[1]).toEqual({ start: 13 * MB, end: 20 * MB, done: true })
  })

  it('续传偏移正好等于已传整片（8MB 边界）', () => {
    const chunks = planChunks(20 * MB, 8 * MB)
    expect(chunks[0]).toEqual({ start: 8 * MB, end: 16 * MB, done: false })
    expect(chunks[1]).toEqual({ start: 16 * MB, end: 20 * MB, done: true })
  })

  it('已传完但未确认完成：返回一个 done 分片用于确认', () => {
    expect(planChunks(8 * MB, 8 * MB)).toEqual([{ start: 8 * MB, end: 8 * MB, done: true }])
  })

  it('支持自定义分片大小', () => {
    expect(planChunks(10, 0, 4)).toEqual([
      { start: 0, end: 4, done: false },
      { start: 4, end: 8, done: false },
      { start: 8, end: 10, done: true },
    ])
  })

  it('非法入参抛 RangeError', () => {
    expect(() => planChunks(10, 11)).toThrow(RangeError)
    expect(() => planChunks(10, -1)).toThrow(RangeError)
    expect(() => planChunks(-5, 0)).toThrow(RangeError)
  })

  it('默认分片大小是 8MB', () => {
    expect(DEFAULT_PART_SIZE).toBe(8 * 1024 * 1024)
  })
})
