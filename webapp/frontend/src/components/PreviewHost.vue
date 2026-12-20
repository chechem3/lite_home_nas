<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ApiError, errMsg } from '../api/http'
import { fsMeta, fsSaveText, fsText } from '../api/fs'
import { rawUrl } from '../api/urls'
import { closePreview, confirmDialog, markListDirty, preview } from '../stores/ui'
import { KEEP_OPEN, useOverlay } from '../utils/overlayHistory'
import { detectEol, fromLf, toLf } from '../utils/text'
import type { Eol } from '../utils/text'
import { classify, kindLabel } from '../utils/filetype'
import { formatDate, formatSize } from '../utils/format'
import { triggerDownload } from '../utils/download'
import { toast } from '../stores/toast'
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
// 文本编辑状态
const editing = ref(false)
const draft = ref('')
const saving = ref(false)
/** 保存时发现文件在别处被改过了：编辑框上方给出“重新加载”“仍然保存”两个选择 */
const conflict = ref(false)
/** 这个文件用的换行符。文本框里一律是 \n，保存时换回文件原来的 */
const eol = ref<Eol>('\n')
/** 网页里能编辑的文本上限，和后端一致（字节） */
const TEXT_LIMIT = 256 * 1024

// 音视频加载失败（不支持的编码等）
const mediaFailed = ref(false)

// 预览是一种浮层：开着时按系统返回只退出预览，留在原来的文件夹（锁住页面滚动也由它统一管）。
// 编辑器里还有没保存的修改时先问一句，这一层先留着
function requestClose(): void | typeof KEEP_OPEN {
  if (!editing.value || !dirty.value) {
    closePreview()
    return
  }
  void confirmDiscard().then((ok) => {
    if (ok) closePreview()
  })
  return KEEP_OPEN
}
useOverlay(
  () => preview.value !== null,
  requestClose
)

const canEdit = computed(() => kind.value === 'text' && textData.value !== null && !textData.value.truncated)
const dirty = computed(() => draft.value !== toLf(textData.value?.text ?? ''))

watch(preview, async (p) => {
  textData.value = null
  textError.value = ''
  editing.value = false
  conflict.value = false
  mediaFailed.value = false
  if (!p || classify(p.entry.name) !== 'text') return
  const path = p.entry.path
  try {
    const data = await fsText(path)
    if (preview.value?.entry.path !== path) return // 等待期间换成了别的文件
    textData.value = data
    eol.value = detectEol(data.text)
    // 新建出来的文件：直接开始写
    if (p.edit && !data.truncated) startEdit()
  } catch (e) {
    if (preview.value?.entry.path === path) textError.value = errMsg(e)
  }
})

function startEdit(): void {
  if (!textData.value) return
  draft.value = toLf(textData.value.text)
  conflict.value = false
  editing.value = true
}

function confirmDiscard(): Promise<boolean> {
  return confirmDialog({
    title: '放弃修改？',
    message: '还有没保存的修改，放弃以后这次改动就没了。',
    danger: true,
    confirmText: '放弃',
    cancelText: '继续编辑',
  })
}

/** 离开编辑。改过东西时先问一句 */
async function cancelEdit(): Promise<void> {
  if (dirty.value && !(await confirmDiscard())) return
  editing.value = false
  conflict.value = false
}

/**
 * 保存。平时带着“开始编辑时文件的修改时间”：文件在这期间被别处改过了，后端回 409，这里给出两个选择。
 * force 是“仍然保存”：不核对，直接盖掉。
 */
async function save(force: boolean): Promise<void> {
  const e = entry.value
  if (!e || saving.value) return
  // 换回文件原来的换行符：在网页里改一个字，不会让整个文件的换行符都变掉
  const text = fromLf(draft.value, eol.value)
  if (new Blob([text]).size > TEXT_LIMIT) {
    toast('内容太长了，网页里最多保存 256KB', 'error')
    return
  }
  saving.value = true
  try {
    const saved = await fsSaveText(e.path, text, force ? undefined : e.mtime)
    textData.value = { text, truncated: false }
    editing.value = false
    conflict.value = false
    // 预览里的条目换成保存后的（修改时间变了）；文件列表那边也刷新一下。原地改，不触发上面重新加载
    if (preview.value) preview.value.entry = saved
    markListDirty()
    toast('已保存', 'success')
  } catch (err) {
    if (err instanceof ApiError && err.status === 409 && !force) {
      // 弄清楚是哪一种 409：文件确实被别处改过了（给两个选择），还是原文件被别的程序打开、替换不了（直接说原因）
      const now = await fsMeta(e.path).catch(() => null)
      if (now && now.mtime !== e.mtime) conflict.value = true
      else toast(errMsg(err), 'error')
    } else {
      toast(errMsg(err), 'error')
    }
  } finally {
    saving.value = false
  }
}

/** 冲突时选“重新加载”：丢掉自己改的，换成文件里现在的内容 */
async function reloadAfterConflict(): Promise<void> {
  const p = entry.value
  if (!p) return
  try {
    const data = await fsText(p.path)
    const meta = await fsMeta(p.path)
    if (preview.value?.entry.path !== p.path) return
    textData.value = data
    eol.value = detectEol(data.text)
    preview.value.entry = meta
    editing.value = false
    conflict.value = false
    markListDirty()
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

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
            <button class="icon-btn on-dark" aria-label="关闭" data-testid="preview-close" @click="requestClose"><Icon name="close" :size="22" /></button>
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
              <div v-if="editing" class="edit-bar">
                <button class="text-btn" data-testid="edit-cancel" @click="cancelEdit">取消</button>
                <span class="edit-state" data-testid="edit-state">{{ dirty ? '已修改' : '' }}</span>
                <button class="btn btn-primary edit-save" :disabled="!dirty || saving" data-testid="edit-save" @click="save(false)">
                  {{ saving ? '保存中…' : '保存' }}
                </button>
              </div>
              <div v-else-if="canEdit" class="edit-bar">
                <span class="edit-state" />
                <button class="text-btn" data-testid="text-edit" @click="startEdit"><Icon name="edit" :size="16" />编辑</button>
              </div>
              <!-- 保存时发现文件在别处被改过了：两个选择都摆出来，不弹框（弹框点外面就等于“仍然保存”，太容易误盖） -->
              <div v-if="conflict" class="edit-conflict" data-testid="edit-conflict">
                <span>文件在别处被改过了。重新加载会丢掉你改的；仍然保存会盖掉别处的修改。</span>
                <button class="text-btn" data-testid="edit-reload" @click="reloadAfterConflict">重新加载</button>
                <button class="text-btn danger" data-testid="edit-force-save" @click="save(true)">仍然保存</button>
              </div>
              <textarea v-if="editing" v-model="draft" class="editor" spellcheck="false" data-testid="text-editor"></textarea>
              <pre v-else-if="textData" class="preview-text" data-testid="preview-text">{{ textData.text }}</pre>
              <div v-else-if="textError" class="preview-fallback" data-testid="preview-fallback"><p>{{ textError }}</p><button class="btn btn-primary" @click="download">下载文件</button></div>
              <div v-else class="preview-loading">加载中…</div>
              <div v-if="textData?.truncated" class="preview-note">内容过长，只显示前 256KB；这么大的文件请在电脑上改</div>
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
  min-height: 0;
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

/* 文本编辑：顶部一条工具栏（编辑 / 取消、保存），中间是多行文本框 */
.edit-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 8px 0 12px;
  min-height: 44px;
  border-bottom: 1px solid var(--border);
  background: var(--card);
}

.edit-state {
  flex: 1;
  min-width: 0;
  font-size: 12px;
  color: var(--text-2);
}

.edit-bar .text-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.edit-save {
  height: 32px;
  padding: 0 14px;
  font-size: 14px;
}

.edit-save:disabled {
  opacity: 0.5;
}

.edit-conflict {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 12px;
  padding: 8px 12px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--text);
  background: var(--primary-weak);
}

.edit-conflict .text-btn {
  height: 36px;
}

.editor {
  flex: 1;
  min-height: 0;
  width: 100%;
  margin: 0;
  padding: 16px;
  border: none;
  outline: none;
  resize: none;
  background: var(--card);
  color: var(--text);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, 'Courier New', monospace;
  font-size: 13px;
  line-height: 1.6;
  tab-size: 4;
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
