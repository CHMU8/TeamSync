<script setup lang="ts">
import WorkItemList from './WorkItemList.vue'
import WorkItemTree from './WorkItemTree.vue'
import SegmentedControl from '../../shared/SegmentedControl.vue'
import { flattenWorkTree } from './work-tree'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectScopeSelector from '../../shared/ProjectScopeSelector.vue'
import { projectScope, projectSummaryReturn } from '../../shared/project-scope'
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
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { useAuthStore } from '../auth/store'
import type { AccountOption } from '../accounts/api'
import { getProject, getSubsystem, listMembers, listSubsystems } from '../projects/api'
import EntityDeleteButton from '../projects/EntityDeleteButton.vue'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  createWorkWithAttachments,
  eligibleWorkMembers,
  emptyWorkInput,
  getWork,
  listAllWork,
  listWork,
  listWorkTree,
  workStatusLabel,
  workLocation,
} from './api'
import type { WorkInput, WorkSummary, WorkTreeNode, WorkType } from './api'
import type { PendingWorkFile } from './pending'
import { creationLabel, creationTypes, preferredCreationType, workFromParent, workStatuses } from './workflow'
const WorkEditor = defineAsyncComponent(() => import('./WorkEditor.vue'))
const WorkBatchEditor = defineAsyncComponent(() => import('./WorkBatchEditor.vue'))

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
const treeNodes = ref<WorkTreeNode[]>([])
const matchedTotal = ref(0)
const view = computed({
  get: () => (route.query.view === 'tree' ? 'tree' : 'list'),
  set: (value: 'tree' | 'list') => {
    void router.replace({
      query: { ...route.query, view: value === 'tree' ? 'tree' : undefined, page: undefined },
    })
  },
})
const total = ref(0)
const page = ref(1)
const busy = ref(true)
const saving = ref(false)
const loadingOptions = ref(false)
const error = ref('')
const saveError = ref('')
useVisibleErrors(error, saveError)
const dialog = ref(false)
const selectionMode = ref(false)
const selectedIds = ref<string[]>([])
const batchDialog = ref(false)
const batchBusy = ref(false)
const batchEditor = ref<{ confirmDiscard: () => Promise<boolean> } | null>(null)
const selectedItems = computed(() =>
  items.value.filter((item) => selectedIds.value.includes(item.id) && item.canEdit),
)
const editableIds = computed(() => items.value.filter((item) => item.canEdit).map((item) => item.id))
const pageSelected = computed(
  () => editableIds.value.length > 0 && editableIds.value.every((id) => selectedIds.value.includes(id)),
)
const editor = ref<{ confirmDiscard: () => Promise<boolean>; markSaved: () => void } | null>(null)
async function canLeave() {
  if (saving.value || batchBusy.value) return false
  if (dialog.value && !(await (editor.value?.confirmDiscard() ?? true))) return false
  return !batchDialog.value || (await (batchEditor.value?.confirmDiscard() ?? true))
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async () => {
  if (!(await canLeave())) return false
  dialog.value = false
  batchDialog.value = false
  selectedIds.value = []
  scopeRequestId += 1
})
async function closeEditor(done: () => void) {
  if (await canLeave()) done()
}
function toggleSelection() {
  selectionMode.value = !selectionMode.value
  selectedIds.value = []
}
async function batchSaved() {
  batchDialog.value = false
  selectedIds.value = []
  await load()
}
const form = ref<WorkInput>(emptyWorkInput())
const filters = reactive({ type: '', status: '', ownerId: '', risk: '', state: '', q: '', targetVersion: '' })
const availableTypes = computed(() => creationTypes(project.value?.roles || []))
const hasFilters = computed(() => Object.values(filters).some(Boolean))
const primaryCreation = computed(() => preferredCreationType(project.value?.roles || [], filters.type))
const filtersExpanded = ref(false)
const filterCount = computed(() => Object.values(filters).filter(Boolean).length)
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
      view.value === 'tree'
        ? listWorkTree(projectId(), { ...filters, subsystemId: subsystemId.value }, page.value)
        : listWork(projectId(), { ...filters, subsystemId: subsystemId.value }, page.value),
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
      treeNodes.value = 'matchedTotal' in result ? (result.items as WorkTreeNode[]) : []
      items.value =
        'matchedTotal' in result
          ? flattenWorkTree(treeNodes.value).map(({ item }) => ({
              ...item,
              canEdit: item.canEdit && item.matchesFilter,
            }))
          : result.items
      matchedTotal.value = 'matchedTotal' in result ? Number(result.matchedTotal) : result.total
      selectedIds.value = selectedIds.value.filter((id) =>
        items.value.some((item) => item.id === id && item.canEdit),
      )
      total.value = result.total
      currentSubsystem.value = subsystem
    }
  } catch (cause) {
    if (current === requestId) {
      project.value = null
      currentSubsystem.value = null
      items.value = []
      treeNodes.value = []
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
    if (parent && (!['REQUIREMENT', 'TASK'].includes(parent.type) || type === 'REQUIREMENT'))
      throw new Error('需求或任务下可创建子任务和关联 BUG')
    form.value = parent
      ? workFromParent(parent, type as 'TASK' | 'BUG')
      : emptyWorkInput(type, subsystemId.value || null)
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
    saving.value = false
    await router.push(workLocation(projectId(), created.item.id, created.item.workNumber, route.fullPath))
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
  <section class="work-items-page">
    <RouterLink
      :to="projectSummaryReturn(route.query.summaryFrom) || `/projects/${projectId()}`"
      class="back-link"
      >← {{ projectSummaryReturn(route.query.summaryFrom) ? '返回风险汇总' : '返回项目' }}</RouterLink
    >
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
        <ElButton
          v-if="project.project.status !== 'ARCHIVED'"
          :disabled="saving || batchBusy"
          @click="toggleSelection"
          >{{ selectionMode ? '退出多选' : '批量处理' }}</ElButton
        >
        <div v-if="project.project.status !== 'ARCHIVED'" class="split-action">
          <ElButton type="primary" @click="openCreate(primaryCreation)"
            ><AppIcon name="plus" />{{ creationLabel(primaryCreation) }}</ElButton
          >
          <ActionMenu
            label="更多工作项操作"
            icon="down"
            :actions="[
              ...availableTypes
                .filter((type) => type !== primaryCreation)
                .map((type) => ({ key: type, label: creationLabel(type), icon: 'tasks' as const })),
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
    <div class="work-view-switch">
      <SegmentedControl
        v-model="view"
        label="工作项视图"
        :options="[
          { value: 'list', label: '列表' },
          { value: 'tree', label: '需求—任务—BUG 树' },
        ]"
      /><span v-if="!busy"
        >{{ view === 'tree' ? '匹配 ' : '' }}{{ matchedTotal }} 项{{
          view === 'tree' ? ` · ${total} 个顶层分组` : ''
        }}</span
      >
    </div>
    <ElButton
      class="mobile-filter-toggle"
      :aria-expanded="filtersExpanded"
      aria-controls="work-item-filters"
      @click="filtersExpanded = !filtersExpanded"
      >{{ filtersExpanded ? '收起筛选' : '筛选'
      }}{{ filterCount ? ` · ${filterCount} 项条件` : '' }}</ElButton
    >
    <div
      id="work-item-filters"
      class="filter-toolbar section-panel work-filters"
      :class="{ 'filters-collapsed': !filtersExpanded }"
    >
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
      <ElEmpty
        :description="
          hasFilters
            ? '没有符合筛选条件的工作项'
            : `还没有工作项，点击“${creationLabel(primaryCreation)}”开始`
        "
      >
        <ElButton v-if="hasFilters" @click="clearFilters">清除筛选</ElButton>
        <ElButton
          v-else-if="project && project.project.status !== 'ARCHIVED'"
          type="primary"
          @click="openCreate(primaryCreation)"
          >{{ creationLabel(primaryCreation) }}</ElButton
        >
      </ElEmpty>
    </div>
    <template v-else>
      <div v-if="selectionMode" class="work-batch-toolbar">
        <label class="work-batch-mobile-all"
          ><input
            type="checkbox"
            aria-label="全选本页工作项"
            :checked="pageSelected"
            :disabled="batchBusy || !editableIds.length || editableIds.length > 100"
            @change="selectedIds = ($event.target as HTMLInputElement).checked ? [...editableIds] : []"
          />全选本页</label
        >
        <span
          >已选 {{ selectedItems.length }} 项 ·
          {{
            view === 'tree'
              ? '选择本页匹配项，包含收起子项；每批最多 100 项'
              : '可全选本页有编辑权限的未结束工作项'
          }}</span
        >
        <ElButton type="primary" :disabled="!selectedItems.length || batchBusy" @click="batchDialog = true"
          >批量修改</ElButton
        >
      </div>
      <WorkItemTree
        v-if="view === 'tree'"
        :nodes="treeNodes"
        :people="projectMembers"
        :selectable="selectionMode"
        v-model:selected-ids="selectedIds"
        :selection-disabled="batchBusy"
        :can-create-children="!!project && project.project.status !== 'ARCHIVED'"
        :item-link="(item) => workLocation(projectId(), item.id, item.workNumber, route.fullPath)"
        @create="(type, parentId) => openCreate(type, parentId)"
      />
      <WorkItemList
        v-else
        :items="items"
        :people="projectMembers"
        :selectable="selectionMode"
        v-model:selected-ids="selectedIds"
        :selection-disabled="batchBusy"
        :item-link="(item) => workLocation(projectId(), item.id, item.workNumber, route.fullPath)"
      />
    </template>
    <WorkBatchEditor
      v-if="batchDialog"
      ref="batchEditor"
      :project-id="projectId()"
      :items="selectedItems"
      :members="projectMembers"
      @busy="batchBusy = $event"
      @close="batchDialog = false"
      @saved="batchSaved"
    />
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
      :title="creationLabel(form.type)"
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
        :roles="project?.roles || []"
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

<style scoped>
.work-view-switch {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
  margin: 14px 0;
}
.work-view-switch > span {
  font-size: 12px;
  color: #7a8799;
}
.work-batch-mobile-all {
  display: none;
}
@media (max-width: 760px) {
  .work-batch-mobile-all {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .work-batch-mobile-all input {
    width: 18px;
    height: 18px;
    accent-color: #3977e3;
  }
}
.work-batch-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 12px;
  margin: 14px 0;
  padding: 12px 16px;
  border: 1px solid #dce5f2;
  border-radius: 10px;
  background: #f2f6fd;
  font-size: 13px;
  color: #52647d;
}
</style>
