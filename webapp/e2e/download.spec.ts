import fs from 'node:fs'
import { expect, entryByName, loginViaUi, makeStamp, openFolder, test } from './helpers'

test.describe('下载', () => {
  test('单文件下载：内容和上传的一致', async ({ page, api, workFolder }) => {
    const body = Buffer.from('download-me 下载内容 ✓', 'utf8')
    await api.upload(workFolder, 'dl.txt', body)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    const row = entryByName(page, 'dl.txt')
    const dlPromise = page.waitForEvent('download')
    await row.getByTestId('entry-more').click()
    await page.getByTestId('menu-download').click()
    const download = await dlPromise

    expect(download.suggestedFilename()).toBe('dl.txt')
    const saved = fs.readFileSync(await download.path())
    expect(saved.equals(body)).toBe(true)
  })

  test('多选打包下载 zip：魔数正确且包含两个文件', async ({ page, api, workFolder }) => {
    const s = makeStamp()
    const f1 = `${s}-zip-a.txt`
    const f2 = `${s}-zip-b.txt`
    await api.upload(workFolder, f1, Buffer.from('zip-a-content'))
    await api.upload(workFolder, f2, Buffer.from('zip-b-content 更长一些'))

    await loginViaUi(page)
    await openFolder(page, workFolder)

    await entryByName(page, f1).click({ button: 'right' })
    await expect(page.getByTestId('sel-count')).toContainText('已选 1 项')
    await entryByName(page, f2).click()
    await expect(page.getByTestId('sel-count')).toContainText('已选 2 项')

    const dlPromise = page.waitForEvent('download')
    await page.getByTestId('act-download').click()
    const download = await dlPromise

    expect(download.suggestedFilename()).toMatch(/\.zip$/)
    const zip = fs.readFileSync(await download.path())
    expect(zip.length).toBeGreaterThan(4)
    expect(zip.subarray(0, 4).toString('latin1')).toBe('PK\x03\x04')
    // zip 的本地文件头里保存着原始文件名
    expect(zip.includes(Buffer.from(f1, 'utf8'))).toBe(true)
    expect(zip.includes(Buffer.from(f2, 'utf8'))).toBe(true)
  })
})
