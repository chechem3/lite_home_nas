<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import type { Entry } from '../types'
import { rawUrl, thumbUrl } from '../api/urls'
import { triggerDownload } from '../utils/download'
import Icon from './Icon.vue'

const props = defineProps<{
  /** 同批次的图片列表（用于左右切换） */
  images: Entry[]
  startIndex: number
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const idx = ref(Math.max(0, Math.min(props.startIndex, props.images.length - 1)))
const mode = ref<'thumb' | 'raw' | 'fail'>('thumb')
const scale = ref(1)
const tx = ref(0)
const ty = ref(0)
const loaded = ref(false)

const cur = computed(() => props.images[idx.value] ?? null)

const src = computed(() => {
  const c = cur.value
  if (!c || mode.value === 'fail') return ''
  return mode.value === 'thumb' ? thumbUrl(c.path, 1024) : rawUrl(c.path)
})

function clampIndex(i: number): number {
  return Math.max(0, Math.min(i, props.images.length - 1))
}

function go(delta: number): void {
  if (scale.value > 1.02) return
  const next = clampIndex(idx.value + delta)
  if (next !== idx.value) {
    idx.value = next
  }
}

function onError(): void {
  if (mode.value === 'thumb') mode.value = 'raw'
  else mode.value = 'fail'
}

function resetZoom(): void {
  scale.value = 1
  tx.value = 0
  ty.value = 0
}

function onKey(e: KeyboardEvent): void {
  if (e.key === 'Escape') emit('close')
  else if (e.key === 'ArrowLeft') go(-1)
  else if (e.key === 'ArrowRight') go(1)
}

onMounted(() => {
  window.addEventListener('keydown', onKey)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKey)
  document.body.classList.remove('no-scroll')
})

watch(idx, () => {
  mode.value = 'thumb'
  loaded.value = false
  resetZoom()
  // 预加载相邻图片
  for (const d of [-1, 1]) {
    const n = props.images[clampIndex(idx.value + d)]
    if (n) {
      const img = new Image()
      img.src = thumbUrl(n.path, 1024)
    }
  }
})

function onImgLoad(): void {
  loaded.value = true
}

/* ---- 手势：单指滑动切换 / 缩放后单指平移 / 双指捏合缩放 / 双击缩放 ---- */
interface Gesture {
  active: boolean
  startX: number
  startY: number
  lastX: number
  lastY: number
  startDist: number
  startScale: number
  startTx: number
  startTy: number
  moved: boolean
}

let g: Gesture | null = null
let lastTapTime = 0

function touchDist(t1: Touch, t2: Touch): number {
  const dx = t1.clientX - t2.clientX
  const dy = t1.clientY - t2.clientY
  return Math.hypot(dx, dy)
}

function onTouchStart(e: TouchEvent): void {
  if (e.touches.length === 1) {
    const t = e.touches[0]
    if (!t) return
    g = {
      active: true,
      startX: t.clientX,
      startY: t.clientY,
      lastX: t.clientX,
      lastY: t.clientY,
      startDist: 0,
      startScale: scale.value,
      startTx: tx.value,
      startTy: ty.value,
      moved: false,
    }
  } else if (e.touches.length >= 2) {
    const t1 = e.touches[0]
    const t2 = e.touches[1]
    if (!t1 || !t2) return
    g = {
      active: true,
      startX: 0,
      startY: 0,
      lastX: 0,
      lastY: 0,
      startDist: touchDist(t1, t2),
      startScale: scale.value,
      startTx: tx.value,
      startTy: ty.value,
      moved: true,
    }
  }
}

function onTouchMove(e: TouchEvent): void {
  if (!g) return
  if (e.touches.length >= 2) {
    const t1 = e.touches[0]
    const t2 = e.touches[1]
    if (!t1 || !t2) return
    const d = touchDist(t1, t2)
    if (g.startDist > 0) {
      scale.value = Math.max(1, Math.min(4, (g.startScale * d) / g.startDist))
      if (scale.value <= 1.02) {
        tx.value = 0
        ty.value = 0
      }
    }
  } else if (e.touches.length === 1) {
    const t = e.touches[0]
    if (!t) return
    const dx = t.clientX - g.lastX
    const dy = t.clientY - g.lastY
    g.lastX = t.clientX
    g.lastY = t.clientY
    if (Math.abs(t.clientX - g.startX) > 8 || Math.abs(t.clientY - g.startY) > 8) g.moved = true
    if (scale.value > 1.02) {
      tx.value += dx
      ty.value += dy
    }
  }
}

function onTouchEnd(e: TouchEvent): void {
  if (!g) return
  // 双指手势结束后若缩放很小则复位
  if (scale.value <= 1.02) resetZoom()
  // 单指未缩放时按滑动距离翻页
  if (scale.value === 1 && !e.touches.length) {
    const dx = g.lastX - g.startX
    const dy = g.lastY - g.startY
    if (!g.moved) {
      // 视为点按，处理双击
      const now = Date.now()
      if (now - lastTapTime < 300) {
        scale.value = scale.value > 1.5 ? 1 : 2
        tx.value = 0
        ty.value = 0
        lastTapTime = 0
      } else {
        lastTapTime = now
      }
    } else if (Math.abs(dx) > 48 && Math.abs(dy) < 60) {
      go(dx < 0 ? 1 : -1)
    }
  }
  g = null
}

function onDblClick(): void {
  scale.value = scale.value > 1.5 ? 1 : 2
  tx.value = 0
  ty.value = 0
}

const imgStyle = computed(() => ({
  transform: `translate(${tx.value}px, ${ty.value}px) scale(${scale.value})`,
  transition: g ? 'none' : 'transform 0.2s ease',
}))

function downloadCur(): void {
  const c = cur.value
  if (!c) return
  triggerDownload(rawUrl(c.path, true), c.name)
}
</script>

<template>
  <div
    class="imgview"
    data-testid="image-viewer"
    @touchstart="onTouchStart"
    @touchmove="onTouchMove"
    @touchend="onTouchEnd"
    @touchcancel="onTouchEnd"
    @dblclick="onDblClick"
  >
    <header class="imgview-top">
      <button class="icon-btn on-dark" aria-label="关闭" data-testid="viewer-close" @click="emit('close')"><Icon name="close" :size="22" /></button>
      <div v-if="props.images.length > 0" class="imgview-count" data-testid="viewer-count">{{ idx + 1 }} / {{ props.images.length }}</div>
      <button class="icon-btn on-dark" aria-label="下载" data-testid="viewer-download" @click="downloadCur"><Icon name="download" :size="22" /></button>
    </header>

    <div class="imgview-stage" @click.self="emit('close')">
      <img
        v-if="cur && mode !== 'fail'"
        :key="cur.path"
        class="imgview-img"
        :class="{ 'img-loading': !loaded }"
        :src="src"
        :style="imgStyle"
        draggable="false"
        alt=""
        @error="onError"
        @load="onImgLoad"
      />
      <div v-else class="imgview-fail">
        <p>此设备不支持预览该格式</p>
        <button class="btn btn-primary" @click="downloadCur">下载文件</button>
      </div>

      <button v-if="idx > 0 && scale === 1" class="imgview-nav prev" aria-label="上一张" @click="go(-1)">
        <Icon name="chevron-left" :size="24" />
      </button>
      <button v-if="idx < props.images.length - 1 && scale === 1" class="imgview-nav next" aria-label="下一张" @click="go(1)">
        <Icon name="chevron-right" :size="24" />
      </button>
    </div>
  </div>
</template>

<style scoped>
.imgview {
  position: fixed;
  inset: 0;
  background: #0b0d10;
  z-index: 95;
  display: flex;
  flex-direction: column;
}

.imgview-top {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 52px;
  padding: calc(env(safe-area-inset-top)) 8px 0;
  z-index: 2;
}

.imgview-count {
  flex: 1;
  text-align: center;
  color: #fff;
  font-size: 14px;
}

.imgview-stage {
  flex: 1;
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  touch-action: none;
}

.imgview-img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  user-select: none;
  -webkit-user-drag: none;
}

.img-loading {
  opacity: 0.35;
  transition: opacity 0.25s ease;
}

.imgview-fail {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  color: rgba(255, 255, 255, 0.85);
  font-size: 14px;
}

.imgview-nav {
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
}

.imgview-nav.prev {
  left: 10px;
}

.imgview-nav.next {
  right: 10px;
}
</style>
