import type { Locator, Page } from '@playwright/test'
import { expect, entryByName, loginViaUi, makeStamp, openFolder, PNG_1PX, test } from './helpers'

/** 已经在文件所在的文件夹里、预览关着：点开一个文本文件并点“编辑”，返回编辑框 */
async function openEditorAgain(page: Page, name: string): Promise<Locator> {
  await entryByName(page, name).click()
  await expect(page.getByTestId('preview-text')).toBeVisible()
  await page.getByTestId('text-edit').click()
  const editor = page.getByTestId('text-editor')
  await expect(editor).toBeVisible()
  return editor
}

/** 进入文件夹，打开一个文本文件并点“编辑”，返回编辑框 */
async function openEditor(page: Page, name: string, dir: string): Promise<Locator> {
  await openFolder(page, dir)
  await entryByName(page, name).click()
  await expect(page.getByTestId('preview-text')).toBeVisible()
  await page.getByTestId('text-edit').click()
  const editor = page.getByTestId('text-editor')
  await expect(editor).toBeVisible()
  return editor
}

test.describe('新建文件与在线编辑', () => {
  test('F1 “添加 → 新建文件”：建出空文件并直接进入编辑', async ({ page, api, workFolder }) => {
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('fab-add').click()
    await page.getByTestId('fab-new-file').click()
    await page.getByTestId('dlg-input').fill('笔记.txt')
    await page.getByTestId('dlg-confirm').click()

    // 直接进入编辑：预览开着，标题是文件名，编辑框是空的
    await expect(page.getByTestId('preview-layer')).toBeVisible()
    await expect(page.getByTestId('preview-title')).toHaveText('笔记.txt')
    await expect(page.getByTestId('text-editor')).toHaveValue('')

    // 硬盘上是一个 0 字节的文件
    const entry = (await api.list(workFolder)).find((e) => e.name === '笔记.txt')
    expect(entry?.size).toBe(0)

    // 写两行、保存：回到预览，内容是刚写的
    await page.getByTestId('text-editor').fill('第一行\n第二行')
    await page.getByTestId('edit-save').click()
    await expect(page.getByTestId('preview-text')).toHaveText('第一行\n第二行')
    expect(await api.text(`${workFolder}/笔记.txt`)).toBe('第一行\n第二行')
  })

  test('F2 编辑并保存：关掉再打开还是新内容，修改时间是保存的时间', async ({ page, api, workFolder }) => {
    const content = '第一行\n第二行：改过了'
    await api.upload(workFolder, '笔记.txt', Buffer.from('第一版'), Date.now() - 3600_000)
    await loginViaUi(page)
    const openedAt = Date.now()

    const editor = await openEditor(page, '笔记.txt', workFolder)
    await expect(editor).toHaveValue('第一版')
    await editor.fill(content)
    await expect(page.getByTestId('edit-state')).toHaveText('已修改')
    await page.getByTestId('edit-save').click()
    await expect(page.getByTestId('preview-text')).toHaveText(content)

    // 硬盘上是新内容；修改时间是保存的时间（上传时指定的是一个小时以前，不会沿用）
    expect(await api.text(`${workFolder}/笔记.txt`)).toBe(content)
    const meta = await api.meta(`${workFolder}/笔记.txt`)
    expect(meta.entry?.size).toBe(Buffer.byteLength(content))
    expect(Date.parse(meta.entry!.mtime)).toBeGreaterThanOrEqual(openedAt - 2000)

    // 关掉预览：列表里还在；再打开，还是新内容
    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
    await expect(entryByName(page, '笔记.txt')).toBeVisible()
    await entryByName(page, '笔记.txt').click()
    await expect(page.getByTestId('preview-text')).toHaveText(content)
    await page.getByTestId('preview-close').click()
  })

  test('F3（预期 FAIL）同名文件已经存在：不覆盖，输入框变成“笔记 (1).txt”', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, '笔记.txt', Buffer.from('原来的内容'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('fab-add').click()
    await page.getByTestId('fab-new-file').click()
    await page.getByTestId('dlg-input').fill('笔记.txt')
    await page.getByTestId('dlg-confirm').click()

    // 对话框还在，提示换名字，输入框里已经改成“笔记 (1).txt”
    await expect(page.getByTestId('dlg-input')).toHaveValue('笔记 (1).txt')
    await page.getByTestId('dlg-cancel').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)

    expect(await api.text(`${workFolder}/笔记.txt`)).toBe('原来的内容')
    const notes = (await api.list(workFolder)).filter((e) => e.name.startsWith('笔记'))
    expect(notes.map((e) => e.name)).toEqual(['笔记.txt'])
  })

  test('F4 改了没保存就取消、关闭、按系统返回：都先问一句；放弃以后内容没变', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, '笔记.txt', Buffer.from('原来的内容'))
    await loginViaUi(page)

    const editor = await openEditor(page, '笔记.txt', workFolder)
    await editor.fill('改了一半')

    // 取消：问“放弃修改？”，选“继续编辑”，回到编辑框，改的还在
    await page.getByTestId('edit-cancel').click()
    await expect(page.locator('.dlg-title')).toHaveText('放弃修改？')
    await page.getByTestId('dlg-cancel').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(page.getByTestId('text-editor')).toHaveValue('改了一半')

    // 系统返回：也先问。选“继续编辑”，预览还开着、改的还在
    await page.goBack()
    await expect(page.locator('.dlg-title')).toHaveText('放弃修改？')
    await page.getByTestId('dlg-cancel').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(page.getByTestId('preview-layer')).toBeVisible()
    await expect(page.getByTestId('text-editor')).toHaveValue('改了一半')

    // 再按系统返回，这回选“放弃”：预览关掉，只退了这一层，还在原来的文件夹里
    await page.goBack()
    await expect(page.locator('.dlg-title')).toHaveText('放弃修改？')
    await page.getByTestId('dlg-confirm').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)

    // 关闭按钮也一样会问
    await entryByName(page, '笔记.txt').click()
    await page.getByTestId('text-edit').click()
    await page.getByTestId('text-editor').fill('又改了一半')
    await page.getByTestId('preview-close').click()
    await expect(page.locator('.dlg-title')).toHaveText('放弃修改？')
    await page.getByTestId('dlg-confirm').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)

    expect(await api.text(`${workFolder}/笔记.txt`)).toBe('原来的内容')
  })

  test('F5 编辑期间文件在别处被改了：保存时给出“重新加载 / 仍然保存”', async ({ page, api, workFolder }) => {
    const path = `${workFolder}/笔记.txt`
    await api.upload(workFolder, '笔记.txt', Buffer.from('开始的内容'))
    await loginViaUi(page)

    // 第一遍：选“重新加载”，看到的是别处写入的内容
    let editor = await openEditor(page, '笔记.txt', workFolder)
    await editor.fill('手机上改的')
    await api.overwrite(workFolder, '笔记.txt', Buffer.from('电脑上改的'))
    await page.getByTestId('edit-save').click()
    await expect(page.getByTestId('edit-conflict')).toBeVisible()
    expect(await api.text(path)).toBe('电脑上改的') // 冲突的时候什么都没写进去
    await page.getByTestId('edit-reload').click()
    await expect(page.getByTestId('preview-text')).toHaveText('电脑上改的')
    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)

    // 第二遍：选“仍然保存”，以文本框里的为准
    editor = await openEditorAgain(page, '笔记.txt')
    await editor.fill('手机上改的')
    await api.overwrite(workFolder, '笔记.txt', Buffer.from('电脑上又改的'))
    await page.getByTestId('edit-save').click()
    await expect(page.getByTestId('edit-conflict')).toBeVisible()
    await page.getByTestId('edit-force-save').click()
    await expect(page.getByTestId('preview-text')).toHaveText('手机上改的')
    expect(await api.text(path)).toBe('手机上改的')
    await page.getByTestId('preview-close').click()
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)

    // 没有冲突时正常保存，不会误报
    editor = await openEditorAgain(page, '笔记.txt')
    await editor.fill('再改一次')
    await page.getByTestId('edit-save').click()
    await expect(page.getByTestId('preview-text')).toHaveText('再改一次')
    await expect(page.getByTestId('edit-conflict')).toHaveCount(0)
  })

  test('F6 单项菜单里复制文件名、复制路径', async ({ page, context, api, workFolder }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await api.upload(workFolder, '照片.jpg', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)
    const item = entryByName(page, '照片.jpg')

    const readClipboard = (): Promise<string> => page.evaluate(() => navigator.clipboard.readText())

    await item.getByTestId('entry-more').click()
    await page.getByTestId('menu-copy-name').click()
    await expect(page.locator('.toast').filter({ hasText: '已复制文件名' })).toBeVisible()
    expect(await readClipboard()).toBe('照片.jpg')

    await item.getByTestId('entry-more').click()
    await page.getByTestId('menu-copy-path').click()
    await expect(page.locator('.toast').filter({ hasText: '已复制路径' })).toBeVisible()
    expect(await readClipboard()).toBe(`/${workFolder}/照片.jpg`)
  })

  test('F7 重命名时只选中原名，扩展名没被选中', async ({ page, api, workFolder }) => {
    const newName = '全家福-' + makeStamp()
    await api.upload(workFolder, '照片.jpg', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, '照片.jpg').getByTestId('entry-more').click()
    await page.getByTestId('menu-rename').click()
    const input = page.getByTestId('dlg-input')
    await expect(input).toHaveValue('照片.jpg')
    const selection = await input.evaluate((el) => [el.selectionStart, el.selectionEnd])
    expect(selection).toEqual([0, '照片'.length])

    // 直接输入就是换名字，扩展名还在
    await page.keyboard.insertText(newName)
    await expect(input).toHaveValue(newName + '.jpg')
    await page.getByTestId('dlg-confirm').click()
    await expect(entryByName(page, newName + '.jpg')).toBeVisible()
    expect((await api.meta(`${workFolder}/${newName}.jpg`)).status).toBe(200)
  })

  test('F9 Windows 换行符（CRLF）的文件：改完保存，换行符和原来一样；没改过时不显示“已修改”', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'win.txt', Buffer.from('第一行\r\n第二行\r\n'))
    await loginViaUi(page)

    const editor = await openEditor(page, 'win.txt', workFolder)
    await expect(editor).toHaveValue('第一行\n第二行\n')
    await expect(page.getByTestId('edit-state')).toHaveText('')

    await editor.fill('第一行\n第二行：改了\n第三行\n')
    await page.getByTestId('edit-save').click()
    await expect(page.getByTestId('preview-text')).toHaveText('第一行\n第二行：改了\n第三行\n')
    // 硬盘上还是 Windows 的换行符，新加的行也一样
    expect(await api.text(`${workFolder}/win.txt`)).toBe('第一行\r\n第二行：改了\r\n第三行\r\n')
  })

  test('F8（预期 FAIL）越界的、不该改的都被拒绝，文件没被改动', async ({ api, workFolder }) => {
    test.skip(test.info().project.name !== 'mobile', '只走接口，一种视口就够')

    // 开头带空字节的“图片”（PNG 的文件头就是这样）
    await api.upload(workFolder, '图片.png', Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), Buffer.from([0, 0])]))
    expect((await api.create(workFolder, '笔记.txt')).status).toBe(200)

    // 一个合法的、但不是文件现在修改时间的时间（一个小时以前）
    const now = (await api.meta(`${workFolder}/笔记.txt`)).entry!.mtime
    const stale = new Date(Date.parse(now) - 3600_000).toISOString()

    const cases: Array<[string, () => Promise<number>, number]> = [
      ['路径越界（../x.txt）', async () => (await api.saveText('../x.txt', 'x')).status, 400],
      ['目标是文件夹', async () => (await api.saveText(workFolder, 'x')).status, 400],
      ['不是文本文件（图片）', async () => (await api.saveText(`${workFolder}/图片.png`, 'x')).status, 415],
      ['内容超过 256KB', async () => (await api.saveText(`${workFolder}/笔记.txt`, 'a'.repeat(256 * 1024 + 1))).status, 413],
      ['整个请求体超过 2MB', async () => (await api.saveText(`${workFolder}/笔记.txt`, 'a'.repeat(2 * 1024 * 1024))).status, 413],
      ['带着过期的修改时间', async () => (await api.saveText(`${workFolder}/笔记.txt`, 'x', stale)).status, 409],
      ['新建文件的名字里带 /', async () => (await api.create(workFolder, 'a/b.txt')).status, 400],
    ]
    for (const [what, run, want] of cases) {
      expect(await run(), what).toBe(want)
    }

    // 被拒绝的这些没有改动文件，也没有多出文件
    expect(await api.text(`${workFolder}/笔记.txt`)).toBe('')
    const names = (await api.list(workFolder)).map((e) => e.name).sort()
    expect(names).toEqual(['图片.png', '笔记.txt'].sort())
  })
})
