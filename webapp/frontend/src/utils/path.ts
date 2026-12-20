/**
 * 路径工具。
 * 约定：内部路径是相对共享根目录、以 / 分隔的字符串；根目录是空串。
 * URL 中的路径参数：逐段 encodeURIComponent 后再用 / 连接。
 */

/** 把内部路径编码为 URL 路径段（根目录返回空串） */
export function encodePath(path: string): string {
  if (path === '') return ''
  return path
    .split('/')
    .filter((s) => s.length > 0)
    .map((s) => encodeURIComponent(s))
    .join('/')
}

/** 把 URL 中的路径段解码回内部路径；个别段落解码失败时保留原样 */
export function decodePath(encoded: string): string {
  if (encoded === '') return ''
  const parts = encoded.split('/').map((seg) => {
    try {
      return decodeURIComponent(seg)
    } catch {
      return seg
    }
  })
  return parts.join('/')
}

/** 连接目录和名字（dir 为根目录时直接返回 name） */
export function joinPath(dir: string, name: string): string {
  if (dir === '') return name
  return dir + '/' + name
}

/** 父目录；根目录（含空串、单段）的父目录是根目录 */
export function parentOf(path: string): string {
  const i = path.lastIndexOf('/')
  return i < 0 ? '' : path.slice(0, i)
}

/** 最后一段名字 */
export function baseName(path: string): string {
  const i = path.lastIndexOf('/')
  return i < 0 ? path : path.slice(i + 1)
}

/** 按段拆分；根目录返回 [] */
export function segmentsOf(path: string): string[] {
  return path === '' ? [] : path.split('/')
}

/** 判断 child 是否在 dir 内（含 dir 自身） */
export function isInsideOrSelf(dir: string, child: string): boolean {
  return child === dir || child.startsWith(dir + '/')
}
