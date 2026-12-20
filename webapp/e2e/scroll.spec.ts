import type { APIRequestContext, Page } from '@playwright/test'
import { entryByName, expect, loginViaUi, makeStamp, openFolder, PNG_1PX, test } from './helpers'

// 滚动位置：回到看过的文件夹时回到离开时的位置，新进入时从顶部开始。
// 要让列表能滚动，先往工作目录里传几十个文件夹和文件。

const FILE_COUNT = 60
const FOLDER_COUNT = 30

class Many {
  constructor(readonly ctx: APIRequestContext) {}

  async upload(dir: string, name: string): Promise<void> {
    const res = await this.ctx.put(`/api/upload?path=${encodeURIComponent(dir)}&name=${encodeURIComponent(name)}&done=1`, {
      data: Buffer.from('x'),
      headers: { 'Content-Type': 'application/octet-stream' },
    })
    if (res.status() !== 200) throw new Error(`upload ${name}: HTTP ${res.status()}`)
  }

  async mkdir(parent: string, name: string): Promise<void> {
    const res = await this.ctx.post('/api/fs/mkdir', { data: { path: parent, name } })
    if (res.status() !== 200) throw new Error(`mkdir ${name}: HTTP ${res.status()}`)
  }

  /** 传 FILE_COUNT 个小文件，名字都以 prefix 开头 */
  async uploadFiles(dir: string, prefix: string): Promise<void> {
    for (let i = 0; i < FILE_COUNT; i++) {
      await this.upload(dir, `${prefix}-${String(i).padStart(3, '0')}.txt`)
    }
  }

  /** 建 FOLDER_COUNT 个文件夹：dir-000 … dir-029。返回最后一个的名字（它在列表里排在所有文件夹的末尾） */
  async mkdirs(dir: string): Promise<string> {
    for (let i = 0; i < FOLDER_COUNT; i++) {
      await this.mkdir(dir, `dir-${String(i).padStart(3, '0')}`)
    }
    return `dir-${String(FOLDER_COUNT - 1).padStart(3, '0')}`
  }
}

const scrollY = (page: Page): Promise<number> => page.evaluate(() => window.scrollY)

/** 把列表滚到中间，返回这时距离顶部的像素 */
async function scrollToListMiddle(page: Page): Promise<number> {
  await page.evaluate(() => window.scrollTo(0, 1200))
  await expect.poll(() => scrollY(page)).toBeGreaterThan(600)
  return scrollY(page)
}

/** 等列表重新加载完、滚动位置恢复好（相差不超过 2 像素） */
async function expectRestored(page: Page, marker: string, want: number): Promise<void> {
  await expect(page.getByTestId('entry-item').filter({ hasText: marker })).toBeAttached()
  // 列表出来以后应用才把位置滚回去：等两帧，别在它滚之前就下结论
  await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
  const diff = Math.abs((await scrollY(page)) - want)
  expect(diff, `滚动位置应回到 ${want}，实际相差 ${diff}`).toBeLessThan(3)
}

test.describe('滚动位置', () => {
  test('滚到中间，点一个在屏幕里的文件夹进去，按返回：回到原来的位置', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const many = new Many(api.ctx)
    const last = await many.mkdirs(workFolder)
    await many.uploadFiles(workFolder, s)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    // 文件夹排在列表前面：先滚到让最后一个文件夹出现在屏幕里，再记位置（点它时页面不会再滚）
    const target = page.getByTestId('entry-item').filter({ hasText: last })
    await target.scrollIntoViewIfNeeded()
    const y = await scrollY(page)
    expect(y).toBeGreaterThan(600)

    await target.click()
    await expect(page.getByTestId('breadcrumb')).toContainText(last)
    expect(await scrollY(page)).toBe(0)

    await page.goBack()
    await expectRestored(page, 'dir-000', y)
  })

  test('第一次进入一个文件夹时在顶部；重新点进去也从顶部开始', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const sub = 'sub-' + s
    await new Many(api.ctx).uploadFiles(workFolder, s)
    await api.mkdir(workFolder, sub)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await scrollToListMiddle(page)
    // 回到顶部去点文件夹（它在列表最前面）
    await page.evaluate(() => window.scrollTo(0, 0))
    await openFolder(page, sub)
    expect(await scrollY(page)).toBe(0)
    await page.goBack()
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
    // 不是返回、是重新点进去：从顶部开始
    await openFolder(page, sub)
    expect(await scrollY(page)).toBe(0)
  })

  test('滚到中间，点开一张图片，按返回关掉预览：位置不变', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    await new Many(api.ctx).uploadFiles(workFolder, s)
    await api.upload(workFolder, 'pic.png', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    // 先让这张图片出现在屏幕里，再记位置：点它的时候页面就不会再滚动
    await entryByName(page, 'pic.png').scrollIntoViewIfNeeded()
    const y = await scrollY(page)
    expect(y).toBeGreaterThan(0)
    await entryByName(page, 'pic.png').click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    expect(Math.abs((await scrollY(page)) - y)).toBeLessThan(3)
  })

  test('文件页滚到中间，去“设置”再按返回：回到原来的位置', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    await new Many(api.ctx).uploadFiles(workFolder, s)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    const y = await scrollToListMiddle(page)
    await page.getByTestId('nav-settings').click()
    await expect(page.getByTestId('settings-usage')).toBeVisible()
    await page.goBack()
    await expectRestored(page, `${s}-000.txt`, y)
  })
})
