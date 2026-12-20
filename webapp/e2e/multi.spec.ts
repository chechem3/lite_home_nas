import { expect, entryByName, loginViaUi, makeStamp, openFolder, test } from './helpers'

test.describe('多选与回收站', () => {
  test('多选两项批量删除；回收站里恢复一项、彻底删除另一项', async ({ page, api, workFolder }) => {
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

    // 批量删除（确认）
    await page.getByTestId('act-delete').click()
    await expect(page.getByTestId('dlg-confirm')).toBeVisible()
    await page.getByTestId('dlg-confirm').click()
    await expect(entryByName(page, f1)).toHaveCount(0)
    await expect(entryByName(page, f2)).toHaveCount(0)

    // 回收站里能看到这两项
    await page.getByTestId('nav-trash').click()
    const t1 = page.getByTestId('trash-list').getByTestId('entry-item').filter({ hasText: f1 })
    const t2 = page.getByTestId('trash-list').getByTestId('entry-item').filter({ hasText: f2 })
    await expect(t1).toBeVisible()
    await expect(t2).toBeVisible()

    // 恢复第一项
    await t1.click()
    await page.getByTestId('trash-restore').click()
    await expect(page.getByTestId('dlg-confirm')).toBeVisible()
    await page.getByTestId('dlg-confirm').click()
    await expect(t1).toHaveCount(0)
    await expect(t2).toBeVisible()

    // 彻底删除第二项
    await t2.click()
    await page.getByTestId('trash-purge').click()
    await expect(page.getByTestId('dlg-confirm')).toBeVisible()
    await page.getByTestId('dlg-confirm').click()
    await expect(t2).toHaveCount(0)

    // 接口核对：第一项已恢复，第二项已删除
    const names = (await api.list(workFolder)).map((e) => e.name)
    expect(names).toContain(f1)
    expect(names).not.toContain(f2)
  })
})
