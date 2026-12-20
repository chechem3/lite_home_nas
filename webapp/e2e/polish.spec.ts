import { expect, loginViaUi, makeStamp, openFolder, test } from './helpers'

test.describe('交互上的小改进', () => {
  test('列表很长时右下角出现“回到顶部”，点了回到顶部并消失', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    for (let i = 0; i < 60; i++) {
      await api.upload(workFolder, `${s}-${String(i).padStart(3, '0')}.txt`, Buffer.from('x'))
    }
    await loginViaUi(page)
    await openFolder(page, workFolder)
    const backTop = page.getByTestId('back-top')
    await expect(backTop).toHaveCount(0)

    await page.evaluate(() => window.scrollTo(0, 1500))
    await expect(backTop).toBeVisible()

    await backTop.click()
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0)
    await expect(backTop).toHaveCount(0)
  })

  test('“新建文件夹”对话框里输入名字后按回车：文件夹建出来', async ({ page, api, workFolder }) => {
    const name = 'enter-' + makeStamp()
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('fab-add').click()
    await page.getByTestId('fab-new-folder').click()
    const input = page.getByTestId('dlg-input')
    await input.fill(name)
    await input.press('Enter')

    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    expect((await api.list(workFolder)).map((e) => e.name)).toContain(name)
  })

  test('不用长按：点顶栏的“选择”就进入多选，按返回退出', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const f1 = `${s}-one.txt`
    const f2 = `${s}-two.txt`
    await api.upload(workFolder, f1, Buffer.from('1'))
    await api.upload(workFolder, f2, Buffer.from('2'))
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await page.getByTestId('files-select').click()
    await expect(page.getByTestId('sel-count')).toHaveText('已选 0 项')
    await page.getByTestId('entry-item').filter({ hasText: f1 }).click()
    await page.getByTestId('entry-item').filter({ hasText: f2 }).click()
    await expect(page.getByTestId('sel-count')).toHaveText('已选 2 项')

    await page.goBack()
    await expect(page.getByTestId('sel-count')).toHaveCount(0)
    await expect(page.getByTestId('breadcrumb')).toContainText(workFolder)
    await expect(page.getByTestId('files-select')).toBeVisible()
  })
})
