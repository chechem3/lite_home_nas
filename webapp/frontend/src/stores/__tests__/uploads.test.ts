import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { PutChunkOpts } from '../../api/upload'
import { ApiError } from '../../api/http'

const putChunkMock = vi.fn<(opts: PutChunkOpts) => Promise<unknown>>()
const statusMock = vi.fn<(dir: string, name: string, uid: string) => Promise<{ partSize?: number }>>()
const discardMock = vi.fn<(dir: string, name: string, uid: string) => Promise<void>>()

vi.mock('../../api/upload', () => ({
  putChunk: (...args: [PutChunkOpts]) => putChunkMock(...args),
  uploadStatus: (...args: [string, string, string]) => statusMock(...args),
  discardUpload: (...args: [string, string, string]) => discardMock(...args),
}))

import { addFiles, cancelTask, clearFinished, lastCompletedPath, retryTask, uploads } from '../uploads'
import type { UploadTask } from '../uploads'

/** 不依赖 DOM Blob/File 的假文件（slice 不会被真正调用：putChunk 已被 mock） */
function fakeFile(size: number, name = 'f.bin'): File {
  return {
    name,
    size,
    lastModified: 1700000000000,
    webkitRelativePath: '',
    slice: () => ({ size: 0 }) as unknown as Blob,
  } as unknown as File
}

function uidOfPutCall(i: number): string {
  return putChunkMock.mock.calls[i]?.[0]?.uid ?? ''
}

/** 冲刷微任务队列（discardQuietly 是不 await 的后台动作） */
async function flushMicrotasks(): Promise<void> {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

describe('uploads store', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    putChunkMock.mockReset()
    statusMock.mockReset()
    discardMock.mockReset()
    uploads.tasks = []
    lastCompletedPath.value = ''
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('每个任务生成独立的 16 位 uid（字符集 [A-Za-z0-9_-]）', () => {
    putChunkMock.mockResolvedValue(undefined)
    addFiles([fakeFile(8, 'a.bin'), fakeFile(8, 'b.bin')], '')
    const [t1, t2] = uploads.tasks
    expect(t1?.uid).toMatch(/^[A-Za-z0-9_-]{16}$/)
    expect(t2?.uid).toMatch(/^[A-Za-z0-9_-]{16}$/)
    expect(t1?.uid).not.toBe(t2?.uid)
  })

  it('自动重试（网络失败）后保持同一个 uid，续传查询也带同一 uid', async () => {
    statusMock.mockResolvedValue({ partSize: 0 })
    putChunkMock
      .mockRejectedValueOnce(new ApiError(0, '网络中断'))
      .mockResolvedValueOnce({ partSize: 8 })
    addFiles([fakeFile(8)], '照片')
    await vi.advanceTimersByTimeAsync(10)
    const t = uploads.tasks[0] as UploadTask
    expect(t.status).toBe('uploading')
    expect(putChunkMock).toHaveBeenCalledTimes(1)
    expect(statusMock).toHaveBeenCalledTimes(1)

    // 越过 1s 退避，触发自动重试
    await vi.advanceTimersByTimeAsync(1200)
    await vi.advanceTimersByTimeAsync(10)

    expect(t.status).toBe('done')
    expect(putChunkMock).toHaveBeenCalledTimes(2)
    expect(uidOfPutCall(0)).toBe(uidOfPutCall(1))
    expect(uidOfPutCall(1)).toBe(t.uid)
    // 首查 + 重试前共两次 status 查询，都带同一个 uid
    expect(statusMock).toHaveBeenCalledTimes(2)
    expect(statusMock.mock.calls[0]?.[2]).toBe(t.uid)
    expect(statusMock.mock.calls[1]?.[2]).toBe(t.uid)
  })

  it('手动重试（404 失败后点重试）保持同一个 uid', async () => {
    statusMock.mockResolvedValue({ partSize: 0 })
    putChunkMock.mockRejectedValueOnce(new ApiError(404, '不存在'))
    addFiles([fakeFile(8)], '')
    await vi.advanceTimersByTimeAsync(10)
    const t = uploads.tasks[0] as UploadTask
    expect(t.status).toBe('error')

    putChunkMock.mockResolvedValueOnce(undefined)
    retryTask(t.id)
    await vi.advanceTimersByTimeAsync(10)

    expect(t.status).toBe('done')
    expect(putChunkMock).toHaveBeenCalledTimes(2)
    expect(uidOfPutCall(1)).toBe(uidOfPutCall(0))
    expect(uidOfPutCall(0)).toBe(t.uid)
  })

  it('取消上传中的任务会中断并丢弃服务器上的临时文件', async () => {
    statusMock.mockResolvedValue({ partSize: 0 })
    putChunkMock.mockReturnValue(new Promise(() => undefined)) // 模拟一直传不完
    discardMock.mockResolvedValue(undefined)
    addFiles([fakeFile(1024)], '照片')
    await vi.advanceTimersByTimeAsync(10)
    const t = uploads.tasks[0] as UploadTask
    expect(t.status).toBe('uploading')
    expect(t.started).toBe(true)

    const done = cancelTask(t.id)
    await vi.advanceTimersByTimeAsync(10)
    await done

    expect(discardMock).toHaveBeenCalledTimes(1)
    expect(discardMock).toHaveBeenCalledWith('照片', 'f.bin', t.uid)
    expect(uploads.tasks.length).toBe(0)
  })

  it('清除失败任务时丢弃其临时文件', async () => {
    statusMock.mockResolvedValue({ partSize: 0 })
    putChunkMock.mockRejectedValue(new ApiError(500, '服务器错误')) // 500 持续失败直到自动重试耗尽
    discardMock.mockResolvedValue(undefined)
    addFiles([fakeFile(8)], '')
    // 连续失败 9 次（含首次）后转 error；指数退避封顶 20s，推进足够长的假时间
    await vi.advanceTimersByTimeAsync(300000)
    const t = uploads.tasks[0] as UploadTask
    expect(t.status).toBe('error')

    clearFinished()
    await flushMicrotasks()

    expect(uploads.tasks.length).toBe(0)
    expect(discardMock).toHaveBeenCalledWith('', 'f.bin', t.uid)
  })
})
