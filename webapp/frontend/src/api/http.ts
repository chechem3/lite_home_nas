/** fetch 封装：同源 JSON 接口、错误统一转 ApiError、401 触发未登录回调 */

export class ApiError extends Error {
  readonly status: number
  /** 后端给的错误码（比如 conflict、exists）；后端没给时是空串 */
  readonly code: string
  constructor(status: number, message: string, code = '') {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

type UnauthorizedHook = () => void
let unauthorizedHook: UnauthorizedHook | null = null

/** 注册“收到 401”时的回调（由 session store 调用一次） */
export function onUnauthorized(hook: UnauthorizedHook): void {
  unauthorizedHook = hook
}

/** 手动触发未登录处理（XHR 上传等非 fetch 通道使用） */
export function notifyUnauthorized(): void {
  unauthorizedHook?.()
}

export interface RequestOpts {
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE'
  /** JSON 请求体，会自动序列化并带 Content-Type */
  body?: unknown
  /** 为 true 时 401 不触发未登录回调（例如登录接口本身） */
  skipAuthRedirect?: boolean
  /** 为 true 时允许 200 且空响应体（返回 undefined） */
  emptyOk?: boolean
}

/** 后端出错时的响应体：{"error": 错误码, "message": 给人看的原因} */
async function errorInfo(res: Response): Promise<{ message: string; code: string }> {
  const fallback = fallbackMessage(res.status)
  try {
    const data: unknown = await res.json()
    if (data && typeof data === 'object') {
      const o = data as { message?: unknown; error?: unknown }
      const message = typeof o.message === 'string' && o.message ? o.message : fallback
      const code = typeof o.error === 'string' ? o.error : ''
      return { message, code }
    }
  } catch {
    /* 忽略解析失败 */
  }
  return { message: fallback, code: '' }
}

function fallbackMessage(status: number): string {
  switch (status) {
    case 400:
      return '请求无效'
    case 401:
      return '未登录或登录已过期'
    case 404:
      return '不存在或已被删除'
    case 409:
      return '操作冲突'
    case 500:
      return '服务器错误'
    default:
      return '请求失败(' + status + ')'
  }
}

/** 发起同源 JSON 请求；成功返回解析后的数据（204/空体时返回 undefined） */
export async function request<T>(url: string, opts: RequestOpts = {}): Promise<T> {
  let res: Response
  try {
    res = await fetch(url, {
      method: opts.method ?? 'GET',
      headers: opts.body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
      credentials: 'same-origin',
    })
  } catch {
    throw new ApiError(0, '网络连接失败，请检查网络')
  }

  if (res.status === 401 && !opts.skipAuthRedirect) notifyUnauthorized()

  if (!res.ok) {
    const info = await errorInfo(res)
    throw new ApiError(res.status, info.message, info.code)
  }
  if (res.status === 204) return undefined as T

  const text = await res.text()
  if (text === '') {
    if (opts.emptyOk) return undefined as T
    throw new ApiError(res.status, '响应为空')
  }
  try {
    return JSON.parse(text) as T
  } catch {
    throw new ApiError(res.status, '响应格式错误')
  }
}

/** 把任意异常转成可展示的中文提示 */
export function errMsg(e: unknown): string {
  if (e instanceof ApiError) return e.message
  if (e instanceof Error && e.message) return e.message
  return '操作失败，请重试'
}
