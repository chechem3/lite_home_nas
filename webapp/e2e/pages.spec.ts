import { expect, loginViaUi, makeStamp, openFolder, test } from './helpers'

test.describe('其他页面与 PWA 资源', () => {
  test('底部导航只有“文件”和“设置”；去掉的老地址落到文件页', async ({ page }) => {
    await loginViaUi(page)
    const items = page.locator('.app-nav .nav-item')
    await expect(items).toHaveText(['文件', '设置'])
    await expect(page.getByTestId('nav-recent')).toHaveCount(0)
    await expect(page.getByTestId('nav-trash')).toHaveCount(0)

    for (const hash of ['#/recent', '#/trash']) {
      await page.goto('/' + hash)
      await expect(page.getByTestId('nav-files')).toHaveClass(/active/)
      await expect(page.getByTestId('file-list').or(page.getByTestId('empty-upload'))).toBeVisible()
    }
  })

  test('“最近”“回收站”的接口已经没有了，一律 404', async ({ api }) => {
    for (const [method, path] of [
      ['GET', '/api/fs/recent'],
      ['GET', '/api/trash/list'],
      ['POST', '/api/trash/restore'],
      ['POST', '/api/trash/delete'],
      ['POST', '/api/trash/empty'],
    ] as const) {
      const res = await api.ctx[method.toLowerCase() as 'get' | 'post'](path, { data: {} })
      expect(res.status(), `${method} ${path}`).toBe(404)
    }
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
    const json = (await man.json()) as { display: string; icons: Array<{ sizes: string }>; shortcuts?: unknown[] }
    expect(json.display).toBe('standalone')
    const sizes = json.icons.map((i) => i.sizes)
    expect(sizes).toContain('192x192')
    expect(sizes).toContain('512x512')
    // 主屏幕图标的长按菜单里不再有“最近”的快捷方式
    expect(json.shortcuts ?? []).toHaveLength(0)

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
