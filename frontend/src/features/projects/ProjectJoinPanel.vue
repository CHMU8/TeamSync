<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElDialog,
  ElFormItem,
  ElInput,
  ElMessage,
  ElMessageBox,
  ElOption,
  ElPagination,
  ElSelect,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { copyText } from '../../shared/clipboard'
import { projectRoleLabel, projectRoleOptions } from '../../shared/project-roles'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { announceInboxChange } from '../inbox/api'
import {
  createJoinLink,
  decideJoinRequest,
  getJoinLink,
  joinStatusLabel,
  listJoinRequests,
  revokeJoinLink,
} from './join-api'
import type { JoinLink, JoinRequest } from './join-api'
const props = defineProps<{ projectId: string; archived: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const link = ref<JoinLink | null>(null),
  items = ref<JoinRequest[]>([]),
  total = ref(0),
  page = ref(1),
  status = ref('PENDING'),
  error = ref(''),
  busy = ref(false),
  saving = ref(false),
  sharePath = ref(''),
  dialog = ref(false),
  selected = ref<JoinRequest | null>(null)
const form = reactive({ approve: true, roles: [] as string[], reason: '' })
const baseline = ref('')
const snapshot = () => JSON.stringify(form)
const shareURL = computed(() =>
  sharePath.value ? new URL(sharePath.value, globalThis.location.origin).href : '',
)
let version = 0,
  disposed = false
async function load() {
  const ticket = ++version
  const pid = props.projectId
  busy.value = true
  error.value = ''
  try {
    const [metadata, requests] = await Promise.all([
      getJoinLink(pid),
      listJoinRequests(pid, status.value, page.value),
    ])
    if (!disposed && ticket === version) {
      link.value = metadata
      items.value = requests.items
      total.value = requests.total
    }
  } catch (cause) {
    if (!disposed && ticket === version) error.value = errorMessage(cause)
  } finally {
    if (!disposed && ticket === version) busy.value = false
  }
}
async function generate() {
  if (saving.value || props.archived) return
  if (link.value?.enabled) {
    try {
      await ElMessageBox.confirm('重新生成会使旧申请链接失效，已提交的申请不受影响。', '重新生成申请链接', {
        confirmButtonText: '重新生成',
        cancelButtonText: '取消',
      })
    } catch {
      return
    }
  }
  saving.value = true
  error.value = ''
  try {
    link.value = await createJoinLink(props.projectId, link.value?.revision || 0)
    sharePath.value = link.value.path || ''
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function copy() {
  try {
    await copyText(shareURL.value)
    ElMessage.success('申请链接已复制，可交给需要加入的成员')
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function revoke() {
  if (!link.value || saving.value) return
  try {
    await ElMessageBox.confirm('撤销后，旧链接不能再提交新申请；待处理申请仍会保留。', '撤销申请链接', {
      confirmButtonText: '撤销链接',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  saving.value = true
  try {
    await revokeJoinLink(props.projectId, link.value.revision)
    sharePath.value = ''
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function decide(item: JoinRequest, approve: boolean) {
  selected.value = item
  Object.assign(form, { approve, roles: [...item.requestedRoles], reason: '' })
  baseline.value = snapshot()
  dialog.value = true
}
async function save() {
  if (!selected.value || saving.value) return
  if (form.approve && !form.roles.length) {
    error.value = '请确认至少一个项目角色'
    return
  }
  if (!form.approve && !form.reason.trim()) {
    error.value = '请填写拒绝原因'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await decideJoinRequest(props.projectId, selected.value.id, {
      ...form,
      revision: selected.value.revision,
    })
    dialog.value = false
    await load()
    announceInboxChange()
    emit('changed')
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function leave() {
  if (saving.value) return false
  if (!dialog.value || snapshot() === baseline.value) return true
  try {
    await ElMessageBox.confirm('本次处理尚未保存，是否放弃输入？', '申请处理未保存', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续处理',
    })
    return true
  } catch {
    return false
  }
}
async function close(done: () => void) {
  if (await leave()) done()
}
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
const unregister = registerContextLeaveCheck(leave)
function unload(event: BeforeUnloadEvent) {
  if (saving.value || (dialog.value && snapshot() !== baseline.value)) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', unload)
onBeforeUnmount(() => {
  globalThis.removeEventListener('beforeunload', unload)
  disposed = true
  version++
  unregister()
})
watch(
  () => props.projectId,
  () => {
    sharePath.value = ''
    link.value = null
    items.value = []
    page.value = 1
    dialog.value = false
    void load()
  },
  { immediate: true },
)
function filter() {
  page.value = 1
  void load()
}
</script>
<template>
  <article id="project-join" class="section-panel project-join-panel" aria-label="加入项目申请">
    <div class="section-title">
      <div>
        <h2>加入项目申请</h2>
        <p class="muted">分享申请链接，由你确认角色后加入项目；受限子系统仍单独授权。</p>
      </div>
      <ElButton :loading="busy" :disabled="saving" @click="load">刷新</ElButton>
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" />
    <div v-if="!archived" class="heading-actions">
      <ElButton :loading="saving" @click="generate">{{
        link?.enabled ? '重新生成申请链接' : '生成申请链接'
      }}</ElButton
      ><ElButton v-if="link?.enabled" :disabled="saving" @click="revoke">撤销链接</ElButton
      ><span v-if="link?.enabled && link.expiresAt" class="field-help"
        >有效期至 {{ new Date(link.expiresAt).toLocaleString('zh-CN') }}</span
      >
    </div>
    <div v-if="shareURL" class="join-share">
      <ElInput :model-value="shareURL" readonly aria-label="可分享的项目申请链接" /><ElButton @click="copy"
        >复制申请链接</ElButton
      >
      <p class="field-help">请现在复制链接；重新生成会替换旧链接。收到链接的成员仍需登录并由经理批准。</p>
    </div>
    <ElSelect v-model="status" aria-label="加入申请状态" :disabled="saving" @change="filter"
      ><ElOption
        v-for="state in ['PENDING', 'APPROVED', 'REJECTED', 'CANCELLED']"
        :key="state"
        :value="state"
        :label="joinStatusLabel(state)"
    /></ElSelect>
    <p v-if="!busy && !items.length" class="muted">暂无{{ joinStatusLabel(status) }}的申请。</p>
    <div v-for="item in items" :key="item.id" class="join-request">
      <h3>{{ item.displayName }}（{{ item.username }}） · {{ joinStatusLabel(item.status) }}</h3>
      <p>申请岗位：{{ item.requestedRoles.map(projectRoleLabel).join('、') }}</p>
      <p>{{ item.message }}</p>
      <p v-if="item.decisionNote">{{ item.decisionNote }}</p>
      <div v-if="item.status === 'PENDING' && !archived" class="heading-actions">
        <ElButton type="primary" :disabled="saving || !item.accountEnabled" @click="decide(item, true)"
          >确认角色并加入</ElButton
        ><ElButton :disabled="saving" @click="decide(item, false)">拒绝申请</ElButton>
      </div>
    </div>
    <ElPagination
      v-if="total > 20"
      v-model:current-page="page"
      :page-size="20"
      :total="total"
      layout="prev,pager,next"
      @current-change="load"
    />
    <ElDialog
      v-model="dialog"
      :title="form.approve ? '确认项目角色' : '拒绝加入申请'"
      width="min(540px,94vw)"
      :before-close="close"
      :close-on-click-modal="false"
      :show-close="!saving"
      ><p>{{ selected?.displayName }}（{{ selected?.username }}）</p>
      <ElAlert v-if="error" :title="error" type="error" :closable="false" />
      <ElCheckboxGroup v-if="form.approve" v-model="form.roles" :disabled="saving" aria-label="批准项目角色"
        ><ElCheckbox v-for="role in projectRoleOptions" :key="role.code" :value="role.code">{{
          role.label
        }}</ElCheckbox></ElCheckboxGroup
      >
      <ElFormItem v-else label="拒绝原因" required
        ><ElInput
          v-model="form.reason"
          aria-label="加入申请拒绝原因"
          type="textarea"
          :rows="3"
          maxlength="1000"
          :disabled="saving"
      /></ElFormItem>
      <p class="field-help">本操作不授予平台管理员权限，也不授权受限子系统。</p>
      <template #footer
        ><ElButton :disabled="saving" @click="close(() => (dialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="save">{{
          form.approve ? '批准并加入' : '确认拒绝'
        }}</ElButton></template
      >
    </ElDialog>
  </article>
</template>
<style scoped>
.project-join-panel {
  padding: 24px;
  margin: 20px 0;
}
.project-join-panel > .el-select {
  max-width: 240px;
  margin-top: 20px;
}
.join-share {
  margin: 16px 0;
}
.join-request {
  padding: 16px 0;
  border-top: 1px solid #e5e7eb;
}
.project-join-panel .el-checkbox-group {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
</style>
