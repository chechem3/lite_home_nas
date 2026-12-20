import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { MeInfo } from '../../api/auth'

const getMeMock = vi.fn<() => Promise<MeInfo>>()
const loginMock = vi.fn<(password: string) => Promise<void>>()
const logoutMock = vi.fn<() => Promise<void>>()

vi.mock('../../api/auth', () => ({
  getMe: () => getMeMock(),
  login: (password: string) => loginMock(password),
  logout: () => logoutMock(),
}))
vi.mock('../../api/http', () => ({ onUnauthorized: vi.fn(), ApiError: class extends Error {} }))

import { refreshSession, session } from '../session'

describe('session store', () => {
  beforeEach(() => {
    getMeMock.mockReset()
    loginMock.mockReset()
    logoutMock.mockReset()
    session.checked = false
    session.loggedIn = false
    session.passwordRequired = true
  })

  it('服务端设了密码：passwordRequired 为 true', async () => {
    getMeMock.mockResolvedValue({ user: 'cat', https: true, version: 'v1', password: true })
    await refreshSession()
    expect(session.loggedIn).toBe(true)
    expect(session.passwordRequired).toBe(true)
    expect(session.user).toBe('cat')
    expect(session.https).toBe(true)
  })

  it('服务端没设密码：passwordRequired 为 false', async () => {
    getMeMock.mockResolvedValue({ user: 'cat', https: false, version: 'v1', password: false })
    await refreshSession()
    expect(session.loggedIn).toBe(true)
    expect(session.passwordRequired).toBe(false)
  })

  it('服务端没报告 password 这一项：按设了密码处理', async () => {
    getMeMock.mockResolvedValue({ user: 'cat' })
    await refreshSession()
    expect(session.passwordRequired).toBe(true)
  })

  it('没登录（/api/me 抛错）：loggedIn 为 false，但 checked 为 true', async () => {
    getMeMock.mockRejectedValue(new Error('401'))
    await refreshSession()
    expect(session.loggedIn).toBe(false)
    expect(session.checked).toBe(true)
  })
})
