import { expect, PASSWORD, test } from './helpers'

test.describe('登录与会话', () => {
  test('未登录访问首页被带到登录页', async ({ page }) => {
    await page.goto('/')
    const pw = page.getByTestId('login-password')
    await pw.waitFor({ state: 'visible', timeout: 20_000 })
    expect(new URL(page.url()).hash).toBe('#/login')
    await expect(page.getByTestId('login-submit')).toBeVisible()
  })

  test('错误密码提示“密码不正确”', async ({ page }) => {
    await page.goto('/')
    const pw = page.getByTestId('login-password')
    await pw.waitFor({ state: 'visible' })
    await pw.fill('definitely-wrong-password')
    await page.getByTestId('login-submit').click()
    await expect(page.getByTestId('login-error')).toContainText('密码不正确')
    // 仍在登录页
    await expect(page.getByTestId('login-password')).toBeVisible()
  })

  test('正确密码登录进入文件页', async ({ page }) => {
    await page.goto('/')
    await page.getByTestId('login-password').fill(PASSWORD)
    await page.getByTestId('login-submit').click()
    await expect(page.getByTestId('nav-files')).toBeVisible()
    await expect(page.getByTestId('login-password')).toHaveCount(0)
    expect(new URL(page.url()).hash).toBe('#/files')
  })

  test('刷新页面后不用重新登录（会话 Cookie 保持）', async ({ page }) => {
    await page.goto('/')
    await page.getByTestId('login-password').fill(PASSWORD)
    await page.getByTestId('login-submit').click()
    await expect(page.getByTestId('nav-files')).toBeVisible()

    await page.reload()
    await expect(page.getByTestId('nav-files')).toBeVisible()
    await expect(page.getByTestId('login-password')).toHaveCount(0)
    expect(new URL(page.url()).hash).toBe('#/files')
  })
})
