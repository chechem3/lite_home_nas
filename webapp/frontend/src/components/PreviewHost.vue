<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { fsText } from '../api/fs'
import { errMsg } from '../api/http'
import { rawUrl } from '../api/urls'
import { route } from '../router'
import { closePreview, preview } from '../stores/ui'
import { classify, kindLabel } from '../utils/filetype'
import { formatDate, formatSize } from '../utils/format'
import { triggerDownload } from '../utils/download'
import FileIcon from './FileIcon.vue'
import Icon from './Icon.vue'
import ImageViewer from './ImageViewer.vue'
import type { FileKind } from '../utils/filetype'

const entry = computed(() => preview.value?.entry ?? null)
const kind = computed<FileKind>(() => (entry.value ? classify(entry.value.name) : 'other'))
const isImage = computed(() => kind.value === 'image')
const images = computed(() => (preview.value?.siblings ?? []).filter((e) => e.type === 'file' && classify(e.name) === 'image'))
const startIndex = computed(() => {
  const e = entry.value
  if (!e) return 0
  const i = images.value.findIndex((x) => x.path === e.path)
  return i < 0 ? 0 : i
})

const rawSrc = computed(() => (entry.value ? rawUrl(entry.value.path) : ''))

// 文本预览状态
const textData = ref<{ text: string; truncated: boolean } | null>(null)
const textError = ref('')
// 音视频加载失败（不支持的编码等）
const mediaFailed = ref(false)

watch(preview, async (p) => {
  textData.value = null
  textError.value = ''
  mediaFailed.value = false
  document.body.classList.toggle('no-scroll', p !== null)
  if (!p) return
  if (classify(p.entry.name) === 'text') {
    try {
      textData.value = await fsText(p.entry.path)
    } catch (e) {
      textError.value = errMsg(e)
    }
  }
})

onUnmounted(() => {
  document.body.classList.remove('no-scroll')
})

// 路由变化（含系统返回键）时自动关闭预览
watch(route, () => {
  if (preview.value !== null) closePreview()
})

function download(): void {
  const e = entry.value
  if (!e) return
  triggerDownload(rawUrl(e.path, true), e.name)
}

const unsupportedText = computed(() => {
  if (mediaFailed.value) return '此设备不支持预览该格式'
  return kindLabel(kind.value) + '文件暂不支持预览'
})
</script>

<template>
  <Teleport to="body">
    <!-- duration 兜底：即使 transitionend 丢失（后台标签等）也能移除遮罩层 -->
    <Transition name="fade" :duration="{ enter: 220, leave: 200 }">
      <div v-if="entry" class="preview-layer" data-testid="preview-layer">
        <!-- 图片走全屏查看器 -->
        <ImageViewer v-if="isImage" :images="images" :start-index="startIndex" @close="closePreview" />

        <div v-else class="preview-panel">
          <header class="preview-head">
            <button class="icon-btn on-dark" aria-label="关闭" data-testid="preview-close" @click="closePreview"><Icon name="close" :size="22" /></button>
            <div class="preview-title" data-testid="preview-title">{{ entry.name }}</div>
            <button class="icon-btn on-dark" aria-label="下载" data-testid="preview-download" @click="download"><Icon name="download" :size="22" /></button>
          </header>

          <div class="preview-body">
            <!-- 视频 -->
            <video
              v-if="kind === 'video' && !mediaFailed"
              :key="entry.path"
              class="preview-video"
              :src="rawSrc"
              controls
              playsinline
              preload="metadata"
              data-testid="preview-video"
              @error="mediaFailed = true"
            />
            <!-- 音频 -->
            <div v-else-if="kind === 'audio' && !mediaFailed" class="preview-audio-card">
              <FileIcon kind="audio" :size="64" />
              <audio class="preview-audio" :src="rawSrc" controls preload="metadata" @error="mediaFailed = true" />
            </div>
            <!-- 文本 / 代码 -->
            <div v-else-if="kind === 'text'" class="preview-text-wrap">
              <pre v-if="textData" class="preview-text" data-testid="preview-text">{{ textData.text }}</pre>
              <div v-else-if="textError" class="preview-fallback" data-testid="preview-fallback"><p>{{ textError }}</p><button class="btn btn-primary" @click="download">下载文件</button></div>
              <div v-else class="preview-loading">加载中…</div>
              <div v-if="textData?.truncated" class="preview-note">内容过长，仅显示前 256KB</div>
            </div>
            <!-- PDF -->
            <iframe v-else-if="kind === 'pdf'" :key="entry.path" class="preview-frame" :src="rawSrc" title="PDF 预览" data-testid="preview-frame" />
            <!-- 其他类型 -->
            <div v-else class="preview-fallback" data-testid="preview-fallback">
              <FileIcon :kind="kind === 'other' ? 'other' : kind" :size="72" />
              <p>{{ unsupportedText }}</p>
              <span class="preview-meta">{{ formatSize(entry.size) }} · {{ formatDate(entry.mtime) }}</span>
              <button class="btn btn-primary" @click="download">下载文件</button>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
.preview-layer {
  position: fixed;
  inset: 0;
  z-index: 90;
  background: #101216;
}

.preview-panel {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
}

.preview-head {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: calc(env(safe-area-inset-top)) 8px 0;
  height: calc(52px + env(safe-area-inset-top));
}

.preview-title {
  flex: 1;
  min-width: 0;
  color: #fff;
  font-size: 15px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  text-align: center;
}

.preview-body {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding-bottom: env(safe-area-inset-bottom);
}

.preview-video {
  width: 100%;
  height: 100%;
  object-fit: contain;
  background: #000;
}

.preview-audio-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 24px;
  width: 100%;
  max-width: 420px;
  padding: 24px;
}

.preview-audio {
  width: 100%;
}

.preview-text-wrap {
  width: 100%;
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--card);
  border-radius: 12px 12px 0 0;
  margin: 0 8px;
  overflow: hidden;
}

.preview-text {
  flex: 1;
  overflow: auto;
  margin: 0;
  padding: 16px;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, 'Courier New', monospace;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre;
  color: var(--text);
  user-select: text;
  -webkit-user-select: text;
}

.preview-note {
  padding: 8px 16px;
  font-size: 12px;
  color: var(--text-2);
  background: var(--card-2);
}

.preview-frame {
  width: 100%;
  height: 100%;
  border: none;
  background: #fff;
}

.preview-fallback {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  color: rgba(255, 255, 255, 0.85);
  font-size: 14px;
  padding: 24px;
  text-align: center;
}

.preview-meta {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.55);
}

.preview-loading {
  padding: 48px 0;
  color: var(--text-2);
  font-size: 14px;
  width: 100%;
  text-align: center;
}
</style>
