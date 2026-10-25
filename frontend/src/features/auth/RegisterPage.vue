<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElButton, ElForm, ElFormItem, ElInput } from 'element-plus'
import AuthStory from './AuthStory.vue'
import { loginDestination } from './redirect'
import { errorMessage, post } from '../../shared/http'

const router = useRouter()
const route = useRoute()
const form = reactive({ username: '', displayName: '', password: '', confirmPassword: '' })
const busy = ref(false)
const error = ref('')
useVisibleErrors(error)

async function submit() {
  if (busy.value) return
  const username = form.username.trim().toLowerCase()
  if (!/^[a-z0-9]{3,64}$/.test(username)) {
    error.value = '用户名需为 3 至 64 位字母或数字'
    return
  }
  if (!form.displayName.trim() || form.displayName.trim().length > 100) {
    error.value = '姓名应为 1 至 100 个字符'
    return
  }
  if (form.password.length < 6 || new globalThis.TextEncoder().encode(form.password).length > 72) {
    error.value = '密码至少 6 位，且不超过 72 字节'
    return
  }
  if (form.password !== form.confirmPassword) {
    error.value = '两次输入的密码不一致'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await post('/auth/register', {
      username,
      displayName: form.displayName.trim(),
      password: form.password,
    })
    form.password = ''
    form.confirmPassword = ''
    await router.replace({
      name: 'login',
      query: { registered: '1', redirect: loginDestination(route.query.redirect) },
    })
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
      <div class="login-card register-card">
        <span class="eyebrow">加入合拍</span>
        <h2>创建你的账号</h2>
        <p class="muted">注册后可通过经理提供的申请链接申请加入项目，由经理确认项目角色。</p>
        <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
        <ElForm label-position="top" @submit.prevent="submit">
          <ElFormItem label="用户名">
            <ElInput
              v-model="form.username"
              name="username"
              autocomplete="username"
              maxlength="64"
              placeholder="3 至 64 位字母或数字"
              size="large"
              :disabled="busy"
            />
          </ElFormItem>
          <ElFormItem label="姓名">
            <ElInput
              v-model="form.displayName"
              name="displayName"
              autocomplete="name"
              maxlength="100"
              placeholder="你的姓名或常用称呼"
              size="large"
              :disabled="busy"
            />
          </ElFormItem>
          <ElFormItem label="密码">
            <ElInput
              v-model="form.password"
              name="password"
              type="password"
              show-password
              autocomplete="new-password"
              placeholder="至少 6 位，可以只用数字"
              size="large"
              :disabled="busy"
            />
          </ElFormItem>
          <ElFormItem label="确认密码">
            <ElInput
              v-model="form.confirmPassword"
              name="confirmPassword"
              type="password"
              show-password
              autocomplete="new-password"
              placeholder="再次输入密码"
              size="large"
              :disabled="busy"
            />
          </ElFormItem>
          <ElButton type="primary" size="large" native-type="submit" :loading="busy" class="login-submit"
            >注册账号</ElButton
          >
        </ElForm>
        <p class="login-help">
          已有账号？<RouterLink
            :to="{ path: '/login', query: { redirect: loginDestination(route.query.redirect) } }"
            >返回登录</RouterLink
          >
        </p>
      </div>
    </section>
  </main>
</template>
