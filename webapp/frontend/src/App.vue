<script setup lang="ts">
import { computed, onMounted, onUnmounted, watchEffect } from 'vue'
import type { Component } from 'vue'
import { replaceHash, route } from './router'
import type { RouteName } from './router'
import { refreshSession, session } from './stores/session'
import { initTheme } from './stores/settings'
import { hasActiveUploads } from './stores/uploads'
import { isStandalone } from './utils/pwa'
import AppNav from './components/AppNav.vue'
import DialogHost from './components/DialogHost.vue'
import PreviewHost from './components/PreviewHost.vue'
import ToastHost from './components/ToastHost.vue'
import UploadPanel from './components/UploadPanel.vue'
import FilesView from './views/FilesView.vue'
import InstallView from './views/InstallView.vue'
import LoginView from './views/LoginView.vue'
import RecentView from './views/RecentView.vue'
import SettingsView from './views/SettingsView.vue'
import TrashView from './views/TrashView.vue'

const VIEWS: Record<Exclude<RouteName, 'login'>, Component> = {
  files: FilesView,
  recent: RecentView,
  trash: TrashView,
  settings: SettingsView,
  install: InstallView,
}

const view = computed<Component>(() => VIEWS[route.name === 'login' ? 'files' : route.name])

// 登录守卫：未登录只允许留在登录页；已登录访问登录页则跳到文件页
watchEffect(() => {
  if (!session.checked) return
  if (!session.loggedIn && route.name !== 'login') {
    replaceHash('#/login')
  } else if (session.loggedIn && route.name === 'login') {
    replaceHash('#/files')
  }
})

function onBeforeUnload(e: BeforeUnloadEvent): void {
  if (hasActiveUploads.value) {
    e.preventDefault()
    e.returnValue = ''
  }
}

onMounted(() => {
  initTheme()
  void refreshSession()
  window.addEventListener('beforeunload', onBeforeUnload)
})

onUnmounted(() => {
  window.removeEventListener('beforeunload', onBeforeUnload)
})
</script>

<template>
  <!-- 启动检查中 -->
  <div v-if="!session.checked" class="splash">
    <div class="splash-logo">
      <svg width="34" height="34" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 18.5h9.5a4 4 0 0 0 .7-7.95A6.2 6.2 0 0 0 5.1 9.2 4.3 4.3 0 0 0 7 18.5z" /></svg>
    </div>
    <div class="splash-text">家庭网盘</div>
  </div>

  <!-- 未登录：只渲染登录页 -->
  <LoginView v-else-if="!session.loggedIn" />

  <!-- 已登录：应用外壳 -->
  <template v-else>
    <div class="app-shell" :class="{ 'is-standalone': isStandalone() }">
      <AppNav />
      <main class="app-main">
        <component :is="view" />
      </main>
    </div>
    <UploadPanel />
    <PreviewHost />
    <DialogHost />
  </template>

  <ToastHost />
</template>
