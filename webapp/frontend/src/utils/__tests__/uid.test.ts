import { describe, expect, it } from 'vitest'
import { genUid } from '../uid'

describe('genUid', () => {
  it('默认长度 16 且只含 [A-Za-z0-9_-]', () => {
    const uid = genUid()
    expect(uid).toHaveLength(16)
    expect(uid).toMatch(/^[A-Za-z0-9_-]{16}$/)
  })

  it('支持自定义长度', () => {
    expect(genUid(8)).toHaveLength(8)
    expect(genUid(24)).toMatch(/^[A-Za-z0-9_-]{24}$/)
    expect(genUid(0)).toHaveLength(1)
  })

  it('多次生成互不相同', () => {
    const seen = new Set<string>()
    for (let i = 0; i < 200; i++) seen.add(genUid())
    expect(seen.size).toBe(200)
  })
})
