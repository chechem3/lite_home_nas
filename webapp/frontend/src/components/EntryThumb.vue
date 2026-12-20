<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Entry } from '../types'
import { classify } from '../utils/filetype'
import { thumbUrl } from '../api/urls'
import FileIcon from './FileIcon.vue'
import type { FileIconKind } from './FileIcon.vue'

const props = withDefaults(
  defineProps<{
    entry: Entry
    /** 缩略图请求尺寸：列表用 256，大图用 1024 */
    size?: 256 | 1024
  }>(),
  { size: 256 }
)

const kind = computed<FileIconKind>(() => (props.entry.type === 'dir' ? 'dir' : classify(props.entry.name)))
const isImage = computed(() => kind.value === 'image')
const isVideo = computed(() => kind.value === 'video')
const failed = ref(false)

watch(
  () => props.entry.path,
  () => {
    failed.value = false
  }
)
</script>

<template>
  <div class="entry-thumb">
    <img
      v-if="isImage && !failed"
      :src="thumbUrl(props.entry.path, props.size)"
      loading="lazy"
      alt=""
      @error="failed = true"
    />
    <FileIcon v-else :kind="kind" size="100%" />
    <span v-if="isVideo" class="play-badge" />
  </div>
</template>
