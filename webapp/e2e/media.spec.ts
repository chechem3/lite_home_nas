import fs from 'node:fs'
import path from 'node:path'
import type { APIResponse } from '@playwright/test'
import type { Page } from '@playwright/test'
import { encodePath } from '../frontend/src/utils/path'
import { expect, loginViaUi, makeBinary, openFolder, PNG_1PX, test } from './helpers'
import type { NasApi } from './helpers'

// 更多媒体格式：HEIC 照片（板子上转成 JPEG 给网页）、放不了的视频说清是什么编码、TIFF。
//
// 三个 HEIC 小图在 fixtures/ 里：板子上用 heif-enc 现做的（96×64，蓝底，左上角一块红、右下角一块绿），不是本人的照片。
// tiny.heic 是原样的；tiny-rot.heic 的文件头里写着“逆时针转 270°”；tiny-mirror.heic 写着“左右翻”。
//
// 电脑上没有 HEIC 的转换工具，所以“能看”的那几条只在板子上跑（装了工具才跑）；
// “没有转换工具”那条反过来，只在电脑上跑。

const fixture = (name: string): Buffer => fs.readFileSync(path.join(__dirname, 'fixtures', name))
const TINY = fixture('tiny.heic')
const TINY_ROT = fixture('tiny-rot.heic')
const TINY_MIRROR = fixture('tiny-mirror.heic')
/** 有 HEIC 的文件头、内容却是坏的 */
const BROKEN = Buffer.concat([Buffer.from([0, 0, 0, 24]), Buffer.from('ftypheic', 'latin1'), Buffer.from([0, 0, 0, 0]), Buffer.from('mif1heic', 'latin1'), makeBinary(4096, 9)])

const isMobile = (): boolean => test.info().project.name === 'mobile'

function thumbUrl(file: string, size: 256 | 1024): string {
  return '/api/thumb?path=' + encodePath(file) + '&size=' + String(size)
}

/** 这台服务上装没装 HEIC 的转换工具（电脑上没有，板子上有）：拿一张真的 HEIC 问一下缩略图接口 */
async function converterInstalled(api: NasApi, workFolder: string): Promise<boolean> {
  await api.upload(workFolder, 'probe.heic', TINY)
  const res = await api.ctx.get(thumbUrl(`${workFolder}/probe.heic`, 256))
  return res.status() !== 503
}

async function thumbStatus(api: NasApi, file: string): Promise<{ status: number; body: string }> {
  const res = await api.ctx.get(thumbUrl(file, 256))
  return { status: res.status(), body: (await res.body()).toString('utf8') }
}

/** 列表里这一格是缩略图：图片出来了、也加载完了（板子上第一次要现转，一两秒） */
async function expectEntryThumb(page: Page, name: string): Promise<void> {
  const img = page.getByTestId('entry-item').filter({ hasText: name }).locator('.entry-thumb img')
  await expect(img).toBeVisible({ timeout: 30_000 })
  await expect.poll(() => img.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
}

/** 列表里这一格是类型图标（缩略图出不来时）。图标是图片出错以后才画的，所以它出来了就说明已经定下来了 */
async function expectEntryIcon(page: Page, name: string): Promise<void> {
  await expect(page.getByTestId('entry-item').filter({ hasText: name }).locator('.entry-thumb svg')).toBeVisible({ timeout: 30_000 })
}

/** 双击（手机：真的触摸两下；桌面：真的鼠标双击） */
async function doubleTap(page: Page, x: number, y: number): Promise<void> {
  if (isMobile()) {
    await page.touchscreen.tap(x, y)
    await page.waitForTimeout(60)
    await page.touchscreen.tap(x, y)
  } else {
    await page.mouse.dblclick(x, y)
  }
}

async function scaleOf(page: Page): Promise<number> {
  const t = await page.evaluate(() => (document.querySelector('.imgview-img') as HTMLElement | null)?.style.transform ?? '')
  const m = /scale\(([\d.]+)\)/.exec(t)
  return m ? Number(m[1]) : Number.NaN
}

/** 查看器里这张图的尺寸，和图片坐标 (x, y) 处的颜色 */
function pixel(page: Page, x: number, y: number): Promise<{ w: number; h: number; r: number; g: number; b: number }> {
  return page.evaluate(
    ([px, py]) => {
      const img = document.querySelector('.imgview-img') as HTMLImageElement
      const c = document.createElement('canvas')
      c.width = img.naturalWidth
      c.height = img.naturalHeight
      const g = c.getContext('2d')!
      g.drawImage(img, 0, 0)
      const d = g.getImageData(px, py, 1, 1).data
      return { w: c.width, h: c.height, r: d[0], g: d[1], b: d[2] }
    },
    [x, y]
  )
}

function expectRed(p: { r: number; g: number; b: number }): void {
  expect(p.r).toBeGreaterThan(170)
  expect(p.g).toBeLessThan(100)
  expect(p.b).toBeLessThan(100)
}

/** 绕开浏览器的缓存，直接问服务要一次缩略图，量它多久回图 */
function timeThumb(page: Page, url: string): Promise<{ status: number; ms: number }> {
  return page.evaluate(async (u) => {
    const t0 = performance.now()
    const res = await fetch(u, { cache: 'reload', credentials: 'same-origin' })
    await res.blob()
    return { status: res.status, ms: performance.now() - t0 }
  }, url)
}

/** 拼一个只有“目录”的 MOV 文件头：一条画面的轨道（编码标记是 codec）、一条声音的轨道，没有画面数据。和真文件一样能认出编码 */
function movHeader(codec: string): Buffer {
  const be = (n: number): Buffer => {
    const b = Buffer.alloc(4)
    b.writeUInt32BE(n >>> 0)
    return b
  }
  const box = (typ: string, ...body: Buffer[]): Buffer => {
    const content = Buffer.concat(body)
    return Buffer.concat([be(8 + content.length), Buffer.from(typ, 'latin1'), content])
  }
  const track = (handler: string, fourcc: string): Buffer =>
    box(
      'trak',
      box('mdia', box('hdlr', Buffer.alloc(8), Buffer.from(handler, 'latin1'), Buffer.alloc(12)), box('minf', box('stbl', box('stsd', be(0), be(1), box(fourcc, Buffer.alloc(78))))))
    )
  return Buffer.concat([
    box('ftyp', Buffer.from('qt  ', 'latin1'), Buffer.alloc(12)),
    box('mdat', Buffer.alloc(64)),
    box('moov', track('vide', codec), track('soun', 'mp4a')),
  ])
}

/** 一张不压缩的 RGB TIFF（w×h）：蓝底，左上角一块红。浏览器自己不认 TIFF，靠后端生成缩略图 */
function makeTiff(w: number, h: number): Buffer {
  const pixels = Buffer.alloc(w * h * 3)
  const put = (x: number, y: number, r: number, g: number, b: number): void => {
    const i = (y * w + x) * 3
    pixels[i] = r
    pixels[i + 1] = g
    pixels[i + 2] = b
  }
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) put(x, y, 30, 90, 200)
  for (let y = 0; y < 16; y++) for (let x = 0; x < 16; x++) put(x, y, 220, 30, 30)

  const ifdOffset = 8
  const entries: Array<[number, number, number, number]> = [
    // 标签，类型（3 = 16 位整数，4 = 32 位整数），个数，值
    [256, 4, 1, w], // 图宽
    [257, 4, 1, h], // 图高
    [258, 3, 3, 0], // 每个样本几位：占 6 个字节，放不进条目里，下面填上它的位置
    [259, 3, 1, 1], // 不压缩
    [262, 3, 1, 2], // RGB
    [273, 4, 1, 0], // 像素从哪里开始（下面填）
    [277, 3, 1, 3], // 每个像素 3 个样本
    [278, 4, 1, h], // 一条带就是整个图
    [279, 4, 1, pixels.length], // 像素共多少字节
  ]
  const ifdSize = 2 + entries.length * 12 + 4
  const bitsOffset = ifdOffset + ifdSize
  const pixelsOffset = bitsOffset + 6
  entries[2][3] = bitsOffset
  entries[5][3] = pixelsOffset
  const ifd = Buffer.alloc(ifdSize)
  ifd.writeUInt16LE(entries.length, 0)
  for (const [i, [tag, type, count, value]] of entries.entries()) {
    const o = 2 + i * 12
    ifd.writeUInt16LE(tag, o)
    ifd.writeUInt16LE(type, o + 2)
    ifd.writeUInt32LE(count, o + 4)
    if (type === 3) ifd.writeUInt16LE(value, o + 8)
    else ifd.writeUInt32LE(value, o + 8)
  }
  const bits = Buffer.alloc(6)
  for (const i of [0, 2, 4]) bits.writeUInt16LE(8, i)
  const header = Buffer.alloc(8)
  header.write('II', 0, 'latin1')
  header.writeUInt16LE(42, 2)
  header.writeUInt32LE(ifdOffset, 4)
  return Buffer.concat([header, ifd, bits, pixels])
}

/** 打开一个文件，等查看器里的图加载出来 */
async function openImage(page: Page, name: string): Promise<void> {
  await page.getByTestId('entry-item').filter({ hasText: name }).click()
  await expect(page.getByTestId('image-viewer')).toBeVisible()
  await expect(page.locator('.imgview-img')).toBeVisible({ timeout: 30_000 })
  await expect.poll(() => page.evaluate(() => (document.querySelector('.imgview-img') as HTMLImageElement)?.naturalWidth ?? 0)).toBeGreaterThan(0)
}

test.describe('HEIC 照片', () => {
  test('M1、M2 列表里有缩略图，点开能看，双击放大和 JPEG 一样', async ({ page, api, workFolder }) => {
    test.skip(!(await converterInstalled(api, workFolder)), '这台服务上没有 HEIC 的转换工具（电脑上就是这样）')
    for (const n of ['tiny.heic', 'tiny-rot.heic', 'tiny-mirror.heic']) await api.upload(workFolder, n, fixture(n))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    // M1：格子里是缩略图，不是类型图标
    for (const n of ['tiny.heic', 'tiny-rot.heic', 'tiny-mirror.heic']) await expectEntryThumb(page, n)

    // M2：点开能看；缩略图的内容和方向都对（板子上那个版本的转换工具不转，是程序按文件头转正的）
    await openImage(page, 'tiny.heic')
    const plain = await pixel(page, 4, 4)
    expect([plain.w, plain.h]).toEqual([96, 64])
    expectRed(plain)
    expect((await pixel(page, 90, 58)).g).toBeGreaterThan(150) // 右下角是绿的

    // 挂了“逆时针转 270°”的：出来是竖的，红块在右上角
    await page.getByTestId('viewer-close').click()
    await openImage(page, 'tiny-rot.heic')
    const rot = await pixel(page, 60, 4)
    expect([rot.w, rot.h]).toEqual([64, 96])
    expectRed(rot)
    expect((await pixel(page, 4, 4)).b).toBeGreaterThan(150) // 左上角是蓝的

    // 挂了“左右翻”的：红块翻到右上角
    await page.getByTestId('viewer-close').click()
    await openImage(page, 'tiny-mirror.heic')
    const mirror = await pixel(page, 90, 4)
    expect([mirror.w, mirror.h]).toEqual([96, 64])
    expectRed(mirror)

    // 双击放大到 2 倍，再双击还原
    const cx = isMobile() ? 195 : 640
    await doubleTap(page, cx, 420)
    await expect.poll(() => scaleOf(page)).toBe(2)
    await page.waitForTimeout(400)
    expect(await scaleOf(page)).toBe(2)
    await doubleTap(page, cx, 420)
    await expect.poll(() => scaleOf(page)).toBe(1)
    await page.getByTestId('viewer-close').click()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
  })

  test('M3 转过一次的缩略图直接读缓存：两种尺寸都很快回图', async ({ page, api, workFolder }) => {
    test.skip(!(await converterInstalled(api, workFolder)), '这台服务上没有 HEIC 的转换工具')
    await api.upload(workFolder, 'photo.heic', TINY)
    const first = await api.ctx.get(thumbUrl(`${workFolder}/photo.heic`, 1024))
    expect(first.status()).toBe(200) // 这一次要现转，慢一些没关系
    await loginViaUi(page)

    // 列表用的小图和点开看的大图是一次转出来的：都从缓存里直接给
    for (const size of [256, 1024] as const) {
      const again = await timeThumb(page, thumbUrl(`${workFolder}/photo.heic`, size))
      expect(again.status).toBe(200)
      expect(again.ms, `${size} 的缩略图第二次应很快`).toBeLessThan(500)
    }
  })

  test('M5 没有转换工具时：接口回 503 并写明怎么装；列表里是图标，点开写明原因并给“下载”', async ({ page, api, workFolder }) => {
    test.skip(await converterInstalled(api, workFolder), '这台服务上装了转换工具，不会有这种情况')
    await api.upload(workFolder, 'IMG_0001.HEIC', TINY)
    const r = await thumbStatus(api, `${workFolder}/IMG_0001.HEIC`)
    expect(r.status).toBe(503)
    expect(r.body).toContain('libheif-examples')
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await expectEntryIcon(page, 'IMG_0001.HEIC')
    await page.getByTestId('entry-item').filter({ hasText: 'IMG_0001.HEIC' }).click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    const fail = page.getByTestId('viewer-fail')
    await expect(fail).toBeVisible({ timeout: 30_000 })
    await expect(fail).toContainText('libheif-examples')
    await expect(page.getByTestId('viewer-fail-download')).toBeVisible()
    // 关得掉，不崩
    await page.getByTestId('viewer-close').click()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
  })

  test('M6 坏的 HEIC、只是扩展名叫 .heic 的：按“不支持”处理，界面不留白', async ({ page, api, workFolder }) => {
    const installed = await converterInstalled(api, workFolder)
    await api.upload(workFolder, 'broken.heic', BROKEN)
    await api.upload(workFolder, 'fake.heic', Buffer.from('this is not a heif file, just some text'))
    // 有转换工具时坏的会真的去转、转不出来，回 415；没有时连转都没法转，和 M5 一样回 503
    expect((await thumbStatus(api, `${workFolder}/broken.heic`)).status).toBe(installed ? 415 : 503)
    expect((await thumbStatus(api, `${workFolder}/fake.heic`)).status).toBe(415)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await expectEntryIcon(page, 'fake.heic')
    await page.getByTestId('entry-item').filter({ hasText: 'fake.heic' }).click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await expect(page.getByTestId('viewer-fail')).toBeVisible({ timeout: 30_000 })
    await expect(page.getByTestId('viewer-fail')).toContainText('不支持预览')
    await expect(page.getByTestId('viewer-fail-download')).toBeVisible()
    await page.getByTestId('viewer-close').click()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
  })

  test('M8 越界的、不该处理的路径', async ({ api, workFolder }) => {
    await api.upload(workFolder, 'pic.png', PNG_1PX)
    const info = async (p: string): Promise<APIResponse> => api.ctx.get('/api/fs/videoinfo?path=' + encodePath(p))
    // 越界的路径不能用 encodePath（它会拒绝 ..），直接拼
    expect((await api.ctx.get('/api/fs/videoinfo?path=..%2Fx')).status()).toBe(400)
    expect((await info(workFolder)).status()).toBe(400) // 文件夹
    const pic = await info(`${workFolder}/pic.png`)
    expect(pic.status()).toBe(200)
    expect(await pic.json()).toEqual({ codec: '', name: '' })
    expect((await info(`${workFolder}/nope.mov`)).status()).toBe(404)
    // 缩略图接口：文件夹 400、越界 400
    expect((await api.ctx.get(thumbUrl(workFolder, 256))).status()).toBe(400)
    expect((await api.ctx.get('/api/thumb?path=..%2Fx')).status()).toBe(400)
  })
})

test.describe('视频和 TIFF', () => {
  test('M7 放不了的视频说清是什么编码；认不出的还是笼统的那句', async ({ page, api, workFolder }) => {
    await loginViaUi(page)
    // 只有文件头的 MOV（H.265）：哪台设备都放不了，提示里要写明 H.265 和哪些设备能放
    await api.upload(workFolder, 'IMG_0001.MOV', movHeader('hvc1'))
    await api.upload(workFolder, 'clip.mp4', movHeader('avc1'))
    await api.upload(workFolder, 'garbage.mp4', makeBinary(64 * 1024, 11))
    await openFolder(page, workFolder)

    await page.getByTestId('entry-item').filter({ hasText: 'IMG_0001.MOV' }).click()
    const failed = page.getByTestId('vp-failed')
    await expect(failed).toBeVisible()
    await expect(failed).toContainText('H.265')
    await expect(failed).toContainText('iPhone')
    await expect(page.getByTestId('vp-failed-download')).toBeVisible()
    await page.getByTestId('preview-close').click()

    await page.getByTestId('entry-item').filter({ hasText: 'clip.mp4' }).click()
    await expect(page.getByTestId('vp-failed')).toBeVisible()
    await expect(page.getByTestId('vp-failed')).toContainText('H.264')
    await page.getByTestId('preview-close').click()

    // 认不出编码的（乱码）：不乱说，还是笼统的提示
    await page.getByTestId('entry-item').filter({ hasText: 'garbage.mp4' }).click()
    await expect(page.getByTestId('vp-failed')).toBeVisible()
    await expect(page.getByTestId('vp-failed')).toContainText('放不了')
    await page.waitForTimeout(500) // 等它问完后端（认不出，提示不会变）
    await expect(page.getByTestId('vp-failed')).not.toContainText('这个视频是')
    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('video-player')).toHaveCount(0)
  })

  test('M10 TIFF：列表里有缩略图，点开能看大图', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'scan.tif', makeTiff(120, 80))
    await loginViaUi(page)
    await openFolder(page, workFolder)
    await expectEntryThumb(page, 'scan.tif')
    await openImage(page, 'scan.tif')
    const p = await pixel(page, 4, 4)
    expect([p.w, p.h]).toEqual([120, 80])
    expectRed(p)
    await page.getByTestId('viewer-close').click()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
  })
})
