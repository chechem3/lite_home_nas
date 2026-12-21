import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Entry } from '../../types'
import { decodeSubtitle, findSubtitle, loadSubtitle, srtToVtt } from '../subtitles'

const file = (name: string, type: 'file' | 'dir' = 'file'): Entry => ({ name, path: '电影/' + name, type, size: 1, mtime: '' })

describe('findSubtitle：在同文件夹里找同名的字幕', () => {
  it('先找完全同名的 .srt / .vtt，不分大小写', () => {
    expect(findSubtitle('电影.mp4', [file('别的.srt'), file('电影.srt')])?.name).toBe('电影.srt')
    expect(findSubtitle('电影.mp4', [file('电影.VTT')])?.name).toBe('电影.VTT')
    expect(findSubtitle('电影.mp4', [file('电影2.srt'), file('电影 副本.srt'), file('电影.mp4')])).toBeNull()
  })

  it('再找同名加语言后缀的，取按名称排的第一条', () => {
    const list = [file('电影.zh.srt'), file('电影.en.srt'), file('电影.srt')]
    expect(findSubtitle('电影.mp4', list)?.name).toBe('电影.srt')
    expect(findSubtitle('电影.mp4', [file('电影.zh.srt'), file('电影.en.srt')])?.name).toBe('电影.en.srt')
  })

  it('别的名字的字幕、文件夹、别的格式都不算', () => {
    expect(findSubtitle('电影.mp4', [file('电影2.srt'), file('电影.ass'), file('电影', 'dir')])).toBeNull()
    expect(findSubtitle('电影.mp4', [])).toBeNull()
  })
})

describe('srtToVtt：把 SRT 转成浏览器认的 VTT', () => {
  it('去掉序号，时间里的逗号换成点，加上文件头', () => {
    const srt = '1\r\n00:00:01,000 --> 00:00:03,500\r\n你好\r\n\r\n2\r\n00:00:04,000 --> 00:00:06,000\r\n第二行\r\n换行的字幕\r\n'
    expect(srtToVtt(srt)).toBe(
      ['WEBVTT', '', '00:00:01.000 --> 00:00:03.500', '你好', '', '00:00:04.000 --> 00:00:06.000', '第二行', '换行的字幕', ''].join('\n')
    )
  })

  it('本来就是 VTT 的内容原样保留', () => {
    const vtt = 'WEBVTT\n\n00:00:01.000 --> 00:00:03.000\n你好\n'
    expect(srtToVtt(vtt)).toBe(vtt)
  })
})

describe('decodeSubtitle：先按 UTF-8 解，解不出来再按 GBK', () => {
  const bytes = (...n: number[]) => new Uint8Array(n)

  it('UTF-8（带不带 BOM 都行）', () => {
    const enc = new TextEncoder().encode('\uFEFF你好\n')
    expect(decodeSubtitle(enc.buffer)).toBe('你好\n')
    expect(decodeSubtitle(new TextEncoder().encode('第一行\r\n第二行').buffer)).toBe('第一行\r\n第二行')
  })

  it('GBK（国内下载的字幕常见）', () => {
    // “你好” 的 GBK 编码
    expect(decodeSubtitle(bytes(0xc4, 0xe3, 0xba, 0xc3).buffer)).toBe('你好')
  })

  it('UTF-16（带 BOM）', () => {
    expect(decodeSubtitle(bytes(0xff, 0xfe, 0x60, 0x4f, 0x7d, 0x59).buffer)).toBe('你好')
  })
})

describe('loadSubtitle：取回字幕文件并转成 VTT', () => {
  beforeEach(() => vi.stubGlobal('fetch', vi.fn()))
  afterEach(() => vi.unstubAllGlobals())

  it('.srt：取原始字节，解码，转成 VTT', async () => {
    const srt = '1\n00:00:01,000 --> 00:00:03,000\n字幕内容 subtitle-test\n'
    vi.mocked(fetch).mockResolvedValue(new Response(new TextEncoder().encode(srt)))
    const vtt = await loadSubtitle('电影/电影.srt')
    expect(vtt).toContain('WEBVTT')
    expect(vtt).toContain('00:00:01.000 --> 00:00:03.000')
    expect(vtt).toContain('字幕内容 subtitle-test')
    expect(vtt).not.toContain('00:00:01,000')
  })

  it('.vtt：解码以后原样用', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response(new TextEncoder().encode('WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHi\n')))
    expect(await loadSubtitle('电影/电影.vtt')).toContain('Hi')
  })

  it('取不回来时报错', async () => {
    vi.mocked(fetch).mockResolvedValue(new Response('nope', { status: 404 }))
    await expect(loadSubtitle('电影/没有.srt')).rejects.toThrow()
  })
})
