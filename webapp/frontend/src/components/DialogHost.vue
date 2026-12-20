<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import type { Entry } from '../types'
import { fsList } from '../api/fs'
import { errMsg } from '../api/http'
import { cancelDialog, closeDialog, dialog } from '../stores/ui'
import { useOverlay } from '../utils/overlayHistory'
import { baseName, parentOf, segmentsOf } from '../utils/path'
import { splitExt } from '../utils/naming'
import FileIcon from './FileIcon.vue'
import Icon from './Icon.vue'

const inputEl = ref<HTMLInputElement | null>(null)
const input = ref('')

// 对话框是一种浮层：开着时按系统返回等于点“取消”，页面不动
useOverlay(
  () => dialog.value !== null,
  () => cancelDialog()
)

// 文件夹选择器状态
const fpPath = ref('')
const fpDirs = ref<Entry[]>([])
const fpLoading = ref(false)
const fpError = ref('')

watch(dialog, async (d) => {
  if (!d) return
  if (d.kind === 'prompt') {
    input.value = d.initial
    await nextTick()
    inputEl.value?.focus()
    // 重命名时只选中原名、不选扩展名：直接输入就是换名字，不会顺手把扩展名也去掉
    const end = d.select === 'base' ? splitExt(input.value).base.length : input.value.length
    inputEl.value?.setSelectionRange(0, end)
  } else if (d.kind === 'folder') {
    fpPath.value = ''
    fpDirs.value = []
    void loadDirs('')
  }
})

async function loadDirs(path: string): Promise<void> {
  fpLoading.value = true
  fpError.value = ''
  try {
    const r = await fsList(path)
    fpDirs.value = r.entries.filter((e) => e.type === 'dir')
  } catch (e) {
    fpError.value = errMsg(e)
  } finally {
    fpLoading.value = false
  }
}

function resolveConfirm(ok: boolean): void {
  const d = dialog.value
  if (!d || d.kind !== 'confirm') return
  d.resolve(ok)
  closeDialog()
}

function resolvePrompt(ok: boolean): void {
  const d = dialog.value
  if (!d || d.kind !== 'prompt') return
  const v = input.value.trim()
  d.resolve(ok && v !== '' ? v : null)
  closeDialog()
}

function closeInfo(): void {
  const d = dialog.value
  if (!d || d.kind !== 'info') return
  d.resolve()
  closeDialog()
}

function chooseFolder(): void {
  const d = dialog.value
  if (!d || d.kind !== 'folder') return
  d.resolve(fpPath.value)
  closeDialog()
}

function cancelFolder(): void {
  const d = dialog.value
  if (!d || d.kind !== 'folder') return
  d.resolve(null)
  closeDialog()
}

function fpUp(): void {
  const p = parentOf(fpPath.value)
  fpPath.value = p
  void loadDirs(p)
}

function fpEnter(e: Entry): void {
  fpPath.value = e.path
  void loadDirs(e.path)
}

interface FpCrumb {
  label: string
  path: string
}

function fpCrumbs(): FpCrumb[] {
  const list: FpCrumb[] = [{ label: '家庭网盘', path: '' }]
  let acc = ''
  for (const seg of segmentsOf(fpPath.value)) {
    acc = acc === '' ? seg : acc + '/' + seg
    list.push({ label: seg, path: acc })
  }
  return list
}

function fpJump(p: string): void {
  fpPath.value = p
  void loadDirs(p)
}
</script>

<template>
  <Teleport to="body">
    <Transition name="fade" :duration="{ enter: 220, leave: 200 }">
      <div v-if="dialog" class="dlg-mask" @click.self="resolveConfirm(false)">
        <div class="dlg-card" role="dialog" aria-modal="true">
          <!-- 确认 -->
          <template v-if="dialog.kind === 'confirm'">
            <div class="dlg-title">{{ dialog.title }}</div>
            <p class="dlg-msg" data-testid="dlg-msg">{{ dialog.message }}</p>
            <div class="dlg-actions">
              <button class="btn" data-testid="dlg-cancel" @click="resolveConfirm(false)">{{ dialog.cancelText }}</button>
              <button class="btn" :class="dialog.danger ? 'btn-danger' : 'btn-primary'" data-testid="dlg-confirm" @click="resolveConfirm(true)">
                {{ dialog.confirmText }}
              </button>
            </div>
          </template>

          <!-- 输入 -->
          <template v-else-if="dialog.kind === 'prompt'">
            <div class="dlg-title">{{ dialog.title }}</div>
            <p v-if="dialog.label" class="dlg-msg">{{ dialog.label }}</p>
            <input
              ref="inputEl"
              v-model="input"
              class="dlg-input"
              :placeholder="dialog.placeholder"
              enterkeyhint="done"
              data-testid="dlg-input"
              @keydown.enter.prevent="resolvePrompt(true)"
              @keydown.esc="resolvePrompt(false)"
            />
            <div class="dlg-actions">
              <button class="btn" data-testid="dlg-cancel" @click="resolvePrompt(false)">取消</button>
              <button class="btn btn-primary" :disabled="input.trim() === ''" data-testid="dlg-confirm" @click="resolvePrompt(true)">
                {{ dialog.confirmText }}
              </button>
            </div>
          </template>

          <!-- 只读信息 -->
          <template v-else-if="dialog.kind === 'info'">
            <div class="dlg-title">{{ dialog.title }}</div>
            <div class="dlg-info-list">
              <div v-for="line in dialog.lines" :key="line.label" class="dlg-info-row">
                <span class="dlg-info-label">{{ line.label }}</span>
                <span class="dlg-info-val">{{ line.value }}</span>
              </div>
            </div>
            <div class="dlg-actions">
              <button class="btn btn-primary" data-testid="dlg-close" @click="closeInfo">关闭</button>
            </div>
          </template>

          <!-- 文件夹选择 -->
          <template v-else-if="dialog.kind === 'folder'">
            <div class="dlg-title">{{ dialog.title }}</div>
            <div class="fp-path">
              <button class="crumb" aria-label="上一级" @click="fpUp"><Icon name="chevron-left" :size="14" /></button>
              <template v-for="(c, i) in fpCrumbs()" :key="c.path">
                <button class="crumb" @click="fpJump(c.path)">{{ c.label }}</button>
                <span v-if="i < fpCrumbs().length - 1" class="crumb-sep">›</span>
              </template>
            </div>
            <div class="fp-list" data-testid="fp-list">
              <div v-if="fpLoading" class="state-hint">加载中…</div>
              <div v-else-if="fpError" class="state-hint">{{ fpError }}</div>
              <div v-else-if="fpDirs.length === 0" class="state-hint">此目录下没有子文件夹</div>
              <div
                v-for="d in fpDirs"
                v-else
                :key="d.path"
                class="entry-row"
                data-testid="fp-item"
                @click="fpEnter(d)"
              >
                <FileIcon kind="dir" :size="36" />
                <div class="row-main">
                  <div class="row-name">{{ baseName(d.path) }}</div>
                </div>
                <Icon name="chevron-right" :size="18" />
              </div>
            </div>
            <div class="fp-actions">
              <button class="btn" data-testid="fp-cancel" @click="cancelFolder">取消</button>
              <button class="btn btn-primary" data-testid="fp-choose" @click="chooseFolder">{{ dialog.actionText }}</button>
            </div>
          </template>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
