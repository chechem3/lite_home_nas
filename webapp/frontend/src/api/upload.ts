import { ApiError, request, notifyUnauthorized } from './http'
import { encodePath } from '../utils/path'

/**
 * 上传接口。
 * 后端语义：offset 是这一片从临时文件的哪个字节开始写；不带 done=1 的请求返回
 * {"partSize": 临时文件现在的总大小}，且不做名字冲突检查；只有 done=1 的那一片
 * 才会把临时文件转正并返回 Entry（同名默认自动改名）。
 * uid 用于区分不同次上传：同一任务的自动/手动重试必须携带同一个 uid。
 */

/** 查询已上传字节数（续传前调用）；没有则为 0 */
export function uploadStatus(dir: string, name: string, uid: string): Promise<{ partSize?: number }> {
  const url =
    '/api/upload/status?path=' + encodePath(dir) +
    '&name=' + encodeURIComponent(name) +
    '&uid=' + encodeURIComponent(uid)
  return request<{ partSize?: number }>(url)
}

export interface PutChunkOpts {
  dir: string
  /** 文件名，可含子路径（照片/a.jpg） */
  name: string
  /** 本次上传的标识 */
  uid: string
  /** 本片起始字节（临时文件内的写入位置） */
  offset: number
  /** 是否最后一片 */
  done: boolean
  /** 本片内容 */
  blob: Blob
  /** 文件最后修改时间（毫秒时间戳字符串），可选 */
  mtime?: string
  /** 中断信号：取消任务时用来中止进行中的分片请求 */
  signal?: AbortSignal
  onProgress?: (loaded: number) => void
}

/** 上传一片（PUT /api/upload）；done=1 返回 Entry，否则返回 {partSize}，统一以 unknown 返回 */
export function putChunk(opts: PutChunkOpts): Promise<unknown> {
  let url =
    '/api/upload?path=' + encodePath(opts.dir) +
    '&name=' + encodeURIComponent(opts.name) +
    '&uid=' + encodeURIComponent(opts.uid) +
    '&offset=' + String(opts.offset)
  if (opts.done) url += '&done=1'

  return new Promise<unknown>((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url, true)
    if (opts.mtime) xhr.setRequestHeader('X-Mtime', opts.mtime)
    xhr.setRequestHeader('Content-Type', 'application/octet-stream')

    const onAbort = (): void => xhr.abort()
    if (opts.signal) {
      if (opts.signal.aborted) onAbort()
      else opts.signal.addEventListener('abort', onAbort)
    }
    const cleanup = (): void => {
      if (opts.signal) opts.signal.removeEventListener('abort', onAbort)
    }

    xhr.upload.onprogress = (e: ProgressEvent) => {
      if (e.lengthComputable) opts.onProgress?.(e.loaded)
    }
    xhr.onload = () => {
      cleanup()
      if (xhr.status >= 200 && xhr.status < 300) {
        const text = xhr.responseText
        if (text === '') {
          resolve(null)
          return
        }
        try {
          resolve(JSON.parse(text) as unknown)
        } catch {
          resolve(null)
        }
        return
      }
      if (xhr.status === 401) notifyUnauthorized()
      const message =
        xhr.status === 401
          ? '登录已过期，请重新登录'
          : xhr.status === 0
            ? '网络中断'
            : '上传失败(' + xhr.status + ')'
      reject(new ApiError(xhr.status, message))
    }
    xhr.onabort = () => {
      cleanup()
      reject(new ApiError(0, '已取消'))
    }
    xhr.onerror = () => {
      cleanup()
      reject(new ApiError(0, '网络中断'))
    }
    xhr.ontimeout = () => {
      cleanup()
      reject(new ApiError(0, '网络超时'))
    }
    xhr.send(opts.blob)
  })
}

/** 丢弃某次上传的临时文件（DELETE /api/upload）；成功 204，失败由调用方静默处理 */
export function discardUpload(dir: string, name: string, uid: string): Promise<void> {
  const url =
    '/api/upload?path=' + encodePath(dir) +
    '&name=' + encodeURIComponent(name) +
    '&uid=' + encodeURIComponent(uid)
  return request<void>(url, { method: 'DELETE', emptyOk: true })
}
