<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElButton, ElForm, ElFormItem, ElInput } from 'element-plus'
import { useAuthStore } from './store'
import AuthStory from './AuthStory.vue'
import { loginDestination } from './redirect'
import { errorMessage } from '../../shared/http'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const form = reactive({ username: '', password: '' })
const busy = ref(false)
const error = ref(route.query.unavailable ? '暂时无法连接服务，请稍后重试' : '')
useVisibleErrors(error)
const notice = ref(
  route.query.registered
    ? '注册成功，请登录；可使用经理提供的申请链接加入项目。'
    : route.query.passwordChanged
      ? '密码已更新，请使用新密码登录。'
      : '',
)
async function submit() {
  if (busy.value) return
  if (!form.username.trim() || !form.password) {
    error.value = '请输入用户名和密码'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await auth.login(form.username, form.password)
    await router.replace(loginDestination(route.query.redirect))
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <AuthStory />
    <section class="login-form-section">
      <div class="login-card">
        <span class="eyebrow">欢迎回来</span>
        <h2>登录你的工作空间</h2>
        <p class="muted">使用你的账号继续协作。</p>
        <ElAlert
          v-if="notice"
          :title="notice"
          type="success"
          :closable="false"
          show-icon
          class="form-alert"
        />
        <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
        <ElForm label-position="top" @submit.prevent="submit">
          <ElFormItem label="用户名"
            ><ElInput
              v-model="form.username"
              name="username"
              autocomplete="username"
              placeholder="请输入用户名"
              size="large"
              :disabled="busy"
          /></ElFormItem>
          <ElFormItem label="密码"
            ><ElInput
              v-model="form.password"
              name="password"
              type="password"
              show-password
              autocomplete="current-password"
              placeholder="请输入密码"
              size="large"
              :disabled="busy"
          /></ElFormItem>
          <ElButton type="primary" size="large" native-type="submit" :loading="busy" class="login-submit"
            >进入工作空间</ElButton
          >
        </ElForm>
        <p class="login-help">
          还没有账号？<RouterLink
            :to="{ path: '/register', query: { redirect: loginDestination(route.query.redirect) } }"
            >立即注册</RouterLink
          >
        </p>
      </div>
    </section>
  </main>
</template>
