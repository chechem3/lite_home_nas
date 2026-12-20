import { expect, PASSWORD, passwordRequired, test } from './helpers'

// 设了密码才有登录页；没设密码时这几个用例没有意义，跳过。
// 没设密码的情况单独有一个用例。
const withPassword = '只在设了密码时执行'

test.describe('登录与会话', () => {
  test('未登录访问首页被带到登录页', async ({ page, api }) => {
    test.skip(!(await passwordRequired(api)), withPassword)
    await page.goto('/')
    const pw = page.getByTestId('login-password')
    await pw.waitFor({ state: 'visible', timeout: 20_000 })
    expect(new URL(page.url()).hash).toBe('#/login')
    await expect(page.getByTestId('login-submit')).toBeVisible()
  })

  test('错误密码提示“密码不正确”', async ({ page, api }) => {
    test.skip(!(await passwordRequired(api)), withPassword)
    await page.goto('/')
    const pw = page.getByTestId('login-password')
    await pw.waitFor({ state: 'visible' })
    await pw.fill('definitely-wrong-password')
    await page.getByTestId('login-submit').click()
    await expect(page.getByTestId('login-error')).toContainText('密码不正确')
    // 仍在登录页
    await expect(page.getByTestId('login-password')).toBeVisible()
  })

  test('正确密码登录进入文件页', async ({ page, api }) => {
    test.skip(!(await passwordRequired(api)), withPassword)
    await page.goto('/')
    await page.getByTestId('login-password').fill(PASSWORD)
    await page.getByTestId('login-submit').click()
    await expect(page.getByTestId('nav-files')).toBeVisible()
    await expect(page.getByTestId('login-password')).toHaveCount(0)
    expect(new URL(page.url()).hash).toBe('#/files')
  })

  test('刷新页面后不用重新登录（会话 Cookie 保持）', async ({ page, api }) => {
    const hasPassword = await passwordRequired(api)
    await page.goto('/')
    const loginForm = page.getByTestId('login-password')
    await expect(loginForm.or(page.getByTestId('nav-files')).first()).toBeVisible({ timeout: 20_000 })
    if (await loginForm.isVisible()) {
      await loginForm.fill(PASSWORD)
      await page.getByTestId('login-submit').click()
    }
    await expect(page.getByTestId('nav-files')).toBeVisible()

    await page.reload()
    await expect(page.getByTestId('nav-files')).toBeVisible()
    await expect(page.getByTestId('login-password')).toHaveCount(0)
    // 设了密码：登录后被带到 #/files。没设密码：地址栏保持原样（不带 #），路由默认就是文件页
    expect(new URL(page.url()).hash).toBe(hasPassword ? '#/files' : '')
  })

  test('没设密码：打开就是文件页，设置页没有“退出登录”', async ({ page, api }) => {
    test.skip(await passwordRequired(api), '只在没设密码时执行')
    await page.goto('/')
    await expect(page.getByTestId('nav-files')).toBeVisible({ timeout: 20_000 })
    await expect(page.getByTestId('login-password')).toHaveCount(0)
    // 没经过登录这一步，地址栏没有被改写
    expect(new URL(page.url()).hash).toBe('')
    await page.getByTestId('nav-settings').click()
    await expect(page.getByTestId('settings-no-password')).toBeVisible()
    await expect(page.getByTestId('logout-btn')).toHaveCount(0)
  })
})
