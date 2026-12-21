import type { Entry, ListResult, RenameResult, SearchResult, Usage } from '../types'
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

/** 新建空文件。同名已经存在时后端回 409，不会覆盖 */
export function fsCreate(parent: string, name: string): Promise<Entry> {
  return request<Entry>('/api/fs/create', { method: 'POST', body: { path: parent, name } })
}

/**
 * 保存文本：用 text 替换文件的全部内容，返回保存后的条目（修改时间变了）。
 * mtime 是开始编辑时看到的修改时间：从那时到现在文件在别处被改过了，后端回 409，不会盖掉。
 * 不给 mtime 就不核对（“仍然保存”）。
 */
export function fsSaveText(path: string, text: string, mtime?: string): Promise<Entry> {
  const body = mtime === undefined ? { path, text } : { path, text, mtime }
  return request<Entry>('/api/text', { method: 'PUT', body })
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

/**
 * 删除（文件或文件夹，文件夹连里面的内容一起）。没有回收站，删掉就找不回来。
 * 文件夹里的文件还有程序开着时会暂时删不掉：后端回 409，提示稍后再试
 */
export function fsDelete(paths: string[]): Promise<void> {
  return request<void>('/api/fs/delete', { method: 'POST', body: { paths }, emptyOk: true })
}

/** 文本预览（前 256KB；二进制文件会报错） */
export function fsText(path: string): Promise<{ text: string; truncated: boolean }> {
  return request<{ text: string; truncated: boolean }>('/api/text?path=' + encodePath(path))
}

/** 视频用的编码。不是 MP4 / MOV 这类文件的，两项都是空串 */
export interface VideoInfo {
  /** 文件头里的四字符标记（avc1、hvc1……） */
  codec: string
  /** 给人看的名字（H.264、H.265……） */
  name: string
}

/** 视频用的编码。后端只读文件开头的一小段，不解码 */
export function fsVideoInfo(path: string): Promise<VideoInfo> {
  return request<VideoInfo>('/api/fs/videoinfo?path=' + encodePath(path))
}
