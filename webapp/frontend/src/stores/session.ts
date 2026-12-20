import { reactive } from 'vue'
import { getMe, login as apiLogin, logout as apiLogout } from '../api/auth'
import { onUnauthorized } from '../api/http'

export interface SessionState {
  /** 是否已完成启动时的 /api/me 检查 */
  checked: boolean
  loggedIn: boolean
  user: string
  https: boolean
  version: string
  /** 服务端是否设了密码；没设时设置页不显示“退出登录” */
  passwordRequired: boolean
}

export const session = reactive<SessionState>({
  checked: false,
  loggedIn: false,
  user: '',
  https: false,
  version: '',
  passwordRequired: true,
})

// 任意接口返回 401 时，标记为未登录（App 里的守卫会跳到登录页）
onUnauthorized(() => {
  session.loggedIn = false
})

/** 启动时调用一次；无论成功失败都会置 checked */
export async function refreshSession(): Promise<void> {
  try {
    const me = await getMe()
    session.loggedIn = true
    session.user = typeof me.user === 'string' ? me.user : ''
    session.https = me.https === true
    session.version = typeof me.version === 'string' ? me.version : ''
    session.passwordRequired = me.password !== false
  } catch {
    session.loggedIn = false
  } finally {
    session.checked = true
  }
}

/** 登录；失败抛 ApiError（401 = 密码错误） */
export async function login(password: string): Promise<void> {
  await apiLogin(password)
  await refreshSession()
  if (!session.loggedIn) throw new Error('登录失败')
}

/** 退出登录；接口失败也视为已退出 */
export async function logout(): Promise<void> {
  try {
    await apiLogout()
  } catch {
    /* 忽略登出接口错误 */
  }
  session.loggedIn = false
  session.user = ''
}
