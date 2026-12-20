<script lang="ts">
import { computed } from 'vue'
import { classify } from '../utils/filetype'
import type { FileKind } from '../utils/filetype'

export type FileIconKind = FileKind | 'dir'

/** 每种类型的底色、前景色与内部 SVG 路径（静态数据，非用户输入） */
const ICONS: Record<FileIconKind, { bg: string; fg: string; svg: string }> = {
  dir: {
    bg: '#FDF1D7',
    fg: '#B07C22',
    svg: '<path d="M3.5 7.5a2 2 0 0 1 2-2h4.2l1.8 2h7a2 2 0 0 1 2 2v8.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>',
  },
  image: {
    bg: '#E5F6EB',
    fg: '#2F9E62',
    svg: '<path d="M4.5 5h15v14h-15z"/><path d="M9 8.7a1.1 1.1 0 1 1 0 2.2 1.1 1.1 0 0 1 0-2.2z"/><path d="M4.5 16.5L9 12l3 3 3.5-3.5 4 4"/>',
  },
  video: {
    bg: '#F1E9FD',
    fg: '#7C4DD8',
    svg: '<path d="M4.5 5h15v14h-15z"/><path d="M10.2 9.3v5.4l4.8-2.7z"/>',
  },
  audio: {
    bg: '#FDE9F3',
    fg: '#C94C8B',
    svg: '<path d="M9 17.5V6.5l9-1.8v10.8"/><path d="M9 17.5a2.2 2.2 0 1 1-4.4 0 2.2 2.2 0 0 1 4.4 0z"/><path d="M18 15.5a2.2 2.2 0 1 1-4.4 0 2.2 2.2 0 0 1 4.4 0z"/>',
  },
  pdf: {
    bg: '#FDE9E9',
    fg: '#D04545',
    svg: '<path d="M6.5 3.5h7L18 8v12.5H6.5z"/><path d="M13.5 3.5V8H18M9 12.5h6M9 16h6"/>',
  },
  text: {
    bg: '#E7F0FE',
    fg: '#3B6FE0',
    svg: '<path d="M6.5 3.5h7L18 8v12.5H6.5z"/><path d="M13.5 3.5V8H18M9 12h6M9 15.5h6M9 19h4"/>',
  },
  doc: {
    bg: '#E8EAFE',
    fg: '#4A5FD0',
    svg: '<path d="M6.5 3.5h7L18 8v12.5H6.5z"/><path d="M13.5 3.5V8H18"/><path d="M9 12.5h6M9 16h6M9 13l3-1.5 3 1.5"/>',
  },
  archive: {
    bg: '#FFF0E4',
    fg: '#D0702A',
    svg: '<path d="M6.5 3.5h11v17h-11z"/><path d="M12 3.5v4M12 9v1.5M12 12.5v1.5"/><path d="M10.5 15.5h3v3.5h-3z"/>',
  },
  installer: {
    bg: '#E2F5F4',
    fg: '#26938D',
    svg: '<path d="M12 3.5a8.5 8.5 0 1 1 0 17 8.5 8.5 0 0 1 0-17z"/><path d="M12 7.5v6M9.2 11l2.8 3 2.8-3"/>',
  },
  other: {
    bg: '#EEF0F4',
    fg: '#7A8399',
    svg: '<path d="M6.5 3.5h7L18 8v12.5H6.5z"/><path d="M13.5 3.5V8H18M9.5 12h5"/>',
  },
}

function resolve(kind: FileIconKind | undefined, name: string | undefined): FileIconKind {
  if (kind) return kind
  return classify(name ?? '')
}
</script>

<script setup lang="ts">
const props = defineProps<{
  /** 文件名（未传 kind 时按扩展名推断） */
  name?: string
  /** 显式指定类型，优先于 name 推断 */
  kind?: FileIconKind
  /** 图标尺寸（px 数字或任意 CSS 尺寸字符串） */
  size?: number | string
}>()

const resolved = computed<FileIconKind>(() => resolve(props.kind, props.name))
const meta = computed(() => ICONS[resolved.value])
const px = computed(() =>
  typeof props.size === 'number' ? props.size + 'px' : props.size ?? '40px'
)
</script>

<template>
  <span
    class="file-icon"
    :data-kind="resolved"
    :style="{ width: px, height: px, background: meta.bg, color: meta.fg }"
  >
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" v-html="meta.svg" />
  </span>
</template>
