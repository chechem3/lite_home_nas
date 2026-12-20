<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { Entry, TrashEntry } from '../types'
import { trashDelete, trashEmpty, trashList, trashRestore } from '../api/trash'
import { errMsg } from '../api/http'
import { toast } from '../stores/toast'
import { confirmDialog } from '../stores/ui'
import { formatDate, formatSize } from '../utils/format'
import EntryItem from '../components/EntryItem.vue'
import Icon from '../components/Icon.vue'

const entries = ref<TrashEntry[]>([])
const loading = ref(true)
const errorText = ref('')
const selection = ref(new Set<string>())

const selectMode = computed(() => selection.value.size > 0)
const selectedIds = computed(() => Array.from(selection.value))

/** 回收站条目映射成 Entry 供列表组件展示 */
function toEntry(t: TrashEntry): Entry {
  return { name: t.name, path: t.path, type: t.isDir ? 'dir' : 'file', size: t.size, mtime: t.deletedAt }
}

async function load(): Promise<void> {
  loading.value = true
  errorText.value = ''
  try {
    const r = await trashList()
    entries.value = r.entries
    selection.value = new Set()
  } catch (e) {
    errorText.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)

function toggle(id: string): void {
  const s = new Set(selection.value)
  if (s.has(id)) s.delete(id)
  else s.add(id)
  selection.value = s
}

function toggleAll(): void {
  if (selection.value.size === entries.value.length && entries.value.length > 0) {
    selection.value = new Set()
  } else {
    selection.value = new Set(entries.value.map((t) => t.id))
  }
}

async function restoreSel(): Promise<void> {
  const ids = selectedIds.value
  if (ids.length === 0) return
  const ok = await confirmDialog({
    title: '恢复',
    message: ids.length > 1 ? `确定把选中的 ${ids.length} 项恢复到原位置吗？` : '确定把它恢复到原位置吗？',
    confirmText: '恢复',
  })
  if (!ok) return
  try {
    const r = await trashRestore(ids)
    toast(`已恢复 ${r.paths.length} 项`, 'success')
    void load()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function purgeSel(): Promise<void> {
  const ids = selectedIds.value
  if (ids.length === 0) return
  const ok = await confirmDialog({
    title: '彻底删除',
    message: ids.length > 1 ? `确定彻底删除这 ${ids.length} 项吗？此操作不可恢复！` : '确定彻底删除吗？此操作不可恢复！',
    danger: true,
    confirmText: '彻底删除',
  })
  if (!ok) return
  try {
    await trashDelete(ids)
    toast('已彻底删除', 'success')
    void load()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

async function emptyTrash(): Promise<void> {
  const ok = await confirmDialog({
    title: '清空回收站',
    message: `将彻底删除回收站里的全部 ${entries.value.length} 项，此操作不可恢复！`,
    danger: true,
    confirmText: '清空',
  })
  if (!ok) return
  try {
    await trashEmpty()
    toast('回收站已清空', 'success')
    void load()
  } catch (e) {
    toast(errMsg(e), 'error')
  }
}

function subText(t: TrashEntry): string {
  return '原路径：/' + t.path
}

function sub2Text(t: TrashEntry): string {
  return formatDate(t.deletedAt) + (t.isDir ? '' : ' · ' + formatSize(t.size))
}
</script>

<template>
  <div class="page">
    <header class="topbar">
      <div class="topbar-logo"><Icon name="trash" :size="24" /></div>
      <h1 class="topbar-title">回收站</h1>
      <button v-if="!selectMode && entries.length > 0" class="text-btn danger" data-testid="trash-empty" @click="emptyTrash">清空</button>
      <button v-if="entries.length > 0" class="text-btn" data-testid="trash-select-all" @click="toggleAll">
        {{ selection.size === entries.length && entries.length > 0 ? '取消全选' : '全选' }}
      </button>
    </header>

    <div v-if="loading" class="skeleton-list">
      <div v-for="i in 6" :key="i" class="skeleton-row">
        <div class="sk-box" style="width: 42px; height: 42px" />
        <div style="flex: 1">
          <div class="sk-box" style="height: 14px; width: 50%; margin-bottom: 8px" />
          <div class="sk-box" style="height: 11px; width: 65%" />
        </div>
      </div>
    </div>

    <div v-else-if="errorText !== ''" class="state">
      <div class="state-ic"><Icon name="info" :size="34" /></div>
      <p>{{ errorText }}</p>
      <button class="btn btn-primary" @click="load">重试</button>
    </div>

    <div v-else-if="entries.length === 0" class="state">
      <div class="state-ic"><Icon name="trash" :size="34" /></div>
      <p>回收站是空的</p>
    </div>

    <template v-else>
      <div class="entry-list" data-testid="trash-list">
        <EntryItem
          v-for="t in entries"
          :key="t.id"
          :entry="toEntry(t)"
          variant="row"
          :select-mode="true"
          :selected="selection.has(t.id)"
          :sub="subText(t)"
          :sub2="sub2Text(t)"
          :more="false"
          @activate="toggle(t.id)"
          @select="toggle(t.id)"
        />
      </div>

      <div v-if="selectMode" class="sel-bar">
        <button class="sel-action" data-testid="trash-restore" @click="restoreSel">
          <Icon name="restore" :size="21" /><span>恢复</span>
        </button>
        <button class="sel-action danger" data-testid="trash-purge" @click="purgeSel">
          <Icon name="trash" :size="21" /><span>彻底删除</span>
        </button>
      </div>
    </template>
  </div>
</template>

<style scoped>
.sel-action {
  min-width: 120px;
}
</style>
