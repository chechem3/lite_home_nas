<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import type { Entry } from '../types'
import { rawUrl, thumbUrl } from '../api/urls'
import { triggerDownload } from '../utils/download'
import { formatDate, formatSize } from '../utils/format'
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
/** 顶栏和底部的文件名是不是显示着（单击图片切换） */
const chromeOn = ref(true)
/** 手指（或鼠标）正按在图片上：变换不要过渡动画，要跟手 */
const touching = ref(false)
const imgEl = ref<HTMLImageElement | null>(null)
const stageEl = ref<HTMLElement | null>(null)

const MAX_SCALE = 4
const EDGE_SLACK = 40 // 放大后拖动，图片边缘最多越过屏幕这么多像素
const TAP_MS = 280 // 两次点按间隔在这以内算双击；单击要等这么久，看有没有第二下
const SWIPE_X = 56 // 没放大时左右滑超过这么多像素就翻页
const SWIPE_DOWN = 80 // 没放大时下滑超过这么多像素就关闭

const cur = computed(() => props.images[idx.value] ?? null)

/** 这一张的缩略图（点开看的大图）的地址。它是 fetch 下来以后生成的本地地址，不是接口的地址 */
const thumbSrc = ref('')
/** 接口说这张图看不了的原因（比如板子上没装 HEIC 的转换工具）；空串表示接口没说 */
const reason = ref('')
let thumbObjectUrl = ''
let loadSeq = 0 // 翻页以后，上一张的请求回来了也不能再改界面

const src = computed(() => {
  const c = cur.value
  if (!c || mode.value === 'fail') return ''
  return mode.value === 'thumb' ? thumbSrc.value : rawUrl(c.path)
})

/** 看不了时给人看的话：接口说了原因就说原因，没说就是笼统的那句 */
const failText = computed(() => reason.value || '此设备不支持预览该格式')

function revokeThumb(): void {
  if (thumbObjectUrl) URL.revokeObjectURL(thumbObjectUrl)
  thumbObjectUrl = ''
}

/**
 * 取一张图的缩略图。不直接把接口的地址交给 <img>，而是自己 fetch：<img> 拿不到出错时接口说的话，
 * 而 HEIC 这类图片看不了时接口会写明原因（503），要读出来给人看。
 */
async function loadThumb(path: string): Promise<void> {
  const seq = ++loadSeq
  try {
    const res = await fetch(thumbUrl(path, 1024), { credentials: 'same-origin' })
    if (!res.ok) {
      // 503 是后端特意的说明，别的出错码不给人看
      if (res.status === 503) {
        const data = (await res.json().catch(() => null)) as { message?: unknown } | null
        if (seq === loadSeq) reason.value = typeof data?.message === 'string' ? data.message : ''
      }
      if (seq === loadSeq && mode.value === 'thumb') mode.value = 'raw' // Safari 自己认 HEIC：原文件说不定能直接显示
      return
    }
    const blob = await res.blob()
    if (seq !== loadSeq) return // 人已经翻到别的图了
    revokeThumb()
    thumbObjectUrl = URL.createObjectURL(blob)
    thumbSrc.value = thumbObjectUrl
  } catch {
    if (seq === loadSeq && mode.value === 'thumb') mode.value = 'raw'
  }
}

function clampIndex(i: number): number {
  return Math.max(0, Math.min(i, props.images.length - 1))
}

/** 切到相邻的一张。放大时不翻页：这时左右滑动移动的是图片 */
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
  if (tapTimer !== null) clearTimeout(tapTimer)
  revokeThumb()
})

watch(
  () => cur.value?.path,
  (path) => {
    mode.value = 'thumb'
    loaded.value = false
    reason.value = ''
    resetZoom()
    if (path) void loadThumb(path)
    // 预加载相邻图片
    for (const d of [-1, 1]) {
      const n = props.images[clampIndex(idx.value + d)]
      if (n) {
        const img = new Image()
        img.src = thumbUrl(n.path, 1024)
      }
    }
  },
  { immediate: true }
)

function onImgLoad(): void {
  loaded.value = true
}

/* ---------- 缩放的几何 ---------- */

/**
 * 图片按 1 倍显示时的大小：保持原来的比例，放得下就按原尺寸显示，放不下才缩小到正好放进舞台
 * （和样式里的 max-width / max-height 一致；这里只用来算平移的范围）
 */
function fitSize(): { w: number; h: number } {
  const img = imgEl.value
  const stage = stageEl.value
  if (!img || !stage || !img.naturalWidth || !img.naturalHeight) return { w: 0, h: 0 }
  const r = Math.min(1, stage.clientWidth / img.naturalWidth, stage.clientHeight / img.naturalHeight)
  return { w: img.naturalWidth * r, h: img.naturalHeight * r }
}

/** 放大后图片能平移的范围：边缘最多越过舞台边缘 EDGE_SLACK 像素，不会被拖出屏幕 */
function clampPan(x: number, y: number, s: number): { x: number; y: number } {
  const stage = stageEl.value
  const { w, h } = fitSize()
  const mx = Math.max(0, (w * s - (stage?.clientWidth ?? 0)) / 2) + EDGE_SLACK
  const my = Math.max(0, (h * s - (stage?.clientHeight ?? 0)) / 2) + EDGE_SLACK
  return { x: Math.min(mx, Math.max(-mx, x)), y: Math.min(my, Math.max(-my, y)) }
}

/**
 * 把缩放改成 next，并保持手指下面的那一点不动（px、py 是手指在页面上的位置）。
 * 做法是补偿平移：那一点离图片中心的距离乘以缩放的变化。
 */
function zoomTo(next: number, px: number, py: number): void {
  const stage = stageEl.value
  if (!stage) return
  const s0 = scale.value
  const s1 = Math.max(1, Math.min(MAX_SCALE, next))
  const r = stage.getBoundingClientRect()
  const fx = px - (r.left + r.width / 2)
  const fy = py - (r.top + r.height / 2)
  const p = clampPan(tx.value + fx * (s0 - s1), ty.value + fy * (s0 - s1), s1)
  scale.value = s1
  tx.value = p.x
  ty.value = p.y
  if (s1 <= 1.02) resetZoom()
}

function onWheel(e: WheelEvent): void {
  // 电脑上滚轮缩放，以鼠标位置为中心
  zoomTo(scale.value * (e.deltaY < 0 ? 1.2 : 1 / 1.2), e.clientX, e.clientY)
}

/* ---------- 手势：统一用指针事件，手指、鼠标、触控笔走同一套代码 ---------- */

interface Pt {
  id: number
  x: number
  y: number
}
interface Drag {
  startX: number
  startY: number
  startTx: number
  startTy: number
  startScale: number
  moved: boolean
}
interface Pinch {
  startDist: number
  startMidX: number
  startMidY: number
  startScale: number
  startTx: number
  startTy: number
}

const pointers = new Map<number, Pt>()
let drag: Drag | null = null
let pinch: Pinch | null = null
let lastTap = 0
let lastTapX = 0
let lastTapY = 0
let tapTimer: number | null = null

function dist(a: Pt, b: Pt): number {
  return Math.hypot(a.x - b.x, a.y - b.y)
}

function onPointerDown(e: PointerEvent): void {
  if (e.pointerType === 'mouse' && e.button !== 0) return
  // 顶栏、翻页箭头这些按钮照常点，不算手势
  if (e.target instanceof Element && e.target.closest('button')) return
  pointers.set(e.pointerId, { id: e.pointerId, x: e.clientX, y: e.clientY })
  if (pointers.size === 1) {
    drag = {
      startX: e.clientX,
      startY: e.clientY,
      startTx: tx.value,
      startTy: ty.value,
      startScale: scale.value,
      moved: false,
    }
    pinch = null
  } else if (pointers.size === 2) {
    const [a, b] = [...pointers.values()] as [Pt, Pt]
    pinch = {
      startDist: dist(a, b),
      startMidX: (a.x + b.x) / 2,
      startMidY: (a.y + b.y) / 2,
      startScale: scale.value,
      startTx: tx.value,
      startTy: ty.value,
    }
    drag = null
  }
  touching.value = true
}

function onPointerMove(e: PointerEvent): void {
  const p = pointers.get(e.pointerId)
  if (!p) return
  p.x = e.clientX
  p.y = e.clientY

  if (pointers.size >= 2 && pinch) {
    // 双指捏合：按两指距离的比例缩放，以两指的中点为中心；中点挪了，图片跟着挪
    const [a, b] = [...pointers.values()] as [Pt, Pt]
    const d = dist(a, b)
    const midX = (a.x + b.x) / 2
    const midY = (a.y + b.y) / 2
    const s1 = Math.max(1, Math.min(MAX_SCALE, pinch.startScale * (d / pinch.startDist)))
    const r = stageEl.value?.getBoundingClientRect()
    const fx = pinch.startMidX - (r ? r.left + r.width / 2 : 0)
    const fy = pinch.startMidY - (r ? r.top + r.height / 2 : 0)
    const c = clampPan(
      pinch.startTx + fx * (pinch.startScale - s1) + (midX - pinch.startMidX),
      pinch.startTy + fy * (pinch.startScale - s1) + (midY - pinch.startMidY),
      s1
    )
    scale.value = s1
    tx.value = c.x
    ty.value = c.y
    return
  }
  if (!drag) return
  const dx = e.clientX - drag.startX
  const dy = e.clientY - drag.startY
  if (!drag.moved && Math.hypot(dx, dy) > 10) drag.moved = true
  if (!drag.moved) return
  if (drag.startScale > 1.02) {
    // 放大以后：单指拖动的是图片，有边界
    const c = clampPan(drag.startTx + dx, drag.startTy + dy, drag.startScale)
    tx.value = c.x
    ty.value = c.y
  } else {
    // 没放大：图片跟着手指走一点，表示“这一划是翻页或者关闭”
    if (Math.abs(dx) >= Math.abs(dy)) {
      tx.value = dx
      ty.value = 0
    } else {
      tx.value = 0
      ty.value = dy > 0 ? dy : dy / 4 // 往上划只是象征性地跟一点
    }
  }
}

function onPointerUp(e: PointerEvent): void {
  if (!pointers.delete(e.pointerId)) return
  if (pointers.size === 1) {
    // 双指抬起了一根：剩下那根接着拖，不要跳
    const rest = [...pointers.values()][0]
    if (rest) {
      drag = {
        startX: rest.x,
        startY: rest.y,
        startTx: tx.value,
        startTy: ty.value,
        startScale: scale.value,
        moved: true,
      }
    }
    pinch = null
    return
  }
  if (pointers.size > 0) return
  touching.value = false
  const d = drag
  drag = null
  pinch = null
  if (!d) return

  if (!d.moved) {
    onTap(e.clientX, e.clientY)
    return
  }
  if (d.startScale > 1.02) {
    // 放大状态下的拖动：拖的过程中就限制在边界里了；窗口大小可能变过，松手时再对一次
    const c = clampPan(tx.value, ty.value, scale.value)
    tx.value = c.x
    ty.value = c.y
    return
  }
  const dx = e.clientX - d.startX
  const dy = e.clientY - d.startY
  if (Math.abs(dx) > SWIPE_X && Math.abs(dx) > Math.abs(dy)) {
    resetZoom()
    go(dx < 0 ? 1 : -1)
  } else if (dy > SWIPE_DOWN && dy > Math.abs(dx)) {
    emit('close')
  } else {
    resetZoom()
  }
}

/** 点按：单击切换顶栏和文件名；短时间内连点两下是双击，放大或还原。 */
function onTap(x: number, y: number): void {
  const now = Date.now()
  const isDouble = now - lastTap < TAP_MS && Math.abs(x - lastTapX) < 40 && Math.abs(y - lastTapY) < 40
  if (tapTimer !== null) {
    clearTimeout(tapTimer)
    tapTimer = null
  }
  if (isDouble) {
    lastTap = 0
    zoomTo(scale.value > 1.02 ? 1 : 2, x, y)
    return
  }
  lastTap = now
  lastTapX = x
  lastTapY = y
  tapTimer = window.setTimeout(() => {
    tapTimer = null
    chromeOn.value = !chromeOn.value
  }, TAP_MS)
}

const imgStyle = computed(() => ({
  transform: `translate(${tx.value}px, ${ty.value}px) scale(${scale.value})`,
  transition: touching.value ? 'none' : 'transform 0.2s ease',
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
    :class="{ 'chrome-hidden': !chromeOn }"
    data-testid="image-viewer"
    @pointerdown="onPointerDown"
    @pointermove="onPointerMove"
    @pointerup="onPointerUp"
    @pointercancel="onPointerUp"
    @contextmenu.prevent
  >
    <header class="imgview-top">
      <button class="icon-btn on-dark" aria-label="关闭" data-testid="viewer-close" @click="emit('close')"><Icon name="close" :size="22" /></button>
      <div v-if="props.images.length > 0" class="imgview-count" data-testid="viewer-count">{{ idx + 1 }} / {{ props.images.length }}</div>
      <button class="icon-btn on-dark" aria-label="下载" data-testid="viewer-download" @click="downloadCur"><Icon name="download" :size="22" /></button>
    </header>

    <div ref="stageEl" class="imgview-stage" @wheel.prevent="onWheel">
      <img
        v-if="cur && mode !== 'fail' && src"
        ref="imgEl"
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
      <div v-else-if="mode === 'fail'" class="imgview-fail" data-testid="viewer-fail">
        <p>{{ failText }}</p>
        <button class="btn btn-primary" data-testid="viewer-fail-download" @click="downloadCur">下载文件</button>
      </div>

      <button v-if="idx > 0 && scale === 1" class="imgview-nav prev" aria-label="上一张" @click="go(-1)">
        <Icon name="chevron-left" :size="24" />
      </button>
      <button v-if="idx < props.images.length - 1 && scale === 1" class="imgview-nav next" aria-label="下一张" @click="go(1)">
        <Icon name="chevron-right" :size="24" />
      </button>
    </div>

    <footer v-if="cur" class="imgview-caption" data-testid="viewer-caption">
      <div class="imgview-name">{{ cur.name }}</div>
      <div class="imgview-meta">{{ formatSize(cur.size) }} · {{ formatDate(cur.mtime) }}</div>
    </footer>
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
  touch-action: none; /* 缩放、翻页自己处理，不让浏览器再接管成页面缩放 */
  user-select: none;
  -webkit-user-select: none;
}

.imgview-top {
  display: flex;
  align-items: center;
  gap: 4px;
  height: 52px;
  padding: calc(env(safe-area-inset-top)) 8px 0;
  z-index: 2;
  transition: opacity 0.2s ease;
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
}

/* 顶栏和底部的文件名贴在图片上下，各有一层渐变衬底 */
.imgview-caption {
  padding: 28px 20px calc(18px + env(safe-area-inset-bottom));
  background: linear-gradient(to top, rgba(0, 0, 0, 0.55), rgba(0, 0, 0, 0));
  color: #fff;
  text-align: center;
  transition: opacity 0.2s ease;
}

.imgview-name {
  font-size: 14px;
  word-break: break-all;
}

.imgview-meta {
  margin-top: 4px;
  font-size: 12px;
  color: rgba(255, 255, 255, 0.65);
}

/* 单击以后藏起顶栏和文件名，只剩图片 */
.chrome-hidden .imgview-top,
.chrome-hidden .imgview-caption {
  opacity: 0;
  pointer-events: none;
}

.imgview-img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
  user-select: none;
  -webkit-user-drag: none;
  will-change: transform;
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
