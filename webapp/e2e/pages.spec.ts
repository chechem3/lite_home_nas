import { expect, loginViaUi, makeStamp, openFolder, test } from './helpers'

test.describe('其他页面与 PWA 资源', () => {
  test('最近页：刚上传的文件出现在最前面', async ({ page, api, workFolder }) => {
    const name = 'recent-' + makeStamp() + '.txt'
    // mtime 放到未来 60 秒，保证它排在真实板子上已有的文件前面
    await api.upload(workFolder, name, Buffer.from('recent'), Date.now() + 60_000)

    await loginViaUi(page)
    await page.getByTestId('nav-recent').click()
    const list = page.getByTestId('recent-list')
    await expect(list).toBeVisible()
    const names = await list.getByTestId('entry-name').allTextContents()
    expect(names[0]).toBe(name)
  })

  test('设置页：存储信息与版本号，与 /api/me 一致', async ({ page, api }) => {
    await loginViaUi(page)
    await page.getByTestId('nav-settings').click()
    await expect(page.getByTestId('settings-usage')).toBeVisible()
    const version = page.getByTestId('settings-version')
    await expect(version).not.toHaveText('—')
    const me = await api.me()
    await expect(version).toHaveText(me.version)
  })

  test('manifest 与 sw.js 资源', async ({ request }) => {
    const man = await request.get('/manifest.webmanifest')
    expect(man.status()).toBe(200)
    const json = (await man.json()) as { display: string; icons: Array<{ sizes: string }> }
    expect(json.display).toBe('standalone')
    const sizes = json.icons.map((i) => i.sizes)
    expect(sizes).toContain('192x192')
    expect(sizes).toContain('512x512')

    const sw = await request.get('/sw.js')
    expect(sw.status()).toBe(200)
    expect(sw.headers()['service-worker-allowed']).toBe('/')
  })

  test('Service Worker 注册成功（scope 为根）', async ({ page }) => {
    await page.goto('/')
    // 等应用启动完成：设了密码是登录页，没设密码是文件页
    await page
      .getByTestId('login-password')
      .or(page.getByTestId('nav-files'))
      .first()
      .waitFor({ state: 'visible', timeout: 20_000 })
    const scope = await page.evaluate(
      () =>
        Promise.race([
          navigator.serviceWorker.ready.then((r) => r.scope),
          new Promise<string>((_, rej) => setTimeout(() => rej(new Error('Service Worker 注册超时')), 20_000)),
        ])
    )
    expect(scope.endsWith('/')).toBe(true)
  })

  test('手机视口无横向滚动条', async ({ page, api, workFolder }) => {
    test.skip(test.info().project.name !== 'mobile', '仅手机视口执行')
    const fname = 'noscroll-' + makeStamp() + '.txt'
    await api.upload(workFolder, fname, Buffer.from('x'))
    await loginViaUi(page)
    await openFolder(page, workFolder)
    await expect(page.getByTestId('entry-item').filter({ hasText: fname })).toBeVisible()
    const ok = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)
    expect(ok).toBe(true)
  })
})
