/**
 * 同名字幕：在同文件夹里找和视频同名的 .srt / .vtt，取回来、解好码、转成浏览器认的格式。
 *
 * 字幕用 /api/raw 取原始字节、在前端解码，不走 /api/text：那个接口会把不认识的字节换成问号，
 * GBK 编码的字幕（国内下载的常见）经它就救不回来了。
 */
import type { Entry } from '../types'
import { rawUrl } from '../api/urls'
import { splitExt } from './naming'

const SUB_EXTS = new Set(['srt', 'vtt'])

/**
 * 找同名的字幕。先找和视频名字完全一样的（电影.srt），再找名字加语言后缀的（电影.zh.srt）；
 * 不分大小写。同一档里有几个时取按名称排的第一个。
 */
export function findSubtitle(name: string, siblings: Entry[]): Entry | null {
  const base = splitExt(name).base.toLowerCase()
  let best: Entry | null = null
  let bestRank = 3
  for (const e of siblings) {
    if (e.type !== 'file') continue
    const { base: b, ext } = splitExt(e.name)
    if (!SUB_EXTS.has(ext.slice(1).toLowerCase())) continue
    const bl = b.toLowerCase()
    const rank = bl === base ? 1 : bl.startsWith(base + '.') ? 2 : 0
    if (rank === 0) continue
    if (rank < bestRank || (rank === bestRank && best !== null && bl < best.name.toLowerCase())) {
      best = e
      bestRank = rank
    }
  }
  return best
}

const TIME_RE = /^\d{1,3}:\d{2}:\d{2}[.,]\d{1,3}\s*-->/

/** 把 SRT 转成 VTT：去掉每条的序号，时间里的逗号换成点，加上文件头。已经是 VTT 的原样返回。 */
export function srtToVtt(text: string): string {
  const body = text.replace(/^\uFEFF/, '')
  if (body.startsWith('WEBVTT')) return body
  const out: string[] = []
  // 一个光秃秃的数字行多半是序号，要等看到下一行是时间才敢丢掉（字幕本身也可能是一行数字）
  let pendingIndex: string | null = null
  for (const raw of body.replace(/\r\n/g, '\n').split('\n')) {
    const line = raw.trim()
    if (TIME_RE.test(line)) {
      out.push(line.replace(/,/g, '.'))
      pendingIndex = null
      continue
    }
    if (pendingIndex !== null) {
      out.push(pendingIndex)
      pendingIndex = null
    }
    if (/^\d+$/.test(line)) pendingIndex = raw
    else out.push(raw)
  }
  if (pendingIndex !== null) out.push(pendingIndex)
  return 'WEBVTT\n\n' + out.join('\n')
}

function stripBom(text: string): string {
  return text.replace(/^\uFEFF/, '')
}

/** 解码字幕文件：开头有 UTF-16 的标记就按 UTF-16；否则先按 UTF-8 严格解，解不出来再按 GBK */
export function decodeSubtitle(buf: ArrayBuffer): string {
  const head = new Uint8Array(buf, 0, Math.min(2, buf.byteLength))
  if (head[0] === 0xff && head[1] === 0xfe) return stripBom(new TextDecoder('utf-16le').decode(buf))
  if (head[0] === 0xfe && head[1] === 0xff) return stripBom(new TextDecoder('utf-16be').decode(buf))
  try {
    return stripBom(new TextDecoder('utf-8', { fatal: true }).decode(buf))
  } catch {
    return new TextDecoder('gbk').decode(buf)
  }
}

/** 取回一个字幕文件，返回能直接交给 <track> 的 VTT 文本 */
export async function loadSubtitle(path: string): Promise<string> {
  const res = await fetch(rawUrl(path), { credentials: 'same-origin' })
  if (!res.ok) throw new Error(`字幕没取回来（HTTP ${res.status}）`)
  const text = decodeSubtitle(await res.arrayBuffer())
  return splitExt(path).ext.toLowerCase() === '.srt' ? srtToVtt(text) : stripBom(text)
}
