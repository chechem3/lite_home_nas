<script setup lang="ts">
import { ref } from 'vue'
import { ApiError } from '../api/http'
import { login } from '../stores/session'
import Icon from '../components/Icon.vue'

const password = ref('')
const loading = ref(false)
const error = ref('')

async function submit(): Promise<void> {
  const pw = password.value
  if (pw === '' || loading.value) return
  loading.value = true
  error.value = ''
  try {
    await login(pw)
    // 成功后由 App 的登录守卫跳转到文件页
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) error.value = '密码不正确'
    else error.value = e instanceof Error && e.message ? e.message : '登录失败，请稍后重试'
    password.value = ''
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <div class="login-card">
      <div class="login-logo"><Icon name="cloud" :size="34" /></div>
      <h1 class="login-title">家庭网盘</h1>
      <p class="login-sub">家庭局域网文件服务</p>
      <form @submit.prevent="submit">
        <input
          v-model="password"
          type="password"
          class="login-input"
          placeholder="请输入访问密码"
          autocomplete="current-password"
          data-testid="login-password"
          autofocus
        />
        <div class="login-err" data-testid="login-error">{{ error }}</div>
        <button type="submit" class="btn btn-primary login-btn" data-testid="login-submit" :disabled="loading || password === ''">
          {{ loading ? '登录中…' : '登录' }}
        </button>
      </form>
    </div>
  </div>
</template>

<style scoped>
.login-page {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  padding-top: calc(env(safe-area-inset-top) + 24px);
}

.login-card {
  width: 100%;
  max-width: 340px;
  background: var(--card);
  border-radius: 18px;
  padding: 30px 24px 26px;
  box-shadow: var(--shadow);
}

.login-logo {
  width: 64px;
  height: 64px;
  border-radius: 20px;
  background: var(--primary);
  color: #fff;
  display: flex;
  align-items: center;
  justify-content: center;
  margin: 0 auto 14px;
}

.login-title {
  text-align: center;
  font-size: 20px;
  font-weight: 700;
}

.login-sub {
  text-align: center;
  color: var(--text-2);
  font-size: 13px;
  margin: 4px 0 22px;
}

.login-input {
  width: 100%;
  height: 46px;
  border-radius: 12px;
  border: 1px solid var(--border);
  background: var(--bg);
  padding: 0 14px;
  font-size: 15px;
  color: var(--text);
  outline: none;
}

.login-input:focus {
  border-color: var(--primary);
}

.login-err {
  color: var(--danger);
  font-size: 13px;
  margin-top: 10px;
  text-align: center;
  min-height: 20px;
}

.login-btn {
  width: 100%;
  margin-top: 6px;
}
</style>
