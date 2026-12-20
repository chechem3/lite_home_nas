import { expect, entryByName, loginViaUi, makeBinary, makePdf, openFolder, PNG_1PX, test } from './helpers'

test.describe('预览', () => {
  test('图片：全屏查看器可开关，缩略图接口 200', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'pic.png', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, 'pic.png').click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await expect(page.getByTestId('viewer-count')).toHaveText('1 / 1')

    // 后端缩略图可能需要一点时间生成
    await expect
      .poll(() => api.thumbOk(`${workFolder}/pic.png`), { timeout: 30_000, intervals: [500, 1000, 2000] })
      .toBe(true)

    await page.getByTestId('viewer-close').click()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
  })

  test('文本：能看到内容', async ({ page, api, workFolder }) => {
    const content = '# e2e 文本\n内容 content-12345'
    await api.upload(workFolder, 'note.md', Buffer.from(content, 'utf8'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, 'note.md').click()
    await expect(page.getByTestId('preview-layer')).toBeVisible()
    await expect(page.getByTestId('preview-text')).toContainText('内容 content-12345')

    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
  })

  test('视频：预览层能打开，raw 支持 Range 返回 206', async ({ page, api, workFolder }) => {
    const body = makeBinary(256 * 1024, 42)
    await api.upload(workFolder, 'clip.mp4', body)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, 'clip.mp4').click()
    await expect(page.getByTestId('preview-layer')).toBeVisible()
    await expect(page.getByTestId('preview-title')).toContainText('clip.mp4')

    const range = await api.rawRange(`${workFolder}/clip.mp4`, 0, 99)
    expect(range.status).toBe(206)
    expect(range.body.length).toBe(100)
    expect(range.headers['content-range']).toBe(`bytes 0-99/${body.length}`)

    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
  })

  test('PDF：预览层能打开且 iframe 指向 raw，Range 返回 206', async ({ page, api, workFolder }) => {
    const body = makePdf()
    await api.upload(workFolder, 'doc.pdf', body)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, 'doc.pdf').click()
    await expect(page.getByTestId('preview-layer')).toBeVisible()
    const frame = page.getByTestId('preview-frame')
    await expect(frame).toBeVisible()
    expect(await frame.getAttribute('src')).toContain('/api/raw')

    const range = await api.rawRange(`${workFolder}/doc.pdf`, 0, 49)
    expect(range.status).toBe(206)
    expect(range.body.length).toBe(50)
    expect(range.headers['content-range']).toBe(`bytes 0-49/${body.length}`)

    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
  })
})
