/** 文本文件里的换行符处理（在线编辑用） */

export type Eol = '\n' | '\r\n'

/** 统一成 \n：网页的文本框只认这一种换行符 */
export function toLf(text: string): string {
  return text.replace(/\r\n/g, '\n')
}

/**
 * 这个文件用的是哪种换行符：Windows 上建的文件是 \r\n，别处多是 \n。按出现得多的那种算；
 * 没有换行符、或者两种一样多时算 \n。
 */
export function detectEol(text: string): Eol {
  const crlf = text.split('\r\n').length - 1
  const lf = text.split('\n').length - 1 - crlf
  return crlf > lf ? '\r\n' : '\n'
}

/** 把 \n 换回文件原来的换行符，保存时用：在网页里改一个字，不会让整个文件的换行符都变掉 */
export function fromLf(text: string, eol: Eol): string {
  return eol === '\r\n' ? text.replace(/\n/g, '\r\n') : text
}
