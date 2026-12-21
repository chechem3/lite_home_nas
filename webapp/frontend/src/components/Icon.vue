<script lang="ts">
/** 内联 SVG 线性图标集合（stroke 风格，个别使用填充） */
export type IconName =
  | 'folder'
  | 'trash'
  | 'sliders'
  | 'search'
  | 'dots'
  | 'plus'
  | 'close'
  | 'chevron-left'
  | 'chevron-right'
  | 'arrow-up'
  | 'check'
  | 'check-circle'
  | 'download'
  | 'upload'
  | 'upload-folder'
  | 'new-folder'
  | 'edit'
  | 'move'
  | 'copy'
  | 'info'
  | 'grid'
  | 'list'
  | 'cloud'
  | 'shield'
  | 'lock'
  | 'eye'
  | 'back'
  | 'minimize'
  | 'link'
  | 'file'
  | 'play'
  | 'pause'
  | 'rewind'
  | 'forward'
  | 'skip-prev'
  | 'skip-next'
  | 'fullscreen'
  | 'fullscreen-exit'
  | 'subtitles'
  | 'playlist'
  | 'pip'
  | 'replay'

const PATHS: Record<IconName, string> = {
  folder:
    'M3.5 7.5a2 2 0 0 1 2-2h4.2l1.8 2h7a2 2 0 0 1 2 2v8.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z',
  trash:
    'M4.5 6.5h15M9.5 6.5v-1a1.5 1.5 0 0 1 1.5-1.5h2a1.5 1.5 0 0 1 1.5 1.5v1M6.5 6.5l.9 12.1a1.5 1.5 0 0 0 1.5 1.4h6.2a1.5 1.5 0 0 0 1.5-1.4l.9-12.1M10 10.5v6M14 10.5v6',
  sliders:
    'M10.9 3.5h2.2l.5 2.2 1.9.8 1.9-1.2 1.5 1.5-1.2 1.9.8 1.9 2.2.5v2.2l-2.2.5-.8 1.9 1.2 1.9-1.5 1.5-1.9-1.2-1.9.8-.5 2.2h-2.2l-.5-2.2-1.9-.8-1.9 1.2-1.5-1.5 1.2-1.9-.8-1.9-2.2-.5v-2.2l2.2-.5.8-1.9-1.2-1.9 1.5-1.5 1.9 1.2 1.9-.8z M12 9.6a2.4 2.4 0 1 1 0 4.8 2.4 2.4 0 0 1 0-4.8z',
  search: 'M10.8 4.5a6.3 6.3 0 1 1 0 12.6 6.3 6.3 0 0 1 0-12.6zM15.4 15.4L20 20',
  dots: 'M12 4.4a1.3 1.3 0 1 1 0 2.6 1.3 1.3 0 0 1 0-2.6zM12 10.7a1.3 1.3 0 1 1 0 2.6 1.3 1.3 0 0 1 0-2.6zM12 17a1.3 1.3 0 1 1 0 2.6 1.3 1.3 0 0 1 0-2.6z',
  plus: 'M12 5v14M5 12h14',
  close: 'M6 6l12 12M18 6L6 18',
  'chevron-left': 'M14.5 5.5L8 12l6.5 6.5',
  'chevron-right': 'M9.5 5.5L16 12l-6.5 6.5',
  'arrow-up': 'M12 19V5M5.5 11.5L12 5l6.5 6.5',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  'check-circle':
    'M12 3.8a8.2 8.2 0 1 1 0 16.4 8.2 8.2 0 0 1 0-16.4zM8.4 12.4l2.5 2.5 4.7-5.2',
  download: 'M12 4v10.5M7.5 11L12 15.5 16.5 11M5 19.5h14',
  upload: 'M12 15.5V5M7.5 9.5L12 5l4.5 4.5M5 19.5h14',
  'upload-folder':
    'M3.5 7.5a2 2 0 0 1 2-2h4.2l1.8 2h7a2 2 0 0 1 2 2v8.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z M12 16v-4.5M9.8 13.2L12 11l2.2 2.2',
  'new-folder':
    'M3.5 7.5a2 2 0 0 1 2-2h4.2l1.8 2h7a2 2 0 0 1 2 2v8.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z M12 11v5M9.5 13.5h5',
  edit: 'M4.5 19.5l.9-3.6L16.7 4.6a1.9 1.9 0 0 1 2.7 2.7L8.1 18.6l-3.6.9zM14.5 6.8l2.7 2.7',
  move: 'M3.5 7.5a2 2 0 0 1 2-2h4.2l1.8 2h7a2 2 0 0 1 2 2v8.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z M10.5 13.5h6M14.5 11.5l2 2-2 2',
  copy: 'M9.5 9.5h10v10h-10zM4.5 14.5v-10h10',
  info: 'M12 3.8a8.2 8.2 0 1 1 0 16.4 8.2 8.2 0 0 1 0-16.4zM12 11v5M12 7.8v.01',
  grid: 'M4.5 4.5h6v6h-6zM13.5 4.5h6v6h-6zM4.5 13.5h6v6h-6zM13.5 13.5h6v6h-6z',
  list: 'M8.5 6.5h11M8.5 12h11M8.5 17.5h11M4.5 6.5h.01M4.5 12h.01M4.5 17.5h.01',
  cloud:
    'M7 18.5h9.5a4 4 0 0 0 .7-7.95A6.2 6.2 0 0 0 5.1 9.2 4.3 4.3 0 0 0 7 18.5z',
  shield: 'M12 3.5l7 2.8v5.6c0 4.3-2.9 7.2-7 8.6-4.1-1.4-7-4.3-7-8.6V6.3z',
  lock: 'M7 11V8a5 5 0 0 1 10 0v3M5.5 11h13v8.5h-13z',
  eye: 'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12zM12 9a3 3 0 1 1 0 6 3 3 0 0 1 0-6z',
  back: 'M4 12h15M13 6l6 6-6 6',
  minimize: 'M6 12h12',
  link: 'M10 14a4 4 0 0 1 0-5.6l2.5-2.5a4 4 0 0 1 5.6 5.6l-1.2 1.2M14 10a4 4 0 0 1 0 5.6l-2.5 2.5a4 4 0 0 1-5.6-5.6l1.2-1.2',
  file: 'M6.5 3.5h7l4.5 4.5v12a1 1 0 0 1-1 1h-10.5a1 1 0 0 1-1-1v-15.5a1 1 0 0 1 1-1zM13.5 3.5v4.5h4.5',
  play: 'M8 5.2v13.6L19 12z',
  pause: 'M8.5 5.5v13M15.5 5.5v13',
  rewind: 'M11 5.5a6.8 6.8 0 1 1-6.4 4.4M4.5 4.5v5.2h5.2',
  forward: 'M13 5.5a6.8 6.8 0 1 0 6.4 4.4M19.5 4.5v5.2h-5.2',
  'skip-prev': 'M6 5.5v13M18 6l-9 6 9 6z',
  'skip-next': 'M18 5.5v13M6 6l9 6-9 6z',
  fullscreen: 'M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5',
  'fullscreen-exit': 'M9 4v5H4M15 4v5h5M9 20v-5H4M15 20v-5h5',
  subtitles:
    'M4 5.5h16A1.5 1.5 0 0 1 21.5 7v10a1.5 1.5 0 0 1-1.5 1.5H4A1.5 1.5 0 0 1 2.5 17V7A1.5 1.5 0 0 1 4 5.5zM6 14.5h5M13.5 14.5h4.5M6 11.5h3.5',
  playlist: 'M4 6.5h13M4 12h13M4 17.5h7M16.5 11.5l5 3-5 3z',
  pip: 'M3.5 5.5h17v13h-17zM12.5 12.5h6v4h-6z',
  replay: 'M5.5 4.5v5.2h5.2M5.9 9.7A6.8 6.8 0 1 1 5.5 12.5',
}

/** 使用填充而非描边的图标 */
const FILLED: ReadonlySet<IconName> = new Set<IconName>(['dots', 'play'])
</script>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ name: IconName; size?: number }>()

const filled = computed(() => FILLED.has(props.name))
const d = computed(() => PATHS[props.name])
const px = computed(() => (props.size ?? 24) + 'px')
</script>

<template>
  <svg
    :width="px"
    :height="px"
    viewBox="0 0 24 24"
    :fill="filled ? 'currentColor' : 'none'"
    :stroke="filled ? 'none' : 'currentColor'"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path :d="d" />
  </svg>
</template>
