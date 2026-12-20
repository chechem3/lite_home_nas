<script setup lang="ts">
import { computed } from 'vue'
import { segmentsOf } from '../utils/path'

const props = defineProps<{ path: string }>()

const emit = defineEmits<{
  (e: 'navigate', path: string): void
}>()

interface Crumb {
  label: string
  path: string
}

const crumbs = computed<Crumb[]>(() => {
  const list: Crumb[] = [{ label: '家庭网盘', path: '' }]
  let acc = ''
  for (const seg of segmentsOf(props.path)) {
    acc = acc === '' ? seg : acc + '/' + seg
    list.push({ label: seg, path: acc })
  }
  return list
})
</script>

<template>
  <nav class="crumbs" aria-label="所在位置">
    <template v-for="(c, i) in crumbs" :key="c.path">
      <button
        class="crumb"
        :class="{ active: i === crumbs.length - 1 }"
        @click="emit('navigate', c.path)"
      >
        {{ c.label }}
      </button>
      <span v-if="i < crumbs.length - 1" class="crumb-sep">›</span>
    </template>
  </nav>
</template>
