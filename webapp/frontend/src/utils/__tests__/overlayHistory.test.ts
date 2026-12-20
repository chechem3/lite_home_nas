import { beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import {
  KEEP_OPEN,
  closeAllOverlays,
  initOverlayHistory,
  overlayDepth,
  resetOverlayHistoryForTest,
  useOverlay,
  whenHistorySettled,
} from '../overlayHistory'

/** 历史后退是异步的：等事件到货 */
const waitPop = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 30))

/** 历史里当前这条记录带不带浮层标记 */
const marked = (): boolean => Boolean(history.state?.nasOverlay)

describe('overlayHistory', () => {
  beforeEach(async () => {
    resetOverlayHistoryForTest()
    history.replaceState({}, '', '/')

    // 系统返回 = 浏览器后退。监听是全局装一次的，这里每个用例结束都摘掉，免得相互干扰
    vi.restoreAllMocks()
  })

  it('打开浮层压一条历史记录并锁住滚动；用按钮关掉时记录退回去', async () => {
    initOverlayHistory()
    const scope = effectScope()
    const open = ref(false)
    scope.run(() => useOverlay(open, () => { open.value = false }))

    open.value = true
    expect(overlayDepth()).toBe(1)
    expect(marked()).toBe(true)
    expect(document.body.classList.contains('no-scroll')).toBe(true)

    open.value = false
    expect(overlayDepth()).toBe(0)
    expect(document.body.classList.contains('no-scroll')).toBe(false)
    await whenHistorySettled()
    expect(marked()).toBe(false)
    scope.stop()
  })

  it('系统返回只关最上面的一层，一层层退；都关了以后当前记录不再带标记', async () => {
    initOverlayHistory()
    const scope = effectScope()
    const bottom = ref(false)
    const top = ref(false)
    scope.run(() => useOverlay(bottom, () => { bottom.value = false }))
    scope.run(() => useOverlay(top, () => { top.value = false }))

    bottom.value = true
    top.value = true
    expect(overlayDepth()).toBe(2)

    history.back()
    await waitPop()
    expect(top.value).toBe(false)
    expect(bottom.value).toBe(true)
    expect(overlayDepth()).toBe(1)

    history.back()
    await waitPop()
    expect(bottom.value).toBe(false)
    expect(overlayDepth()).toBe(0)
    expect(marked()).toBe(false)
    scope.stop()
  })

  it('用按钮关掉后，那条自己触发的 popstate 不会再去关别的浮层', async () => {
    initOverlayHistory()
    const scope = effectScope()
    const a = ref(false)
    const b = ref(false)
    scope.run(() => useOverlay(a, () => { a.value = false }))
    scope.run(() => useOverlay(b, () => { b.value = false }))

    a.value = true
    b.value = true
    // 点按钮关掉 b（不是系统返回）：应用自己退一条历史
    b.value = false
    await whenHistorySettled()
    expect(a.value).toBe(true)
    expect(overlayDepth()).toBe(1)

    // 这时再按系统返回：关掉 a
    history.back()
    await waitPop()
    expect(a.value).toBe(false)
    expect(overlayDepth()).toBe(0)
    scope.stop()
  })

  it('关掉全部浮层（准备跳转页面）：历史一次退到底，退完才继续', async () => {
    initOverlayHistory()
    const scope = effectScope()
    const a = ref(false)
    const b = ref(false)
    const c = ref(false)
    scope.run(() => useOverlay(a, () => { a.value = false }))
    scope.run(() => useOverlay(b, () => { b.value = false }))
    scope.run(() => useOverlay(c, () => { c.value = false }))
    a.value = true
    b.value = true
    c.value = true
    const before = history.length

    await closeAllOverlays()
    expect(overlayDepth()).toBe(0)
    expect(a.value).toBe(false)
    expect(b.value).toBe(false)
    expect(c.value).toBe(false)
    expect(marked()).toBe(false)
    expect(history.length).toBe(before)
    scope.stop()
  })

  it('同一时刻关掉两层（比如选完文件夹后多选也跟着退出）：两条记录都退完才算完', async () => {
    initOverlayHistory()
    const scope = effectScope()
    const a = ref(false)
    const b = ref(false)
    scope.run(() => useOverlay(a, () => { a.value = false }))
    scope.run(() => useOverlay(b, () => { b.value = false }))
    a.value = true
    b.value = true
    expect(marked()).toBe(true)

    b.value = false
    a.value = false
    expect(overlayDepth()).toBe(0)
    await whenHistorySettled()
    expect(marked()).toBe(false)
    scope.stop()
  })

  it('刷新以后带着标记、浮层却没了的记录，启动时先退掉', async () => {
    // 模拟：上一回开着浮层时刷新了页面
    history.replaceState({}, '', '/')
    history.pushState({ nasOverlay: true }, '', '/')
    expect(marked()).toBe(true)

    initOverlayHistory()
    await waitPop()
    expect(marked()).toBe(false)
    expect(overlayDepth()).toBe(0)
  })

  it('没有浮层时系统返回不归这里管', async () => {
    initOverlayHistory()
    const close = vi.fn()
    history.back()
    await waitPop()
    expect(close).not.toHaveBeenCalled()
    expect(overlayDepth()).toBe(0)
  })

  it('浮层可以先不关（编辑器里还有没保存的修改）：它留在最上面并补压一条记录，关它时弹出的确认框成了新的一层', async () => {
    initOverlayHistory()
    const scope = effectScope()
    const ask = ref(false) // “放弃修改？”确认框
    const editor = ref(false) // 预览层
    let dirty = true
    scope.run(() => useOverlay(ask, () => { ask.value = false }))
    scope.run(() =>
      useOverlay(editor, () => {
        if (dirty) {
          ask.value = true // 先问一句，这一层留着
          return KEEP_OPEN
        }
        editor.value = false
      })
    )

    editor.value = true
    const before = history.length
    history.back() // 系统返回（浏览器会丢掉“前进”方向的那条记录）
    await waitPop()
    expect(editor.value).toBe(true)
    expect(ask.value).toBe(true)
    expect(overlayDepth()).toBe(2)
    expect(marked()).toBe(true)
    // 后面压着两条：预览层一条、确认框一条
    expect(history.length).toBe(before + 1)

    // 选“继续编辑”：确认框关掉，预览层还在、还登记着
    ask.value = false
    await whenHistorySettled()
    expect(overlayDepth()).toBe(1)
    expect(editor.value).toBe(true)
    expect(marked()).toBe(true)

    // 再按系统返回：照样先问
    history.back()
    await waitPop()
    expect(ask.value).toBe(true)
    expect(overlayDepth()).toBe(2)

    // 选“放弃”：确认框和预览层一起关掉，回到没有浮层的那条记录
    dirty = false
    ask.value = false
    editor.value = false
    await whenHistorySettled()
    expect(overlayDepth()).toBe(0)
    expect(marked()).toBe(false)
    scope.stop()
  })
})
