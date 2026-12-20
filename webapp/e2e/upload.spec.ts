import { expect, entryByName, loginViaUi, makeBinary, openFolder, sha256, test, uploadViaUi } from './helpers'

test.describe('上传', () => {
  test('界面上传小文件，内容与大小和接口核对一致', async ({ page, api, workFolder }) => {
    const body = Buffer.from('上传内容 e2e ✓ 123', 'utf8')
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await uploadViaUi(page, [{ name: 'ui-upload.txt', mimeType: 'text/plain', buffer: body }])

    await expect(entryByName(page, 'ui-upload.txt')).toBeVisible({ timeout: 30_000 })
    const got = await api.raw(`${workFolder}/ui-upload.txt`)
    expect(got.status).toBe(200)
    expect(got.body.equals(body)).toBe(true)
    const meta = await api.meta(`${workFolder}/ui-upload.txt`)
    expect(meta.entry?.size).toBe(body.length)
  })

  test('界面上传约 12MB 文件验证分片上传（核对 sha256 与大小）', async ({ page, api, workFolder }) => {
    const body = makeBinary(12 * 1024 * 1024, 20261220)
    await loginViaUi(page)
    await openFolder(page, workFolder)

    await uploadViaUi(page, [{ name: 'big.bin', mimeType: 'application/octet-stream', buffer: body }])

    await expect(entryByName(page, 'big.bin')).toBeVisible({ timeout: 60_000 })
    const meta = await api.meta(`${workFolder}/big.bin`)
    expect(meta.entry?.size).toBe(body.length)
    const got = await api.raw(`${workFolder}/big.bin`)
    expect(got.status).toBe(200)
    expect(got.body.length).toBe(body.length)
    expect(sha256(got.body)).toBe(sha256(body))
  })
})
