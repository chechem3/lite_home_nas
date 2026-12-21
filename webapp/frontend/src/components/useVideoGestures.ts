/**
 * 视频画面上的手势：把指针事件归成四种——单击、双击、长按、左右滑动。手指、鼠标、触控笔走同一套代码。
 *
 * 按下时先不确定是哪种，看手指怎么动：
 *   - 移动超过 10 像素：是滑动（取消长按的计时）；
 *   - 按住 400 毫秒没动：是长按；
 *   - 抬起时既没动也不够长：是点按。连着两下（280 毫秒以内、位置挨着）是双击，否则等 280 毫秒以后算单击。
 * 两根手指按上来，这一下全部作废。
 *
 * 给没接触过的人：指针事件是浏览器对“手指按在屏幕上、移动、抬起”的统一说法，鼠标和触控笔也是同一套。
 */
import { onScopeDispose, watch } from 'vue'
import type { Ref } from 'vue'

export interface GestureHandlers {
  onTap: () => void
  /** 双击。xRatio 是点在画面宽度的哪个位置：0 是最左边，1 是最右边 */
  onDoubleTap: (xRatio: number) => void
  onLongPressStart: () => void
  onLongPressEnd: () => void
  /** 滑动中：已经滑过了多少秒（往右为正）。只用来显示提示，不真的跳 */
  onSeekMove: (deltaSec: number) => void
  /** 松手：真正跳过去 */
  onSeekEnd: (deltaSec: number) => void
}

export interface GestureOptions extends GestureHandlers {
  /** 画面在屏幕上的宽度（像素）。默认问舞台元素自己；测试里传一个固定的 */
  width?: () => number
}

const MOVE_SLOP = 10 // 移动超过这么多像素算滑动
const LONG_MS = 400 // 按住这么久没动算长按
const TAP_MS = 280 // 两下点按间隔在这以内算双击；单击要等这么久看有没有第二下
const TAP_DIST = 40 // 两下点按的位置相差不超过这么多才算同一处的双击
const SEC_PER_WIDTH = 90 // 滑过一屏宽算多少秒
const SLOW_AFTER_Y = 60 // 手指往下滑过这么多像素以后……
const SLOW_FACTOR = 0.2 // ……同样的距离只算五分之一，用来精调

interface Active {
  id: number
  x0: number
  y0: number
  mode: 'press' | 'swipe' | 'longpress'
  /** 滑动中已经滑过的秒数，松手时交出去 */
  delta: number
}

export function useVideoGestures(stage: Ref<HTMLElement | null>, opts: GestureOptions): void {
  let active: Active | null = null
  /** 现在按着几根手指 */
  let downCount = 0
  let longTimer: number | null = null
  let tapTimer: number | null = null
  let lastTap = { at: 0, x: 0, y: 0 }
  const widthOf = opts.width ?? (() => stage.value?.clientWidth ?? 0)

  const clearLong = (): void => {
    if (longTimer !== null) {
      clearTimeout(longTimer)
      longTimer = null
    }
  }

  /** 滑过 (dx, dy) 像素对应多少秒 */
  const secondsFor = (dx: number, dy: number): number => {
    const w = widthOf()
    if (w <= 0) return 0
    return ((dx / w) * SEC_PER_WIDTH) * (dy > SLOW_AFTER_Y ? SLOW_FACTOR : 1)
  }

  function onPointerDown(e: PointerEvent): void {
    if (e.pointerType === 'mouse' && e.button !== 0) return
    // 画面上的按钮（大的播放按钮）照常点，不算手势
    if (e.target instanceof Element && e.target.closest('button, a, input')) return
    downCount++
    if (downCount > 1) {
      // 第二根手指：这一下全部作废，等手指都抬起来再说
      if (active?.mode === 'longpress') opts.onLongPressEnd()
      clearLong()
      active = null
      return
    }
    try {
      stage.value?.setPointerCapture(e.pointerId)
    } catch {
      /* 有的浏览器不让捕获：手指移出画面时事件会少几个，不碍事 */
    }
    active = { id: e.pointerId, x0: e.clientX, y0: e.clientY, mode: 'press', delta: 0 }
    clearLong()
    longTimer = window.setTimeout(() => {
      longTimer = null
      if (active && active.mode === 'press') {
        active.mode = 'longpress'
        opts.onLongPressStart()
      }
    }, LONG_MS)
  }

  function onPointerMove(e: PointerEvent): void {
    const a = active
    if (!a || a.id !== e.pointerId) return
    const dx = e.clientX - a.x0
    const dy = e.clientY - a.y0
    if (a.mode === 'press' && Math.hypot(dx, dy) > MOVE_SLOP) {
      a.mode = 'swipe'
      clearLong()
    }
    if (a.mode === 'swipe') {
      a.delta = secondsFor(dx, dy)
      opts.onSeekMove(a.delta)
    }
  }

  function onPointerUp(e: PointerEvent, cancelled: boolean): void {
    downCount = Math.max(0, downCount - 1)
    const a = active
    if (!a || a.id !== e.pointerId) return
    active = null
    clearLong()
    if (a.mode === 'longpress') {
      opts.onLongPressEnd()
      return
    }
    if (cancelled) return
    if (a.mode === 'swipe') {
      opts.onSeekEnd(a.delta)
      return
    }
    onTap(e.clientX, e.clientY)
  }

  /** 点按：短时间内连着两下是双击；否则等一下看有没有第二下，没有才算单击 */
  function onTap(x: number, y: number): void {
    if (tapTimer !== null) {
      clearTimeout(tapTimer)
      tapTimer = null
    }
    const now = Date.now()
    const isDouble = now - lastTap.at < TAP_MS && Math.abs(x - lastTap.x) < TAP_DIST && Math.abs(y - lastTap.y) < TAP_DIST
    if (isDouble) {
      lastTap.at = 0
      const w = widthOf()
      const left = stage.value?.getBoundingClientRect().left ?? 0
      opts.onDoubleTap(w > 0 ? Math.min(1, Math.max(0, (x - left) / w)) : 0.5)
      return
    }
    lastTap = { at: now, x, y }
    tapTimer = window.setTimeout(() => {
      tapTimer = null
      opts.onTap()
    }, TAP_MS)
  }

  function bind(el: HTMLElement): void {
    el.addEventListener('pointerdown', onPointerDown)
    el.addEventListener('pointermove', onPointerMove)
    el.addEventListener('pointerup', onPointerUpPlain)
    el.addEventListener('pointercancel', onPointerCancel)
  }
  function unbind(el: HTMLElement): void {
    el.removeEventListener('pointerdown', onPointerDown)
    el.removeEventListener('pointermove', onPointerMove)
    el.removeEventListener('pointerup', onPointerUpPlain)
    el.removeEventListener('pointercancel', onPointerCancel)
  }
  const onPointerUpPlain = (e: PointerEvent): void => onPointerUp(e, false)
  const onPointerCancel = (e: PointerEvent): void => onPointerUp(e, true)

  watch(
    stage,
    (el, prev) => {
      if (prev) unbind(prev)
      if (el) bind(el)
    },
    { immediate: true }
  )

  onScopeDispose(() => {
    if (stage.value) unbind(stage.value)
    clearLong()
    if (tapTimer !== null) clearTimeout(tapTimer)
  })
}
