/** 与后端接口契约对应的数据类型 */

/** 文件/文件夹条目 */
export interface Entry {
  name: string
  /** 相对共享根目录、斜杠分隔的路径，根目录为空串 */
  path: string
  type: 'file' | 'dir'
  size: number
  /** RFC3339 时间 */
  mtime: string
}

export interface ListResult {
  path: string
  entries: Entry[]
}

export interface SearchResult {
  entries: Entry[]
}

export interface RecentResult {
  entries: Entry[]
}

export interface Usage {
  available: boolean
  total: number
  used: number
  free: number
}

export interface RenameResult {
  path: string
  entry: Entry
}

export interface DeleteResult {
  ids: string[]
}

export interface TrashEntry {
  id: string
  name: string
  path: string
  deletedAt: string
  isDir: boolean
  size: number
}

export interface TrashListResult {
  entries: TrashEntry[]
}

export interface RestoreResult {
  paths: string[]
}
