<script setup lang="ts">
import ActionMenu from '../../shared/ActionMenu.vue'
import AppIcon from '../../shared/AppIcon.vue'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, onMounted, reactive, ref, watch } from 'vue'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElForm,
  ElFormItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElSelect,
  ElPagination,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { useAuthStore } from '../auth/store'
import { errorMessage } from '../../shared/http'
import { createUser, listUsers, renameUser, resetUserPassword, setPlatformAdmin, setUserEnabled } from './api'
import type { ManagedAccount } from './api'
import { listProjectTreeSnapshot } from '../projects/api'
import type { Project } from '../projects/api'
import { projectRoleLabel } from '../../shared/project-roles'
import { useRouter } from 'vue-router'

const auth = useAuthStore()
const router = useRouter()
const joinProject = ref('')
const projects = ref<Project[]>([])
const users = ref<ManagedAccount[]>([])
const page = ref(1)
const total = ref(0)
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
const dialog = ref<'create' | 'rename' | 'reset' | ''>('')
const dialogOpen = computed({
  get: () => dialog.value !== '',
  set: (value: boolean) => {
    if (!value) dialog.value = ''
  },
})
const selected = ref<ManagedAccount | null>(null)
const form = reactive({ username: '', displayName: '', password: '' })
let requestId = 0

async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const result = await listUsers(page.value)
    if (current === requestId) {
      users.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
function open(mode: 'create' | 'rename' | 'reset', user: ManagedAccount | null = null) {
  selected.value = user
  joinProject.value = ''
  Object.assign(form, { username: '', displayName: user?.displayName || '', password: '' })
  saveError.value = ''
  dialog.value = mode
}
watch(dialog, (value) => {
  if (!value) form.password = ''
})
async function save() {
  if (saving.value) return
  if (dialog.value === 'create' && !/^[a-z0-9]{3,64}$/.test(form.username.trim().toLowerCase())) {
    saveError.value = '用户名需为 3 至 64 位字母或数字'
    return
  }
  if (dialog.value !== 'reset' && !form.displayName.trim()) {
    saveError.value = '请填写姓名'
    return
  }
  if (
    dialog.value !== 'rename' &&
    (form.password.length < 6 || new globalThis.TextEncoder().encode(form.password).length > 72)
  ) {
    saveError.value = '密码至少 6 位，且不超过 72 字节'
    return
  }
  saving.value = true
  saveError.value = ''
  try {
    if (dialog.value === 'create') {
      const account = await createUser({
        username: form.username,
        displayName: form.displayName,
        password: form.password,
      })
      if (joinProject.value) {
        dialog.value = ''
        form.password = ''
        ElMessage.success('账号已创建，请继续选择项目角色并确认加入')
        await router.push({ path: `/projects/${joinProject.value}`, query: { invite: account.username } })
        return
      }
    } else if (dialog.value === 'rename' && selected.value) {
      await renameUser(selected.value.id, form.displayName)
      if (selected.value.id === auth.user?.id) await auth.refresh()
    } else if (dialog.value === 'reset' && selected.value)
      await resetUserPassword(selected.value.id, form.password)
    dialog.value = ''
    ElMessage.success('操作已保存')
    await load()
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function changeStatus(user: ManagedAccount, field: 'enabled' | 'platformAdmin') {
  const next = !user[field]
  const action =
    field === 'enabled' ? (next ? '启用' : '停用') : next ? '授予平台管理员权限' : '撤销平台管理员权限'
  try {
    await ElMessageBox.confirm(`确定要为 ${user.displayName} ${action}吗？`, '确认账号操作', {
      type: 'warning',
    })
  } catch {
    return
  }
  error.value = ''
  try {
    if (field === 'enabled') await setUserEnabled(user.id, next)
    else await setPlatformAdmin(user.id, next)
    ElMessage.success('账号状态已更新')
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
onMounted(async () => {
  await load()
  try {
    projects.value = (await listProjectTreeSnapshot()).entries
      .filter((entry) => entry.canCreateChild && entry.project.status !== 'ARCHIVED')
      .map((entry) => entry.project)
  } catch (cause) {
    error.value = errorMessage(cause)
  }
})
</script>

<template>
  <section>
    <div class="page-heading">
      <div>
        <span class="eyebrow">TEAM MEMBERS</span>
        <h1>成员账号</h1>
        <p class="muted">创建真实成员账号，维护姓名、登录状态与平台管理员权限。</p>
      </div>
      <ElButton type="primary" size="large" @click="open('create')"><AppIcon name="plus" />新建账号</ElButton>
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <ElSkeleton v-if="busy" :rows="6" animated class="state-card" />
    <div v-else class="detail-panel table-scroll">
      <table class="data-table">
        <thead>
          <tr>
            <th>姓名 / 用户名</th>
            <th>账号状态</th>
            <th>平台权限</th>
            <th>可见项目 / 角色</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="user in users" :key="user.id">
            <td>
              <strong>{{ user.displayName }}</strong
              ><small>{{ user.username }}</small>
            </td>
            <td>
              <ElTag :type="user.enabled ? 'success' : 'info'" effect="plain">{{
                user.enabled ? '可登录' : '已停用'
              }}</ElTag>
            </td>
            <td>
              <ElTag v-if="user.platformAdmin" effect="plain">平台管理员</ElTag
              ><span v-else class="muted">普通成员</span>
            </td>
            <td class="account-memberships">
              <div
                v-for="project in user.projects || []"
                :key="project.id"
                class="account-project-membership"
              >
                <RouterLink :to="`/projects/${project.id}`">{{ project.name }}</RouterLink
                ><small>{{ project.roles.map(projectRoleLabel).join('、') }}</small>
              </div>
              <span v-if="!user.projects?.length" class="field-help">在你可见的项目中暂无成员关系</span>
            </td>
            <td class="row-actions">
              <ElButton text type="primary" @click="open('rename', user)">修改姓名</ElButton>
              <ActionMenu
                v-if="user.id !== auth.user?.id"
                :label="`${user.displayName}的账号操作`"
                :actions="[
                  { key: 'reset', label: '重置密码', icon: 'lock' },
                  { key: 'admin', label: user.platformAdmin ? '撤销管理员' : '设为管理员', icon: 'users' },
                  {
                    key: 'enabled',
                    label: user.enabled ? '停用账号' : '启用账号',
                    icon: user.enabled ? 'archive' : 'users',
                    danger: user.enabled,
                    divided: true,
                  },
                ]"
                @select="
                  $event === 'reset'
                    ? open('reset', user)
                    : changeStatus(user, $event === 'admin' ? 'platformAdmin' : 'enabled')
                "
              />
            </td>
          </tr>
        </tbody>
      </table>
      <p v-if="!users.length" class="muted">暂无账号。</p>
    </div>
    <ElPagination
      v-if="total > 20"
      v-model:current-page="page"
      :page-size="20"
      :total="total"
      layout="prev, pager, next"
      class="pagination"
      @current-change="load"
    />
    <ElDialog
      v-model="dialogOpen"
      :title="dialog === 'create' ? '新建成员账号' : dialog === 'rename' ? '修改姓名' : '重置密码'"
      width="min(520px, 92vw)"
      :close-on-click-modal="!saving"
      :show-close="!saving"
    >
      <ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <ElForm label-position="top" @submit.prevent="save">
        <ElFormItem v-if="dialog === 'create'" label="创建后继续配置项目（可选）"
          ><ElSelect v-model="joinProject" clearable placeholder="稍后加入项目"
            ><ElOption
              v-for="project in projects"
              :key="project.id"
              :value="project.id"
              :label="project.name"
          /></ElSelect>
          <p class="field-help">
            创建账号后进入所选项目，确认业务角色再加入。受限子系统需单独授权。
          </p></ElFormItem
        >
        <ElFormItem v-if="dialog === 'create'" label="用户名"
          ><ElInput v-model="form.username" maxlength="64" autocomplete="off" :disabled="saving"
        /></ElFormItem>
        <ElFormItem v-if="dialog !== 'reset'" label="姓名"
          ><ElInput v-model="form.displayName" maxlength="100" :disabled="saving"
        /></ElFormItem>
        <ElFormItem v-if="dialog !== 'rename'" :label="dialog === 'create' ? '初始密码' : '新密码'"
          ><ElInput
            v-model="form.password"
            type="password"
            show-password
            autocomplete="new-password"
            :disabled="saving"
          />
          <p class="field-help">至少 6 位，可以只用数字。请通过合适渠道交给本人。</p></ElFormItem
        >
      </ElForm>
      <template #footer
        ><ElButton :disabled="saving" @click="dialog = ''">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="save">保存</ElButton></template
      >
    </ElDialog>
  </section>
</template>
