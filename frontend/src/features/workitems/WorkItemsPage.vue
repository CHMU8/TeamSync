<script setup lang="ts">
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { defineAsyncComponent, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import type { AccountOption } from '../accounts/api'
import { getProject, listMembers, listSubsystems, priorityLabel } from '../projects/api'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  createWorkWithAttachments,
  eligibleWorkMembers,
  emptyWorkInput,
  listAllWork,
  listWork,
  workStatusLabel,
  workStatusType,
  workTypeLabel,
  workUrl,
} from './api'
import type { WorkInput, WorkSummary, WorkType } from './api'
import type { PendingWorkFile } from './pending'
const WorkEditor = defineAsyncComponent(() => import('./WorkEditor.vue'))

const route = useRoute()
const router = useRouter()
const projectId = () => String(route.params.id)
const project = ref<ProjectDetail | null>(null)
const subsystems = ref<Subsystem[]>([])
const projectMembers = ref<ProjectMember[]>([])
const eligible = ref<AccountOption[]>([])
const parents = ref<WorkSummary[]>([])
const items = ref<WorkSummary[]>([])
const total = ref(0)
const page = ref(1)
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
const dialog = ref(false)
const form = ref<WorkInput>(emptyWorkInput())
const filters = reactive({ type: '', status: '', ownerId: '' })
const memberName = (id: string | null) =>
  projectMembers.value.find((m) => m.id === id)?.displayName || '未指派'
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [currentProject, scopes, members, result] = await Promise.all([
      getProject(projectId()),
      listSubsystems(projectId()),
      listMembers(projectId()),
      listWork(projectId(), filters, page.value),
    ])
    if (current === requestId) {
      project.value = currentProject
      subsystems.value = scopes
      projectMembers.value = members
      items.value = result.items
      total.value = result.total
    }
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
async function scopeChanged(subsystemId: string | null) {
  try {
    const [members, requirements, tasks] = await Promise.all([
      eligibleWorkMembers(projectId(), subsystemId),
      listAllWork(projectId(), { type: 'REQUIREMENT' }),
      listAllWork(projectId(), { type: 'TASK' }),
    ])
    eligible.value = members
    parents.value = [...requirements, ...tasks].filter((item) => item.subsystemId === subsystemId)
  } catch (cause) {
    saveError.value = errorMessage(cause)
  }
}
async function openCreate(type: WorkType, parentId: string | null = null) {
  form.value = emptyWorkInput(type, null, parentId)
  saveError.value = ''
  dialog.value = true
  await scopeChanged(null)
}
async function create(input: WorkInput, files: PendingWorkFile[]) {
  if (saving.value) return
  saving.value = true
  saveError.value = ''
  try {
    const created = await createWorkWithAttachments(projectId(), input, files)
    dialog.value = false
    await router.push(workUrl(projectId(), created.item.id))
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch(
  () => route.params.id,
  async () => {
    page.value = 1
    await load()
    if (route.query.create === 'TASK') {
      await openCreate('TASK', typeof route.query.parentId === 'string' ? route.query.parentId : null)
    }
  },
  { immediate: true },
)
watch(filters, () => {
  page.value = 1
  load()
})
</script>
<template>
  <section>
    <RouterLink :to="`/projects/${projectId()}`" class="back-link">← 返回项目</RouterLink>
    <div class="page-heading">
      <div>
        <span class="eyebrow">{{ project?.project.projectKey || 'WORK ITEMS' }}</span>
        <h1>需求、任务与 BUG</h1>
        <p class="muted">从需求拆分到开发交付，再到缺陷修复与测试回归。</p>
      </div>
      <div v-if="project && project.project.status !== 'ARCHIVED'" class="heading-actions">
        <ElButton
          v-if="project.roles.some((role) => ['PRODUCT', 'MANAGER'].includes(role))"
          @click="openCreate('REQUIREMENT')"
          >新建需求</ElButton
        ><ElButton @click="openCreate('TASK')">新建任务</ElButton
        ><ElButton type="primary" @click="openCreate('BUG')">提交 BUG</ElButton>
      </div>
    </div>
    <div class="detail-panel section-panel work-filters">
      <ElSelect v-model="filters.type" placeholder="全部类型"
        ><ElOption value="" label="全部类型" /><ElOption value="REQUIREMENT" label="需求" /><ElOption
          value="TASK"
          label="任务" /><ElOption value="BUG" label="BUG" /></ElSelect
      ><ElSelect v-model="filters.status" placeholder="全部状态" filterable
        ><ElOption value="" label="全部状态" /><ElOption
          v-for="status in [
            'DRAFT',
            'IN_REVIEW',
            'CONFIRMED',
            'TODO',
            'IN_PROGRESS',
            'IN_ACCEPTANCE',
            'DONE',
            'NEW',
            'TRIAGE',
            'FIXING',
            'VERIFYING',
            'REOPENED',
            'CLOSED',
            'WONT_FIX',
            'CANCELLED',
          ]"
          :key="status"
          :value="status"
          :label="workStatusLabel(status)" /></ElSelect
      ><ElSelect v-model="filters.ownerId" placeholder="全部负责人" filterable
        ><ElOption value="" label="全部负责人" /><ElOption
          v-for="member in projectMembers"
          :key="member.id"
          :value="member.id"
          :label="`${member.displayName} (${member.username})`"
      /></ElSelect>
    </div>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!items.length" class="state-card empty-card">
      <ElEmpty description="当前筛选下暂无工作项" />
    </div>
    <div v-else class="work-list">
      <RouterLink v-for="item in items" :key="item.id" :to="workUrl(projectId(), item.id)" class="work-card"
        ><div class="work-card-title">
          <span class="project-key">{{ item.itemKey }}</span
          ><ElTag effect="plain">{{ workTypeLabel(item.type) }}</ElTag
          ><ElTag v-if="item.blocked" type="danger" effect="plain">阻塞</ElTag
          ><ElTag
            :type="workStatusType(item.status)"
            :class="`work-status--${item.status.toLowerCase()}`"
            effect="light"
            >{{ workStatusLabel(item.status) }}</ElTag
          >
        </div>
        <h2>{{ item.title }}</h2>
        <div class="work-card-foot">
          <span>{{ priorityLabel(item.priority) }}</span
          ><span>负责人：{{ memberName(item.ownerId) }}</span
          ><span v-if="item.targetDate">目标：{{ item.targetDate }}</span
          ><span class="card-arrow">→</span>
        </div></RouterLink
      >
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
      v-model="dialog"
      title="新建工作项"
      width="min(760px, 95vw)"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert" /><WorkEditor
        :initial="form"
        :members="eligible"
        :subsystems="subsystems"
        :parents="parents"
        :busy="saving"
        mode="create"
        @scope-changed="scopeChanged"
        @submit="create"
    /></ElDialog>
  </section>
</template>
