/**
 * 上传分片计划：每片默认 8MB，从已有偏移续传。
 * 分片区间为 [start, end)（end 不含）。
 */

export const DEFAULT_PART_SIZE = 8 * 1024 * 1024

export interface UploadChunk {
  start: number
  /** 不含该字节 */
  end: number
  /** 是否为最后一片（done=1） */
  done: boolean
}

/**
 * 计算从 offset 开始到文件末尾的分片列表。
 * - 空文件：返回一个 [0,0) 的 done 分片（用空请求体触发完成）。
 * - offset >= size（数据已传完但未确认完成）：返回一个 [size,size) 的 done 分片。
 */
export function planChunks(size: number, offset: number, partSize: number = DEFAULT_PART_SIZE): UploadChunk[] {
  if (!Number.isFinite(size) || size < 0) throw new RangeError('文件大小无效')
  if (!Number.isFinite(offset) || offset < 0 || offset > size) throw new RangeError('续传偏移超出文件范围')
  const part = Number.isFinite(partSize) && partSize > 0 ? Math.floor(partSize) : DEFAULT_PART_SIZE
  if (size === 0) return [{ start: 0, end: 0, done: true }]
  if (offset >= size) return [{ start: size, end: size, done: true }]
  const chunks: UploadChunk[] = []
  for (let s = offset; s < size; s += part) {
    const end = Math.min(s + part, size)
    chunks.push({ start: s, end, done: end >= size })
  }
  return chunks
}
