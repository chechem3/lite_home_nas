<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Entry } from '../types'
import { rawUrl } from '../api/urls'
import { fsVideoInfo } from '../api/fs'
import { classify } from '../utils/filetype'
import { codecFailure, formatClock, formatSize } from '../utils/format'
import { parentOf } from '../utils/path'
import { triggerDownload } from '../utils/download'
import { useOverlay } from '../utils/overlayHistory'
import { SPEEDS, clearPosition, getPosition, getSpeed, savePosition, setSpeed } from '../utils/videoSession'
import { findSubtitle, loadSubtitle } from '../utils/subtitles'
import { useVideoGestures } from './useVideoGestures'
import Icon from './Icon.vue'

/**
 * 视频播放器：自带控制条和手势，代替浏览器原生的那条。
 *   - 快进 / 快退：按钮、双击画面两侧、在画面上左右滑动、拖进度条，一次 10 秒；
 *   - 倍速：六档菜单，记住上次选的；长按画面临时加倍；
 *   - 续播：记住每个视频看到哪里（只记在这台设备的浏览器里）；
 *   - 同文件夹里切换：上一个 / 下一个、选集；
 *   - 全屏（横的视频试着转成横向）、画中画、同名字幕、通知栏和耳机线控、电脑键盘。
 * 为什么做、怎么定的见 doc/plans/records/20261221_lubancat1n_webapp_video_player.md。
 */
const props = defineProps<{
  entry: Entry
  siblings: Entry[]
}>()

const emit = defineEmits<{
  /** 换成了同文件夹里的另一个视频。由外面把 entry 换掉，播放器本身不重建（全屏状态得以保持） */
  (e: 'switch', entry: Entry): void
  (e: 'close'): void
}>()

const SEEK_STEP = 10 // 按钮、双击一次跳多少秒
const KEY_STEP = 5 // 电脑键盘的方向键一次跳多少秒
const HIDE_MS = 3000 // 播放时控制条多久没碰就自动隐藏
const RESUME_MIN = 5 // 开头不足这么多秒的不用续播
const END_SLACK = 5 // 离结尾不到这么多秒的不记（下次从头放）
const SAVE_EVERY = 3 // 播放中每隔多少秒记一次进度
const MAX_RATE = 4 // 长按临时倍速的上限

const rootEl = ref<HTMLElement | null>(null)
const stageEl = ref<HTMLElement | null>(null)
const videoEl = ref<HTMLVideoElement | null>(null)
const seekEl = ref<HTMLElement | null>(null)

const src = computed(() => rawUrl(props.entry.path))
const isPlaying = ref(false)
const loading = ref(true)
const ended = ref(false)
/** 放不了时的提示；空串表示没问题 */
const failed = ref('')
/** 浏览器不让自动播放（比如 iPhone）：画面中间显示一个大的播放按钮 */
const needTap = ref(false)
const current = ref(0)
const duration = ref(0)
const buffered = ref(0)
const speed = ref(getSpeed())
/** 控制条（顶栏和底部）是不是显示着 */
const chrome = ref(true)
const speedMenu = ref(false)
const episodes = ref(false)
/** 正在拖进度条 */
const scrubbing = ref(false)
const scrubTarget = ref(0)
/** 滑动、长按时画面中央的提示（两行） */
const hud = ref<[string, string] | null>(null)
/** 双击、按钮快进时点按处冒出来的小提示 */
const burst = ref<{ text: string; x: number } | null>(null)
const isFullscreen = ref(false)
const isPip = ref(false)
const subtitle = ref<Entry | null>(null)
const subUrl = ref('')
const subOn = ref(true)
/** 续播提示：从第几秒继续的 */
const resumePos = ref<number | null>(null)

const selfFullscreen = typeof document !== 'undefined' && typeof document.documentElement.requestFullscreen === 'function'
const pipSupported =
  typeof document !== 'undefined' &&
  typeof document.pictureInPictureEnabled === 'boolean' &&
  typeof HTMLVideoElement.prototype.requestPictureInPicture === 'function'

/* ---------- 同文件夹里的其它视频 ---------- */

const videos = computed<Entry[]>(() => {
  const list = props.siblings.filter((e) => e.type === 'file' && classify(e.name) === 'video')
  return list.some((e) => e.path === props.entry.path) ? list : [props.entry, ...list]
})
const index = computed(() => videos.value.findIndex((e) => e.path === props.entry.path))
const hasPrev = computed(() => index.value > 0)
const hasNext = computed(() => index.value >= 0 && index.value < videos.value.length - 1)

function switchTo(next: Entry | undefined): void {
  if (!next || next.path === props.entry.path) return
  saveNow()
  speedMenu.value = false
  episodes.value = false
  emit('switch', next)
}

const goPrev = (): void => switchTo(videos.value[index.value - 1])
const goNext = (): void => switchTo(videos.value[index.value + 1])

/* ---------- 播放、进度 ---------- */

function toggle(): void {
  const v = videoEl.value
  if (!v || failed.value) return
  if (v.paused) void v.play().catch(() => (needTap.value = true))
  else v.pause()
}

function seekTo(t: number): void {
  const v = videoEl.value
  if (!v) return
  const max = isFinite(v.duration) ? v.duration : Number.MAX_SAFE_INTEGER
  v.currentTime = Math.min(Math.max(0, t), max)
  current.value = v.currentTime
  if (ended.value && !isPlaying.value) {
    ended.value = false
    void v.play().catch(() => (needTap.value = true))
  }
}

/** 快进 / 快退。xRatio 是点的位置在画面宽度的哪里（0~1），小提示在那里冒出来 */
function skip(sec: number, xRatio?: number): void {
  seekTo((videoEl.value?.currentTime ?? current.value) + sec)
  const n = Math.abs(sec)
  showBurst(sec > 0 ? `前进 ${n} 秒` : `后退 ${n} 秒`, xRatio)
  poke()
  navigator.vibrate?.(8)
}

function restart(): void {
  resumePos.value = null
  ended.value = false
  seekTo(0)
  toggle()
}

let burstTimer: number | null = null
function showBurst(text: string, xRatio = 0.5): void {
  burst.value = { text, x: Math.min(0.9, Math.max(0.1, xRatio)) * 100 }
  if (burstTimer !== null) clearTimeout(burstTimer)
  burstTimer = window.setTimeout(() => {
    burst.value = null
    burstTimer = null
  }, 700)
}

/** 现在的进度占时长的比例；拖着进度条时显示拖到的位置 */
const shownRatio = computed(() => {
  if (duration.value <= 0) return 0
  return Math.min(1, Math.max(0, (scrubbing.value ? scrubTarget.value : current.value) / duration.value))
})
const shownBuffer = computed(() => (duration.value > 0 ? Math.min(1, buffered.value / duration.value) : 0))
const shownTime = computed(() => (scrubbing.value ? scrubTarget.value : current.value))

function ratioFromEvent(e: PointerEvent): number {
  const r = seekEl.value?.getBoundingClientRect()
  if (!r || r.width <= 0) return 0
  return Math.min(1, Math.max(0, (e.clientX - r.left) / r.width))
}
function onSeekDown(e: PointerEvent): void {
  if (duration.value <= 0 || failed.value) return
  scrubbing.value = true
  scrubTarget.value = ratioFromEvent(e) * duration.value
  try {
    seekEl.value?.setPointerCapture(e.pointerId)
  } catch {
    /* 忽略 */
  }
}
function onSeekMove(e: PointerEvent): void {
  if (scrubbing.value) scrubTarget.value = ratioFromEvent(e) * duration.value
}
function onSeekUp(): void {
  if (!scrubbing.value) return
  scrubbing.value = false
  seekTo(scrubTarget.value)
  poke()
}

/* ---------- 记住看到哪里 ---------- */

let lastSaved = -1
function saveNow(): void {
  const v = videoEl.value
  if (!v || !isFinite(v.duration) || v.duration <= 0) return
  const t = v.currentTime
  if (t < RESUME_MIN || t > v.duration - END_SLACK) clearPosition(props.entry.path)
  else savePosition(props.entry.path, t)
  lastSaved = t
}

/* ---------- 控制条的显示和自动隐藏 ---------- */

let hideTimer: number | null = null
function clearHide(): void {
  if (hideTimer !== null) {
    clearTimeout(hideTimer)
    hideTimer = null
  }
}
/** 显示控制条；正在播放的话，过一会儿自动藏起来 */
function poke(): void {
  chrome.value = true
  clearHide()
  if (isPlaying.value && !speedMenu.value && !episodes.value) {
    hideTimer = window.setTimeout(() => {
      hideTimer = null
      chrome.value = false
    }, HIDE_MS)
  }
}
function toggleChrome(): void {
  if (chrome.value) {
    clearHide()
    chrome.value = false
  } else {
    poke()
  }
}
watch([speedMenu, episodes], ([a, b]) => {
  if (a || b) clearHide()
  else poke()
})

/* ---------- 画面上的手势 ---------- */

let baseRate = 1
let longPressing = false

useVideoGestures(stageEl, {
  onTap: toggleChrome,
  onDoubleTap: (r) => {
    if (r > 2 / 3) skip(SEEK_STEP, r)
    else if (r < 1 / 3) skip(-SEEK_STEP, r)
    else {
      toggle()
      poke()
    }
  },
  onLongPressStart: () => {
    const v = videoEl.value
    if (!v || v.paused || failed.value) return // 暂停着的时候长按什么都不做
    baseRate = v.playbackRate
    longPressing = true
    v.playbackRate = Math.min(MAX_RATE, baseRate * 2)
    hud.value = ['倍速播放中', `${v.playbackRate.toFixed(1)}×`]
    navigator.vibrate?.(15)
  },
  onLongPressEnd: () => {
    const v = videoEl.value
    if (!v || !longPressing) return
    longPressing = false
    v.playbackRate = baseRate
    hud.value = null
  },
  onSeekMove: (delta) => {
    const target = Math.min(duration.value || 0, Math.max(0, current.value + delta))
    hud.value = [`${formatClock(target)} / ${formatClock(duration.value)}`, `${delta >= 0 ? '前进' : '后退'} ${Math.round(Math.abs(delta))} 秒`]
    poke()
  },
  onSeekEnd: (delta) => {
    hud.value = null
    if (Math.abs(delta) >= 1) seekTo(current.value + delta)
    else poke()
  },
})

/** 电脑上动一下鼠标就显示控制条（手指不算：点一下以后的“模拟鼠标”会把刚藏起来的控制条又翻出来） */
function onRootPointerMove(e: PointerEvent): void {
  if (e.pointerType === 'mouse' && !longPressing) poke()
}

/* ---------- 倍速 ---------- */

const speedLabel = computed(() => (speed.value === 1 ? '倍速' : `${speed.value}×`))

function pickSpeed(s: number): void {
  speed.value = s
  setSpeed(s)
  if (!longPressing && videoEl.value) {
    videoEl.value.defaultPlaybackRate = s
    videoEl.value.playbackRate = s
  }
  speedMenu.value = false
}

// 倍速菜单和选集列表画在播放器里面（全屏时才看得见），但照常登记为浮层：开着时按系统返回只关掉它
useOverlay(speedMenu, () => {
  speedMenu.value = false
})
useOverlay(episodes, () => {
  episodes.value = false
})

/* ---------- 视频元素的事件 ---------- */

/** 视频头部没写时长时：时长算出来以后要做的事 */
let pendingStart: (() => void) | null = null

function open(): void {
  isPlaying.value = false
  loading.value = true
  ended.value = false
  failed.value = ''
  needTap.value = false
  current.value = 0
  duration.value = 0
  buffered.value = 0
  hud.value = null
  burst.value = null
  resumePos.value = null
  pendingStart = null
  lastSaved = -1
  speedMenu.value = false
  episodes.value = false
  poke()
  setMediaMetadata()
}

watch(() => props.entry.path, () => {
  open()
  void loadSubs()
})

function onLoadedMetadata(): void {
  const v = videoEl.value
  if (!v) return
  if (!isFinite(v.duration) || v.duration <= 0) {
    // 有的视频头部没写时长（微信、部分安卓手机录的）：先跳到一个很大的时间点，浏览器就会把时长算出来
    pendingStart = applyStart
    v.currentTime = 1e101
    return
  }
  applyStart()
}

function onDurationChange(): void {
  const v = videoEl.value
  const go = pendingStart
  if (!go || !v || !isFinite(v.duration) || v.duration <= 0) return
  pendingStart = null
  go()
}

function applyStart(): void {
  const v = videoEl.value
  if (!v) return
  duration.value = v.duration
  v.defaultPlaybackRate = speed.value
  v.playbackRate = speed.value
  const saved = getPosition(props.entry.path)
  const start = saved !== null && saved >= RESUME_MIN && saved < v.duration - END_SLACK ? saved : 0
  // 一定要设一次：刚用过“先跳到一个很大的时间点”算时长的视频，这会儿正停在结尾
  v.currentTime = start
  current.value = start
  if (start > 0) {
    resumePos.value = start
    window.setTimeout(() => (resumePos.value = null), 4000)
  }
  void v
    .play()
    .then(() => poke())
    .catch(() => {
      // 浏览器不让自动播放：让人自己点
      needTap.value = true
      loading.value = false
      poke()
    })
}

function onVideoError(): void {
  const err = videoEl.value?.error
  if (!err) return
  if (err.code === MediaError.MEDIA_ERR_ABORTED) return // 换视频时上一个没加载完被自己打断，不是故障
  if (err.code === MediaError.MEDIA_ERR_NETWORK) {
    failed.value = '网络出错，这个视频没加载下来。'
  } else {
    failed.value = '这个视频的格式或编码，这台设备的浏览器放不了。'
    explainFailure()
  }
  isPlaying.value = false
  loading.value = false
  hud.value = null
  chrome.value = true
  clearHide()
}

/**
 * 放不了多半是编码的事（iPhone 拍的视频是 H.265，很多安卓手机和电脑放不了）。
 * 问一下后端这个视频是什么编码（它只读文件头，很快），认出来的话把话说清楚、告诉人哪些设备能放。
 * 回答回来以前换了视频、或者这个视频又放起来了，就不动提示了。
 */
let failureSeq = 0
async function explainFailure(): Promise<void> {
  const path = props.entry.path
  const seq = ++failureSeq
  try {
    const info = await fsVideoInfo(path)
    const text = codecFailure(info.name)
    if (seq !== failureSeq || path !== props.entry.path || !failed.value || !text) return
    failed.value = text
  } catch {
    /* 问不到就保持原来的提示 */
  }
}

function readBuffered(): void {
  const v = videoEl.value
  if (!v || v.buffered.length === 0) {
    buffered.value = 0
    return
  }
  buffered.value = v.buffered.end(v.buffered.length - 1)
}

function onPlay(): void {
  isPlaying.value = true
  ended.value = false
  needTap.value = false
  poke()
}
function onPause(): void {
  isPlaying.value = false
  saveNow()
  chrome.value = true
  clearHide()
}
function onEnded(): void {
  isPlaying.value = false
  ended.value = true
  clearPosition(props.entry.path)
  hud.value = null
  chrome.value = true
  clearHide()
}
function onTimeUpdate(): void {
  const v = videoEl.value
  if (!v) return
  current.value = v.currentTime
  if (!scrubbing.value && Math.abs(v.currentTime - lastSaved) >= SAVE_EVERY) {
    saveNow()
    syncPositionState()
  }
}
// 换视频时浏览器会把播放速度重置成默认值（会触发 ratechange）。倍速以 speed 为准，不跟着元素走；
// 所以换视频前把“默认速度”也设成用户选的那个，重置了也是同一个值
function onRateChange(): void {
  syncPositionState()
}

/* ---------- 全屏、画中画 ---------- */

async function toggleFullscreen(): Promise<void> {
  if (selfFullscreen) {
    try {
      if (document.fullscreenElement) {
        await document.exitFullscreen()
      } else {
        await rootEl.value?.requestFullscreen()
        await lockLandscape()
      }
    } catch {
      /* 浏览器拒绝了或者用户取消：不影响播放 */
    }
  } else if (typeof (videoEl.value as { webkitEnterFullscreen?: () => void } | null)?.webkitEnterFullscreen === 'function') {
    // iPhone 上网页不能把自己全屏：用系统播放器的全屏（它自带倍速和进度条）
    ;(videoEl.value as unknown as { webkitEnterFullscreen: () => void }).webkitEnterFullscreen()
  }
  poke()
}

/** 视频是横的、手机竖着：试着把屏幕转成横向。浏览器不让就算了，方向跟着系统自动转 */
async function lockLandscape(): Promise<void> {
  const v = videoEl.value
  if (!v || !v.videoWidth || v.videoWidth <= v.videoHeight || window.innerWidth > window.innerHeight) return
  try {
    await screen.orientation.lock('landscape')
  } catch {
    /* 忽略 */
  }
}

function onFullscreenChange(): void {
  isFullscreen.value = document.fullscreenElement === rootEl.value
  if (!isFullscreen.value && screen.orientation && typeof screen.orientation.unlock === 'function') {
    try {
      screen.orientation.unlock()
    } catch {
      /* 忽略 */
    }
  }
  poke()
}

async function togglePip(): Promise<void> {
  const v = videoEl.value
  if (!v) return
  try {
    if (document.pictureInPictureElement) await document.exitPictureInPicture()
    else await v.requestPictureInPicture()
  } catch {
    /* 忽略 */
  }
}

/* ---------- 字幕 ---------- */

async function loadSubs(): Promise<void> {
  if (subUrl.value) URL.revokeObjectURL(subUrl.value)
  subUrl.value = ''
  subtitle.value = null
  const found = findSubtitle(props.entry.name, props.siblings)
  if (!found) return
  subtitle.value = found
  try {
    const vtt = await loadSubtitle(found.path)
    if (subtitle.value?.path !== found.path) return // 这期间换了视频
    subUrl.value = URL.createObjectURL(new Blob([vtt], { type: 'text/vtt' }))
    await nextTick()
    applySubMode()
  } catch {
    subtitle.value = null
  }
}

function applySubMode(): void {
  const track = videoEl.value?.textTracks[0]
  if (track) track.mode = subOn.value ? 'showing' : 'hidden'
}

function toggleSubs(): void {
  subOn.value = !subOn.value
  applySubMode()
  poke()
}

/* ---------- 通知栏和耳机线控 ---------- */

const MEDIA_ACTIONS = ['play', 'pause', 'seekbackward', 'seekforward', 'previoustrack', 'nexttrack', 'seekto'] as const

function setMediaMetadata(): void {
  if (!('mediaSession' in navigator) || typeof MediaMetadata === 'undefined') return
  navigator.mediaSession.metadata = new MediaMetadata({
    title: props.entry.name,
    artist: parentOf(props.entry.path) === '' ? '家庭网盘' : parentOf(props.entry.path).split('/').pop(),
    album: '家庭网盘',
  })
}

function setupMediaSession(): void {
  if (!('mediaSession' in navigator)) return
  const ms = navigator.mediaSession
  ms.setActionHandler('play', () => void videoEl.value?.play())
  ms.setActionHandler('pause', () => videoEl.value?.pause())
  ms.setActionHandler('seekbackward', () => skip(-SEEK_STEP))
  ms.setActionHandler('seekforward', () => skip(SEEK_STEP))
  ms.setActionHandler('previoustrack', goPrev)
  ms.setActionHandler('nexttrack', goNext)
  ms.setActionHandler('seekto', (d) => {
    if (d.seekTime !== undefined) seekTo(d.seekTime)
  })
  syncPositionState()
}

/** 把进度告诉系统：通知栏上的那条进度才对得上 */
function syncPositionState(): void {
  const v = videoEl.value
  if (!('mediaSession' in navigator) || !v || !('setPositionState' in navigator.mediaSession)) return
  if (!isFinite(v.duration) || v.duration <= 0) return
  try {
    navigator.mediaSession.setPositionState({
      duration: v.duration,
      playbackRate: v.playbackRate,
      position: Math.min(v.currentTime, v.duration),
    })
  } catch {
    /* 参数不合适时它会抛错，忽略 */
  }
}

function teardownMediaSession(): void {
  if (!('mediaSession' in navigator)) return
  navigator.mediaSession.metadata = null
  for (const a of MEDIA_ACTIONS) {
    try {
      navigator.mediaSession.setActionHandler(a, null)
    } catch {
      /* 忽略 */
    }
  }
}

/* ---------- 电脑键盘 ---------- */

function setVolume(delta: number): void {
  const v = videoEl.value
  if (!v) return
  v.volume = Math.min(1, Math.max(0, v.volume + delta))
  v.muted = false
}

function onKey(e: KeyboardEvent): void {
  const t = e.target as HTMLElement | null
  if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA')) return
  switch (e.key) {
    case ' ':
    case 'k':
    case 'K':
      e.preventDefault()
      toggle()
      poke()
      break
    case 'ArrowLeft':
      e.preventDefault()
      skip(-KEY_STEP)
      break
    case 'ArrowRight':
      e.preventDefault()
      skip(KEY_STEP)
      break
    case 'j':
    case 'J':
      skip(-SEEK_STEP)
      break
    case 'l':
    case 'L':
      skip(SEEK_STEP)
      break
    case 'ArrowUp':
      e.preventDefault()
      setVolume(0.1)
      break
    case 'ArrowDown':
      e.preventDefault()
      setVolume(-0.1)
      break
    case 'm':
    case 'M':
      if (videoEl.value) videoEl.value.muted = !videoEl.value.muted
      break
    case 'f':
    case 'F':
      void toggleFullscreen()
      break
    case 'Escape':
      // 全屏时只退出全屏（真按 Esc 多半是浏览器自己退的，预览留着），下一步再管菜单和预览
      if (document.fullscreenElement) {
        void document.exitFullscreen().catch(() => undefined)
        break
      }
      if (speedMenu.value) speedMenu.value = false
      else if (episodes.value) episodes.value = false
      else emit('close')
      break
  }
}

/* ---------- 下载、生命周期 ---------- */

function download(): void {
  triggerDownload(rawUrl(props.entry.path, true), props.entry.name)
}

const saveOnHide = (): void => saveNow()

onMounted(() => {
  open()
  void loadSubs()
  setupMediaSession()
  window.addEventListener('keydown', onKey)
  window.addEventListener('pagehide', saveOnHide)
  document.addEventListener('visibilitychange', saveOnHide)
  document.addEventListener('fullscreenchange', onFullscreenChange)
  videoEl.value?.addEventListener('webkitendfullscreen', poke)
})

// 用 onBeforeUnmount 而不是 onUnmounted：那时视频元素的引用还在，能读到放到哪里了
onBeforeUnmount(() => {
  if (videoEl.value) {
    saveNow()
    videoEl.value.pause() // 元素从页面上拿掉以后不会自己停：不暂停的话，关掉预览声音还接着响
  }
  teardownMediaSession()
  window.removeEventListener('keydown', onKey)
  window.removeEventListener('pagehide', saveOnHide)
  document.removeEventListener('visibilitychange', saveOnHide)
  document.removeEventListener('fullscreenchange', onFullscreenChange)
  videoEl.value?.removeEventListener('webkitendfullscreen', poke)
  clearHide()
  if (burstTimer !== null) clearTimeout(burstTimer)
  if (subUrl.value) URL.revokeObjectURL(subUrl.value)
  // 还在全屏里关掉预览：全屏的元素没了，浏览器会自己退出去
})
</script>

<template>
  <div ref="rootEl" class="vp" :class="{ 'chrome-hidden': !chrome }" data-testid="video-player" @pointermove="onRootPointerMove" @contextmenu.prevent>
    <!-- 画面：手势都在这一层上 -->
    <div ref="stageEl" class="vp-stage" data-testid="vp-stage">
      <video
        ref="videoEl"
        class="vp-video"
        :src="src"
        playsinline
        webkit-playsinline
        preload="metadata"
        data-testid="vp-video"
        @loadedmetadata="onLoadedMetadata"
        @durationchange="onDurationChange"
        @error="onVideoError"
        @play="onPlay"
        @playing="loading = false"
        @pause="onPause"
        @ended="onEnded"
        @timeupdate="onTimeUpdate"
        @progress="readBuffered"
        @waiting="loading = true"
        @ratechange="onRateChange"
        @enterpictureinpicture="isPip = true"
        @leavepictureinpicture="isPip = false"
      >
        <track v-if="subUrl" :src="subUrl" kind="subtitles" label="字幕" />
      </video>

      <!-- 放不了 -->
      <div v-if="failed" class="vp-center" data-testid="vp-failed">
        <Icon name="info" :size="40" />
        <p class="vp-center-text">{{ failed }}</p>
        <span class="vp-center-meta">{{ formatSize(entry.size) }}</span>
        <button class="vp-pill" data-testid="vp-failed-download" @click="download"><Icon name="download" :size="18" />下载</button>
      </div>

      <!-- 播完了 -->
      <div v-else-if="ended" class="vp-center vp-row" data-testid="vp-ended">
        <button class="vp-pill" data-testid="vp-replay" @click="restart"><Icon name="replay" :size="20" />重播</button>
        <button v-if="hasNext" class="vp-pill vp-pill-primary" data-testid="vp-ended-next" @click="goNext">
          <Icon name="skip-next" :size="20" />下一个
        </button>
      </div>

      <!-- 浏览器不让自动播放 -->
      <button v-else-if="needTap && !isPlaying" class="vp-bigplay" aria-label="播放" data-testid="vp-play-big" @click.stop="toggle">
        <Icon name="play" :size="44" />
      </button>

      <!-- 缓冲中 -->
      <div v-else-if="loading && !isPlaying" class="vp-spinner" />

      <!-- 滑动、长按时的提示 -->
      <div v-if="hud" class="vp-hud" data-testid="vp-hud">
        <b>{{ hud[0] }}</b>
        <span>{{ hud[1] }}</span>
      </div>
      <div v-if="burst" class="vp-burst" :style="{ left: burst.x + '%' }" data-testid="vp-burst">{{ burst.text }}</div>
    </div>

    <!-- 续播提示 -->
    <div v-if="resumePos !== null" class="vp-resume" data-testid="vp-resume">
      已从 {{ formatClock(resumePos) }} 继续
      <button class="vp-link" data-testid="vp-restart" @click="restart">从头开始</button>
    </div>

    <!-- 顶栏 -->
    <header class="vp-top">
      <button class="vp-iconbtn" aria-label="关闭" data-testid="preview-close" @click="emit('close')"><Icon name="close" :size="22" /></button>
      <div class="vp-title" data-testid="preview-title">{{ entry.name }}</div>
      <button class="vp-iconbtn" aria-label="下载" data-testid="preview-download" @click="download"><Icon name="download" :size="22" /></button>
    </header>

    <!-- 控制条 -->
    <div class="vp-controls" data-testid="vp-controls">
      <div
        ref="seekEl"
        class="vp-seek"
        data-testid="vp-seek"
        @pointerdown="onSeekDown"
        @pointermove="onSeekMove"
        @pointerup="onSeekUp"
        @pointercancel="onSeekUp"
      >
        <div class="vp-seek-buffer" :style="{ width: shownBuffer * 100 + '%' }" />
        <div class="vp-seek-fill" :style="{ width: shownRatio * 100 + '%' }" />
        <div class="vp-seek-knob" :style="{ left: shownRatio * 100 + '%' }" />
      </div>
      <div class="vp-times">
        <span data-testid="vp-time">{{ formatClock(shownTime) }}</span>
        <span>{{ formatClock(duration) }}</span>
      </div>
      <div class="vp-row">
        <button class="vp-iconbtn" :disabled="!hasPrev" aria-label="上一个" data-testid="vp-prev" @click="goPrev"><Icon name="skip-prev" :size="24" /></button>
        <button class="vp-iconbtn" aria-label="后退 10 秒" data-testid="vp-back" @click="skip(-SEEK_STEP)"><Icon name="rewind" :size="26" /></button>
        <button class="vp-playbtn" :aria-label="isPlaying ? '暂停' : '播放'" data-testid="vp-play" @click="toggle">
          <Icon :name="isPlaying ? 'pause' : 'play'" :size="30" />
        </button>
        <button class="vp-iconbtn" aria-label="前进 10 秒" data-testid="vp-fwd" @click="skip(SEEK_STEP)"><Icon name="forward" :size="26" /></button>
        <button class="vp-iconbtn" :disabled="!hasNext" aria-label="下一个" data-testid="vp-next" @click="goNext"><Icon name="skip-next" :size="24" /></button>
      </div>
      <div class="vp-tools">
        <button class="vp-tool" :class="{ on: speed !== 1 }" data-testid="vp-speed" @click="speedMenu ? (speedMenu = false) : (speedMenu = true)">
          {{ speedLabel }}
        </button>
        <button v-if="subtitle" class="vp-tool" :class="{ on: subOn }" aria-label="字幕" data-testid="vp-subtitles" @click="toggleSubs">
          <Icon name="subtitles" :size="22" />
        </button>
        <button v-if="videos.length > 1" class="vp-tool" data-testid="vp-episodes" @click="episodes ? (episodes = false) : (episodes = true)">
          <Icon name="playlist" :size="22" /><span>选集</span>
        </button>
        <button v-if="pipSupported" class="vp-tool" :class="{ on: isPip }" aria-label="画中画" data-testid="vp-pip" @click="togglePip">
          <Icon name="pip" :size="22" />
        </button>
        <button class="vp-tool" :aria-label="isFullscreen ? '退出全屏' : '全屏'" data-testid="vp-fullscreen" @click="toggleFullscreen">
          <Icon :name="isFullscreen ? 'fullscreen-exit' : 'fullscreen'" :size="24" />
        </button>
      </div>
    </div>

    <!-- 倍速菜单（画在播放器里面：全屏时才看得见） -->
    <Transition name="fade">
      <div v-if="speedMenu" class="vp-sheet" data-testid="vp-speed-menu">
        <button
          v-for="s in SPEEDS"
          :key="s"
          class="vp-chip"
          :class="{ on: s === speed }"
          :data-testid="'vp-speed-' + s"
          @click="pickSpeed(s)"
        >
          {{ s }}×
        </button>
      </div>
    </Transition>

    <!-- 选集 -->
    <Transition name="fade">
      <div v-if="episodes" class="vp-sheet vp-eps" data-testid="vp-episode-list">
        <button
          v-for="(v, i) in videos"
          :key="v.path"
          class="vp-ep"
          :class="{ on: i === index }"
          :data-testid="i === index ? 'vp-episode-current' : 'vp-episode'"
          @click="switchTo(v)"
        >
          <Icon :name="i === index ? 'play' : 'file'" :size="16" />
          <span>{{ v.name }}</span>
        </button>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.vp {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  background: #000;
  color: #fff;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
}
.vp:fullscreen {
  width: 100%;
  height: 100%;
}

/* 画面：所有手势都在这一层上；视频本身不接事件 */
.vp-stage {
  position: absolute;
  inset: 0;
  touch-action: none;
  cursor: pointer;
  overflow: hidden;
}
.vp-video {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
  pointer-events: none;
  background: #000;
}

/* 顶栏和控制条盖在画面上；藏起来时不能挡着手势 */
.vp-top,
.vp-controls {
  position: absolute;
  left: 0;
  right: 0;
  z-index: 3;
  transition: opacity 0.2s, transform 0.2s;
}
.vp-top {
  top: 0;
  display: flex;
  align-items: center;
  gap: 4px;
  height: calc(52px + env(safe-area-inset-top));
  padding: env(safe-area-inset-top) 8px 0;
  background: linear-gradient(to bottom, rgba(0, 0, 0, 0.7), rgba(0, 0, 0, 0));
}
.vp-controls {
  bottom: 0;
  padding: 24px 12px calc(10px + env(safe-area-inset-bottom));
  background: linear-gradient(to top, rgba(0, 0, 0, 0.75), rgba(0, 0, 0, 0));
}
.vp.chrome-hidden .vp-top,
.vp.chrome-hidden .vp-controls {
  opacity: 0;
  pointer-events: none;
}
.vp.chrome-hidden .vp-top {
  transform: translateY(-10px);
}
.vp.chrome-hidden .vp-controls {
  transform: translateY(10px);
}

.vp-title {
  flex: 1;
  min-width: 0;
  font-size: 15px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  text-align: center;
}

/* 按钮 */
.vp-iconbtn,
.vp-playbtn,
.vp-tool,
.vp-pill {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border: none;
  background: none;
  color: #fff;
  cursor: pointer;
}
.vp-iconbtn {
  width: 44px;
  height: 44px;
  border-radius: 50%;
}
.vp-iconbtn:active,
.vp-tool:active {
  background: rgba(255, 255, 255, 0.14);
}
.vp-iconbtn:disabled {
  opacity: 0.3;
  cursor: default;
}
.vp-playbtn {
  width: 60px;
  height: 60px;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.16);
}

/* 进度条 */
.vp-seek {
  position: relative;
  height: 28px;
  margin: 0 4px;
  cursor: pointer;
  touch-action: none;
}
.vp-seek::before {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  top: 12px;
  height: 4px;
  border-radius: 2px;
  background: rgba(255, 255, 255, 0.22);
}
.vp-seek-buffer,
.vp-seek-fill {
  position: absolute;
  left: 0;
  top: 12px;
  height: 4px;
  border-radius: 2px;
  pointer-events: none;
}
.vp-seek-buffer {
  background: rgba(255, 255, 255, 0.45);
}
.vp-seek-fill {
  background: var(--primary);
}
.vp-seek-knob {
  position: absolute;
  top: 8px;
  width: 12px;
  height: 12px;
  margin-left: -6px;
  border-radius: 50%;
  background: #fff;
  pointer-events: none;
  transition: transform 0.15s;
}
.vp-seek:active .vp-seek-knob {
  transform: scale(1.4);
}

.vp-times {
  display: flex;
  justify-content: space-between;
  margin: 0 6px 4px;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  color: rgba(255, 255, 255, 0.8);
}

.vp-row {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}

.vp-tools {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  margin-top: 2px;
}
.vp-tool {
  height: 40px;
  min-width: 44px;
  padding: 0 8px;
  border-radius: 8px;
  font-size: 14px;
  color: rgba(255, 255, 255, 0.88);
}
.vp-tool.on {
  color: #fff;
  background: rgba(255, 255, 255, 0.14);
}

/* 画面中央：放不了、播完了、不让自动播放、缓冲中 */
.vp-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 24px;
  text-align: center;
  color: rgba(255, 255, 255, 0.9);
  cursor: default;
}
.vp-center-text {
  max-width: 420px;
  margin: 0;
  font-size: 15px;
  line-height: 1.6;
}
.vp-center-meta {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.55);
}
.vp-pill {
  height: 40px;
  padding: 0 16px;
  border-radius: 20px;
  font-size: 14px;
  background: rgba(255, 255, 255, 0.16);
}
.vp-pill-primary {
  background: var(--primary);
}
.vp-bigplay {
  position: absolute;
  left: 50%;
  top: 50%;
  width: 76px;
  height: 76px;
  margin: -38px 0 0 -38px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: 50%;
  background: rgba(0, 0, 0, 0.45);
  color: #fff;
  cursor: pointer;
}
.vp-bigplay :deep(svg) {
  margin-left: 4px;
}
.vp-spinner {
  position: absolute;
  left: 50%;
  top: 50%;
  width: 40px;
  height: 40px;
  margin: -20px 0 0 -20px;
  border: 3px solid rgba(255, 255, 255, 0.25);
  border-top-color: #fff;
  border-radius: 50%;
  animation: vp-spin 0.9s linear infinite;
}
@keyframes vp-spin {
  to {
    transform: rotate(360deg);
  }
}

/* 手势提示 */
.vp-hud {
  position: absolute;
  left: 50%;
  top: 50%;
  transform: translate(-50%, -50%);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  padding: 12px 18px;
  border-radius: 10px;
  background: rgba(0, 0, 0, 0.65);
  font-size: 18px;
  font-variant-numeric: tabular-nums;
  pointer-events: none;
  white-space: nowrap;
}
.vp-hud b {
  font-weight: 600;
}
.vp-hud span {
  font-size: 13px;
  color: rgba(255, 255, 255, 0.8);
}
.vp-burst {
  position: absolute;
  top: 50%;
  transform: translate(-50%, -50%);
  padding: 8px 14px;
  border-radius: 18px;
  background: rgba(0, 0, 0, 0.65);
  font-size: 14px;
  white-space: nowrap;
  pointer-events: none;
  animation: vp-pop 0.7s ease-out;
}
@keyframes vp-pop {
  0% {
    opacity: 0;
  }
  15% {
    opacity: 1;
  }
  100% {
    opacity: 0;
  }
}

/* 续播提示 */
.vp-resume {
  position: absolute;
  top: calc(60px + env(safe-area-inset-top));
  left: 50%;
  transform: translateX(-50%);
  z-index: 4;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 14px;
  border-radius: 20px;
  background: rgba(0, 0, 0, 0.7);
  font-size: 13px;
  white-space: nowrap;
}
.vp-link {
  border: none;
  background: none;
  padding: 0;
  color: #8fb4ff;
  font-size: 13px;
  cursor: pointer;
}

/* 倍速菜单、选集：画在播放器里面（全屏时只显示全屏的元素和它的子孙，挂到页面最外层会看不见） */
.vp-sheet {
  position: absolute;
  left: 0;
  right: 0;
  bottom: calc(10px + env(safe-area-inset-bottom));
  z-index: 5;
  max-height: 60%;
  overflow: auto;
  padding: 12px 16px calc(12px + env(safe-area-inset-bottom));
  border-radius: 14px 14px 0 0;
  background: rgba(22, 24, 28, 0.96);
}
.vp-eps {
  bottom: calc(190px + env(safe-area-inset-bottom));
  border-radius: 14px;
  margin: 0 12px;
  padding-bottom: 12px;
}
.vp-chip {
  height: 38px;
  padding: 0 14px;
  margin: 4px 6px 4px 0;
  border: none;
  border-radius: 19px;
  background: rgba(255, 255, 255, 0.12);
  color: #fff;
  font-size: 14px;
  cursor: pointer;
}
.vp-chip.on {
  background: var(--primary);
}
.vp-ep {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-height: 44px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: none;
  color: rgba(255, 255, 255, 0.85);
  font-size: 14px;
  text-align: left;
  cursor: pointer;
}
.vp-ep span {
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.vp-ep.on {
  color: #fff;
  background: rgba(255, 255, 255, 0.12);
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.15s;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}

/* 电脑：控制条窄一点，靠中间 */
@media (min-width: 700px) {
  .vp-controls {
    left: 50%;
    right: auto;
    width: min(760px, 90vw);
    margin-left: calc(min(760px, 90vw) / -2);
    border-radius: 14px 14px 0 0;
  }
}
</style>
