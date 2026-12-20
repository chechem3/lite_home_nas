import { createHash } from 'node:crypto'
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

export interface Entry {
  name: string
  path: string
  type: 'file' | 'dir'
  size: number
  mtime: string
}

export interface TrashEntry {
  id: string
  name: string
  path: string
  deletedAt: string
  isDir: boolean
  size: number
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

  async meta(path: string): Promise<{ status: number; entry?: Entry }> {
    const res = await this.ctx.get('/api/fs/meta?path=' + encodePath(path))
    if (res.status() !== 200) return { status: res.status() }
    return { status: 200, entry: (await res.json()) as Entry }
  }

  async remove(paths: string[]): Promise<string[]> {
    const res = await this.ctx.post('/api/fs/delete', { data: { paths } })
    if (res.status() !== 200) throw new Error(`delete 失败: HTTP ${res.status()}`)
    const json = (await res.json()) as { ids: string[] }
    return json.ids
  }

  async trashList(): Promise<TrashEntry[]> {
    const res = await this.ctx.get('/api/trash/list')
    expect(res.status()).toBe(200)
    const json = (await res.json()) as { entries: TrashEntry[] }
    return json.entries
  }

  async restore(ids: string[]): Promise<void> {
    const res = await this.ctx.post('/api/trash/restore', { data: { ids } })
    if (res.status() !== 200) throw new Error(`restore 失败: HTTP ${res.status()}`)
  }

  async purge(ids: string[]): Promise<void> {
    const res = await this.ctx.post('/api/trash/delete', { data: { ids } })
    // 彻底删除成功时接口回 204（没有正文）。原来这里按 200 判断，一直当成失败，
    // 测试的收尾于是静默跳过，回收站里留下测试条目
    if (res.status() !== 204) throw new Error(`trash delete 失败: HTTP ${res.status()}`)
  }

  /** 清理回收站里属于 prefix（目录或前缀路径）的条目，不碰其他内容 */
  async purgeUnder(prefix: string): Promise<void> {
    const entries = await this.trashList()
    const ids = entries
      .filter((e) => e.path === prefix || e.path.startsWith(prefix + '/'))
      .map((e) => e.id)
    if (ids.length > 0) await this.purge(ids)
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
    // 收尾：删除工作目录并清掉它在回收站里的条目（不碰目录以外的任何内容）
    try {
      await api.remove([name])
    } catch {
      /* 可能已被测试删除 */
    }
    try {
      await api.purgeUnder(name)
    } catch {
      /* 忽略清理失败，避免掩盖用例本身的错误 */
    }
  },
})

export { expect }
