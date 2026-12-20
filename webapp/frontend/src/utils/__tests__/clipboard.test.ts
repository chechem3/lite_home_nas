import { afterEach, describe, expect, it, vi } from 'vitest'
import { copyText } from '../clipboard'

describe('copyText', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('HTTPS 下用浏览器自带的剪贴板接口', async () => {
    const writeText = vi.fn(async () => undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
    Object.defineProperty(window, 'isSecureContext', { value: true, configurable: true })
    await copyText('/照片/2026')
    expect(writeText).toHaveBeenCalledWith('/照片/2026')
  })

  it('HTTP 访问时没有剪贴板接口：退回老办法，复制完把临时的输入框去掉', async () => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
    Object.defineProperty(window, 'isSecureContext', { value: false, configurable: true })
    const exec = vi.fn((_cmd: string) => true)
    document.execCommand = exec

    await copyText('笔记.txt')
    expect(exec).toHaveBeenCalledWith('copy')
    expect(document.querySelectorAll('textarea')).toHaveLength(0)
  })

  it('老办法也失败时报错，不假装成功', async () => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true })
    Object.defineProperty(window, 'isSecureContext', { value: false, configurable: true })
    document.execCommand = vi.fn(() => false)
    await expect(copyText('x')).rejects.toThrow()
    expect(document.querySelectorAll('textarea')).toHaveLength(0)
  })
})
