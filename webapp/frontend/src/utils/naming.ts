/** 文件名的拆分和建议（新建、重命名时用） */

/** 把文件名拆成“名字”和“扩展名”（带点）。没有扩展名时 ext 是空串 */
export function splitExt(name: string): { base: string; ext: string } {
  const i = name.lastIndexOf('.')
  // 点在开头（.gitignore）或结尾（name.）不算扩展名
  if (i <= 0 || i === name.length - 1) return { base: name, ext: '' }
  return { base: name.slice(0, i), ext: name.slice(i) }
}

/** 已经有同名的时候建议一个新名字：笔记.txt → “笔记 (1).txt”；已经是“笔记 (1).txt”就接着往下数 */
export function suggestName(name: string): string {
  const { base, ext } = splitExt(name)
  const m = /^(.*) \((\d+)\)$/.exec(base)
  const n = m ? Number(m[2]) + 1 : 1
  return `${m ? m[1] : base} (${n})${ext}`
}
