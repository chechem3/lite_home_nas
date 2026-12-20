import { expect, closeSheet, entryByName, loginViaUi, makeStamp, openFolder, test } from './helpers'

test.describe('文件页基础操作', () => {
  test('界面新建文件夹并出现在列表和接口', async ({ page, api, workFolder }) => {
    await loginViaUi(page)
    await openFolder(page, workFolder)
    const sub = 'sub-' + makeStamp()

    await page.getByTestId('fab-add').click()
    await page.getByTestId('fab-new-folder').click()
    const input = page.getByTestId('dlg-input')
    await expect(input).toBeVisible()
    await input.fill(sub)
    await page.getByTestId('dlg-confirm').click()

    const item = entryByName(page, sub)
    await expect(item).toBeVisible()
    const names = (await api.list(workFolder)).map((e) => e.name)
    expect(names).toContain(sub)
  })

  test('接口上传的文件出现在列表里', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'api-file.txt', Buffer.from('# e2e 接口上传\nhello'))
    await loginViaUi(page)
    await openFolder(page, workFolder)
    await expect(entryByName(page, 'api-file.txt')).toBeVisible()
    const entry = (await api.list(workFolder)).find((e) => e.name === 'api-file.txt')
    expect(entry?.size).toBeGreaterThan(0)
  })

  test('界面重命名，列表和接口都显示新名字', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'rename-me.txt', Buffer.from('abc'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    const row = entryByName(page, 'rename-me.txt')
    await row.getByTestId('entry-more').click()
    await page.getByTestId('menu-rename').click()

    const input = page.getByTestId('dlg-input')
    await expect(input).toBeVisible()
    await input.fill('renamed-done.txt')
    await page.getByTestId('dlg-confirm').click()

    await expect(entryByName(page, 'renamed-done.txt')).toBeVisible()
    await expect(entryByName(page, 'rename-me.txt')).toHaveCount(0)
    expect((await api.meta(`${workFolder}/renamed-done.txt`)).status).toBe(200)
    expect((await api.meta(`${workFolder}/rename-me.txt`)).status).toBe(404)
  })

  test('移动到子文件夹：原位置消失、新位置出现', async ({ page, api, workFolder }) => {
    const sub = 'dest-' + makeStamp()
    await api.mkdir(workFolder, sub)
    await api.upload(workFolder, 'mover.txt', Buffer.from('move me'))

    await loginViaUi(page)
    await openFolder(page, workFolder)

    // 右键进入多选（选中该文件），点“移动到”
    const row = entryByName(page, 'mover.txt')
    await row.click({ button: 'right' })
    await expect(page.getByTestId('sel-count')).toContainText('已选 1 项')
    await page.getByTestId('act-move').click()

    // 文件夹选择器：进入工作目录，再进入子目录，选择
    const fpWork = page.getByTestId('fp-item').filter({ hasText: workFolder })
    await expect(fpWork).toBeVisible()
    await fpWork.click()
    const fpSub = page.getByTestId('fp-item').filter({ hasText: sub })
    await expect(fpSub).toBeVisible()
    await fpSub.click()
    await page.getByTestId('fp-choose').click()

    await expect(entryByName(page, 'mover.txt')).toHaveCount(0)
    expect((await api.meta(`${workFolder}/${sub}/mover.txt`)).status).toBe(200)
    expect((await api.meta(`${workFolder}/mover.txt`)).status).toBe(404)
  })

  test('排序：名称/时间/大小、升降序', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const fAlpha = `${s}-alpha.txt`
    const fBeta = `${s}-beta.txt`
    const fGamma = `${s}-gamma.txt`
    const t = Date.now()
    // 上传顺序 gamma → beta → alpha；X-Mtime 递增，两种实现（尊重/忽略头）下“时间降序”都是 alpha 最前
    await api.upload(workFolder, fGamma, Buffer.alloc(100, 1), t + 1000)
    await api.upload(workFolder, fBeta, Buffer.alloc(500, 2), t + 2000)
    await api.upload(workFolder, fAlpha, Buffer.alloc(2000, 3), t + 3000)

    await loginViaUi(page)
    await openFolder(page, workFolder)
    const names = async (): Promise<string[]> => page.getByTestId('entry-name').allTextContents()

    const setSort = async (key: string, order?: 'asc' | 'desc'): Promise<void> => {
      await page.getByTestId('files-more').click()
      await page.getByTestId('sort-' + key).click()
      if (order) await page.getByTestId('order-' + order).click()
      await closeSheet(page)
    }

    // 名称升序（默认）
    await expect(page.getByTestId('entry-name')).toHaveText([fAlpha, fBeta, fGamma])
    // 名称降序：只反转文件顺序
    await setSort('name', 'desc')
    await expect(page.getByTestId('entry-name')).toHaveText([fGamma, fBeta, fAlpha])
    // 时间降序：alpha 最前
    await setSort('mtime', 'desc')
    await expect(page.getByTestId('entry-name')).toHaveText([fAlpha, fBeta, fGamma])
    // 时间升序
    await setSort('mtime', 'asc')
    await expect(page.getByTestId('entry-name')).toHaveText([fGamma, fBeta, fAlpha])
    // 大小升序：gamma(100) → beta(500) → alpha(2000)
    await setSort('size', 'asc')
    await expect(page.getByTestId('entry-name')).toHaveText([fGamma, fBeta, fAlpha])
    // 大小降序
    await setSort('size', 'desc')
    await expect(page.getByTestId('entry-name')).toHaveText([fAlpha, fBeta, fGamma])
    void names
  })

  test('视图切换列表/网格', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'view-toggle.txt', Buffer.from('view'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('files-more').click()
    await page.getByTestId('view-grid').click()
    await closeSheet(page)
    await expect(page.getByTestId('grid-view')).toBeVisible()
    await expect(page.getByTestId('grid-view').getByTestId('entry-name')).toHaveText(['view-toggle.txt'])

    await page.getByTestId('files-more').click()
    await page.getByTestId('view-list').click()
    await closeSheet(page)
    await expect(page.getByTestId('file-list')).toBeVisible()
  })

  test('搜索：部分文件名可搜到，结果带所在路径', async ({ page, api, workFolder }) => {
    const needle = 'needle-' + makeStamp()
    await api.upload(workFolder, needle + '-report.txt', Buffer.from('x'))
    await api.upload(workFolder, 'plain.txt', Buffer.from('y'))

    await loginViaUi(page)
    await openFolder(page, workFolder)
    await page.getByTestId('files-search').click()
    const input = page.getByTestId('search-input')
    await expect(input).toBeVisible()
    await input.fill(needle)
    await input.press('Enter')

    await expect(page.getByTestId('search-count')).toContainText('1')
    const item = page.getByTestId('search-results').getByTestId('entry-item').filter({ hasText: needle + '-report.txt' })
    await expect(item).toBeVisible()
    // 结果里带所在路径（父目录名）
    await expect(item).toContainText(workFolder)

    await page.getByTestId('search-cancel').click()
    await expect(page.getByTestId('fab-add')).toBeVisible()
  })
})
