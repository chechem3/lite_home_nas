<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { fsUsage } from '../api/fs'
import { errMsg } from '../api/http'
import { logout, session } from '../stores/session'
import { setTheme, settings } from '../stores/settings'
import type { ThemeMode } from '../stores/settings'
import { toast } from '../stores/toast'
import { install, promptInstall } from '../utils/pwa'
import { formatSize, formatPercent } from '../utils/format'
import Icon from '../components/Icon.vue'

const usage = ref<{ total: number; used: number; free: number; available: boolean } | null>(null)
const usageError = ref('')

async function loadUsage(): Promise<void> {
  usageError.value = ''
  try {
    usage.value = await fsUsage()
  } catch (e) {
    usageError.value = errMsg(e)
  }
}

onMounted(loadUsage)

const usedPercent = computed(() => {
  const u = usage.value
  if (!u || u.total <= 0) return 0
  return Math.min(1, u.used / u.total)
})

const themeOptions: Array<{ value: ThemeMode; label: string }> = [
  { value: 'system', label: '跟随系统' },
  { value: 'light', label: '浅色' },
  { value: 'dark', label: '深色' },
]

async function doLogout(): Promise<void> {
  await logout()
  toast('已退出登录', 'success')
  // App 的登录守卫会自动跳到登录页
}

function onInstall(): void {
  void promptInstall()
}
</script>

<template>
  <div class="page">
    <header class="topbar">
      <div class="topbar-logo"><Icon name="sliders" :size="24" /></div>
      <h1 class="topbar-title">设置</h1>
    </header>

    <!-- 存储空间 -->
    <div class="set-title">存储空间</div>
    <div class="card set-card" data-testid="settings-usage">
      <div class="set-row" style="min-height: auto; padding: 14px 0; display: block">
        <template v-if="usageError">
          <span class="set-sub">{{ usageError }}</span>
        </template>
        <template v-else-if="usage">
          <div v-if="!usage.available" class="set-sub" style="margin-bottom: 8px">存储暂不可用</div>
          <div class="set-label" style="margin-bottom: 8px">
            已用 {{ formatSize(usage.used) }} / 共 {{ formatSize(usage.total) }}
            <span class="set-sub">（剩余 {{ formatSize(usage.free) }}）</span>
          </div>
          <div class="usage-bar"><div class="usage-fill" :style="{ width: formatPercent(usedPercent) }" /></div>
        </template>
        <template v-else>
          <span class="set-sub">加载中…</span>
        </template>
      </div>
    </div>

    <!-- 账号 -->
    <div class="set-title">账号</div>
    <div class="card set-card">
      <div class="set-row">
        <div class="set-label">当前用户</div>
        <div class="set-value">{{ session.user || '—' }}</div>
      </div>
      <div v-if="session.passwordRequired" class="set-row">
        <div class="set-label">退出登录</div>
        <button class="btn" style="height: 36px; padding: 0 14px" data-testid="logout-btn" @click="doLogout">退出</button>
      </div>
      <div v-else class="set-row">
        <div class="set-label">登录密码</div>
        <div class="set-value" data-testid="settings-no-password">未设置，打开就能用</div>
      </div>
    </div>

    <!-- 安装到主屏幕 -->
    <div class="set-title">安装到主屏幕</div>
    <div class="card set-card">
      <div class="set-row">
        <div class="set-label">
          把网盘装到手机桌面
          <div class="set-sub">像 App 一样全屏打开，支持离线外壳</div>
        </div>
        <button v-if="install.available" class="btn btn-primary" style="height: 36px; padding: 0 14px" @click="onInstall">
          安装
        </button>
        <a v-else class="btn" style="height: 36px; padding: 0 14px" href="#/install">查看方法</a>
      </div>
    </div>

    <!-- 连接方式 -->
    <div class="set-title">连接方式</div>
    <div class="card set-card">
      <div class="set-row">
        <div class="set-label">
          <template v-if="session.https">
            <Icon name="lock" :size="15" /> 已通过 HTTPS 连接
            <div class="set-sub">可安全安装证书并添加到主屏幕</div>
          </template>
          <template v-else>
            <Icon name="info" :size="15" /> 当前为 HTTP 连接
            <div class="set-sub">不能安装为应用，部分浏览器功能受限；建议配置 HTTPS 并安装证书</div>
          </template>
        </div>
        <a class="btn" style="height: 36px; padding: 0 14px" href="#/install">详情</a>
      </div>
    </div>

    <!-- 外观 -->
    <div class="set-title">外观</div>
    <div class="card set-card">
      <div class="set-row">
        <div class="set-label">深色模式</div>
      </div>
      <div class="seg" style="margin: 4px 0 12px">
        <button
          v-for="o in themeOptions"
          :key="o.value"
          :class="{ active: settings.theme === o.value }"
          @click="setTheme(o.value)"
        >
          {{ o.label }}
        </button>
      </div>
    </div>

    <!-- 关于 -->
    <div class="set-title">关于</div>
    <div class="card set-card">
      <div class="set-row">
        <div class="set-label">版本</div>
        <div class="set-value" data-testid="settings-version">{{ session.version || '—' }}</div>
      </div>
    </div>
  </div>
</template>
