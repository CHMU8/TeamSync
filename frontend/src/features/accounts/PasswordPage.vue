<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElAlert, ElButton, ElForm, ElFormItem, ElInput } from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { changeMyPassword } from './api'

const router = useRouter()
const auth = useAuthStore()
const form = reactive({ currentPassword: '', newPassword: '', confirmPassword: '' })
const busy = ref(false)
const error = ref('')
useVisibleErrors(error)
async function save() {
  if (busy.value) return
  if (form.newPassword !== form.confirmPassword) {
    error.value = '两次输入的新密码不一致'
    return
  }
  if (form.newPassword.length < 6 || new globalThis.TextEncoder().encode(form.newPassword).length > 72) {
    error.value = '新密码至少 6 位，且不超过 72 字节'
    return
  }
  busy.value = true
  error.value = ''
  try {
    await changeMyPassword(form.currentPassword, form.newPassword)
    Object.assign(form, { currentPassword: '', newPassword: '', confirmPassword: '' })
    auth.invalidate()
    await router.replace({ name: 'login', query: { passwordChanged: '1' } })
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">ACCOUNT SECURITY</span>
        <h1>修改密码</h1>
        <p class="muted">修改成功后，所有已登录设备都需要用新密码重新登录。</p>
      </div>
    </div>
    <div class="detail-panel narrow-panel">
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
      <ElForm label-position="top" @submit.prevent="save">
        <ElFormItem label="当前密码"
          ><ElInput
            v-model="form.currentPassword"
            type="password"
            show-password
            autocomplete="current-password"
            :disabled="busy"
        /></ElFormItem>
        <ElFormItem label="新密码"
          ><ElInput
            v-model="form.newPassword"
            type="password"
            show-password
            autocomplete="new-password"
            :disabled="busy"
        /></ElFormItem>
        <ElFormItem label="再次输入新密码"
          ><ElInput
            v-model="form.confirmPassword"
            type="password"
            show-password
            autocomplete="new-password"
            :disabled="busy"
        /></ElFormItem>
        <ElButton type="primary" native-type="submit" :loading="busy">保存新密码</ElButton>
      </ElForm>
    </div>
  </section>
</template>
