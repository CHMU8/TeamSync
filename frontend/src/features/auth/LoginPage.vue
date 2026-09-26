<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElButton, ElForm, ElFormItem, ElInput } from 'element-plus'
import { useAuthStore } from './store'
import { errorMessage } from '../../shared/http'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()
const form = reactive({ username: '', password: '' })
const busy = ref(false)
const error = ref(route.query.unavailable ? '暂时无法连接服务，请稍后重试' : '')
const notice = ref(route.query.passwordChanged ? '密码已更新，请使用新密码登录。' : '')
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
    await router.replace('/projects')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-story">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">合</span><span>合拍 <small>TeamSync</small></span>
      </div>
      <div class="story-body">
        <span class="eyebrow">让团队更合拍</span>
        <h1>让信息同步，<br />让协作向前。</h1>
        <p>把需求、设计、研发与测试连接在同一个项目空间，让每一份交付都有清晰的依据。</p>
        <div class="role-ribbon"><span>产品</span><span>设计</span><span>研发</span><span>测试</span></div>
      </div>
      <span class="story-footer">合拍团队协作平台</span>
    </section>
    <section class="login-form-section">
      <div class="login-card">
        <span class="eyebrow">欢迎回来</span>
        <h2>登录你的工作空间</h2>
        <p class="muted">使用团队分配的账号继续协作。</p>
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
        <p class="login-help">还没有账号？请联系平台管理员。</p>
      </div>
    </section>
  </main>
</template>
