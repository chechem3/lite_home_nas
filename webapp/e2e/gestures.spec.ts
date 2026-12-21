import type { Page } from '@playwright/test'
import { expect, loginViaUi, openFolder, test } from './helpers'

// 查看图片的手势。双击用真的触摸事件（手机视口）或真的鼠标双击（桌面视口）；
// 拖动、捏合用合成的事件：Playwright 没有现成的“两根手指”接口，合成事件和真事件走的是同一段代码（指针事件）。

/** 传一张 800×600 的纯色图片，返回文件名 */
async function uploadBigImage(page: Page, api: { upload: (dir: string, name: string, body: Buffer) => Promise<void> }, dir: string, name: string): Promise<void> {
  await page.goto('/')
  const b64 = await page.evaluate(() => {
    const c = document.createElement('canvas')
    c.width = 800
    c.height = 600
    const g = c.getContext('2d')!
    g.fillStyle = '#3a7bd5'
    g.fillRect(0, 0, 800, 600)
    return c.toDataURL('image/png').split(',')[1]
  })
  await api.upload(dir, name, Buffer.from(b64, 'base64'))
}

/** 在图片查看器上合成一个指针事件（手指） */
async function pointer(page: Page, type: 'pointerdown' | 'pointermove' | 'pointerup', x: number, y: number, id = 1): Promise<void> {
  await page.evaluate(
    ([t, px, py, pid]) => {
      const el = document.querySelector('[data-testid="image-viewer"]')!
      el.dispatchEvent(
        new PointerEvent(t, {
          pointerId: pid,
          pointerType: 'touch',
          isPrimary: pid === 1,
          clientX: px,
          clientY: py,
          bubbles: true,
          cancelable: true,
          button: 0,
          buttons: t === 'pointerup' ? 0 : 1,
        })
      )
    },
    [type, x, y, id] as const
  )
}

/** 单指从 (x1,y1) 拖到 (x2,y2)，分几步走 */
async function drag(page: Page, x1: number, y1: number, x2: number, y2: number, steps = 6): Promise<void> {
  await pointer(page, 'pointerdown', x1, y1)
  for (let i = 1; i <= steps; i++) {
    await pointer(page, 'pointermove', x1 + ((x2 - x1) * i) / steps, y1 + ((y2 - y1) * i) / steps)
  }
  await pointer(page, 'pointerup', x2, y2)
}

async function scaleOf(page: Page): Promise<number> {
  const t = await page.evaluate(() => {
    const img = document.querySelector('.imgview-img') as HTMLElement | null
    return img ? img.style.transform : ''
  })
  const m = /scale\(([\d.]+)\)/.exec(t)
  return m ? Number(m[1]) : Number.NaN
}

interface Box {
  left: number
  top: number
  right: number
  bottom: number
  width: number
  height: number
  cx: number
  cy: number
}

async function boxes(page: Page): Promise<{ img: Box; stage: Box }> {
  return page.evaluate(() => {
    const box = (el: Element | null): Box => {
      const r = (el as HTMLElement).getBoundingClientRect()
      return { left: r.left, top: r.top, right: r.right, bottom: r.bottom, width: r.width, height: r.height, cx: r.left + r.width / 2, cy: r.top + r.height / 2 }
    }
    return { img: box(document.querySelector('.imgview-img')), stage: box(document.querySelector('.imgview-stage')) }
  })
}

const isMobile = (): boolean => test.info().project.name === 'mobile'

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

async function openViewer(page: Page, api: { upload: (dir: string, name: string, body: Buffer) => Promise<void> }, workFolder: string, names: string[]): Promise<void> {
  for (const n of names) await uploadBigImage(page, api, workFolder, n)
  await loginViaUi(page)
  await openFolder(page, workFolder)
  await page.getByTestId('entry-item').filter({ hasText: names[0] }).click()
  await expect(page.getByTestId('image-viewer')).toBeVisible()
  // 板子上第一次生成这张图的缩略图、再加上硬盘唤醒，偶尔要十几秒；这里测的是手势，不是缩略图多快
  await expect(page.locator('.imgview-img')).toBeVisible({ timeout: 30_000 })
  // 等缩略图加载完：尺寸才是最终的
  await expect.poll(() => page.evaluate(() => (document.querySelector('.imgview-img') as HTMLImageElement)?.naturalWidth ?? 0)).toBeGreaterThan(0)
}

const CENTER = { x: 195, y: 420 }
const DESKTOP_CENTER = { x: 640, y: 420 }
const center = () => (isMobile() ? CENTER : DESKTOP_CENTER)

test.describe('图片查看手势', () => {
  test('双击放大到 2 倍，再双击还原；手机上连点两下只算一次双击', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png'])
    const c = center()
    expect(await scaleOf(page)).toBe(1)

    await doubleTap(page, c.x, c.y)
    await expect.poll(() => scaleOf(page)).toBe(2)
    // 给合成出来的第二次切换留出时间：以前双击会放大又被马上还原
    await page.waitForTimeout(400)
    expect(await scaleOf(page)).toBe(2)

    await doubleTap(page, c.x, c.y)
    await expect.poll(() => scaleOf(page)).toBe(1)
  })

  test('在偏离中心的地方双击：点的那一点还留在手指下面（偏差不超过 8 像素）', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png'])
    const { img } = await boxes(page)
    // 点在图片偏左、略偏上的地方，但离边缘不太近：太靠边时放大要把图片挪出边界才能对准，
    // 而“不能把图片拖出屏幕”优先，只会尽量往那边放大。上下方向同理（图片比舞台矮时上下最多挪 40 像素）
    const px = img.left + img.width * 0.35
    const py = img.top + img.height * 0.45

    await doubleTap(page, px, py)
    await expect.poll(() => scaleOf(page)).toBe(2)
    await page.waitForTimeout(350) // 等放大的过渡动画走完

    const after = await boxes(page)
    // 手指点的是图片上离中心 (px - cx, py - cy) 的那一点；放大后它应该还在 (px, py)
    const pointNow = { x: after.img.cx + (px - img.cx) * 2, y: after.img.cy + (py - img.cy) * 2 }
    expect(Math.abs(pointNow.x - px)).toBeLessThan(8)
    expect(Math.abs(pointNow.y - py)).toBeLessThan(8)
    // 图片确实是 2 倍
    expect(after.img.width / img.width).toBeCloseTo(2, 1)
  })

  test('双指捏合：以两指中点为中心放大', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png'])
    const { img } = await boxes(page)
    const mx = img.cx + 40
    const my = img.cy + 20
    await pointer(page, 'pointerdown', mx - 40, my, 1)
    await pointer(page, 'pointerdown', mx + 40, my, 2)
    for (let i = 1; i <= 5; i++) {
      await pointer(page, 'pointermove', mx - 40 - i * 12, my, 1)
      await pointer(page, 'pointermove', mx + 40 + i * 12, my, 2)
    }
    const s = await scaleOf(page)
    expect(s).toBeGreaterThan(1.5)
    // 中点下面的那一点没动
    const after = await boxes(page)
    expect(Math.abs(after.img.cx + (mx - img.cx) * s - mx)).toBeLessThan(8)
    expect(Math.abs(after.img.cy + (my - img.cy) * s - my)).toBeLessThan(8)
    await pointer(page, 'pointerup', mx - 100, my, 1)
    await pointer(page, 'pointerup', mx + 100, my, 2)
    expect(await scaleOf(page)).toBeCloseTo(s, 3)
  })

  test('放大后把图片往一边一直拖：边缘最多越过屏幕 40 像素，不会被拖出屏幕', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png'])
    const c = center()
    await doubleTap(page, c.x, c.y)
    await expect.poll(() => scaleOf(page)).toBe(2)
    await page.waitForTimeout(350)

    // 往左上一直拖出去很远：露出来的是图片的右下部分。右边缘最多越过舞台右边缘 40 像素；
    // 图片比舞台矮（宽）时本来就居中，这时最多挪 40 像素
    await drag(page, c.x, c.y, c.x - 2000, c.y - 2000, 8)
    await page.waitForTimeout(350)
    let b = await boxes(page)
    expect(b.img.right - b.stage.right).toBeLessThanOrEqual(40.5)
    expect(b.img.right - b.stage.right).toBeGreaterThanOrEqual(-40.5 - Math.max(0, (b.stage.width - b.img.width) / 2))
    expect(b.img.bottom - b.stage.bottom).toBeLessThanOrEqual(40.5)
    expect(b.img.bottom - b.stage.bottom).toBeGreaterThanOrEqual(-40.5 - Math.max(0, (b.stage.height - b.img.height) / 2))

    // 再往右下一直拖：露出来的是左上部分，左边缘、上边缘同理
    await drag(page, c.x, c.y, c.x + 2000, c.y + 2000, 8)
    await page.waitForTimeout(350)
    b = await boxes(page)
    expect(b.img.left - b.stage.left).toBeGreaterThanOrEqual(-40.5)
    expect(b.img.left - b.stage.left).toBeLessThanOrEqual(40.5 + Math.max(0, (b.stage.width - b.img.width) / 2))
    expect(b.img.top - b.stage.top).toBeGreaterThanOrEqual(-40.5)
    expect(b.img.top - b.stage.top).toBeLessThanOrEqual(40.5 + Math.max(0, (b.stage.height - b.img.height) / 2))
  })

  test('单击图片：藏起顶栏和文件名；再单击出现', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png'])
    const viewer = page.getByTestId('image-viewer')
    await expect(viewer).not.toHaveClass(/chrome-hidden/)
    await expect(page.getByTestId('viewer-caption')).toContainText('a.png')

    const c = center()
    if (isMobile()) await page.touchscreen.tap(c.x, c.y)
    else await page.mouse.click(c.x, c.y)
    await expect(viewer).toHaveClass(/chrome-hidden/)

    if (isMobile()) await page.touchscreen.tap(c.x, c.y)
    else await page.mouse.click(c.x, c.y)
    await expect(viewer).not.toHaveClass(/chrome-hidden/)
  })

  test('没放大时下滑超过 80 像素：关闭预览', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png'])
    await drag(page, 195, 300, 195, 460)
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
    // 只滑了不到 80 像素不关
  })

  test('没放大时左右滑动翻页；放大后左右滑动是移动图片，不翻页', async ({ page, api, workFolder }) => {
    await openViewer(page, api, workFolder, ['a.png', 'b.png', 'c.png'])
    const count = page.getByTestId('viewer-count')
    await expect(count).toHaveText('1 / 3')

    await drag(page, 300, 420, 120, 420)
    await expect(count).toHaveText('2 / 3')

    // 放大以后左右滑：还是这一张，图片横向挪了
    const c = center()
    await doubleTap(page, c.x, c.y)
    await expect.poll(() => scaleOf(page)).toBe(2)
    await page.waitForTimeout(350)
    const before = await boxes(page)
    await drag(page, 300, 420, 200, 420)
    await expect(count).toHaveText('2 / 3')
    await page.waitForTimeout(350)
    const after = await boxes(page)
    expect(Math.abs(after.img.cx - before.img.cx)).toBeGreaterThan(5)
  })
})
