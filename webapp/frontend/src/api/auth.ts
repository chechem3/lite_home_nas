import { request } from './http'

export interface MeInfo {
  user?: string
  https?: boolean
  version?: string
  /** 服务端是否设了密码；没设时打开就能用，没有“退出登录”可言 */
  password?: boolean
}

/** 登录；密码错误时抛 401 */
export async function login(password: string): Promise<void> {
  await request<void>('/api/login', { method: 'POST', body: { password }, skipAuthRedirect: true })
}

export async function logout(): Promise<void> {
  await request<void>('/api/logout', { method: 'POST', emptyOk: true, skipAuthRedirect: true })
}

/** 当前登录信息；未登录抛 401 */
export function getMe(): Promise<MeInfo> {
  return request<MeInfo>('/api/me', { skipAuthRedirect: true })
}

/** 健康检查（不需要登录） */
export function health(): Promise<{ ok: boolean }> {
  return request<{ ok: boolean }>('/api/health')
}
