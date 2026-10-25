<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElCheckbox,
  ElCheckboxGroup,
  ElEmpty,
  ElFormItem,
  ElInput,
  ElMessageBox,
  ElPagination,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { projectRoleLabel, projectRoleOptions } from '../../shared/project-roles'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import { announceInboxChange } from '../inbox/api'
import {
  cancelJoinRequest,
  getJoinInvitation,
  invitationCode,
  joinStatusLabel,
  listMyJoinRequests,
  submitJoinRequest,
} from './join-api'
import type { JoinInvitation, JoinRequest } from './join-api'
const route = useRoute(),
  rawLink = ref(''),
  code = ref(''),
  invitation = ref<JoinInvitation | null>(null),
  message = ref(''),
  roles = ref<string[]>([])
const error = ref(''),
  busy = ref(false),
  saving = ref(false),
  items = ref<JoinRequest[]>([]),
  page = ref(1),
  total = ref(0),
  notice = ref('')
let requestsVersion = 0
let version = 0,
  disposed = false
const existing = computed(() =>
  items.value.find((x) => x.projectId === invitation.value?.projectId && x.status === 'PENDING'),
)
async function leave() {
  if (saving.value) return false
  if (!message.value.trim() && !roles.value.length) return true
  try {
    await ElMessageBox.confirm('加入申请尚未提交，离开会丢弃输入。', '申请尚未提交', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续填写',
    })
    return true
  } catch {
    return false
  }
}
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
const unregister = registerContextLeaveCheck(leave)
function unload(event: BeforeUnloadEvent) {
  if (saving.value || message.value.trim() || roles.value.length) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', unload)
onBeforeUnmount(() => {
  disposed = true
  version++
  unregister()
  globalThis.removeEventListener('beforeunload', unload)
})
async function loadRequests() {
  const ticket = ++requestsVersion
  try {
    const result = await listMyJoinRequests(page.value)
    if (!disposed && ticket === requestsVersion) {
      items.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (!disposed) error.value = errorMessage(cause)
  }
}
async function validate() {
  if (busy.value || saving.value) return
  if (!(await leave())) return
  const parsed = invitationCode(rawLink.value)
  if (!parsed) {
    error.value = '请输入经理提供的完整申请链接或申请码'
    return
  }
  const ticket = ++version
  busy.value = true
  error.value = ''
  notice.value = ''
  invitation.value = null
  try {
    const data = await getJoinInvitation(parsed)
    if (ticket === version && !disposed) {
      invitation.value = data
      code.value = parsed
      message.value = ''
      roles.value = []
    }
  } catch (cause) {
    if (ticket === version && !disposed)
      error.value = errorMessage(cause) + '；链接可能已过期或被撤销，请向项目经理索取新链接。'
  } finally {
    if (ticket === version && !disposed) busy.value = false
  }
}
async function submit() {
  if (saving.value || !invitation.value || invitation.value.isMember) return
  if (!message.value.trim() || !roles.value.length) {
    error.value = '请选择希望承担的岗位，并说明加入目的'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await submitJoinRequest(code.value, message.value, roles.value)
    message.value = ''
    roles.value = []
    notice.value = '申请已提交，项目经理将确认角色后加入。'
    page.value = 1
    await loadRequests()
    announceInboxChange()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function cancel(item: JoinRequest) {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    await cancelJoinRequest(item.id, item.revision)
    await loadRequests()
    announceInboxChange()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch(
  () => route.params.code,
  () => {
    invitation.value = null
    message.value = ''
    roles.value = []
    rawLink.value = typeof route.params.code === 'string' ? route.params.code : ''
    void loadRequests()
    if (rawLink.value) void validate()
  },
  { immediate: true },
)
</script>
<template>
  <section>
    <RouterLink to="/projects" class="back-link">← 返回项目空间</RouterLink>
    <div class="page-heading">
      <div>
        <h1>申请加入项目</h1>
        <p class="muted">向项目经理索取申请链接，提交岗位和加入目的；经理批准后即可进入项目。</p>
      </div>
    </div>
    <ElAlert v-if="error" :title="error" type="error" :closable="false" class="form-alert" />
    <ElAlert v-if="notice" :title="notice" type="success" :closable="false" class="form-alert" />
    <article class="section-panel join-form">
      <ElFormItem label="申请链接或申请码"
        ><ElInput
          v-model="rawLink"
          aria-label="项目申请链接"
          :disabled="busy || saving"
          placeholder="粘贴项目经理提供的申请链接" /></ElFormItem
      ><ElButton :loading="busy" :disabled="saving" @click="validate">查看申请项目</ElButton>
      <template v-if="invitation"
        ><h2>{{ invitation.projectName }}</h2>
        <p>{{ invitation.projectKey }} · 处理人：{{ invitation.managers.join('、') || '项目经理' }}</p>
        <template v-if="invitation.isMember"
          ><p>你已加入此项目，角色：{{ invitation.roles.map(projectRoleLabel).join('、') }}。</p>
          <RouterLink :to="`/projects/${invitation.projectId}`"
            ><ElButton type="primary">进入项目</ElButton></RouterLink
          ></template
        >
        <ElAlert
          v-else-if="existing"
          title="你已提交此项目的申请，可在下方查看状态，无需重复提交。"
          type="info"
          :closable="false"
        />
        <template v-else
          ><ElFormItem label="希望承担的岗位（由经理最终确认）" required
            ><ElCheckboxGroup v-model="roles" :disabled="saving" aria-label="申请岗位"
              ><ElCheckbox v-for="role in projectRoleOptions" :key="role.code" :value="role.code">{{
                role.label
              }}</ElCheckbox></ElCheckboxGroup
            ></ElFormItem
          >
          <ElFormItem label="加入目的" required
            ><ElInput
              v-model="message"
              type="textarea"
              :rows="3"
              maxlength="1000"
              aria-label="加入目的"
              :disabled="saving"
              placeholder="说明姓名、岗位及计划参与的工作" /></ElFormItem
          ><ElButton type="primary" :loading="saving" @click="submit">提交加入申请</ElButton>
        </template>
        <p class="field-help">
          批准后可访问项目公共区及未受限子系统；受限子系统需项目经理单独授权。申请岗位不会直接赋予权限。
        </p>
      </template>
    </article>
    <article class="section-panel join-history">
      <div class="section-title">
        <h2>我的加入申请</h2>
        <ElButton :disabled="saving" @click="loadRequests">刷新申请状态</ElButton>
      </div>
      <ElEmpty v-if="!items.length" description="暂无加入申请" />
      <div v-for="item in items" :key="item.id" class="join-request">
        <h3>{{ item.projectName }} · {{ joinStatusLabel(item.status) }}</h3>
        <p>{{ item.message }}</p>
        <p v-if="item.decisionNote">处理说明：{{ item.decisionNote }}</p>
        <template v-if="item.membershipActive"
          ><p>当前角色：{{ item.roles.map(projectRoleLabel).join('、') }}。受限子系统仍需单独授权。</p>
          <RouterLink :to="`/projects/${item.projectId}`"
            ><ElButton type="primary">进入项目</ElButton></RouterLink
          ></template
        >
        <p v-else-if="item.status === 'APPROVED'">当前已不在项目成员中，请联系经理重新申请。</p>
        <ElButton v-if="item.status === 'PENDING'" :disabled="saving" @click="cancel(item)"
          >撤回申请</ElButton
        >
        <details>
          <summary>处理记录</summary>
          <p v-for="event in item.history" :key="event.id">
            {{ event.actorName }} · {{ event.note }} · {{ new Date(event.createdAt).toLocaleString('zh-CN') }}
          </p>
        </details>
      </div>
      <ElPagination
        v-if="total > 20"
        v-model:current-page="page"
        :page-size="20"
        :total="total"
        layout="prev,pager,next"
        @current-change="loadRequests"
      />
    </article>
  </section>
</template>
<style scoped>
.join-form,
.join-history {
  padding: 24px;
  margin-bottom: 20px;
}
.join-request {
  border-top: 1px solid #e5e7eb;
  padding: 16px 0;
}
.join-request details {
  margin-top: 12px;
}
.join-form .el-checkbox-group {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}
</style>
