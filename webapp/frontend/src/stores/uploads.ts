import { computed, reactive, ref } from 'vue'
import { ApiError, errMsg } from '../api/http'
import { discardUpload, putChunk, uploadStatus } from '../api/upload'
import { joinPath } from '../utils/path'
import { genUid } from '../utils/uid'
import { planChunks } from '../utils/uploadPlan'
import type { UploadChunk } from '../utils/uploadPlan'

export interface UploadTask {
  id: number
  /** 目标目录 */
  dir: string
  /** 文件名，可含子路径（文件夹上传时来自 webkitRelativePath） */
  name: string
  file: File
  /** 本次上传的随机标识；自动/手动重试都保持不变，取消时用于丢弃对应临时文件 */
  uid: string
  status: 'pending' | 'uploading' | 'done' | 'error'
  /** 已上传字节（近似值，用于进度显示） */
  sent: number
  /** 字节/秒 */
  speed: number
  retries: number
  error: string
  /** 是否已向服务器写过数据（取消时据此决定是否丢弃临时文件） */
  started: boolean
}

interface UploadsState {
  tasks: UploadTask[]
}

export const uploads = reactive<UploadsState>({ tasks: [] })

/** 最近一个完成的任务对应的目标文件路径（文件页监听它刷新列表） */
export const lastCompletedPath = ref('')

const MAX_PARALLEL = 2
/** 自动重试次数上限，超过后标记失败等待手动重试 */
const MAX_AUTO_RETRIES = 8
const RETRY_BASE_MS = 1000
const RETRY_MAX_MS = 20000

let seq = 0
let pumping = false
/** 进行中任务的中断控制器（取消任务时中止当前分片请求） */
const aborters = new Map<number, AbortController>()

export const activeCount = computed(
  () => uploads.tasks.filter((t) => t.status === 'uploading' || t.status === 'pending').length
)
export const hasActiveUploads = computed(() => activeCount.value > 0)
export const doneCount = computed(() => uploads.tasks.filter((t) => t.status === 'done').length)
export const errorCount = computed(() => uploads.tasks.filter((t) => t.status === 'error').length)
/** 未完成任务的整体进度 0~1 */
export const totalProgress = computed(() => {
  let a = 0
  let b = 0
  for (const t of uploads.tasks) {
    if (t.status === 'done') continue
    a += Math.min(t.sent, t.file.size)
    b += t.file.size
  }
  return b > 0 ? a / b : 0
})
export const finishedAll = computed(
  () => uploads.tasks.length > 0 && uploads.tasks.every((t) => t.status === 'done')
)

function sleep(ms: number): Promise<void> {
  return new Promise((r) => setTimeout(r, ms))
}

/** 加入一批文件；每个任务各自生成 uid，文件夹上传用 File.webkitRelativePath 保留目录结构 */
export function addFiles(files: File[], dir: string): void {
  let added = 0
  for (const f of files) {
    if (!f) continue
    const rel = typeof f.webkitRelativePath === 'string' && f.webkitRelativePath !== '' ? f.webkitRelativePath : f.name
    uploads.tasks.push({
      id: ++seq,
      dir,
      name: rel,
      file: f,
      uid: genUid(),
      status: 'pending',
      sent: 0,
      speed: 0,
      retries: 0,
      error: '',
      started: false,
    })
    added++
  }
  if (added > 0) pump()
}

/** 手动重试失败的任务（保持同一个 uid，从服务器已有的字节数续传） */
export function retryTask(id: number): void {
  const t = uploads.tasks.find((x) => x.id === id)
  if (!t || t.status !== 'error') return
  t.status = 'pending'
  t.error = ''
  t.retries = 0
  pump()
}

/** 静默丢弃服务器上的临时文件（取消/清理用，网络失败忽略） */
function discardQuietly(t: UploadTask): Promise<void> {
  return discardUpload(t.dir, t.name, t.uid).catch(() => {
    /* 静默忽略 */
  })
}

/**
 * 用户取消任务：中断进行中的请求，丢弃服务器上已传的临时文件并移除任务。
 * 已完成的任务没有临时文件，直接移除。
 */
export async function cancelTask(id: number): Promise<void> {
  const t = uploads.tasks.find((x) => x.id === id)
  if (!t) return
  if (t.status === 'uploading') aborters.get(id)?.abort()
  if (t.started && t.status !== 'done') await discardQuietly(t)
  const i = uploads.tasks.indexOf(t)
  if (i >= 0) uploads.tasks.splice(i, 1)
  pump()
}

/** 清掉已完成/已失败的任务；失败的若已产生临时文件则一并丢弃 */
export function clearFinished(): void {
  for (const t of uploads.tasks) {
    if (t.status === 'error' && t.started) void discardQuietly(t)
  }
  uploads.tasks = uploads.tasks.filter((t) => t.status === 'uploading' || t.status === 'pending')
}

/** 调度器：保证最多 2 个文件并行上传 */
function pump(): void {
  if (pumping) return
  pumping = true
  void Promise.resolve()
    .then(async () => {
      for (;;) {
        const running = uploads.tasks.filter((t) => t.status === 'uploading').length
        if (running >= MAX_PARALLEL) break
        const next = uploads.tasks.find((t) => t.status === 'pending')
        if (!next) break
        next.status = 'uploading'
        void runTask(next)
      }
    })
    .finally(() => {
      pumping = false
    })
}

/** 查询服务器上该 uid 临时文件已有的字节数作为续传起点 */
async function fetchOffset(t: UploadTask): Promise<number> {
  const s = await uploadStatus(t.dir, t.name, t.uid)
  const n = typeof s?.partSize === 'number' && Number.isFinite(s.partSize) ? Math.floor(s.partSize) : 0
  return Math.max(0, Math.min(n, t.file.size))
}

/**
 * 上一片成功后计算下一片起点。
 * 服务器返回的 partSize 是临时文件当前总大小；若返回值异常（小于本片末尾）则按本片末尾继续。
 */
function nextOffset(resp: unknown, chunk: UploadChunk, size: number): number {
  let n: unknown = undefined
  if (typeof resp === 'object' && resp !== null) n = (resp as { partSize?: unknown }).partSize
  if (typeof n === 'number' && Number.isFinite(n) && n >= chunk.end) {
    return Math.min(Math.floor(n), size)
  }
  return chunk.end
}

async function runTask(t: UploadTask): Promise<void> {
  const size = t.file.size
  const mtime = t.file.lastModified > 0 ? String(t.file.lastModified) : undefined
  const ac = new AbortController()
  aborters.set(t.id, ac)
  let failures = 0
  try {
    let offset = 0
    try {
      offset = await fetchOffset(t)
    } catch {
      if (ac.signal.aborted) return
      // 首查失败不致命，按 0 继续
    }
    let chunks = planChunks(size, offset)
    for (;;) {
      if (ac.signal.aborted) return
      const chunk = chunks[0]
      if (!chunk) break
      // 速度采样基准（每片重置一次）
      let lastTs = Date.now()
      let lastBytes = chunk.start
      try {
        t.started = true
        const blob = chunk.start < chunk.end ? t.file.slice(chunk.start, chunk.end) : new Blob()
        const resp = await putChunk({
          dir: t.dir,
          name: t.name,
          uid: t.uid,
          offset: chunk.start,
          done: chunk.done,
          blob,
          mtime,
          signal: ac.signal,
          onProgress: (loaded: number) => {
            t.sent = chunk.start + Math.min(loaded, chunk.end - chunk.start)
            const now = Date.now()
            if (now - lastTs >= 500) {
              const dt = (now - lastTs) / 1000
              if (dt > 0) t.speed = Math.max(0, (t.sent - lastBytes) / dt)
              lastTs = now
              lastBytes = t.sent
            }
          },
        })
        failures = 0
        if (chunk.done) {
          finishTask(t)
          return
        }
        t.sent = chunk.end
        chunks = planChunks(size, nextOffset(resp, chunk, size))
      } catch (e) {
        if (ac.signal.aborted) return
        failures++
        t.retries++
        // 明确的客户端错误不再重试
        if (e instanceof ApiError && (e.status === 400 || e.status === 401 || e.status === 404)) {
          failTask(t, e.message)
          return
        }
        if (failures > MAX_AUTO_RETRIES) {
          failTask(t, errMsg(e))
          return
        }
        t.speed = 0
        await sleep(Math.min(RETRY_BASE_MS * 2 ** (failures - 1), RETRY_MAX_MS))
        if (ac.signal.aborted) return
        // 重试前查一次服务器实际进度（同一 uid），从新偏移继续
        try {
          offset = await fetchOffset(t)
        } catch {
          offset = Math.min(t.sent, size)
        }
        chunks = planChunks(size, offset)
      }
    }
    finishTask(t)
  } catch (e) {
    failTask(t, errMsg(e))
  } finally {
    aborters.delete(t.id)
    pump()
  }
}

function finishTask(t: UploadTask): void {
  t.status = 'done'
  t.sent = t.file.size
  t.speed = 0
  t.error = ''
  lastCompletedPath.value = joinPath(t.dir, t.name)
}

function failTask(t: UploadTask, message: string): void {
  t.status = 'error'
  t.speed = 0
  t.error = message || '上传失败'
}
