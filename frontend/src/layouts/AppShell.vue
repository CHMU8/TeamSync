<script setup lang="ts">
import AppIcon from '../shared/AppIcon.vue'
import ActionMenu from '../shared/ActionMenu.vue'
import { useVisibleErrors } from '../shared/useVisibleErrors'
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElAlert, ElAvatar, ElButton, ElDropdown, ElDropdownItem, ElDropdownMenu } from 'element-plus'
import { useAuthStore } from '../features/auth/store'
import { errorMessage } from '../shared/http'
import { confirmContextLeave } from '../shared/navigation-guards'
import { getInboxCounts, inboxPendingCount } from '../features/inbox/api'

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
    openTodos.value = inboxPendingCount(counts)
  } catch {
    /* Keep the last confirmed count during a temporary network failure. */
  }
}
onMounted(() => {
  refreshCounts()
  globalThis.addEventListener('teamsync:inbox-changed', refreshCounts)
  timer = globalThis.setInterval(refreshCounts, 30_000)
})
onUnmounted(() => {
  if (timer !== undefined) globalThis.clearInterval(timer)
  globalThis.removeEventListener('teamsync:inbox-changed', refreshCounts)
})
watch(() => route.fullPath, refreshCounts)
watch(() => auth.user?.activeRole, refreshCounts)
async function switchRole(value: unknown) {
  if (busy.value || value === auth.user?.activeRole) return
  const option = auth.user?.roleOptions?.find((role) => role.role === value)
  if (!option) return
  if (!(await confirmContextLeave()) || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await auth.switchRole(option.role)
    if (route.meta.platformAdmin && !auth.user?.platformAdmin) await router.replace('/projects')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    busy.value = false
  }
}
async function logout() {
  if (busy.value || !(await confirmContextLeave()) || busy.value) return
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
function accountAction(key: string) {
  if (key === 'ai') void router.push('/settings/ai')
  if (key === 'skills') void router.push('/skills')
  if (key === 'password') void router.push('/settings/password')
  if (key === 'logout') void logout()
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
        <RouterLink to="/projects" class="nav-item"><AppIcon name="projects" /> 项目空间</RouterLink>
        <RouterLink to="/boards/projects" class="nav-item"><AppIcon name="portfolio" /> 项目看板</RouterLink>
        <RouterLink to="/my-work" class="nav-item" :aria-label="`我的工作；${openTodos} 条未读消息与资料待办`"
          ><AppIcon name="tasks" /> 我的工作
          <strong v-if="openTodos" class="nav-count" title="未读通知与资料待办合计">{{
            openTodos
          }}</strong></RouterLink
        >
        <small class="pending-count-help">角标：未读消息与资料待办</small>
        <RouterLink v-if="auth.user?.platformAdmin" to="/users" class="nav-item"
          ><AppIcon name="users" /> 成员账号</RouterLink
        >
      </nav>
      <ProjectSidebarTree />
      <div class="sidebar-foot">信息同步 · 责任清晰 · 交付有序</div>
    </aside>
    <div class="main-frame">
      <header class="topbar">
        <span class="topbar-context"
          ><strong>{{ String(route.meta.title || '团队协作') }}</strong
          ><small>合拍工作空间</small></span
        >
        <div class="account-bar">
          <RouterLink to="/search" class="shell-search" aria-label="统一搜索"
            ><AppIcon name="search" /><span>搜索</span></RouterLink
          >
          <ElAvatar :size="30">{{ Array.from(auth.user?.displayName || '合')[0] }}</ElAvatar
          ><span :title="auth.user?.displayName">{{
            auth.user?.canSwitchRole ? auth.user.roleAccountName : auth.user?.displayName
          }}</span>
          <ElDropdown
            v-if="auth.user?.canSwitchRole"
            :disabled="busy"
            trigger="click"
            placement="bottom-end"
            @command="switchRole"
          >
            <ElButton class="role-switch" text :loading="busy" aria-label="切换管理员角色">
              {{ auth.user.roleLabel }} <span aria-hidden="true">▾</span>
            </ElButton>
            <template #dropdown>
              <ElDropdownMenu aria-label="管理员角色">
                <ElDropdownItem
                  v-for="option in auth.user.roleOptions"
                  :key="option.role"
                  :command="option.role"
                  :disabled="busy || option.role === auth.user.activeRole"
                  :class="{ 'role-current': option.role === auth.user.activeRole }"
                >
                  <span class="role-option">
                    <strong>{{ option.label }}</strong>
                    <small>{{ option.accountName }}</small>
                  </span>
                </ElDropdownItem>
              </ElDropdownMenu>
            </template>
          </ElDropdown>
          <ActionMenu
            label="账号设置"
            icon="settings"
            :disabled="busy"
            :actions="[
              { key: 'ai', label: 'MCP连接', icon: 'link' },
              { key: 'skills', label: 'Skill 库', icon: 'document' },
              { key: 'password', label: '修改密码', icon: 'lock' },
              { key: 'logout', label: '退出登录', icon: 'logout', divided: true },
            ]"
            @select="accountAction"
          />
        </div>
      </header>
      <main class="page-content">
        <ElAlert v-if="error" :title="error" type="error" show-icon @close="error = ''" /><RouterView
          :key="auth.user?.activeRole || 'member'"
        />
      </main>
    </div>
  </div>
</template>
