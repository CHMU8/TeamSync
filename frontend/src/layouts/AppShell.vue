<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElAlert, ElAvatar, ElButton } from 'element-plus'
import { useAuthStore } from '../features/auth/store'
import { errorMessage } from '../shared/http'
const auth = useAuthStore()
const router = useRouter()
const error = ref('')
const busy = ref(false)
async function logout() {
  busy.value = true
  try {
    await auth.logout()
    await router.replace('/login')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="app-frame">
    <aside class="sidebar">
      <RouterLink class="brand" to="/projects"
        ><span class="brand-mark" aria-hidden="true">合</span
        ><span>合拍 <small>TeamSync</small></span></RouterLink
      >
      <p class="sidebar-label">协作空间</p>
      <nav aria-label="主导航">
        <RouterLink to="/projects" class="nav-item"><span aria-hidden="true">◫</span> 项目空间</RouterLink>
        <RouterLink v-if="auth.user?.platformAdmin" to="/users" class="nav-item"
          ><span aria-hidden="true">♧</span> 成员账号</RouterLink
        >
      </nav>
      <div class="sidebar-foot">信息同步 · 责任清晰 · 交付有序</div>
    </aside>
    <div class="main-frame">
      <header class="topbar">
        <span>团队协作</span>
        <div class="account-bar">
          <ElAvatar :size="30">{{ Array.from(auth.user?.displayName || '合')[0] }}</ElAvatar
          ><span>{{ auth.user?.displayName }}</span
          ><RouterLink to="/settings/password" class="account-link">修改密码</RouterLink
          ><ElButton text :loading="busy" @click="logout">退出登录</ElButton>
        </div>
      </header>
      <main class="page-content">
        <ElAlert v-if="error" :title="error" type="error" show-icon @close="error = ''" /><RouterView />
      </main>
    </div>
  </div>
</template>
