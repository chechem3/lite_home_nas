<script setup lang="ts">
import { computed } from 'vue'
import { CA_CERT_URL } from '../api/urls'
import { filesHash, navigate } from '../router'
import { install, isIos, isStandalone, promptInstall } from '../utils/pwa'
import Icon from '../components/Icon.vue'

const ios = isIos()

// 把当前平台的小节排在前面
const iosFirst = ios

function goBack(): void {
  if (history.length > 1) history.back()
  else navigate(filesHash(''))
}

async function onInstall(): Promise<void> {
  await promptInstall()
}

const androidSteps: string[] = [
  '使用 Chrome 或 Edge 浏览器打开本页面（需要 HTTPS 地址）',
  '点右上角菜单（⋮）',
  '选择「安装应用」或「添加到主屏幕」',
  '在弹出的确认框里点「安装」',
]

const iosSteps: string[] = [
  '用 Safari 浏览器打开本页面',
  '点底部中间的「分享」按钮（方框加向上箭头）',
  '在菜单里选择「添加到主屏幕」',
  '点右上角「添加」完成安装',
]

const certIosSteps: string[] = [
  '点下方「下载证书」按钮，下载描述文件',
  '打开「设置」→「通用」→「VPN与设备管理」（旧版本叫「描述文件」）',
  '选中下载的描述文件，点「安装」',
  '再到「设置」→「通用」→「关于本机」→「证书信任设置」，打开对应根证书的完全信任',
]

const certAndroidSteps: string[] = [
  '点下方「下载证书」按钮，把证书文件保存到手机',
  '打开「设置」→「安全」→「更多安全设置」→「加密与凭据」→「安装证书」→「CA 证书」',
  '选择刚下载的证书文件完成安装',
  '不同品牌的手机菜单名称略有差异，可在设置里搜索「安装证书」',
]

const showStandaloneTip = computed(() => isStandalone())
</script>

<template>
  <div class="page">
    <header class="topbar">
      <button class="icon-btn" aria-label="返回" @click="goBack"><Icon name="chevron-left" :size="24" /></button>
      <h1 class="topbar-title">安装与证书</h1>
    </header>

    <div v-if="showStandaloneTip" class="http-tip">
      <Icon name="check-circle" :size="18" />
      <span>当前已是以独立应用方式运行，无需再次安装。</span>
    </div>

    <!-- 安装到主屏幕 -->
    <div class="set-title">安装到主屏幕</div>
    <div class="card set-card">
      <div v-if="install.available" class="set-row" style="display: block; padding: 14px 0">
        <div class="set-label" style="margin-bottom: 10px">你的浏览器支持一键安装：</div>
        <button class="btn btn-primary" @click="onInstall">安装到主屏幕</button>
      </div>
      <template v-else>
        <div v-if="!iosFirst" class="set-row" style="display: block; padding: 14px 0">
          <div class="set-label" style="margin-bottom: 4px">安卓（Chrome / Edge）</div>
          <ol class="steps">
            <li v-for="(s, i) in androidSteps" :key="i">{{ s }}</li>
          </ol>
          <p class="set-sub" style="margin-top: 6px">
            前提：必须用 HTTPS 地址访问，并且已经在系统里安装并信任了 NAS 的 CA 证书；否则浏览器不会出现安装入口。
          </p>
        </div>
        <div class="set-row" style="display: block; padding: 14px 0; border-bottom: none">
          <div class="set-label" style="margin-bottom: 4px">iPhone / iPad（Safari）</div>
          <ol class="steps">
            <li v-for="(s, i) in iosSteps" :key="i">{{ s }}</li>
          </ol>
        </div>
      </template>
    </div>

    <!-- 安装证书 -->
    <div class="set-title">安装 CA 证书（首次使用 HTTPS 需要一次）</div>
    <div class="card set-card">
      <div class="set-row" style="display: block; padding: 14px 0">
        <div class="set-label" style="margin-bottom: 4px">iPhone / iPad</div>
        <ol class="steps">
          <li v-for="(s, i) in certIosSteps" :key="i">{{ s }}</li>
        </ol>
      </div>
      <div class="set-row" style="display: block; padding: 14px 0">
        <div class="set-label" style="margin-bottom: 4px">安卓</div>
        <ol class="steps">
          <li v-for="(s, i) in certAndroidSteps" :key="i">{{ s }}</li>
        </ol>
      </div>
      <div class="set-row" style="border-bottom: none; padding-bottom: 14px">
        <a class="btn btn-primary" :href="CA_CERT_URL" download="lubancat-nas-ca.crt">下载证书</a>
        <span class="set-sub">证书只与本 NAS 对应，配置一次即可</span>
      </div>
    </div>
  </div>
</template>
