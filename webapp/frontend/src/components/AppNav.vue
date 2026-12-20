<script setup lang="ts">
import { filesHash, navigate, route } from '../router'
import type { RouteName } from '../router'
import Icon from './Icon.vue'
import type { IconName } from './Icon.vue'

interface NavItem {
  name: Exclude<RouteName, 'login'>
  label: string
  icon: IconName
}

// 底部只有“文件”和“设置”两项。“最近”和“回收站”出于隐私去掉了。
const items: NavItem[] = [
  { name: 'files', label: '文件', icon: 'folder' },
  { name: 'settings', label: '设置', icon: 'sliders' },
]

function go(item: NavItem): void {
  if (item.name === 'files') {
    navigate(filesHash(route.name === 'files' ? route.path : ''))
  } else {
    navigate('#/' + item.name)
  }
}
</script>

<template>
  <nav class="app-nav">
    <div class="nav-brand">
      <span class="nav-logo"><Icon name="cloud" :size="20" /></span>
      <span>家庭网盘</span>
    </div>
    <button
      v-for="it in items"
      :key="it.name"
      class="nav-item"
      :class="{ active: route.name === it.name }"
      :data-testid="'nav-' + it.name"
      @click="go(it)"
    >
      <Icon :name="it.icon" :size="22" />
      <span class="nav-label">{{ it.label }}</span>
    </button>
  </nav>
</template>
