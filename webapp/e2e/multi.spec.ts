import { expect, entryByName, loginViaUi, makeStamp, openFolder, test } from './helpers'

// 没有回收站：删除就是直接删掉硬盘上的东西。删什么都只确认一次，确认框里写明无法恢复。
test.describe('多选与删除', () => {
  test('多选两项批量删除：只确认一次，删掉就是删掉了', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const f1 = `${s}-del-one.txt`
    const f2 = `${s}-del-two.txt`
    await api.upload(workFolder, f1, Buffer.from('one'))
    await api.upload(workFolder, f2, Buffer.from('two'))

    await loginViaUi(page)
    await openFolder(page, workFolder)

    // 右键进入多选并选中第一项
    await entryByName(page, f1).click({ button: 'right' })
    await expect(page.getByTestId('sel-count')).toContainText('已选 1 项')
    // 点击第二项加入多选
    await entryByName(page, f2).click()
    await expect(page.getByTestId('sel-count')).toContainText('已选 2 项')

    // 批量删除：确认框写明无法恢复，只出现这一次
    await page.getByTestId('act-delete').click()
    await expect(page.getByTestId('dlg-msg')).toContainText('这 2 项')
    await expect(page.getByTestId('dlg-msg')).toContainText('删除后无法恢复')
    await page.getByTestId('dlg-confirm').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(entryByName(page, f1)).toHaveCount(0)
    await expect(entryByName(page, f2)).toHaveCount(0)

    // 接口核对：硬盘上确实没有了
    expect((await api.meta(`${workFolder}/${f1}`)).status).toBe(404)
    expect((await api.meta(`${workFolder}/${f2}`)).status).toBe(404)
    expect(await api.list(workFolder)).toEqual([])
  })

  test('删除文件夹：只确认一次；取消时还在，确认后连里面的内容一起没有了', async ({ page, api, workFolder }) => {
    const dir = makeStamp() + '-dir'
    const inner = `${workFolder}/${dir}/inside.txt`
    await api.mkdir(workFolder, dir)
    await api.upload(`${workFolder}/${dir}`, 'inside.txt', Buffer.from('x'))

    await loginViaUi(page)
    await openFolder(page, workFolder)

    // 取消：文件夹和里面的文件都还在
    await entryByName(page, dir).click({ button: 'right' })
    await page.getByTestId('act-delete').click()
    await expect(page.getByTestId('dlg-msg')).toContainText('文件夹')
    await expect(page.getByTestId('dlg-msg')).toContainText('里面的全部内容')
    await expect(page.getByTestId('dlg-msg')).toContainText('删除后无法恢复')
    await page.getByTestId('dlg-cancel').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(entryByName(page, dir)).toBeVisible()
    expect((await api.meta(inner)).status).toBe(200)

    // 确认：只确认这一次，之后不再弹第二个确认框
    await page.getByTestId('act-delete').click()
    await page.getByTestId('dlg-confirm').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(entryByName(page, dir)).toHaveCount(0)
    expect((await api.meta(`${workFolder}/${dir}`)).status).toBe(404)
    expect((await api.meta(inner)).status).toBe(404)
  })

  test('单项菜单里删一个文件：只确认一次', async ({ page, api, workFolder }) => {
    const name = makeStamp() + '-one.txt'
    await api.upload(workFolder, name, Buffer.from('one'))

    await loginViaUi(page)
    await openFolder(page, workFolder)
    const item = entryByName(page, name)
    await item.getByTestId('entry-more').click()
    await page.getByTestId('menu-delete').click()
    await expect(page.getByTestId('dlg-msg')).toContainText('删除后无法恢复')
    await page.getByTestId('dlg-confirm').click()
    await expect(page.locator('.dlg-mask')).toHaveCount(0)
    await expect(item).toHaveCount(0)
    expect((await api.meta(`${workFolder}/${name}`)).status).toBe(404)
  })
})
