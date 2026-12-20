/**
 * 把文字复制到剪贴板（复制文件名、复制路径用）。
 * HTTPS 下用浏览器自带的剪贴板接口；用 HTTP 访问网盘时浏览器不提供这个接口，退回老办法：
 * 放一个看不见的输入框、选中它、执行“复制”命令。
 */
export async function copyText(text: string): Promise<void> {
  if (window.isSecureContext && navigator.clipboard) {
    await navigator.clipboard.writeText(text)
    return
  }
  const ta = document.createElement('textarea')
  ta.value = text
  ta.setAttribute('readonly', '')
  ta.style.position = 'fixed'
  ta.style.top = '0'
  ta.style.opacity = '0'
  document.body.appendChild(ta)
  let ok = false
  try {
    ta.select()
    ta.setSelectionRange(0, text.length)
    ok = document.execCommand('copy')
  } finally {
    ta.remove()
  }
  if (!ok) throw new Error('复制失败，请长按文件名手动复制')
}
