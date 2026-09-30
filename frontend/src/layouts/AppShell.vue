<script setup lang="ts">
import { useVisibleErrors } from '../shared/useVisibleErrors'
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElAvatar, ElButton } from 'element-plus'
import { useAuthStore } from '../features/auth/store'
import { errorMessage } from '../shared/http'
import { getInboxCounts } from '../features/inbox/api'
import AppIcon from '../shared/AppIcon.vue'
import ProjectSidebarTree from '../features/projects/ProjectSidebarTree.vue'
const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const error = ref('')
useVisibleErrors(error)
const busy = ref(false)
const openTodos = ref(0)
let timer: ReturnType<typeof globalThis.setInterval> | undefined
async function refreshCounts() {
  try {
    const counts = await getInboxCounts()
    openTodos.value = counts.openTodos + counts.unreadWorkNotifications + counts.unreadScheduleNotifications
  } catch {
    openTodos.value = 0
  }
}
onMounted(() => {
  refreshCounts()
  timer = globalThis.setInterval(refreshCounts, 30_000)
})
onUnmounted(() => {
  if (timer !== undefined) globalThis.clearInterval(timer)
})
watch(() => route.fullPath, refreshCounts)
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
      <ProjectSidebarTree />
      <nav aria-label="主导航">
        <RouterLink to="/projects" class="nav-item"><AppIcon name="projects" /> 项目空间</RouterLink>
        <RouterLink to="/boards/projects" class="nav-item"><AppIcon name="portfolio" /> 项目看板</RouterLink>
        <RouterLink to="/work-items/mine" class="nav-item"><AppIcon name="tasks" /> 我的工作项</RouterLink>
        <RouterLink to="/inbox" class="nav-item"
          ><AppIcon name="inbox" /> 我的待办
          <strong v-if="openTodos" class="nav-count">{{ openTodos }}</strong></RouterLink
        >
        <RouterLink v-if="auth.user?.platformAdmin" to="/users" class="nav-item"
          ><AppIcon name="users" /> 成员账号</RouterLink
        >
      </nav>
      <div class="sidebar-foot">信息同步 · 责任清晰 · 交付有序</div>
    </aside>
    <div class="main-frame">
      <header class="topbar">
        <span class="topbar-context"
          ><strong>{{ String(route.meta.title || '团队协作') }}</strong
          ><small>合拍工作空间</small></span
        >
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
