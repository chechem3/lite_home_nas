/** 上传任务标识：用于服务端区分不同次上传的临时文件，防止同名重传时接上旧数据 */

const CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-'

/** 生成随机 uid；字符集 [A-Za-z0-9_-]，默认长度 16 */
export function genUid(length = 16): string {
  const n = Math.max(1, Math.floor(length))
  const bytes = new Uint32Array(n)
  const c = globalThis.crypto
  if (c && typeof c.getRandomValues === 'function') {
    c.getRandomValues(bytes)
  } else {
    for (let i = 0; i < n; i++) bytes[i] = Math.floor(Math.random() * 0x100000000)
  }
  let s = ''
  for (let i = 0; i < n; i++) s += CHARS[bytes[i] % CHARS.length]
  return s
}
