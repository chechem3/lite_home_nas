<script setup lang="ts">
import { onUnmounted, watch } from 'vue'

const props = defineProps<{
  open: boolean
  title?: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

watch(
  () => props.open,
  (open) => {
    document.body.classList.toggle('no-scroll', open)
  }
)

onUnmounted(() => {
  document.body.classList.remove('no-scroll')
})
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
