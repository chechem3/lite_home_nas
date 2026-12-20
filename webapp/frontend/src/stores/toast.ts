import { reactive } from 'vue'

export type ToastKind = 'info' | 'success' | 'error'

export interface ToastItem {
  id: number
  text: string
  kind: ToastKind
}

const state = reactive<{ list: ToastItem[] }>({ list: [] })
let seq = 0

function remove(id: number): void {
  const i = state.list.findIndex((t) => t.id === id)
  if (i >= 0) state.list.splice(i, 1)
}

/** 弹一条提示，默认 2.5 秒后消失 */
export function toast(text: string, kind: ToastKind = 'info', ms = 2500): void {
  const id = ++seq
  state.list.push({ id, text, kind })
  window.setTimeout(() => remove(id), ms)
}

export function useToasts(): { list: ToastItem[] } {
  return state
}

export function removeToast(id: number): void {
  remove(id)
}
