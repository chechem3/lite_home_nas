<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import type { Entry } from '../types'
import { fsRecent } from '../api/fs'
import { errMsg } from '../api/http'
import { openPreview } from '../stores/ui'
import { formatDate } from '../utils/format'
import { parentOf } from '../utils/path'
import EntryItem from '../components/EntryItem.vue'
import Icon from '../components/Icon.vue'

const entries = ref<Entry[]>([])
const loading = ref(true)
const errorText = ref('')
/** 硬盘上文件很多时不会全看，只列最近改动过的一部分文件夹里的文件 */
const partial = ref(false)

const fileEntries = computed(() => entries.value.filter((e) => e.type === 'file'))

async function load(): Promise<void> {
  loading.value = true
  errorText.value = ''
  try {
    const r = await fsRecent(100)
    entries.value = r.entries
    partial.value = r.complete === false
  } catch (e) {
    errorText.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

onMounted(load)

function open(e: Entry): void {
  openPreview(e, fileEntries.value)
}

function subText(e: Entry): string {
  const dir = parentOf(e.path) === '' ? '家庭网盘' : parentOf(e.path)
  return `${dir} · ${formatDate(e.mtime)}`
}
</script>

<template>
  <div class="page">
    <header class="topbar">
      <div class="topbar-logo"><Icon name="clock" :size="24" /></div>
      <h1 class="topbar-title">最近</h1>
    </header>

    <div v-if="loading" class="skeleton-list">
      <div v-for="i in 8" :key="i" class="skeleton-row">
        <div class="sk-box" style="width: 42px; height: 42px" />
        <div style="flex: 1">
          <div class="sk-box" style="height: 14px; width: 55%; margin-bottom: 8px" />
          <div class="sk-box" style="height: 11px; width: 40%" />
        </div>
      </div>
    </div>

    <div v-else-if="errorText !== ''" class="state">
      <div class="state-ic"><Icon name="info" :size="34" /></div>
      <p>{{ errorText }}</p>
      <button class="btn btn-primary" @click="load">重试</button>
    </div>

    <div v-else-if="entries.length === 0" class="state">
      <div class="state-ic"><Icon name="clock" :size="34" /></div>
      <p>暂无最近修改的文件</p>
    </div>

    <div v-else class="entry-list" data-testid="recent-list">
      <EntryItem
        v-for="e in entries"
        :key="e.path"
        :entry="e"
        variant="row"
        :sub="subText(e)"
        :more="false"
        @activate="open"
      />
      <p v-if="partial" class="state-hint" data-testid="recent-partial">
        盘上文件很多，这里只是最近改动过的一部分文件夹里的文件。
      </p>
    </div>
  </div>
</template>
