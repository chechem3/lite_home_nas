<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Entry } from '../types'
import { fsCopy, fsCreate, fsDelete, fsList, fsMkdir, fsMove, fsRename, fsSearch } from '../api/fs'
import { ApiError, errMsg } from '../api/http'
import { rawUrl, zipUrl } from '../api/urls'
import { filesHash, navigate, route } from '../router'
import { settings, setOrder, setSort, setView } from '../stores/settings'
import { lastCompletedPath, addFiles } from '../stores/uploads'
import { toast } from '../stores/toast'
import {
  confirmDialog,
  folderPickerDialog,
  infoDialog,
  listVersion,
  openPreview,
  promptDialog,
} from '../stores/ui'
import { useOverlay, whenHistorySettled } from '../utils/overlayHistory'
import { navKind, rememberScroll, restoreY } from '../utils/scrollMemory'
import { classify, kindLabel } from '../utils/filetype'
import { formatDate, formatSize } from '../utils/format'
import { baseName, isInsideOrSelf, parentOf } from '../utils/path'
import { suggestName } from '../utils/naming'
import { copyText } from '../utils/clipboard'
import { triggerDownload } from '../utils/download'
import { install, isIos, promptInstall } from '../utils/pwa'
import { sortEntries } from '../utils/sort'
import Breadcrumb from '../components/Breadcrumb.vue'
import BottomSheet from '../components/BottomSheet.vue'
import EntryItem from '../components/EntryItem.vue'
import Icon from '../components/Icon.vue'
import type { IconName } from '../components/Icon.vue'
import type { SortKey } from '../utils/sort'

/* ---------- 路径与数据 ---------- */
const dirPath = computed(() => (route.name === 'files' ? route.path : ''))
const title = computed(() => (dirPath.value === '' ? '家庭网盘' : baseName(dirPath.value)))

const entries = ref<Entry[]>([])
const loading = ref(true)
const errorText = ref('')
const selection = ref(new Set<string>())
/** 点了顶栏的“选择”以后为真：还没选中任何东西时也留在多选里 */
const selecting = ref(false)
const selectMode = computed(() => selecting.value || selection.value.size > 0)
// 客户端统一排序：文件夹始终在前，排序键/方向变化时无需重新请求
const visible = computed(() => sortEntries(entries.value, settings.sort, settings.order))
const selectedPaths = computed(() => Array.from(selection.value))
const selectedEntries = computed(() => entries.value.filter((e) => selection.value.has(e.path)))

async function load(): Promise<void> {
  if (route.name !== 'files') return
  loading.value = true
  errorText.value = ''
  try {
    const r = await fsList(dirPath.value)
    entries.value = r.entries
    // 刷新以后把已经不存在的条目从多选里去掉（比如删到一半失败了：删掉的不再占着，剩下的还选着）
    if (selection.value.size > 0) {
      const still = new Set(r.entries.map((e) => e.path))
      const kept = new Set([...selection.value].filter((p) => still.has(p)))
      if (kept.size !== selection.value.size) selection.value = kept
    }
  } catch (e) {
    errorText.value = errMsg(e)
  } finally {
    loading.value = false
  }
}

watch(dirPath, (_now, prev) => {
  void showDir(prev)
})

/* ---------- 滚动位置 ---------- */
// 回到看过的文件夹（返回、前进）时回到离开时的位置；新进入一个文件夹时从顶部开始。
// 浏览器自己也会在回退时恢复滚动位置，但那时列表还没加载出来，恢复不了，反而把位置弄乱（所以路由里把它关了）。
const showBackTop = ref(false)
/** 现在显示的是哪个文件夹。离开时用它记滚动位置：那时路由已经变了，不能再问路由 */
let shownDir = ''

async function showDir(prev: string): Promise<void> {
  const kind = navKind()
  if (prev !== dirPath.value) rememberScroll(prev, window.scrollY)
  shownDir = dirPath.value
  const y = restoreY(dirPath.value, kind)
  if (y === null) window.scrollTo(0, 0)
  selecting.value = false
  selection.value = new Set()
  await load()
  await nextTick()
  if (y !== null) window.scrollTo(0, y)
}

function onScroll(): void {
  showBackTop.value = window.scrollY > 600
}

function toTop(): void {
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

onMounted(() => {
  void showDir(dirPath.value)
  httpTipDismissed.value = localStorage.getItem('nasweb.httpTip') === '1'
  window.addEventListener('scroll', onScroll, { passive: true })
})

onBeforeUnmount(() => {
  rememberScroll(shownDir, window.scrollY)
  window.removeEventListener('scroll', onScroll)
})

// 有文件上传到当前目录时自动刷新
watch(lastCompletedPath, (p) => {
  if (p !== '' && parentOf(p) === dirPath.value) void load()
})

// 预览里保存了文本以后，列表里的大小、修改时间要跟着变（预览层还盖在上面，刷新不会被人看到）
watch(listVersion, () => {
  if (route.name === 'files') void load()
})

/* ---------- HTTP 提示条 ---------- */
const httpTipDismissed = ref(false)
const showHttpTip = computed(() => !window.isSecureContext && !isIos() && !httpTipDismissed.value)

function dismissHttpTip(): void {
  httpTipDismissed.value = true
  try {
    localStorage.setItem('nasweb.httpTip', '1')
  } catch {
    /* 忽略 */
  }
}

/* ---------- 选择 ---------- */
function toggleSelect(path: string): void {
  const s = new Set(selection.value)
  if (s.has(path)) s.delete(path)
  else s.add(path)
  selection.value = s
}

function selectAllVisible(): void {
  if (selection.value.size === visible.value.length) {
    selection.value = new Set()
  } else {
    selection.value = new Set(visible.value.map((e) => e.path))
  }
}

/** 顶栏的“选择”：直接进入多选，再点条目来选（不用非得长按） */
function enterSelect(): void {
  selecting.value = true
}

function exitSelect(): void {
  selecting.value = false
  selection.value = new Set()
}

// 多选状态是一种浮层：开着时按系统返回只是退出多选，还留在原来的文件夹
useOverlay(selectMode, exitSelect)

/* ---------- 打开 / 下载 ---------- */
function onRowActivate(e: Entry): void {
  if (selectMode.value) {
    toggleSelect(e.path)
    return
  }
  openEntry(e)
}

function openEntry(e: Entry): void {
  if (e.type === 'dir') {
    navigate(filesHash(e.path))
    return
  }
  openPreview(e, visible.value)
}

function downloadOne(e: Entry): void {
  if (e.type === 'dir') triggerDownload(zipUrl([e.path]), e.name + '.zip')
  else triggerDownload(rawUrl(e.path, true), e.name)
}

function downloadSelection(): void {
  const ps = selectedPaths.value
  if (ps.length === 0) return
  if (ps.length === 1) {
    const en = entries.value.find((x) => x.path === ps[0])
    if (en) {
      downloadOne(en)
      return
    }
  }
  triggerDownload(zipUrl(ps), '下载.zip')
}

/* ---------- 文件操作 ---------- */
async function renameEntry(e: Entry): Promise<void> {
  // 只选中原名、不选扩展名：直接输入就是换名字
  const name = await promptDialog({
    title: '重命名',
    label: '新的名称',
    initial: e.name,
    confirmText: '重命名',
    select: 'base',
  })
  if (!name || name === e.name) return
  try {
    await fsRename(e.path, name)
    toast('已重命名', 'success')
    exitSelect()
    void load()
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

async function newFolder(): Promise<void> {
  const name = await promptDialog({ title: '新建文件夹', label: '文件夹名称', placeholder: '例如：照片', confirmText: '创建' })
  if (!name) return
  try {
    await fsMkdir(dirPath.value, name)
    toast('已创建文件夹', 'success')
    void load()
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

/**
 * 新建一个空文件。已经有同名的时不覆盖：提示一下，把输入框改成“名字 (1).扩展名”让人直接改。
 * 新建出来的是文本文件（能预览的那种）时，直接进预览开始写内容。
 */
async function newFile(): Promise<void> {
  fabOpen.value = false
  let name = await promptDialog({ title: '新建文件', label: '文件名（带扩展名）', placeholder: '例如：笔记.txt', confirmText: '创建' })
  while (name) {
    try {
      const entry = await fsCreate(dirPath.value, name)
      toast('已创建文件', 'success')
      void load()
      if (classify(entry.name) === 'text') openPreview(entry, visible.value, true)
      return
    } catch (err) {
      if (err instanceof ApiError && err.code === 'exists') {
        toast('已经有同名的文件或文件夹了，换一个名字', 'error')
        // 上一个对话框退掉的那条历史记录还没退完，等它退完再开下一个
        await whenHistorySettled()
        name = await promptDialog({
          title: '新建文件',
          label: '已经有同名的了，换一个名字',
          initial: suggestName(name),
          confirmText: '创建',
        })
        continue
      }
      toast(errMsg(err), 'error')
      return
    }
  }
}

async function copyName(e: Entry): Promise<void> {
  try {
    await copyText(e.name)
    toast(e.type === 'dir' ? '已复制文件夹名' : '已复制文件名', 'success')
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

async function copyPath(e: Entry): Promise<void> {
  try {
    await copyText('/' + e.path)
    toast('已复制路径', 'success')
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

async function doMove(paths: string[]): Promise<void> {
  const dest = await folderPickerDialog({ title: '移动到', actionText: '移动到此处' })
  if (dest === null) return
  if (paths.some((p) => isInsideOrSelf(p, dest))) {
    toast('不能移动到自身或其子文件夹', 'error')
    return
  }
  try {
    await fsMove(paths, dest)
    toast(paths.length > 1 ? `已移动 ${paths.length} 项` : '已移动', 'success')
    exitSelect()
    void load()
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

async function doCopy(paths: string[]): Promise<void> {
  const dest = await folderPickerDialog({ title: '复制到', actionText: '复制到此处' })
  if (dest === null) return
  if (paths.some((p) => dest !== '' && dest.startsWith(p + '/'))) {
    toast('不能复制到其子文件夹', 'error')
    return
  }
  try {
    await fsCopy(paths, dest)
    toast(paths.length > 1 ? `已复制 ${paths.length} 项` : '已复制', 'success')
    exitSelect()
    void load()
  } catch (err) {
    toast(errMsg(err), 'error')
  }
}

function confirmDeleteText(items: Entry[]): string {
  if (items.length === 1) {
    const e = items[0]
    if (e.type === 'dir') return `确定删除文件夹「${e.name}」和里面的全部内容吗？删除后无法恢复。`
    return `确定删除「${e.name}」吗？删除后无法恢复。`
  }
  return `确定删除这 ${items.length} 项吗？删除后无法恢复。`
}

/** 删除就是直接删除，没有回收站：删什么都只确认一次，确认框里写明无法恢复 */
async function deleteEntries(items: Entry[]): Promise<void> {
  if (items.length === 0) return
  const ok = await confirmDialog({ title: '删除', message: confirmDeleteText(items), danger: true, confirmText: '删除' })
  if (!ok) return
  try {
    await fsDelete(items.map((e) => e.path))
    toast(items.length > 1 ? `已删除 ${items.length} 项` : '已删除', 'success')
    exitSelect()
  } catch (err) {
    // 多项删到一半失败时，前面删掉的已经不在了：照样刷新列表，剩下的还选着，可以再试
    toast(errMsg(err), 'error')
  }
  void load()
}

function showDetails(e: Entry): void {
  void infoDialog(e.name, [
    { label: '类型', value: e.type === 'dir' ? '文件夹' : kindLabel(classify(e.name)) },
    { label: '大小', value: e.type === 'dir' ? '—' : formatSize(e.size) },
    { label: '修改时间', value: formatDate(e.mtime) },
    { label: '路径', value: '/' + e.path },
  ])
}

const canRename = computed(() => selection.value.size === 1)

function renameSelected(): void {
  const p = selectedPaths.value[0]
  const en = entries.value.find((x) => x.path === p)
  if (en) void renameEntry(en)
}

/* ---------- 单项菜单 ---------- */
const menuEntry = ref<Entry | null>(null)

interface MenuAction {
  key: string
  label: string
  icon: IconName
  danger?: boolean
}

const menuActions = computed<MenuAction[]>(() => {
  const e = menuEntry.value
  if (!e) return []
  const list: MenuAction[] = [
    e.type === 'dir' ? { key: 'open', label: '打开', icon: 'folder' } : { key: 'open', label: '预览', icon: 'eye' },
    { key: 'download', label: '下载', icon: 'download' },
    { key: 'rename', label: '重命名', icon: 'edit' },
    { key: 'copy-name', label: e.type === 'dir' ? '复制文件夹名' : '复制文件名', icon: 'copy' },
    { key: 'copy-path', label: '复制路径', icon: 'link' },
    { key: 'move', label: '移动到', icon: 'move' },
    { key: 'copy', label: '复制到', icon: 'copy' },
    { key: 'detail', label: '详情', icon: 'info' },
    { key: 'delete', label: '删除', icon: 'trash', danger: true },
  ]
  return list
})

function onMenuAction(key: string): void {
  const e = menuEntry.value
  menuEntry.value = null
  if (!e) return
  if (key === 'open') openEntry(e)
  else if (key === 'download') downloadOne(e)
  else if (key === 'rename') void renameEntry(e)
  else if (key === 'copy-name') void copyName(e)
  else if (key === 'copy-path') void copyPath(e)
  else if (key === 'move') void doMove([e.path])
  else if (key === 'copy') void doCopy([e.path])
  else if (key === 'detail') showDetails(e)
  else if (key === 'delete') void deleteEntries([e])
}

/* ---------- 顶部更多菜单 / FAB ---------- */
const moreOpen = ref(false)
const fabOpen = ref(false)

const sortOptions: Array<{ key: SortKey; label: string }> = [
  { key: 'name', label: '名称' },
  { key: 'mtime', label: '修改时间' },
  { key: 'size', label: '大小' },
]

function selectAllFromMenu(): void {
  moreOpen.value = false
  selectAllVisible()
}

const fileInputEl = ref<HTMLInputElement | null>(null)
const dirInputEl = ref<HTMLInputElement | null>(null)

onMounted(() => {
  dirInputEl.value?.setAttribute('webkitdirectory', '')
  dirInputEl.value?.setAttribute('directory', '')
})

function pickFiles(): void {
  fabOpen.value = false
  fileInputEl.value?.click()
}

function pickFolder(): void {
  fabOpen.value = false
  dirInputEl.value?.click()
}

function fabNewFolder(): void {
  fabOpen.value = false
  void newFolder()
}

function onPickFiles(e: Event): void {
  const el = e.target
  if (!(el instanceof HTMLInputElement)) return
  const files = Array.from(el.files ?? [])
  if (files.length > 0) {
    addFiles(files, dirPath.value)
    toast(files.length > 1 ? `已添加 ${files.length} 个上传任务` : '已添加上传任务')
  }
  el.value = ''
}

/* ---------- 搜索 ---------- */
const searchOpen = ref(false)
const searchInputEl = ref<HTMLInputElement | null>(null)
const q = ref('')
const searching = ref(false)
const searched = ref(false)
const results = ref<Entry[]>([])
/** 搜索结果可能不全（文件太多，到时间或到条数上限就停了） */
const resultsPartial = ref(false)

async function openSearch(): Promise<void> {
  searchOpen.value = true
  q.value = ''
  results.value = []
  resultsPartial.value = false
  searched.value = false
  await nextTick()
  searchInputEl.value?.focus()
}

function closeSearch(): void {
  searchOpen.value = false
}

// 搜索层是一种浮层：开着时按系统返回只是关掉它，还留在原来的文件夹
useOverlay(searchOpen, closeSearch)

async function doSearch(): Promise<void> {
  const kw = q.value.trim()
  if (kw === '') return
  searching.value = true
  searched.value = true
  try {
    const r = await fsSearch(kw, dirPath.value)
    results.value = r.entries
    resultsPartial.value = r.complete === false
  } catch (e) {
    toast(errMsg(e), 'error')
  } finally {
    searching.value = false
  }
}

function openResult(e: Entry): void {
  if (e.type === 'dir') {
    closeSearch()
    navigate(filesHash(e.path))
  } else {
    openPreview(e, results.value.filter((x) => x.type === 'file'))
  }
}

/* ---------- 行次要文字 / 导航 ---------- */
function subText(e: Entry): string {
  if (e.type === 'dir') return '文件夹'
  return formatSize(e.size) + ' · ' + formatDate(e.mtime)
}

function goDir(p: string): void {
  navigate(filesHash(p))
}

function goParent(): void {
  navigate(filesHash(parentOf(dirPath.value)))
}
</script>

<template>
  <div class="page">
    <!-- 顶栏 -->
    <header class="topbar">
      <template v-if="!selectMode">
        <button v-if="dirPath !== ''" class="icon-btn" aria-label="上一级" data-testid="files-back" @click="goParent">
          <Icon name="chevron-left" :size="24" />
        </button>
        <div v-else class="topbar-logo"><Icon name="cloud" :size="26" /></div>
        <h1 class="topbar-title">{{ title }}</h1>
        <button class="icon-btn" aria-label="选择" title="选择" data-testid="files-select" @click="enterSelect"><Icon name="check-circle" :size="22" /></button>
        <button class="icon-btn" aria-label="搜索" data-testid="files-search" @click="openSearch"><Icon name="search" :size="22" /></button>
        <button class="icon-btn" aria-label="更多" data-testid="files-more" @click="moreOpen = true"><Icon name="dots" :size="22" /></button>
      </template>
      <template v-else>
        <button class="icon-btn" aria-label="退出多选" data-testid="exit-select" @click="exitSelect"><Icon name="close" :size="22" /></button>
        <div class="topbar-title sel-title" data-testid="sel-count">已选 {{ selection.size }} 项</div>
        <button class="text-btn" data-testid="select-all" @click="selectAllVisible">
          {{ selection.size === visible.length && visible.length > 0 ? '取消全选' : '全选' }}
        </button>
      </template>
    </header>

    <!-- HTTP 访问提示条 -->
    <div v-if="showHttpTip" class="http-tip">
      <span>当前是 HTTP 访问，不能安装为应用。</span>
      <a class="tip-link" href="#/install">点这里查看方法</a>
      <button v-if="install.available" class="text-btn" style="height: 32px" @click="promptInstall">安装到主屏幕</button>
      <button class="icon-btn" style="width: 32px; height: 32px" aria-label="关闭提示" @click="dismissHttpTip">
        <Icon name="close" :size="16" />
      </button>
    </div>

    <!-- 面包屑 -->
    <Breadcrumb v-if="dirPath !== ''" :path="dirPath" @navigate="goDir" />

    <!-- 加载 / 错误 / 空状态 -->
    <div v-if="loading" class="skeleton-list">
      <div v-for="i in 8" :key="i" class="skeleton-row">
        <div class="sk-box" style="width: 42px; height: 42px" />
        <div style="flex: 1">
          <div class="sk-box" style="height: 14px; width: 55%; margin-bottom: 8px" />
          <div class="sk-box" style="height: 11px; width: 30%" />
        </div>
      </div>
    </div>

    <div v-else-if="errorText !== ''" class="state">
      <div class="state-ic"><Icon name="info" :size="34" /></div>
      <p>{{ errorText }}</p>
      <button class="btn btn-primary" @click="load">重试</button>
    </div>

    <div v-else-if="visible.length === 0" class="state">
      <div class="state-ic"><Icon name="folder" :size="34" /></div>
      <p>这里还没有文件</p>
      <button class="btn btn-primary" data-testid="empty-upload" @click="pickFiles">上传文件</button>
    </div>

    <!-- 列表 / 网格 -->
    <template v-else>
      <div v-if="settings.view === 'list'" class="entry-list" data-testid="file-list">
        <EntryItem
          v-for="e in visible"
          :key="e.path"
          :entry="e"
          variant="row"
          :select-mode="selectMode"
          :selected="selection.has(e.path)"
          :sub="subText(e)"
          @activate="onRowActivate"
          @select="toggleSelect(e.path)"
          @menu="menuEntry = $event"
        />
      </div>
      <div v-else class="entry-grid" data-testid="grid-view">
        <EntryItem
          v-for="e in visible"
          :key="e.path"
          :entry="e"
          variant="cell"
          :select-mode="selectMode"
          :selected="selection.has(e.path)"
          @activate="onRowActivate"
          @select="toggleSelect(e.path)"
        />
      </div>
    </template>

    <!-- 悬浮按钮 -->
    <button v-if="!selectMode && !searchOpen" class="fab" aria-label="添加" data-testid="fab-add" @click="fabOpen = true">
      <Icon name="plus" :size="26" />
    </button>

    <!-- 列表很长时回到顶部（在悬浮按钮上面） -->
    <button v-if="showBackTop && !selectMode && !searchOpen" class="back-top" aria-label="回到顶部" data-testid="back-top" @click="toTop">
      <Icon name="arrow-up" :size="22" />
    </button>

    <!-- 多选操作栏 -->
    <div v-if="selectMode" class="sel-bar">
      <button class="sel-action" data-testid="act-move" @click="doMove(selectedPaths)">
        <Icon name="move" :size="21" /><span>移动到</span>
      </button>
      <button class="sel-action" data-testid="act-copy" @click="doCopy(selectedPaths)">
        <Icon name="copy" :size="21" /><span>复制到</span>
      </button>
      <button class="sel-action" data-testid="act-download" @click="downloadSelection">
        <Icon name="download" :size="21" /><span>下载</span>
      </button>
      <button class="sel-action danger" data-testid="act-delete" @click="deleteEntries(selectedEntries)">
        <Icon name="trash" :size="21" /><span>删除</span>
      </button>
      <button class="sel-action" :disabled="!canRename" data-testid="act-rename" @click="renameSelected">
        <Icon name="edit" :size="21" /><span>重命名</span>
      </button>
    </div>

    <!-- 搜索层 -->
    <div v-if="searchOpen" class="search-layer">
      <div class="search-head">
        <div class="search-box">
          <Icon name="search" :size="18" />
          <input
            ref="searchInputEl"
            v-model="q"
            placeholder="搜索当前目录"
            enterkeyhint="search"
            data-testid="search-input"
            @keydown.enter="doSearch"
            @keydown.esc="closeSearch"
          />
        </div>
        <button class="text-btn" data-testid="search-cancel" @click="closeSearch">取消</button>
      </div>
      <div class="search-body" data-testid="search-results">
        <div v-if="searching" class="state-hint">搜索中…</div>
        <div v-else-if="!searched" class="state-hint">输入关键字，回车搜索文件名</div>
        <div v-else-if="results.length === 0" class="state-hint">
          {{ resultsPartial ? '这部分里没有找到匹配的文件' : '没有找到匹配的文件' }}
        </div>
        <template v-else>
          <div class="search-count" data-testid="search-count">找到 {{ results.length }} 项</div>
          <EntryItem
            v-for="e in results"
            :key="e.path"
            :entry="e"
            variant="row"
            :sub="parentOf(e.path) === '' ? '家庭网盘' : parentOf(e.path)"
            :more="false"
            @activate="openResult"
          />
        </template>
        <div v-if="resultsPartial && !searching && searched" class="state-hint" data-testid="search-partial">
          文件太多，只搜索了一部分，结果可能不全。可以进到具体的文件夹里再搜。
        </div>
      </div>
    </div>

    <!-- 隐藏的上传输入 -->
    <input ref="fileInputEl" type="file" multiple class="visually-hidden" data-testid="upload-file-input" @change="onPickFiles" />
    <input ref="dirInputEl" type="file" multiple class="visually-hidden" data-testid="upload-folder-input" @change="onPickFiles" />

    <!-- FAB 菜单 -->
    <BottomSheet :open="fabOpen" title="添加" @close="fabOpen = false">
      <button class="sheet-item" data-testid="fab-upload-file" @click="pickFiles">
        <span class="sheet-ic"><Icon name="upload" :size="20" /></span>上传文件
      </button>
      <button class="sheet-item" data-testid="fab-upload-folder" @click="pickFolder">
        <span class="sheet-ic"><Icon name="upload-folder" :size="20" /></span>上传文件夹
      </button>
      <button class="sheet-item" data-testid="fab-new-folder" @click="fabNewFolder">
        <span class="sheet-ic"><Icon name="new-folder" :size="20" /></span>新建文件夹
      </button>
      <button class="sheet-item" data-testid="fab-new-file" @click="newFile">
        <span class="sheet-ic"><Icon name="file" :size="20" /></span>新建文件
      </button>
    </BottomSheet>

    <!-- 单项菜单 -->
    <BottomSheet :open="menuEntry !== null" :title="menuEntry?.name" @close="menuEntry = null">
      <button
        v-for="a in menuActions"
        :key="a.key"
        class="sheet-item"
        :class="{ danger: a.danger }"
        :data-testid="'menu-' + a.key"
        @click="onMenuAction(a.key)"
      >
        <span class="sheet-ic"><Icon :name="a.icon" :size="20" /></span>{{ a.label }}
      </button>
    </BottomSheet>

    <!-- 更多菜单（排序 / 视图 / 全选） -->
    <BottomSheet :open="moreOpen" title="更多" @close="moreOpen = false">
      <div class="sheet-section">排序方式</div>
      <button v-for="o in sortOptions" :key="o.key" class="sheet-row" :data-testid="'sort-' + o.key" @click="setSort(o.key)">
        <span>{{ o.label }}</span>
        <span class="row-check"><Icon v-if="settings.sort === o.key" name="check" :size="18" /></span>
      </button>
      <div class="sheet-section">顺序</div>
      <div class="seg">
        <button :class="{ active: settings.order === 'asc' }" data-testid="order-asc" @click="setOrder('asc')">升序</button>
        <button :class="{ active: settings.order === 'desc' }" data-testid="order-desc" @click="setOrder('desc')">降序</button>
      </div>
      <div class="sheet-section">视图</div>
      <div class="seg">
        <button :class="{ active: settings.view === 'list' }" data-testid="view-list" @click="setView('list')">列表</button>
        <button :class="{ active: settings.view === 'grid' }" data-testid="view-grid" @click="setView('grid')">网格</button>
      </div>
      <div class="sheet-divider" />
      <button class="sheet-row" data-testid="select-all-menu" @click="selectAllFromMenu">
        <span class="sheet-ic"><Icon name="check-circle" :size="20" /></span>全选
      </button>
    </BottomSheet>
  </div>
</template>
