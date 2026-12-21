import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { expect, test as base } from '@playwright/test'
import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { encodePath } from '../frontend/src/utils/path'

export const PASSWORD = process.env.E2E_PASSWORD ?? 'e2e-local-password'

/** 唯一戳：所有测试资源（文件夹、文件名）都带上，保证在真实板子上也不会撞名 */
export function makeStamp(): string {
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 8)
}

export function sha256(buf: Buffer): string {
  return createHash('sha256').update(buf).digest('hex')
}

/** 测试用的小视频文件的版本；换录法时改它，旧的缓存就不再用 */
const CLIP_VERSION = 'v1'

let clipCache: Buffer | null = null

/**
 * 测试用的小视频（12 秒，320×180，画面上有一个动的方块和秒数）：让浏览器现场录。
 * 仓库里不放二进制文件，也不依赖电脑上装没装别的工具。录一次就存到系统的临时目录里，以后的用例和以后的运行直接用。
 * 这种文件头部没写时长，播放器要自己把它算出来（见 VideoPlayer.vue 的 onLoadedMetadata）——正好和有些安卓手机、微信录的视频一样。
 */
export async function makeClip(page: Page, seconds = 12): Promise<Buffer> {
  if (clipCache) return clipCache
  const file = path.join(os.tmpdir(), `nasweb-e2e-clip-${CLIP_VERSION}-${seconds}s.webm`)
  try {
    const cached = fs.readFileSync(file)
    if (cached.length > 10_000) {
      clipCache = cached
      return clipCache
    }
  } catch {
    /* 还没录过 */
  }
  if (page.url() === 'about:blank') await page.goto('/')
  const b64 = await page.evaluate(async (sec) => {
    const canvas = document.createElement('canvas')
    canvas.width = 320
    canvas.height = 180
    const ctx = canvas.getContext('2d')!
    const stream = canvas.captureStream(15)
    const rec = new MediaRecorder(stream, { mimeType: 'video/webm;codecs=vp8', videoBitsPerSecond: 400_000 })
    const chunks: Blob[] = []
    rec.ondataavailable = (e) => {
      if (e.data.size > 0) chunks.push(e.data)
    }
    const stopped = new Promise<void>((res) => (rec.onstop = () => res()))
    const t0 = performance.now()
    let frame = 0
    rec.start(250)
    await new Promise<void>((done) => {
      const tick = (): void => {
        const t = (performance.now() - t0) / 1000
        ctx.fillStyle = '#123'
        ctx.fillRect(0, 0, 320, 180)
        ctx.fillStyle = '#fc0'
        ctx.fillRect(((t * 40) % 280) + 10, 70, 30, 30)
        ctx.fillStyle = '#fff'
        ctx.font = '16px sans-serif'
        ctx.fillText('t=' + t.toFixed(2) + ' f=' + frame++, 10, 24)
        if (performance.now() - t0 < sec * 1000) requestAnimationFrame(tick)
        else done()
      }
      tick()
    })
    rec.stop()
    await stopped
    const buf = new Uint8Array(await new Blob(chunks, { type: 'video/webm' }).arrayBuffer())
    let s = ''
    for (let i = 0; i < buf.length; i += 0x8000) s += String.fromCharCode(...buf.subarray(i, i + 0x8000))
    return btoa(s)
  }, seconds)
  clipCache = Buffer.from(b64, 'base64')
  try {
    fs.writeFileSync(file, clipCache)
  } catch {
    /* 存不下来也不碍事，下次再录 */
  }
  return clipCache
}

export interface Entry {
  name: string
  path: string
  type: 'file' | 'dir'
  size: number
  mtime: string
}

/** 走接口的后端操作封装（与页面同源） */
export class NasApi {
  constructor(readonly ctx: APIRequestContext) {}

  static async login(ctx: APIRequestContext): Promise<NasApi> {
    const res = await ctx.post('/api/login', { data: { password: PASSWORD } })
    if (res.status() !== 204) throw new Error(`API 登录失败: HTTP ${res.status()}`)
    return new NasApi(ctx)
  }

  async list(dir = ''): Promise<Entry[]> {
    const res = await this.ctx.get('/api/fs/list?path=' + encodePath(dir))
    expect(res.status()).toBe(200)
    const json = (await res.json()) as { entries: Entry[] }
    return json.entries
  }

  async mkdir(parent: string, name: string): Promise<void> {
    const res = await this.ctx.post('/api/fs/mkdir', { data: { path: parent, name } })
    if (res.status() !== 200) throw new Error(`mkdir 失败: HTTP ${res.status()}`)
  }

  async upload(dir: string, name: string, body: Buffer, mtimeMs = Date.now()): Promise<void> {
    const uid = 'apitest' + makeStamp().slice(0, 8)
    const res = await this.ctx.put(
      '/api/upload?path=' + encodePath(dir) + '&name=' + encodeURIComponent(name) + '&uid=' + uid + '&offset=0&done=1',
      { data: body, headers: { 'Content-Type': 'application/octet-stream', 'X-Mtime': String(mtimeMs) } }
    )
    if (res.status() !== 200) throw new Error(`upload 失败: HTTP ${res.status()}`)
  }

  /** 用新内容替换一个已经有的文件（模拟“别处改了它”） */
  async overwrite(dir: string, name: string, body: Buffer): Promise<void> {
    const uid = 'apitest' + makeStamp().slice(0, 8)
    const res = await this.ctx.put(
      '/api/upload?path=' + encodePath(dir) + '&name=' + encodeURIComponent(name) + '&uid=' + uid + '&offset=0&done=1&overwrite=1',
      { data: body, headers: { 'Content-Type': 'application/octet-stream' } }
    )
    if (res.status() !== 200) throw new Error(`overwrite 失败: HTTP ${res.status()}`)
  }

  /** 新建空文件。同名已经存在时回 409 */
  async create(dir: string, name: string): Promise<{ status: number; entry?: Entry }> {
    const res = await this.ctx.post('/api/fs/create', { data: { path: dir, name } })
    if (res.status() !== 200) return { status: res.status() }
    return { status: 200, entry: (await res.json()) as Entry }
  }

  /** 保存文本。带了 mtime（开始编辑时文件的修改时间）而文件在那之后被别处改过了，回 409 */
  async saveText(path: string, text: string, mtime?: string): Promise<{ status: number; entry?: Entry }> {
    const res = await this.ctx.put('/api/text', { data: mtime === undefined ? { path, text } : { path, text, mtime } })
    if (res.status() !== 200) return { status: res.status() }
    return { status: 200, entry: (await res.json()) as Entry }
  }

  async meta(path: string): Promise<{ status: number; entry?: Entry }> {
    const res = await this.ctx.get('/api/fs/meta?path=' + encodePath(path))
    if (res.status() !== 200) return { status: res.status() }
    return { status: 200, entry: (await res.json()) as Entry }
  }

  /** 删除。没有回收站，删掉就找不回来：只用来删测试自己建的东西 */
  async remove(paths: string[]): Promise<void> {
    const res = await this.ctx.post('/api/fs/delete', { data: { paths } })
    // 成功时回 204（没有正文）
    if (res.status() !== 204) throw new Error(`delete 失败: HTTP ${res.status()}`)
  }

  async raw(path: string): Promise<{ status: number; body: Buffer; headers: Record<string, string> }> {
    const res = await this.ctx.get('/api/raw?path=' + encodePath(path))
    return { status: res.status(), body: await res.body(), headers: res.headers() }
  }

  async rawRange(path: string, start: number, end: number) {
    const res = await this.ctx.get('/api/raw?path=' + encodePath(path), {
      headers: { Range: `bytes=${start}-${end}` },
    })
    return { status: res.status(), body: await res.body(), headers: res.headers() }
  }

  async thumbOk(path: string): Promise<boolean> {
    const res = await this.ctx.get('/api/thumb?path=' + encodePath(path) + '&size=256')
    return res.status() === 200
  }

  async text(path: string): Promise<string> {
    const res = await this.ctx.get('/api/text?path=' + encodePath(path))
    expect(res.status()).toBe(200)
    const json = (await res.json()) as { text: string }
    return json.text
  }

  async me(): Promise<{ user: string; https: boolean; version: string; password?: boolean }> {
    const res = await this.ctx.get('/api/me')
    expect(res.status()).toBe(200)
    return (await res.json()) as { user: string; https: boolean; version: string; password?: boolean }
  }
}

/** 服务端是否设了密码。没设时登录页、退出登录这些都不存在，只对设了密码有意义的用例要跳过 */
export async function passwordRequired(api: NasApi): Promise<boolean> {
  return (await api.me()).password !== false
}

/** 界面登录：设了密码就走登录页；没设密码时打开就是文件页 */
export async function loginViaUi(page: Page): Promise<void> {
  await page.goto('/')
  const loginForm = page.getByTestId('login-password')
  const files = page.getByTestId('nav-files')
  await expect(loginForm.or(files).first()).toBeVisible({ timeout: 20_000 })
  if (await loginForm.isVisible()) {
    await loginForm.fill(PASSWORD)
    await page.getByTestId('login-submit').click()
  }
  await expect(files).toBeVisible()
}

/** 在文件页打开某个文件夹（按名字点进去）；空文件夹显示空状态也算成功 */
export async function openFolder(page: Page, name: string): Promise<void> {
  const item = page.getByTestId('entry-item').filter({ hasText: name })
  await expect(item).toBeVisible()
  await item.click()
  await expect(page.getByTestId('breadcrumb')).toContainText(name)
  await expect(page.getByTestId('file-list').or(page.getByTestId('empty-upload'))).toBeVisible()
}

/** 关闭底部弹层（点遮罩左上角空白处） */
export async function closeSheet(page: Page): Promise<void> {
  const mask = page.getByTestId('sheet-mask')
  await expect(mask).toBeVisible()
  await mask.click({ position: { x: 8, y: 8 } })
  await expect(mask).toHaveCount(0)
}

/** 测试数据 */
export const PNG_1PX = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64'
)

export function makeBinary(size: number, seed = 1): Buffer {
  const buf = Buffer.alloc(size)
  let x = (seed >>> 0) || 1
  for (let i = 0; i < size; i++) {
    x = (Math.imul(x, 1103515245) + 12345) >>> 0
    buf[i] = x & 0xff
  }
  return buf
}

export function makePdf(): Buffer {
  const lines = [
    '%PDF-1.4',
    '1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj',
    '2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj',
    '3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]/Contents 4 0 R>>endobj',
    '4 0 obj<</Length 44>>stream',
    'BT /F1 18 Tf 20 100 Td (nasweb e2e) Tj ET',
    'endstream endobj',
    'trailer<</Size 5/Root 1 0 R>>',
    '%%EOF',
  ]
  return Buffer.from(lines.join('\n'), 'latin1')
}

export interface UiFile {
  name: string
  mimeType: string
  buffer: Buffer
}

export async function uploadViaUi(page: Page, files: UiFile[]): Promise<void> {
  await page.getByTestId('upload-file-input').setInputFiles(
    files.map((f) => ({ name: f.name, mimeType: f.mimeType, buffer: f.buffer }))
  )
}

/** 定位文件列表中指定名字的条目 */
export function entryByName(page: Page, name: string): Locator {
  return page.getByTestId('entry-item').filter({ hasText: name })
}

/** 扩展 fixtures：api（已登录的接口上下文）与 workFolder（每个用例独享的工作目录，自动清理） */
export const test = base.extend<{ api: NasApi; workFolder: string }>({
  api: async ({ request }, use) => {
    await use(await NasApi.login(request))
  },
  workFolder: async ({ api }, use) => {
    const name = 'e2e-' + makeStamp()
    await api.mkdir('', name)
    await use(name)
    // 收尾：删掉工作目录（没有回收站，删了就没了；只动这个目录，不碰别的）
    try {
      await api.remove([name])
    } catch {
      /* 可能已被测试删除；清理失败也不掩盖用例本身的错误 */
    }
  },
})

export { expect }
