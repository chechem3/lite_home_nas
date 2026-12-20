import { expect, entryByName, loginViaUi, makeStamp, openFolder, PNG_1PX, test } from './helpers'

// “系统返回”用 page.goBack() 模拟：它和安卓的返回手势、返回键是同一个机制（浏览器历史后退）。
// workFolder 是每个用例在根目录下自己建的文件夹。

test.describe('系统返回只关掉最上面的浮层', () => {
  test('预览图片时按返回：只退出预览，还停在原来的文件夹', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'pic.png', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, 'pic.png').click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(page.getByTestId('preview-layer')).toHaveCount(0)

    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
    await expect(entryByName(page, 'pic.png')).toBeVisible()
  })

  test('“更多”菜单、新建文件夹对话框、搜索层：按返回都只关这一层', async ({ page, api, workFolder }) => {
    await api.upload(workFolder, 'a.txt', Buffer.from('a'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('files-more').click()
    await expect(page.getByTestId('sheet-mask')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('sheet-mask')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)

    await page.getByTestId('fab-add').click()
    await page.getByTestId('fab-new-folder').click()
    await expect(page.getByTestId('dlg-input')).toBeVisible()
    await page.goBack()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)

    await page.getByTestId('files-search').click()
    await expect(page.getByTestId('search-input')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('search-input')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
  })

  test('多选里点“删除”弹出确认框：按返回两次，第一次只关确认框、仍是多选，第二次退出多选', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const f1 = `${s}-one.txt`
    const f2 = `${s}-two.txt`
    await api.upload(workFolder, f1, Buffer.from('1'))
    await api.upload(workFolder, f2, Buffer.from('2'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, f1).click({ button: 'right' })
    await entryByName(page, f2).click()
    await expect(page.getByTestId('sel-count')).toContainText('已选 2 项')

    await page.getByTestId('act-delete').click()
    await expect(page.getByTestId('dlg-msg')).toBeVisible()
    await page.goBack()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(page.getByTestId('sel-count')).toContainText('已选 2 项')

    await page.goBack()
    await expect(page.getByTestId('sel-count')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
    await expect(entryByName(page, f1)).toBeVisible()
  })

  test('预览关掉以后再按一次返回，才回到上一层文件夹（只退一层）', async ({ page, api, workFolder }) => {
    const sub = 'sub-' + makeStamp()
    await api.mkdir(workFolder, sub)
    await api.upload(`${workFolder}/${sub}`, 'pic.png', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)
    await openFolder(page, sub)

    await entryByName(page, 'pic.png').click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(sub)

    await page.goBack()
    await expect(page.getByTestId('breadcrumb')).not.toContainText(sub)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
  })

  test('搜索结果里点进一个文件夹，按返回：回到搜索前的那个文件夹，不会多退一层', async ({ page, api, workFolder }) => {
    const sub = 'findme-' + makeStamp()
    await api.mkdir(workFolder, sub)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('files-search').click()
    await page.getByTestId('search-input').fill(sub)
    await page.getByTestId('search-input').press('Enter')
    await page.getByTestId('search-results').getByTestId('entry-item').filter({ hasText: sub }).click()
    await expect(page.getByTestId('search-input')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(sub)

    await page.goBack()
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
    await expect(page.getByTestId('breadcrumb')).not.toContainText(sub)
    await expect(page.getByTestId('search-input')).toHaveCount(0)
    // 再退一次就到了根目录：中间没有多出来的一条“页面没变”的记录
    await page.goBack()
    await expect(page.getByTestId('breadcrumb')).toHaveCount(0)
    await expect(page.getByTestId('entry-item').filter({ hasText: workFolder })).toBeVisible()
  })

  test('用界面上的按钮关掉浮层以后再按前进：什么都不会重新打开', async ({ page, api, workFolder }) => {
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('files-more').click()
    await expect(page.getByTestId('sheet-mask')).toBeVisible()
    await page.getByTestId('sheet-mask').click({ position: { x: 8, y: 8 } })
    await expect(page.getByTestId('sheet-mask')).toHaveCount(0)
    await page.waitForTimeout(200)

    await page.goForward()
    await page.waitForTimeout(300)
    await expect(page.getByTestId('sheet-mask')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
    // 前进到的那条记录是关掉的浮层留下的：应用应当自己再退回去，下一次按返回照常回到上一层
    await page.goBack()
    await expect(page.getByTestId('breadcrumb')).toHaveCount(0)
  })

  test('预览开着时按返回，不会再像以前那样直接退到上一层文件夹', async ({ page, api, workFolder }) => {
    const sub = 'deep-' + makeStamp()
    await api.mkdir(workFolder, sub)
    await api.upload(`${workFolder}/${sub}`, 'pic.png', PNG_1PX)
    await loginViaUi(page)
    await openFolder(page, workFolder)
    await openFolder(page, sub)

    await entryByName(page, 'pic.png').click()
    await expect(page.getByTestId('image-viewer')).toBeVisible()
    await page.goBack()
    await expect(page.getByTestId('image-viewer')).toHaveCount(0)
    // 以前的做法是“路由一变就关预览”，结果是返回直接退到上一层；现在地址和文件夹都不变
    await expect(page.getByTestId('breadcrumb')).toContainText(sub)
    expect(new URL(page.url()).hash).toContain(encodeURIComponent(sub))
  })
})
