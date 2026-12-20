<script setup lang="ts">
import { useOverlay } from '../utils/overlayHistory'

const props = defineProps<{
  open: boolean
  title?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

// 底部菜单是一种浮层：开着时按系统返回只关掉它（锁住页面滚动也由它统一管）
useOverlay(
  () => props.open,
  () => emit('close')
)
</script>

<template>
  <Teleport to="body">
    <Transition name="sheet" :duration="{ enter: 300, leave: 220 }">
      <div v-if="props.open" class="sheet-mask" data-testid="sheet-mask" @click.self="emit('close')">
        <div class="sheet-panel" role="dialog" aria-modal="true" data-testid="sheet-panel">
          <div class="sheet-grab" />
          <div v-if="props.title" class="sheet-title">{{ props.title }}</div>
          <slot />
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
