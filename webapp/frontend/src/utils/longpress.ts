/** 长按手势：触屏长按触发回调；右键（contextmenu）等价触发 */

export interface LongPressController {
  start: (e: TouchEvent) => void
  move: (e: TouchEvent) => void
  end: () => void
  cancel: () => void
  /** 右键触发；同一长按刚触发过时会忽略，避免触屏长按与模拟右键重复 */
  fireFromContextMenu: (e: MouseEvent) => void
  /** 长按刚触发过后的一小段时间内，吃掉紧跟的 click */
  shouldSuppressClick: () => boolean
}

export function createLongPress(onLongPress: () => void, thresholdMs = 500): LongPressController {
  let timer: number | null = null
  let startX = 0
  let startY = 0
  let firedAt = 0

  const clear = (): void => {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  return {
    start(e: TouchEvent) {
      const t = e.touches[0]
      if (!t) return
      startX = t.clientX
      startY = t.clientY
      clear()
      timer = window.setTimeout(() => {
        timer = null
        firedAt = Date.now()
        // 轻微震动反馈（支持的设备）
        if ('vibrate' in navigator) navigator.vibrate(15)
        onLongPress()
      }, thresholdMs)
    },
    move(e: TouchEvent) {
      const t = e.touches[0]
      if (!t) return
      if (Math.abs(t.clientX - startX) > 10 || Math.abs(t.clientY - startY) > 10) clear()
    },
    end: clear,
    cancel: clear,
    fireFromContextMenu(e: MouseEvent) {
      e.preventDefault()
      const since = Date.now() - firedAt
      if (since >= 0 && since < 1000) return
      firedAt = Date.now()
      onLongPress()
    },
    shouldSuppressClick() {
      return Date.now() - firedAt < 800
    },
  }
}
