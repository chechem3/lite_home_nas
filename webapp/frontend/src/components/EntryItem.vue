<script setup lang="ts">
import { computed } from 'vue'
import type { Entry } from '../types'
import { createLongPress } from '../utils/longpress'
import EntryThumb from './EntryThumb.vue'
import Icon from './Icon.vue'

const props = withDefaults(
  defineProps<{
    entry: Entry
    /** row = 列表行；cell = 网格单元 */
    variant?: 'row' | 'cell'
    /** 多选模式：显示勾选框，点击行切换选中 */
    selectMode?: boolean
    selected?: boolean
    /** 次要文字（覆盖默认） */
    sub?: string
    sub2?: string
    /** 列表行是否显示右侧 ⋮ 按钮 */
    more?: boolean
    /** 列表行是否显示缩略图 */
    thumb?: boolean
  }>(),
  { variant: 'row', selectMode: false, selected: false, sub: '', sub2: '', more: true, thumb: true }
)

const emit = defineEmits<{
  (e: 'activate', entry: Entry): void
  (e: 'select', entry: Entry): void
  (e: 'menu', entry: Entry): void
}>()

const lp = createLongPress(() => emit('select', props.entry))

function onActivate(): void {
  if (lp.shouldSuppressClick()) return
  emit('activate', props.entry)
}

function onContextmenu(e: MouseEvent): void {
  lp.fireFromContextMenu(e)
}

const rootClass = computed(() => (props.variant === 'row' ? 'entry-row' : 'grid-cell'))
const cellSelected = computed(() => props.variant === 'cell' && props.selected)
</script>

<template>
  <div
    :class="[rootClass, { sel: cellSelected }]"
    data-testid="entry-item"
    :data-name="props.entry.name"
    @click="onActivate"
    @touchstart="lp.start"
    @touchmove="lp.move"
    @touchend="lp.end"
    @touchcancel="lp.cancel"
    @contextmenu="onContextmenu"
  >
    <template v-if="props.variant === 'row'">
      <button
        v-if="props.selectMode"
        class="check"
        :class="{ on: props.selected }"
        aria-label="选择"
        data-testid="entry-check"
        @click.stop="emit('select', props.entry)"
      >
        <Icon v-if="props.selected" name="check" :size="15" />
      </button>
      <EntryThumb v-else-if="props.thumb" class="row-thumb" :entry="props.entry" />
      <div class="row-main">
        <div class="row-name" data-testid="entry-name">{{ props.entry.name }}</div>
        <div v-if="props.sub" class="row-sub">{{ props.sub }}</div>
        <div v-if="props.sub2" class="row-sub">{{ props.sub2 }}</div>
      </div>
      <button v-if="props.more" class="icon-btn row-more" aria-label="更多操作" data-testid="entry-more" @click.stop="emit('menu', props.entry)">
        <Icon name="dots" :size="20" />
      </button>
    </template>
    <template v-else>
      <div class="grid-media">
        <button
          v-if="props.selectMode"
          class="check grid-check"
          :class="{ on: props.selected }"
          aria-label="选择"
          data-testid="entry-check"
          @click.stop="emit('select', props.entry)"
        >
          <Icon v-if="props.selected" name="check" :size="15" />
        </button>
        <EntryThumb :entry="props.entry" class="grid-thumb-fill" />
      </div>
      <div class="grid-name" data-testid="entry-name">{{ props.entry.name }}</div>
    </template>
  </div>
</template>

<style scoped>
.grid-thumb-fill {
  width: 100%;
  height: 100%;
}
</style>
