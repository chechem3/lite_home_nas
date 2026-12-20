/**
 * 浮层和浏览器历史之间的桥：让“系统返回”先关掉最上面的那层浮层，而不是直接离开当前页面。
 *
 * 做法：每打开一层浮层（预览、对话框、底部菜单、搜索层、多选），就往浏览器历史里压一条记录（地址不变）。
 * 这样系统返回退回的是这条记录，页面不动，应用收到 popstate 后关掉最上面的一层。
 * 用界面上的按钮关掉浮层时，把这条记录退回去。
 *
 * 约定：浮层开着几层，当前这条历史记录后面就压着几条。最后一条浮层关掉时，当前记录就是打开浮层之前的那一条，
 * 返回键恢复原来的行为（回到上一个文件夹）。记录上带着标记 nasOverlay：刷新或重新打开时标记还在、浮层却没了，
 * 启动时先把这样的记录退掉。
 *
 * 给没接触过的人：history.pushState 是网页往浏览器的“后退”列表里加一条记录的方法，加了以后用户按返回键就回到
 * 加之前的那一页，网页同时收到一个叫 popstate 的通知。
 */
import { onScopeDispose, watch } from 'vue'
import type { WatchSource } from 'vue'

/** 关掉一层浮层的函数。返回 KEEP_OPEN 表示这一层先不关（见 useOverlay） */
type CloseFn = () => void | typeof KEEP_OPEN

/** 关浮层的函数返回它，表示“这一层先不关”。不用 false：`() => (open.value = false)` 这样的写法返回的恰好是 false */
export const KEEP_OPEN: unique symbol = Symbol('keep-open')

interface Entry {
  close: CloseFn
}

/** 开着的浮层，按打开顺序；最后打开的在最上面 */
const stack: Entry[] = []

/** 正在因为系统返回而关浮层：组件的 watcher 不要再自己退历史（浏览器已经退过了） */
let closingFromHistory = false
/** 正在关掉全部浮层准备跳转页面：历史一次退到底，不一层层退 */
let closingAll = false
/** 自己触发、还没到货的历史后退各有几条；退完以后要通知谁 */
let pendingPops = 0
const waiters: Array<() => void> = []
let listening = false

/** 现在开着几层浮层 */
export function overlayDepth(): number {
  return stack.length
}

/** 有浮层时锁住页面滚动 */
function syncBodyLock(): void {
  document.body.classList.toggle('no-scroll', stack.length > 0)
}

function pushEntry(): void {
  history.pushState({ nasOverlay: true }, '', location.href)
}

function flushWaiters(): void {
  const list = waiters.splice(0)
  for (const w of list) w()
}

/**
 * 自己往后退历史。delta 是 -1 就退一条，否则一次退到底（浏览器只发一个 popstate）。
 * 先登记、再后退：popstate 异步到货时才知道这是自己触发的。
 */
function popHistory(delta: number): void {
  pendingPops++
  if (delta === -1) history.back()
  else history.go(delta)
}

function onPopState(): void {
  if (pendingPops > 0) {
    pendingPops--
    if (pendingPops === 0) flushWaiters()
    // 还有自己触发的后退没到货：现在这条记录只是中间状态，等都到齐了再对账。
    // 不等的话，下面“带着标记、浮层却没了就再退一步”会多退一次，把人带出当前的文件夹
    if (pendingPops > 0) return
  } else if (stack.length > 0) {
    // 系统返回：关掉最上面的一层，页面不动。先从栈里摘掉：它正常关掉时就不会再退一次历史（浏览器已经退过了）
    const depth = stack.length
    const top = stack[depth - 1]
    stack.pop()
    closingFromHistory = true
    let keep = false
    try {
      keep = top.close() === KEEP_OPEN
    } finally {
      closingFromHistory = false
    }
    if (keep) {
      // 这一层不肯关：历史已经退了一步，补一条回来，保持“开着几层、后面压着几条”。
      // 放回原来的位置——在关它的过程中新弹出来的确认框下面，系统返回才轮得到先关确认框
      stack.splice(depth - 1, 0, top)
      pushEntry()
      return
    }
    syncBodyLock()
  }
  // 当前记录带着浮层的标记、浮层却都没了（比如“前进”到了一条以前关掉的浮层记录上）：退到不带标记的那一条，
  // 地址一样，页面不会变；不退的话，下次按返回会先退到这条“页面没变”的记录上
  if (stack.length === 0 && history.state?.nasOverlay) history.back()
  // 自己的退回和系统返回撞在一起时，记录数可能对不上：浮层还开着、当前记录却没有标记，补压一条
  if (stack.length > 0 && !history.state?.nasOverlay) pushEntry()
}

/** 只装一次监听；在应用启动时调用 */
export function initOverlayHistory(): void {
  if (listening) return
  listening = true
  history.scrollRestoration = 'manual' // 滚动位置由应用自己记（见 scrollMemory），不让浏览器在回退时乱跳
  window.addEventListener('popstate', onPopState)
  // 刷新或重新打开时，当前记录带着浮层的标记、浮层却没了：onPopState 开头那一段处理不了它（没有事件来触发），这里主动退一步
  if (history.state?.nasOverlay) history.back()
}

/** 自己触发的历史后退都走完了吗 */
export function historySettled(): boolean {
  return pendingPops === 0
}

/** 等自己触发的历史后退都走完 */
export function whenHistorySettled(): Promise<void> {
  if (pendingPops === 0) return Promise.resolve()
  return new Promise((resolve) => {
    waiters.push(resolve)
  })
}

/**
 * 关掉全部浮层，等它们的历史记录都退掉。跳转页面前调用：不先退掉的话，新页面会压在浮层的记录后面，
 * 以后按返回会先回到一条“页面没变”的记录上，看起来像返回键失灵了一次。
 */
export function closeAllOverlays(): Promise<void> {
  const n = stack.length
  if (n === 0) return whenHistorySettled()
  const entries = stack.splice(0).reverse()
  closingAll = true
  try {
    for (const e of entries) e.close()
  } finally {
    closingAll = false
  }
  syncBodyLock()
  popHistory(-n)
  return whenHistorySettled()
}

/**
 * 把一个“开着 / 关着”的状态登记为浮层。打开时压一条历史记录；关掉时（不管是按钮还是系统返回）把记录退回去。
 * requestClose 负责把状态改回关着：系统返回时由这里调用它。
 * 它可以返回 KEEP_OPEN 表示“先不关”：比如编辑器里还有没保存的修改，这时它通常已经另外弹出了一个确认框
 * （确认框自己也是一层浮层）。确认放弃以后由它自己把状态改成关着。
 * 只能在组件的 setup 里（或有作用域的地方）调用。
 */
export function useOverlay(open: WatchSource<boolean>, requestClose: CloseFn): void {
  const entry: Entry = { close: requestClose }
  let registered = false

  const unregister = (): void => {
    if (!registered) return
    registered = false
    const i = stack.indexOf(entry)
    if (i < 0) return // 已经被系统返回摘掉了（见 onPopState），历史也退过了
    stack.splice(i, 1)
    if (!closingAll) popHistory(-1)
  }

  watch(
    open,
    (isOpen) => {
      if (isOpen) {
        if (registered) return
        registered = true
        stack.push(entry)
        pushEntry()
      } else {
        unregister()
      }
      syncBodyLock()
    },
    { flush: 'sync', immediate: true }
  )

  // 组件带着浮层被卸载（比如页面切换了）：按关掉处理
  onScopeDispose(() => {
    if (registered && !closingFromHistory) unregister()
  })
}

/** 测试用：回到初始状态 */
export function resetOverlayHistoryForTest(): void {
  if (listening) window.removeEventListener('popstate', onPopState)
  listening = false
  stack.length = 0
  closingFromHistory = closingAll = false
  pendingPops = 0
  waiters.length = 0
  document.body.classList.remove('no-scroll')
}
