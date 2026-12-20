import { encodePath } from '../utils/path'

/** 文件原始内容地址；download=1 触发下载，否则内联显示 */
export function rawUrl(path: string, download = false): string {
  return '/api/raw?path=' + encodePath(path) + (download ? '&download=1' : '')
}

/**
 * 缩略图地址（仅图片有；size 256 用于列表，1024 用于大图）。
 * 非图片返回 415（也可能是 404/500），前端用 <img> 的 error 事件统一回退到类型图标或 raw。
 */
export function thumbUrl(path: string, size: 256 | 1024 = 256): string {
  return '/api/thumb?path=' + encodePath(path) + '&size=' + String(size)
}

/** 打包下载地址：/api/zip?paths[]=<a>&paths[]=<b>（方括号保持原样，不编码成 %5B%5D） */
export function zipUrl(paths: string[]): string {
  return '/api/zip?' + paths.map((p) => 'paths[]=' + encodeURIComponent(p)).join('&')
}

/** CA 证书下载地址 */
export const CA_CERT_URL = '/ca.crt'
