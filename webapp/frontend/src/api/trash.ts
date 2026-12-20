import type { RestoreResult, TrashListResult } from '../types'
import { request } from './http'

export type { TrashEntry } from '../types'

/** 回收站列表 */
export function trashList(): Promise<TrashListResult> {
  return request<TrashListResult>('/api/trash/list')
}

/** 恢复 */
export function trashRestore(ids: string[]): Promise<RestoreResult> {
  return request<RestoreResult>('/api/trash/restore', { method: 'POST', body: { ids } })
}

/** 彻底删除 */
export function trashDelete(ids: string[]): Promise<void> {
  return request<void>('/api/trash/delete', { method: 'POST', body: { ids }, emptyOk: true })
}

/** 清空回收站 */
export function trashEmpty(): Promise<void> {
  return request<void>('/api/trash/empty', { method: 'POST', emptyOk: true })
}
