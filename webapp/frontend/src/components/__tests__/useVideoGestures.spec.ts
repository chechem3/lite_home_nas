import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { useVideoGestures } from '../useVideoGestures'

// 在舞台元素上发一个指针事件（手指）。接口和真事件一样，走的是同一段代码
function fire(el: Element, type: 'pointerdown' | 'pointermove' | 'pointerup' | 'pointercancel', x: number, y: number, id = 1): void {
  el.dispatchEvent(
    new PointerEvent(type, {
      pointerId: id,
      pointerType: 'touch',
      isPrimary: id === 1,
      clientX: x,
      clientY: y,
      bubbles: true,
      cancelable: true,
      button: 0,
      buttons: type === 'pointerup' || type === 'pointercancel' ? 0 : 1,
    })
  )
}

const WIDTH = 390

/** 装好手势，返回各回调的记录函数 */
function setup() {
  const stage = document.createElement('div')
  document.body.appendChild(stage)
  const stageEl = ref<HTMLElement | null>(stage)
  const h = { onTap: vi.fn(), onDoubleTap: vi.fn(), onLongPressStart: vi.fn(), onLongPressEnd: vi.fn(), onSeekMove: vi.fn(), onSeekEnd: vi.fn() }
  const scope = effectScope()
  scope.run(() => useVideoGestures(stageEl, { width: () => WIDTH, ...h }))
  const off = scope.stop.bind(scope)
  return { stage, h, stop: () => { off(); stage.remove() } }
}

describe('useVideoGestures：把指针事件归成四种手势', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('单击：要等 280 毫秒，看有没有第二下', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 200)
    fire(stage, 'pointerup', 100, 200)
    expect(h.onTap).not.toHaveBeenCalled()
    vi.advanceTimersByTime(279)
    expect(h.onTap).not.toHaveBeenCalled()
    vi.advanceTimersByTime(2)
    expect(h.onTap).toHaveBeenCalledTimes(1)
    stop()
  })

  it('双击：两下挨得近、隔得短，告诉我是点在画面的哪个位置', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 350, 200)
    fire(stage, 'pointerup', 350, 200)
    vi.advanceTimersByTime(150)
    fire(stage, 'pointerdown', 352, 202)
    fire(stage, 'pointerup', 352, 202)
    vi.advanceTimersByTime(400)
    expect(h.onDoubleTap).toHaveBeenCalledTimes(1)
    expect(h.onDoubleTap.mock.calls[0][0]).toBeCloseTo(352 / WIDTH, 3)
    expect(h.onTap).not.toHaveBeenCalled()
    stop()
  })

  it('长按：按住 400 毫秒没动就算；抬起时结束，不算单击', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 200, 300)
    vi.advanceTimersByTime(399)
    expect(h.onLongPressStart).not.toHaveBeenCalled()
    vi.advanceTimersByTime(2)
    expect(h.onLongPressStart).toHaveBeenCalledTimes(1)
    fire(stage, 'pointerup', 200, 300)
    expect(h.onLongPressEnd).toHaveBeenCalledTimes(1)
    vi.advanceTimersByTime(500)
    expect(h.onTap).not.toHaveBeenCalled()
    stop()
  })

  it('滑动：滑过一屏宽算 90 秒，松手时把总共滑过的秒数交出去', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 40, 300)
    fire(stage, 'pointermove', 60, 300) // 刚过 10 像素：算滑动了
    fire(stage, 'pointermove', 235, 302)
    fire(stage, 'pointerup', 235, 302)
    const seconds = (235 - 40) / WIDTH * 90
    expect(h.onSeekMove).toHaveBeenLastCalledWith(closeTo(seconds))
    expect(h.onSeekEnd).toHaveBeenCalledTimes(1)
    expect(h.onSeekEnd.mock.calls[0][0]).toBeCloseTo(seconds, 5)
    expect(h.onTap).not.toHaveBeenCalled()
    expect(h.onLongPressStart).not.toHaveBeenCalled()
    stop()
  })

  it('手指往下滑过 60 像素以后，同样的距离只算五分之一（用来精调）', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 100)
    fire(stage, 'pointermove', 150, 170)
    fire(stage, 'pointermove', 200, 170)
    fire(stage, 'pointerup', 200, 170)
    // 往下滑了 70 像素（超过 60）：灵敏度 ×0.2
    expect(h.onSeekEnd.mock.calls[0][0]).toBeCloseTo((100 / WIDTH) * 90 * 0.2, 5)
    stop()
  })

  it('手指往上滑不降灵敏度', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 300)
    fire(stage, 'pointermove', 150, 200)
    fire(stage, 'pointermove', 200, 200)
    fire(stage, 'pointerup', 200, 200)
    expect(h.onSeekEnd.mock.calls[0][0]).toBeCloseTo((100 / WIDTH) * 90, 5)
    stop()
  })

  it('按住的时候动了：长按取消，变成滑动', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 300)
    vi.advanceTimersByTime(200)
    fire(stage, 'pointermove', 130, 300)
    vi.advanceTimersByTime(400)
    expect(h.onLongPressStart).not.toHaveBeenCalled()
    fire(stage, 'pointerup', 130, 300)
    expect(h.onSeekEnd).toHaveBeenCalledTimes(1)
    stop()
  })

  it('长按中间松手以前移动了：还是长按，不变成滑动', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 300)
    vi.advanceTimersByTime(450)
    fire(stage, 'pointermove', 200, 300)
    fire(stage, 'pointerup', 200, 300)
    expect(h.onLongPressStart).toHaveBeenCalledTimes(1)
    expect(h.onLongPressEnd).toHaveBeenCalledTimes(1)
    expect(h.onSeekEnd).not.toHaveBeenCalled()
    stop()
  })

  it('两根手指按上来：这一下全部作废', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 300, 1)
    fire(stage, 'pointerdown', 300, 300, 2)
    vi.advanceTimersByTime(500)
    fire(stage, 'pointerup', 100, 300, 1)
    fire(stage, 'pointerup', 300, 300, 2)
    vi.advanceTimersByTime(500)
    expect(h.onTap).not.toHaveBeenCalled()
    expect(h.onLongPressStart).not.toHaveBeenCalled()
    expect(h.onSeekEnd).not.toHaveBeenCalled()
    stop()
  })

  it('系统打断了这次触摸（来电、通知）：什么都当作没发生', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 100, 300)
    vi.advanceTimersByTime(100)
    fire(stage, 'pointercancel', 100, 300)
    vi.advanceTimersByTime(1000)
    expect(h.onTap).not.toHaveBeenCalled()
    expect(h.onLongPressStart).not.toHaveBeenCalled()
    stop()
  })

  it('双击以后隔太久再点一下，算新的单击', () => {
    const { stage, h, stop } = setup()
    fire(stage, 'pointerdown', 200, 300)
    fire(stage, 'pointerup', 200, 300)
    vi.advanceTimersByTime(100)
    fire(stage, 'pointerdown', 200, 300)
    fire(stage, 'pointerup', 200, 300)
    vi.advanceTimersByTime(1000)
    fire(stage, 'pointerdown', 200, 300)
    fire(stage, 'pointerup', 200, 300)
    vi.advanceTimersByTime(300)
    expect(h.onDoubleTap).toHaveBeenCalledTimes(1)
    expect(h.onTap).toHaveBeenCalledTimes(1)
    stop()
  })
})

/** 匹配时允许一点浮点误差 */
function closeTo(n: number): number {
  return { asymmetricMatch: (v: number) => Math.abs(v - n) < 1e-6, toString: () => `≈${n}` } as unknown as number
}
