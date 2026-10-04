<script setup lang="ts">
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectScopeSelector from '../../shared/ProjectScopeSelector.vue'
import { projectScope } from '../../shared/project-scope'
import ActionMenu from '../../shared/ActionMenu.vue'
import AppIcon from '../../shared/AppIcon.vue'
import { ElDropdownItem } from 'element-plus'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElInput,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { useAuthStore } from '../auth/store'
import type { AccountOption } from '../accounts/api'
import { getProject, getSubsystem, listMembers, listSubsystems, priorityLabel } from '../projects/api'
import EntityDeleteButton from '../projects/EntityDeleteButton.vue'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  createWorkWithAttachments,
  eligibleWorkMembers,
  emptyWorkInput,
  getWork,
  listAllWork,
  listWork,
  workStatusLabel,
  workStatusType,
  workTypeLabel,
  workUrl,
} from './api'
import type { WorkInput, WorkSummary, WorkType } from './api'
import type { PendingWorkFile } from './pending'
import { creationTypes, taskFromParent, workStatuses } from './workflow'
const WorkEditor = defineAsyncComponent(() => import('./WorkEditor.vue'))

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const projectId = () => String(route.params.id)
const subsystemId = computed(() => projectScope(route))
const currentSubsystem = ref<Subsystem | null>(null)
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
const loadingOptions = ref(false)
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
const dialog = ref(false)
const editor = ref<{ confirmDiscard: () => Promise<boolean>; markSaved: () => void } | null>(null)
const canLeave = () => !dialog.value || (!saving.value && (editor.value?.confirmDiscard() ?? true))
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async () => {
  if (!(await canLeave())) return false
  dialog.value = false
  scopeRequestId += 1
})
async function closeEditor(done: () => void) {
  if (await canLeave()) done()
}
const form = ref<WorkInput>(emptyWorkInput())
const filters = reactive({ type: '', status: '', ownerId: '', risk: '', state: '', q: '', targetVersion: '' })
const availableTypes = computed(() => creationTypes(project.value?.roles || []))
const hasFilters = computed(() => Object.values(filters).some(Boolean))
const memberName = (id: string | null) =>
  projectMembers.value.find((m) => m.id === id)?.displayName || '未指派'
let requestId = 0
let scopeRequestId = 0
let consumedCreationPath = ''
let creationRequestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [currentProject, scopes, members, result, subsystem] = await Promise.all([
      getProject(projectId()),
      listSubsystems(projectId()),
      listMembers(projectId()),
      listWork(projectId(), { ...filters, subsystemId: subsystemId.value }, page.value),
      subsystemId.value ? getSubsystem(projectId(), subsystemId.value) : Promise.resolve(null),
    ])
    if (current === requestId) {
      const lastPage = Math.max(1, Math.ceil(result.total / 20))
      if (page.value > lastPage) {
        await router.replace({ query: { ...route.query, page: lastPage === 1 ? undefined : lastPage } })
        return
      }
      project.value = currentProject
      subsystems.value = scopes
      projectMembers.value = members
      items.value = result.items
      total.value = result.total
      currentSubsystem.value = subsystem
    }
  } catch (cause) {
    if (current === requestId) {
      project.value = null
      currentSubsystem.value = null
      items.value = []
      error.value = errorMessage(cause)
    }
  } finally {
    if (current === requestId) busy.value = false
  }
}
async function scopeChanged(subsystemId: string | null) {
  const current = ++scopeRequestId
  const requestedProject = projectId()
  loadingOptions.value = true
  eligible.value = []
  parents.value = []
  saveError.value = ''
  try {
    const [members, requirements, tasks] = await Promise.all([
      eligibleWorkMembers(requestedProject, subsystemId),
      listAllWork(requestedProject, { type: 'REQUIREMENT', subsystemId }),
      listAllWork(requestedProject, { type: 'TASK', subsystemId }),
    ])
    if (current !== scopeRequestId || requestedProject !== projectId()) return
    eligible.value = members
    parents.value = [...requirements, ...tasks].filter((item) => item.subsystemId === subsystemId)
  } catch (cause) {
    if (current === scopeRequestId) saveError.value = errorMessage(cause)
  } finally {
    if (current === scopeRequestId) loadingOptions.value = false
  }
}
async function openCreate(type: WorkType, parentId: string | null = null) {
  if (
    busy.value ||
    error.value ||
    !project.value ||
    project.value.project.status === 'ARCHIVED' ||
    !availableTypes.value.includes(type)
  )
    return
  const creation = ++creationRequestId
  const requestedProject = projectId()
  const requestedScope = subsystemId.value
  saveError.value = ''
  try {
    const parent = parentId ? (await getWork(requestedProject, parentId)).item : null
    if (
      creation !== creationRequestId ||
      requestedProject !== projectId() ||
      requestedScope !== subsystemId.value
    )
      return
    if (parent && subsystemId.value !== undefined && parent.subsystemId !== subsystemId.value)
      throw new Error('父工作项不属于当前子系统')
    form.value = parent ? taskFromParent(parent) : emptyWorkInput(type, subsystemId.value || null)
    if (type !== 'BUG') form.value.ownerId = auth.user?.id || null
    else form.value.reviewerId = auth.user?.id || null
    dialog.value = true
    await scopeChanged(form.value.subsystemId)
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function create(input: WorkInput, files: PendingWorkFile[]) {
  if (saving.value || loadingOptions.value) return
  saving.value = true
  saveError.value = ''
  try {
    const created = await createWorkWithAttachments(projectId(), input, files)
    editor.value?.markSaved()
    dialog.value = false
    await router.push({ path: workUrl(projectId(), created.item.id), query: { from: route.fullPath } })
  } catch (cause) {
    saveError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch(
  () => route.fullPath,
  async () => {
    const requestedPath = route.fullPath
    if (requestedPath === consumedCreationPath) {
      consumedCreationPath = ''
      return
    }
    creationRequestId += 1
    const type =
      typeof route.query.type === 'string' && ['REQUIREMENT', 'TASK', 'BUG'].includes(route.query.type)
        ? route.query.type
        : ''
    filters.type = type
    filters.status =
      typeof route.query.status === 'string' && workStatuses(type).includes(route.query.status)
        ? route.query.status
        : ''
    filters.ownerId = typeof route.query.ownerId === 'string' ? route.query.ownerId : ''
    for (const key of ['q', 'targetVersion'] as const)
      filters[key] = typeof route.query[key] === 'string' ? String(route.query[key]) : ''
    filters.risk = ['overdue', 'blocked'].includes(String(route.query.risk)) ? String(route.query.risk) : ''
    filters.state = ['active', 'finished', 'all'].includes(String(route.query.state))
      ? String(route.query.state)
      : ''
    const requestedPage = Number(route.query.page)
    page.value =
      Number.isInteger(requestedPage) && requestedPage > 0 && requestedPage <= 1000000 ? requestedPage : 1
    await load()
    if (route.fullPath !== requestedPath) return
    if (
      typeof route.query.create === 'string' &&
      availableTypes.value.includes(route.query.create as WorkType)
    ) {
      const creationType = route.query.create as WorkType
      const parentId = typeof route.query.parentId === 'string' ? route.query.parentId : null
      const query = { ...route.query }
      delete query.create
      delete query.parentId
      const destination = router.resolve({ path: route.path, query, hash: route.hash }).fullPath
      consumedCreationPath = destination
      await router.replace({ query })
      if (route.fullPath !== destination) {
        consumedCreationPath = ''
        return
      }
      await openCreate(creationType, parentId)
    }
  },
  { immediate: true },
)
function filterChanged() {
  if (!workStatuses(filters.type).includes(filters.status)) filters.status = ''
  router.replace({
    query: {
      ...route.query,
      page: undefined,
      type: filters.type || undefined,
      status: filters.status || undefined,
      ownerId: filters.ownerId || undefined,
      risk: filters.risk || undefined,
      state: filters.state || undefined,
      q: filters.q || undefined,
      targetVersion: filters.targetVersion || undefined,
    },
  })
}
function clearFilters() {
  Object.assign(filters, { type: '', status: '', ownerId: '', risk: '', state: '', q: '', targetVersion: '' })
  filterChanged()
}
function changePage(value: number) {
  router.replace({ query: { ...route.query, page: value === 1 ? undefined : value } })
}
</script>
<template>
  <section>
    <RouterLink :to="`/projects/${projectId()}`" class="back-link">← 返回项目</RouterLink>
    <div class="page-heading">
      <div>
        <span class="eyebrow">{{ project?.project.projectKey || 'WORK ITEMS' }}</span>
        <h1>{{ currentSubsystem?.name || '需求、任务与 BUG' }}</h1>
        <p v-if="currentSubsystem" class="muted">
          {{ project?.project.name }} · 子系统工作空间 · 创建者：{{
            currentSubsystem.creatorName || '待核验'
          }}
        </p>
        <p v-else class="muted">从需求拆分到开发交付，再到缺陷修复与测试回归。</p>
        <p v-if="currentSubsystem" class="field-help">此处新增的需求、任务、BUG 均归属当前子系统。</p>
      </div>
      <div v-if="project" class="heading-actions">
        <div v-if="project.project.status !== 'ARCHIVED'" class="split-action">
          <ElButton type="primary" @click="openCreate('TASK')"><AppIcon name="plus" />新建任务</ElButton>
          <ActionMenu
            label="更多工作项操作"
            icon="down"
            :actions="[
              ...(project.roles.some((role) => ['PRODUCT', 'MANAGER'].includes(role))
                ? [{ key: 'REQUIREMENT', label: '新建需求', icon: 'document' as const }]
                : []),
              { key: 'BUG', label: '提交 BUG', icon: 'tasks' },
            ]"
            @select="openCreate($event as 'REQUIREMENT' | 'TASK' | 'BUG')"
          />
        </div>
        <ActionMenu v-if="currentSubsystem?.canDelete" label="子系统设置" icon="settings">
          <template #extra
            ><EntityDeleteButton
              :project-id="projectId()"
              :subsystem-id="currentSubsystem.id"
              kind="子系统"
              @deleted="router.replace(`/projects/${projectId()}`)"
            >
              <template #trigger="{ open, loading }"
                ><ElDropdownItem class="is-danger" :disabled="loading" @click="open"
                  ><AppIcon name="trash" />删除子系统</ElDropdownItem
                ></template
              >
            </EntityDeleteButton></template
          >
        </ActionMenu>
      </div>
    </div>
    <ProjectNavigation :project-id="projectId()" />
    <ProjectScopeSelector :project-id="projectId()" :disabled="saving" />
    <div class="filter-toolbar section-panel work-filters">
      <ElSelect v-model="filters.type" placeholder="全部类型" aria-label="工作项类型" @change="filterChanged"
        ><ElOption value="" label="全部类型" /><ElOption value="REQUIREMENT" label="需求" /><ElOption
          value="TASK"
          label="任务" /><ElOption value="BUG" label="BUG" /></ElSelect
      ><ElSelect
        v-model="filters.status"
        placeholder="全部状态"
        aria-label="工作项状态"
        filterable
        @change="filterChanged"
        ><ElOption value="" label="全部状态" /><ElOption
          v-for="status in workStatuses(filters.type)"
          :key="status"
          :value="status"
          :label="workStatusLabel(status)" /></ElSelect
      ><ElSelect
        v-model="filters.ownerId"
        placeholder="全部负责人"
        aria-label="工作项负责人"
        filterable
        @change="filterChanged"
        ><ElOption value="" label="全部负责人" /><ElOption
          v-for="member in projectMembers"
          :key="member.id"
          :value="member.id"
          :label="`${member.displayName} (${member.username})`"
      /></ElSelect>
      <ElSelect
        v-model="filters.state"
        aria-label="工作项完成情况"
        placeholder="全部完成情况"
        @change="filterChanged"
        ><ElOption value="" label="全部完成情况" /><ElOption value="active" label="未结束" /><ElOption
          value="finished"
          label="已结束"
      /></ElSelect>
      <ElSelect
        v-model="filters.risk"
        clearable
        aria-label="工作项风险"
        placeholder="全部风险"
        @change="filterChanged"
        ><ElOption value="blocked" label="阻塞" /><ElOption value="overdue" label="逾期"
      /></ElSelect>
      <ElInput
        v-model="filters.q"
        aria-label="工作项关键词"
        placeholder="标题或编号"
        maxlength="120"
        clearable
        @keyup.enter="filterChanged"
        @clear="filterChanged"
      />
      <ElButton v-if="hasFilters" text @click="clearFilters">清除筛选</ElButton>
    </div>
    <div v-if="error" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <ElSkeleton v-else-if="busy" :rows="6" animated class="state-card" />
    <div v-else-if="!items.length" class="state-card empty-card">
      <ElEmpty :description="hasFilters ? '没有符合筛选条件的工作项' : '还没有工作项，从一项具体任务开始'">
        <ElButton v-if="hasFilters" @click="clearFilters">清除筛选</ElButton>
        <ElButton
          v-else-if="project && project.project.status !== 'ARCHIVED'"
          type="primary"
          @click="openCreate('TASK')"
          >新建任务</ElButton
        >
      </ElEmpty>
    </div>
    <div v-else class="work-list">
      <RouterLink
        v-for="item in items"
        :key="item.id"
        :to="{ path: workUrl(projectId(), item.id), query: { from: route.fullPath } }"
        class="work-card"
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
      @current-change="changePage"
    />
    <ElDialog
      v-model="dialog"
      title="新建工作项"
      width="min(760px, 95vw)"
      :close-on-click-modal="false"
      :close-on-press-escape="!saving"
      :show-close="!saving"
      destroy-on-close
      :before-close="closeEditor"
      ><ElAlert
        v-if="saveError"
        :title="saveError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert" /><WorkEditor
        ref="editor"
        :initial="form"
        :project-id="projectId()"
        :members="eligible"
        :subsystems="subsystems"
        :parents="parents"
        :project-members="projectMembers"
        :allowed-types="availableTypes"
        :current-user-id="auth.user?.id"
        :fixed-subsystem-id="subsystemId"
        :busy="saving || loadingOptions"
        mode="create"
        @scope-changed="scopeChanged"
        @submit="create"
        @cancel="closeEditor(() => (dialog = false))"
    /></ElDialog>
  </section>
</template>
