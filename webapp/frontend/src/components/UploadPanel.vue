<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  cancelTask,
  clearFinished,
  doneCount,
  errorCount,
  finishedAll,
  hasActiveUploads,
  retryTask,
  totalProgress,
  uploads,
} from '../stores/uploads'
import type { UploadTask } from '../stores/uploads'
import { toast } from '../stores/toast'
import { formatPercent, formatSize, formatSpeed } from '../utils/format'
import Icon from './Icon.vue'

const open = ref(false)
let prevLen = 0

// 新任务加入时自动展开面板
watch(
  () => uploads.tasks.length,
  (n) => {
    if (n > prevLen) open.value = true
    prevLen = n
  }
)

watch(finishedAll, (now, before) => {
  if (now && !before && uploads.tasks.length > 1) toast('上传完成', 'success')
})

const headerText = computed(() => {
  if (uploads.tasks.length === 0) return ''
  if (finishedAll.value) return '上传完成'
  if (errorCount.value > 0) return `上传中 · ${errorCount.value} 个失败`
  return '上传中'
})

function taskSub(t: UploadTask): string {
  const size = `${formatSize(t.sent)} / ${formatSize(t.file.size)}`
  if (t.status === 'pending') return '等待中'
  if (t.status === 'uploading') {
    const sp = formatSpeed(t.speed)
    return sp === '' ? size : `${size} · ${sp}`
  }
  if (t.status === 'done') return `共 ${formatSize(t.file.size)}`
  return t.error || '上传失败'
}

function pct(t: UploadTask): string {
  const base = t.file.size === 0 ? (t.status === 'done' ? 1 : 0) : Math.min(t.sent, t.file.size) / t.file.size
  return formatPercent(base)
}

function onRetry(id: number): void {
  retryTask(id)
}

function onCancel(id: number): void {
  void cancelTask(id)
}
</script>

<template>
  <Teleport to="body">
    <template v-if="uploads.tasks.length > 0">
      <!-- 最小化后的悬浮进度 -->
      <button v-if="!open" class="upload-pill" data-testid="upload-pill" @click="open = true">
        <Icon :name="hasActiveUploads ? 'upload' : 'check-circle'" :size="18" />
        <span v-if="hasActiveUploads">上传中 · {{ formatPercent(totalProgress) }}</span>
        <span v-else>上传完成</span>
        <span v-if="hasActiveUploads" class="pill-bar"><span class="pill-fill" :style="{ width: formatPercent(totalProgress) }" /></span>
      </button>

      <!-- 展开的任务面板 -->
      <div v-else class="upload-panel" data-testid="upload-panel">
        <div class="up-head">
          <span class="up-title" data-testid="upload-panel-title">{{ headerText }}</span>
          <button v-if="doneCount + errorCount > 0" class="text-btn" @click="clearFinished">清除已结束</button>
          <button v-if="hasActiveUploads" class="icon-btn" aria-label="最小化" @click="open = false">
            <Icon name="minimize" :size="18" />
          </button>
          <button v-else class="icon-btn" aria-label="收起" @click="open = false">
            <Icon name="close" :size="18" />
          </button>
        </div>
        <div class="up-list">
          <div v-for="t in uploads.tasks" :key="t.id" class="up-row" data-testid="upload-item">
            <div class="up-main">
              <div class="up-name">{{ t.name }}</div>
              <div class="up-sub" :class="{ 'up-err': t.status === 'error' }">{{ taskSub(t) }}</div>
              <div class="up-bar">
                <div
                  class="up-fill"
                  :class="{ 'up-fill-done': t.status === 'done', 'up-fill-err': t.status === 'error' }"
                  :style="{ width: pct(t) }"
                />
              </div>
            </div>
            <div class="up-side">
              <Icon v-if="t.status === 'done'" name="check-circle" :size="20" />
              <template v-else-if="t.status === 'error'">
                <button class="text-btn" @click="onRetry(t.id)">重试</button>
                <button class="icon-btn up-del" aria-label="取消并清理" @click="onCancel(t.id)">
                  <Icon name="close" :size="16" />
                </button>
              </template>
              <template v-else>
                <span v-if="t.status === 'uploading'" class="up-pct">{{ pct(t) }}</span>
                <button class="icon-btn up-del" aria-label="取消上传" @click="onCancel(t.id)">
                  <Icon name="close" :size="16" />
                </button>
              </template>
            </div>
          </div>
        </div>
      </div>
    </template>
  </Teleport>
</template>

<style scoped>
.upload-pill {
  position: fixed;
  left: 16px;
  bottom: calc(var(--nav-h) + env(safe-area-inset-bottom) + 16px);
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: min(320px, 70vw);
  height: 40px;
  padding: 0 14px;
  border-radius: 999px;
  background: var(--card);
  color: var(--text);
  box-shadow: var(--shadow);
  border: 1px solid var(--border);
  font-size: 13px;
  z-index: 60;
}

.pill-bar {
  position: absolute;
  left: 12px;
  right: 12px;
  bottom: 4px;
  height: 3px;
  border-radius: 2px;
  background: var(--card-2);
  overflow: hidden;
}

.pill-fill {
  display: block;
  height: 100%;
  background: var(--primary);
  border-radius: 2px;
}

.upload-panel {
  position: fixed;
  left: 12px;
  right: 12px;
  bottom: calc(var(--nav-h) + env(safe-area-inset-bottom) + 8px);
  background: var(--card);
  border-radius: 14px;
  border: 1px solid var(--border);
  box-shadow: var(--shadow);
  z-index: 60;
  max-height: 44vh;
  display: flex;
  flex-direction: column;
}

.up-head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 8px 8px 4px 14px;
  border-bottom: 1px solid var(--border);
}

.up-title {
  flex: 1;
  font-size: 14px;
  font-weight: 600;
}

.up-head .text-btn {
  height: 36px;
  font-size: 13px;
}

.up-list {
  overflow-y: auto;
  padding: 4px 14px 10px;
}

.up-row {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}

.up-row:last-child {
  border-bottom: none;
}

.up-main {
  flex: 1;
  min-width: 0;
}

.up-name {
  font-size: 14px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.up-sub {
  font-size: 12px;
  color: var(--text-2);
  margin: 1px 0 4px;
}

.up-sub.up-err {
  color: var(--danger);
}

.up-bar {
  height: 4px;
  border-radius: 2px;
  background: var(--card-2);
  overflow: hidden;
}

.up-fill {
  height: 100%;
  border-radius: 2px;
  background: var(--primary);
  transition: width 0.2s linear;
}

.up-fill-done {
  background: #27a567;
}

.up-fill-err {
  background: var(--danger);
}

.up-side {
  flex: none;
  display: flex;
  align-items: center;
  gap: 2px;
  color: #27a567;
}

.up-pct {
  font-size: 12px;
  color: var(--text-2);
  min-width: 34px;
  text-align: right;
}

.up-del {
  width: 32px;
  height: 32px;
  color: var(--text-2);
}

@media (min-width: 900px) {
  .upload-pill {
    bottom: 16px;
  }
}
</style>
