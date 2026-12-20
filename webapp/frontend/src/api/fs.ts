import type { DeleteResult, Entry, ListResult, RecentResult, RenameResult, SearchResult, Usage } from '../types'
import type { SortKey, SortOrder } from '../utils/sort'
import { encodePath } from '../utils/path'
import { request } from './http'

/** 列目录 */
export function fsList(path: string, sort?: SortKey, order?: SortOrder): Promise<ListResult> {
  let url = '/api/fs/list?path=' + encodePath(path)
  if (sort) url += '&sort=' + sort
  if (order) url += '&order=' + order
  return request<ListResult>(url)
}

/** 按文件名关键字搜索（含子目录、不分大小写） */
export function fsSearch(q: string, path = '', limit = 200): Promise<SearchResult> {
  const url = '/api/fs/search?q=' + encodeURIComponent(q) + '&path=' + encodePath(path) + '&limit=' + String(limit)
  return request<SearchResult>(url)
}

/** 最近修改的文件（从新到旧，只有文件） */
export function fsRecent(limit = 100): Promise<RecentResult> {
  return request<RecentResult>('/api/fs/recent?limit=' + String(limit))
}

/** 存储空间用量 */
export function fsUsage(): Promise<Usage> {
  return request<Usage>('/api/fs/usage')
}

/** 单个条目的元信息 */
export function fsMeta(path: string): Promise<Entry> {
  return request<Entry>('/api/fs/meta?path=' + encodePath(path))
}

/** 新建文件夹（name 可含子路径 a/b） */
export function fsMkdir(parent: string, name: string): Promise<Entry> {
  return request<Entry>('/api/fs/mkdir', { method: 'POST', body: { path: parent, name } })
}

/** 重命名 */
export function fsRename(path: string, name: string): Promise<RenameResult> {
  return request<RenameResult>('/api/fs/rename', { method: 'POST', body: { path, name } })
}

/** 移动到目标文件夹 */
export function fsMove(paths: string[], dest: string): Promise<void> {
  return request<void>('/api/fs/move', { method: 'POST', body: { paths, dest }, emptyOk: true })
}

/** 复制到目标文件夹 */
export function fsCopy(paths: string[], dest: string): Promise<void> {
  return request<void>('/api/fs/copy', { method: 'POST', body: { paths, dest }, emptyOk: true })
}

/** 删除（进回收站） */
export function fsDelete(paths: string[]): Promise<DeleteResult> {
  return request<DeleteResult>('/api/fs/delete', { method: 'POST', body: { paths } })
}

/** 文本预览（前 256KB；二进制文件会报错） */
export function fsText(path: string): Promise<{ text: string; truncated: boolean }> {
  return request<{ text: string; truncated: boolean }>('/api/text?path=' + encodePath(path))
}
