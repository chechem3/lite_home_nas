import { ref } from 'vue'
import type { Entry } from '../types'

/** 全局对话框状态（同一时刻只显示一个） */

export interface InfoLine {
  label: string
  value: string
}

export type DialogState =
  | {
      kind: 'confirm'
      title: string
      message: string
      danger: boolean
      confirmText: string
      cancelText: string
      resolve: (v: boolean) => void
    }
  | {
      kind: 'prompt'
      title: string
      label: string
      initial: string
      placeholder: string
      confirmText: string
      resolve: (v: string | null) => void
    }
  | { kind: 'info'; title: string; lines: InfoLine[]; resolve: () => void }
  | { kind: 'folder'; title: string; actionText: string; resolve: (v: string | null) => void }

export const dialog = ref<DialogState | null>(null)

export function closeDialog(): void {
  dialog.value = null
}

/** 以“取消”语义关闭当前对话框（路由变化等场景） */
export function cancelDialog(): void {
  const d = dialog.value
  if (!d) return
  if (d.kind === 'confirm') d.resolve(false)
  else if (d.kind === 'prompt' || d.kind === 'folder') d.resolve(null)
  else d.resolve()
  dialog.value = null
}

export interface ConfirmOpts {
  title: string
  message: string
  danger?: boolean
  confirmText?: string
  cancelText?: string
}

export function confirmDialog(opts: ConfirmOpts): Promise<boolean> {
  return new Promise((resolve) => {
    dialog.value = {
      kind: 'confirm',
      danger: false,
      confirmText: '确定',
      cancelText: '取消',
      ...opts,
      resolve,
    }
  })
}

export interface PromptOpts {
  title: string
  label?: string
  initial?: string
  placeholder?: string
  confirmText?: string
}

export function promptDialog(opts: PromptOpts): Promise<string | null> {
  return new Promise((resolve) => {
    dialog.value = {
      kind: 'prompt',
      label: '',
      initial: '',
      placeholder: '',
      confirmText: '确定',
      ...opts,
      resolve,
    }
  })
}

/** 只读信息弹窗（文件详情等），关闭时 resolve */
export function infoDialog(title: string, lines: InfoLine[]): Promise<void> {
  return new Promise((resolve) => {
    dialog.value = { kind: 'info', title, lines, resolve }
  })
}

/** 文件夹选择器；resolve 返回选中的目录路径，取消返回 null */
export function folderPickerDialog(opts: { title: string; actionText: string }): Promise<string | null> {
  return new Promise((resolve) => {
    dialog.value = { kind: 'folder', title: opts.title, actionText: opts.actionText, resolve }
  })
}

/** 全局预览状态 */
export interface PreviewState {
  entry: Entry
  /** 同批条目（用于图片左右切换） */
  siblings: Entry[]
}

export const preview = ref<PreviewState | null>(null)

export function openPreview(entry: Entry, siblings: Entry[] = []): void {
  preview.value = { entry, siblings }
}

export function closePreview(): void {
  preview.value = null
}
