<script setup lang="ts">
import StatusBadge from '../../shared/StatusBadge.vue'
import RequirementAcceptanceReview from '../workitems/RequirementAcceptanceReview.vue'
import { useAcceptanceReview } from '../workitems/useAcceptanceReview'
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectScopeSelector from '../../shared/ProjectScopeSelector.vue'
import { workIsOverdue } from '../../shared/status-presentation'
import { projectScope, inScope } from '../../shared/project-scope'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { registerContextLeaveCheck } from '../../shared/navigation-guards'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElInput,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElMessageBox,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { getProject, listMembers, listSubsystems } from '../projects/api'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  getWork,
  listAllWork,
  transitionWork,
  uploadWorkEvidence,
  workPreviewUrl,
  workLocation,
  workLabel,
} from '../workitems/api'
import type { TransitionInput, WorkSummary } from '../workitems/api'
import { creationLabel, preferredCreationType, transitionLabel } from '../workitems/workflow'
import { getTaskBoard } from './board-api'
import type { BoardCard, TaskBoard } from './board-api'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))

const route = useRoute()
const router = useRouter()
const projectId = () => String(route.params.id)
const project = ref<ProjectDetail | null>(null)
const members = ref<ProjectMember[]>([])
const subsystems = ref<Subsystem[]>([])
const allItems = ref<WorkSummary[]>([])
const board = ref<TaskBoard | null>(null)
const busy = ref(true)
const saving = ref(false)
const uploading = ref(0)
const uploadedFiles = ref<string[]>([])
const fileInput = ref<HTMLInputElement | null>(null)
const error = ref('')
const dialogError = ref('')
useVisibleErrors(error, dialogError)
const acceptance = useAcceptanceReview()
const transitionDialog = ref(false)
const selectedCard = ref<BoardCard | null>(null)
const draggedCard = ref<BoardCard | null>(null)
const hoverColumn = ref('')
const filters = reactive({ type: '', subsystemId: '', ownerId: '', targetVersion: '', q: '', risk: '' })
const primaryCreation = computed(() => preferredCreationType(project.value?.roles || [], filters.type))
const mobileFilters = ref(Boolean(route.query.q || route.query.ownerId || route.query.targetVersion))
const transitionForm = reactive<TransitionInput>({
  toStatus: '',
  revision: 0,
  note: '',
  fixSummary: '',
  fixVersion: '',
  verificationNote: '',
  dispositionType: '',
  dispositionReason: '',
  duplicateOf: null,
})
const transitionDirty = computed(
  () =>
    transitionDialog.value &&
    [
      transitionForm.note,
      transitionForm.fixSummary,
      transitionForm.fixVersion,
      transitionForm.verificationNote,
      transitionForm.dispositionReason,
      acceptance.state.exceptionReason,
    ].some((value) => value.trim()),
)
async function leaveTransition() {
  if (saving.value || uploading.value) return false
  if (!transitionDirty.value) return true
  try {
    await ElMessageBox.confirm('本次流转说明尚未保存，是否放弃输入？', '流转尚未提交', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续填写',
    })
    return true
  } catch {
    return false
  }
}
async function closeTransition(done: () => void) {
  if (await leaveTransition()) done()
}
onBeforeRouteLeave(leaveTransition)
onBeforeRouteUpdate(async () => {
  if (!(await leaveTransition())) return false
  transitionDialog.value = false
  acceptance.reset()
})
const unregisterTransition = registerContextLeaveCheck(leaveTransition)
function unload(event: BeforeUnloadEvent) {
  if (transitionDirty.value || saving.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', unload)
onBeforeUnmount(() => {
  unregisterTransition()
  acceptance.reset()
  globalThis.removeEventListener('beforeunload', unload)
})
const columns = [
  { code: 'BACKLOG', label: '待处理', note: '待评审、待分派及尚未开始' },
  { code: 'IN_PROGRESS', label: '进行中', note: '实施或修复中' },
  { code: 'REVIEW', label: '待确认', note: '验收、测试或部署确认' },
  { code: 'DONE', label: '已结束', note: '完成、关闭或取消' },
] as const
const versions = computed(() =>
  [
    ...new Set(allItems.value.map((item) => item.targetVersion).filter((value): value is string => !!value)),
  ].sort(),
)
const duplicateOptions = computed(() =>
  allItems.value.filter((item) => item.type === 'BUG' && item.id !== selectedCard.value?.id),
)
const nameOf = (id: string | null) =>
  members.value.find((member) => member.id === id)?.displayName || '未指派'
const rawItemsIn = (code: string) => {
  if (!board.value) return []
  return code === 'BACKLOG'
    ? board.value.backlog
    : code === 'IN_PROGRESS'
      ? board.value.inProgress
      : code === 'REVIEW'
        ? board.value.review
        : board.value.done
}
const typeOptions = [
  { value: '', label: '全部' },
  { value: 'REQUIREMENT', label: '需求' },
  { value: 'TASK', label: '任务' },
  { value: 'BUG', label: 'BUG' },
]
const typeCounts = computed(() => {
  const scopeItems = allItems.value.filter(
    (item) =>
      inScope(item.subsystemId, projectScope(route)) &&
      (!filters.ownerId || item.ownerId === filters.ownerId) &&
      (!filters.targetVersion || item.targetVersion === filters.targetVersion),
  )
  return Object.fromEntries(
    typeOptions.map((option) => [
      option.value,
      scopeItems.filter((item) => !option.value || item.type === option.value).length,
    ]),
  )
})
const itemsIn = (code: string) =>
  rawItemsIn(code)
    .filter((card) => {
      const query = filters.q.trim().toLocaleLowerCase()
      return (
        (!query || `${card.itemKey} ${card.title}`.toLocaleLowerCase().includes(query)) &&
        (!filters.risk ||
          (filters.risk === 'blocked'
            ? card.blocked
            : filters.risk === 'overdue'
              ? workIsOverdue(card)
              : card.type === 'BUG' && !['CLOSED', 'WONT_FIX'].includes(card.status)))
      )
    })
    .sort(
      (a, b) =>
        Number(b.blocked) - Number(a.blocked) ||
        Number(workIsOverdue(b)) - Number(workIsOverdue(a)) ||
        a.priority - b.priority ||
        a.itemKey.localeCompare(b.itemKey, 'zh-CN', { numeric: true }),
    )
const visibleCount = computed(() => columns.reduce((total, column) => total + itemsIn(column.code).length, 0))
function selectType(value: string) {
  filters.type = value
  filterChanged()
}
function selectRisk(value: string) {
  filters.risk = filters.risk === value ? '' : value
  filterChanged()
}
function clearFilters() {
  Object.assign(filters, { type: '', ownerId: '', targetVersion: '', q: '', risk: '' })
  filterChanged()
}
const columnOf = (status: string) => {
  if (['IN_PROGRESS', 'FIXING'].includes(status)) return 'IN_PROGRESS'
  if (['IN_ACCEPTANCE', 'VERIFYING', 'READY_TO_DEPLOY'].includes(status)) return 'REVIEW'
  if (['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(status)) return 'DONE'
  return 'BACKLOG'
}
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [currentProject, currentMembers, currentSubs, currentBoard, items] = await Promise.all([
      getProject(projectId()),
      listMembers(projectId()),
      listSubsystems(projectId()),
      getTaskBoard(projectId(), filters),
      listAllWork(projectId()),
    ])
    if (current !== requestId) return
    project.value = currentProject
    members.value = currentMembers
    subsystems.value = currentSubs
    board.value = currentBoard
    allItems.value = items
  } catch (cause) {
    if (current === requestId) error.value = errorMessage(cause)
  } finally {
    if (current === requestId) busy.value = false
  }
}
watch(
  () => route.fullPath,
  () => {
    for (const key of Object.keys(filters) as (keyof typeof filters)[])
      filters[key] = typeof route.query[key] === 'string' ? String(route.query[key]) : ''
    const scope = projectScope(route)
    filters.subsystemId = scope === undefined ? '' : scope || 'PUBLIC'
    void load()
  },
  { immediate: true },
)
function filterChanged() {
  void router.replace({
    query: {
      ...route.query,
      type: filters.type || undefined,
      ownerId: filters.ownerId || undefined,
      targetVersion: filters.targetVersion || undefined,
      q: filters.q || undefined,
      risk: filters.risk || undefined,
    },
  })
}

watch(
  () => [transitionDialog.value, transitionForm.toStatus, selectedCard.value?.id],
  () => {
    if (
      transitionDialog.value &&
      transitionForm.toStatus === 'DONE' &&
      selectedCard.value?.type === 'REQUIREMENT'
    )
      void acceptance.load(projectId(), selectedCard.value.id)
    else acceptance.reset()
  },
)
function openTransition(card: BoardCard, nextStatus = '') {
  acceptance.reset()
  if (!card.allowedTransitions.length) return
  selectedCard.value = card
  Object.assign(transitionForm, {
    toStatus: nextStatus || card.allowedTransitions[0] || '',
    revision: card.revision,
    note: '',
    fixSummary: '',
    fixVersion: '',
    verificationNote: '',
    dispositionType: '',
    dispositionReason: '',
    duplicateOf: null,
  })
  dialogError.value = ''
  uploadedFiles.value = []
  transitionDialog.value = true
}
async function applyTransition() {
  if (!selectedCard.value || !transitionForm.toStatus || uploading.value) return
  saving.value = true
  dialogError.value = ''
  try {
    await transitionWork(projectId(), selectedCard.value.id, {
      ...transitionForm,
      ...(selectedCard.value.type === 'REQUIREMENT' && transitionForm.toStatus === 'DONE'
        ? acceptance.payload()
        : {}),
    })
    transitionDialog.value = false
    selectedCard.value = null
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
let uploadQueue: Promise<unknown> = Promise.resolve()
function uploadToSelected(file: File): Promise<string> {
  const card = selectedCard.value
  if (!card) return Promise.reject(new Error('请先选择工作项'))
  if (!file.size || file.size > 20 * 1024 * 1024) return Promise.reject(new Error('单个附件必须小于 20 MiB'))
  uploading.value += 1
  const operation = uploadQueue.then(async () => {
    const attachment = await uploadWorkEvidence(projectId(), card.id, card.revision, file)
    const current = await getWork(projectId(), card.id)
    card.revision = current.item.revision
    if (selectedCard.value?.id === card.id) {
      transitionForm.revision = card.revision
      uploadedFiles.value.push(file.name)
    }
    return workPreviewUrl(projectId(), card.id, attachment.id)
  })
  uploadQueue = operation.catch(() => undefined)
  return operation.finally(() => {
    uploading.value -= 1
  })
}
async function uploadAttachments(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files || [])
  input.value = ''
  if (files.length > 8 || files.reduce((size, file) => size + file.size, 0) > 20 * 1024 * 1024) {
    dialogError.value = '一次最多选择 8 个文件，合计不能超过 20 MiB'
    return
  }
  dialogError.value = ''
  try {
    for (const file of files) await uploadToSelected(file)
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  }
}
function dropOn(targetColumn: string) {
  const card = draggedCard.value
  draggedCard.value = null
  hoverColumn.value = ''
  if (!card || card.column === targetColumn) return
  const next = card.allowedTransitions.find(
    (status) => !['CANCELLED', 'WONT_FIX'].includes(status) && columnOf(status) === targetColumn,
  )
  if (!next) {
    error.value = '当前角色和状态不支持直接移至该列，请按工作项允许的状态顺序流转'
    return
  }
  openTransition(card, next)
}
function clearDrag() {
  draggedCard.value = null
  hoverColumn.value = ''
}
function changeDisposition(value: string) {
  if (value !== 'DUPLICATE') transitionForm.duplicateOf = null
}
</script>

<template>
  <section class="work-board-page">
    <RouterLink :to="`/projects/${projectId()}`" class="back-link"
      >← {{ board?.projectName || '返回项目' }}</RouterLink
    >
    <div class="page-heading board-page-heading">
      <div>
        <h1>工作看板</h1>
        <p class="muted">查看当前阶段，优先处理阻塞与逾期；点击下一步或拖动工作项推进。</p>
      </div>
      <RouterLink
        v-if="project && project.project.status !== 'ARCHIVED'"
        :to="{
          path: `/projects/${projectId()}/work-items`,
          query: { create: primaryCreation, subsystemId: route.query.subsystemId },
        }"
        ><ElButton type="primary">＋ {{ creationLabel(primaryCreation) }}</ElButton></RouterLink
      >
    </div>
    <ProjectNavigation :project-id="projectId()" />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <div class="board-controls section-panel">
      <div class="board-control-top">
        <div class="board-type-filters" role="group" aria-label="工作类型">
          <button
            v-for="option in typeOptions"
            :key="option.value"
            type="button"
            :aria-pressed="filters.type === option.value"
            :class="{ 'is-selected': filters.type === option.value }"
            @click="selectType(option.value)"
          >
            <StatusBadge v-if="option.value" kind="work-type" :value="option.value" /><span v-else
              >全部工作</span
            ><strong>{{ typeCounts[option.value] || 0 }}</strong>
          </button>
        </div>
        <ProjectScopeSelector :project-id="projectId()" :disabled="saving || !!uploading" />
      </div>
      <button
        type="button"
        class="board-mobile-filter-toggle"
        :aria-expanded="mobileFilters"
        @click="mobileFilters = !mobileFilters"
      >
        {{ mobileFilters ? '收起筛选' : '更多筛选' }}
      </button>
      <form class="board-filter-row" :class="{ 'is-open': mobileFilters }" @submit.prevent="filterChanged">
        <ElInput
          v-model="filters.q"
          clearable
          placeholder="搜索标题或编号"
          aria-label="搜索看板"
          @clear="filterChanged"
        />
        <ElSelect
          v-model="filters.ownerId"
          @change="filterChanged"
          filterable
          placeholder="全部负责人"
          aria-label="看板负责人"
          ><ElOption value="" label="全部负责人" /><ElOption
            v-for="person in members"
            :key="person.id"
            :value="person.id"
            :label="person.displayName"
        /></ElSelect>
        <ElSelect
          v-model="filters.targetVersion"
          @change="filterChanged"
          filterable
          placeholder="全部目标版本"
          aria-label="看板目标版本"
          ><ElOption value="" label="全部目标版本" /><ElOption
            v-for="version in versions"
            :key="version"
            :value="version"
            :label="version"
        /></ElSelect>
        <ElButton native-type="submit">查找</ElButton>
      </form>
    </div>
    <ElSkeleton v-if="busy" :rows="8" animated class="state-card" />
    <template v-else-if="board">
      <div class="board-risk-strip board-risk-filters" aria-label="看板风险筛选">
        <button
          type="button"
          class="risk-bugs"
          :aria-pressed="filters.risk === 'bugs'"
          @click="selectRisk('bugs')"
        >
          未关闭 BUG <strong>{{ board.openBugs }}</strong>
        </button>
        <button
          type="button"
          class="risk-blocked"
          :aria-pressed="filters.risk === 'blocked'"
          @click="selectRisk('blocked')"
        >
          阻塞 <strong>{{ board.blockedItems }}</strong>
        </button>
        <button
          type="button"
          class="risk-overdue"
          :aria-pressed="filters.risk === 'overdue'"
          @click="selectRisk('overdue')"
        >
          逾期 <strong>{{ board.overdueItems }}</strong>
        </button>
        <span class="board-visible-count">显示 {{ visibleCount }} 项 · 风险事项优先</span>
        <ElButton
          v-if="filters.risk || filters.q || filters.type || filters.ownerId || filters.targetVersion"
          text
          @click="clearFilters"
          >清除筛选</ElButton
        >
      </div>
      <div class="task-board-grid">
        <section
          v-for="column in columns"
          :key="column.code"
          class="task-board-column"
          :data-stage="column.code"
          :class="{ 'drop-target': hoverColumn === column.code }"
          @dragover.prevent="hoverColumn = column.code"
          @dragleave="hoverColumn = ''"
          @drop.prevent="dropOn(column.code)"
        >
          <header>
            <h2>
              <span class="board-stage-dot" aria-hidden="true"></span>{{ column.label }}
              <strong>{{ itemsIn(column.code).length }}</strong>
            </h2>
            <p>{{ column.note }}</p>
          </header>
          <div class="task-board-cards">
            <p v-if="!itemsIn(column.code).length" class="board-column-empty">此阶段暂无工作</p>
            <article
              v-for="card in itemsIn(column.code)"
              :key="card.id"
              class="task-board-card"
              :class="{ 'is-blocked': card.blocked, 'is-overdue': workIsOverdue(card) }"
              :draggable="card.allowedTransitions.length > 0"
              @dragstart="draggedCard = card"
              @dragend="clearDrag"
            >
              <div class="task-board-card-top">
                <StatusBadge kind="work-type" :value="card.type" size="small" /><span class="project-key">{{
                  workLabel(card)
                }}</span>
              </div>
              <RouterLink
                :to="workLocation(projectId(), card.id, card.workNumber, route.fullPath)"
                class="task-board-title"
                >{{ card.title }}</RouterLink
              >
              <div class="task-board-tags">
                <StatusBadge kind="work-status" :value="card.status" size="small" /><StatusBadge
                  v-if="card.blocked"
                  kind="risk"
                  value="BLOCKED"
                  size="small"
                /><StatusBadge v-if="workIsOverdue(card)" kind="risk" value="OVERDUE" size="small" />
              </div>
              <div class="board-card-person">
                <span class="board-person-avatar" aria-hidden="true">{{
                  nameOf(card.ownerId).slice(0, 1)
                }}</span
                ><span>{{ nameOf(card.ownerId) }}</span
                ><StatusBadge kind="priority" :value="card.priority" size="small" />
              </div>
              <div class="board-card-bottom">
                <div class="board-card-deadline">
                  <span>{{ card.targetDate ? `目标 ${card.targetDate.slice(5)}` : '未设日期' }}</span
                  ><span v-if="card.targetVersion">{{ card.targetVersion }}</span>
                </div>
                <ElButton
                  v-if="card.allowedTransitions.length"
                  class="board-next-action"
                  text
                  type="primary"
                  @click="openTransition(card)"
                  >{{ transitionLabel(card.status, card.allowedTransitions[0] || '') }} →</ElButton
                >
              </div>
            </article>
          </div>
        </section>
      </div>
      <p v-if="!visibleCount" class="board-empty-help">
        当前范围没有符合条件的工作项。可以调整筛选，或从“新建任务”开始。
      </p>
    </template>
    <ElDialog
      v-model="transitionDialog"
      :title="`${selectedCard?.itemKey || ''} · 状态流转`"
      width="min(570px, 94vw)"
      :before-close="closeTransition"
      :show-close="!saving && !uploading"
      :close-on-click-modal="!saving && !uploading"
    >
      <ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <RequirementAcceptanceReview
        v-if="selectedCard?.type === 'REQUIREMENT' && transitionForm.toStatus === 'DONE'"
        v-model="acceptance.state.exceptionReason"
        :preview="acceptance.state.preview"
        :busy="acceptance.state.busy"
        :error="acceptance.state.error"
        @retry="selectedCard && acceptance.load(projectId(), selectedCard.id)"
      />
      <p>目标状态</p>
      <ElSelect v-model="transitionForm.toStatus" :disabled="saving">
        <ElOption
          v-for="status in selectedCard?.allowedTransitions || []"
          :key="status"
          :value="status"
          :label="transitionLabel(selectedCard?.status || '', status)"
        />
      </ElSelect>
      <p class="muted">回退、重开或取消时须填写原因；修复与回归还需填写对应记录。</p>
      <RichTextEditor
        v-model="transitionForm.note"
        label="流转说明或原因"
        compact
        :disabled="saving || !!uploading"
        :image-upload="uploadToSelected"
      />
      <template v-if="selectedCard?.type === 'BUG' && transitionForm.toStatus === 'VERIFYING'">
        <p>修复说明</p>
        <RichTextEditor
          v-model="transitionForm.fixSummary"
          label="修复说明"
          compact
          :disabled="saving || !!uploading"
          :image-upload="uploadToSelected"
        />
        <p>修复版本</p>
        <ElInput v-model="transitionForm.fixVersion" placeholder="可验证的构建或版本" />
      </template>
      <template
        v-if="
          selectedCard?.type === 'BUG' &&
          selectedCard.status === 'VERIFYING' &&
          ['READY_TO_DEPLOY', 'NEW'].includes(transitionForm.toStatus)
        "
      >
        <p>测试回归记录</p>
        <RichTextEditor
          v-model="transitionForm.verificationNote"
          label="测试回归记录"
          compact
          :disabled="saving || !!uploading"
          :image-upload="uploadToSelected"
        />
      </template>
      <template v-if="transitionForm.toStatus === 'WONT_FIX'">
        <p>不处理类别</p>
        <ElSelect
          v-model="transitionForm.dispositionType"
          placeholder="请选择类别"
          @change="changeDisposition"
        >
          <ElOption value="DUPLICATE" label="重复缺陷" />
          <ElOption value="NOT_BUG" label="非缺陷" />
          <ElOption value="CANNOT_REPRODUCE" label="无法复现" />
          <ElOption value="OTHER" label="其他" />
        </ElSelect>
        <p>不处理原因</p>
        <RichTextEditor
          v-model="transitionForm.dispositionReason"
          label="不处理原因"
          compact
          :disabled="saving || !!uploading"
          :image-upload="uploadToSelected"
        />
        <template v-if="transitionForm.dispositionType === 'DUPLICATE'">
          <p>关联原 BUG</p>
          <ElSelect v-model="transitionForm.duplicateOf" filterable placeholder="选择原 BUG">
            <ElOption
              v-for="item in duplicateOptions"
              :key="item.id"
              :value="item.id"
              :label="`${item.itemKey} · ${item.title}`"
            />
          </ElSelect>
        </template>
      </template>
      <div class="rich-attachments">
        <input
          ref="fileInput"
          class="visually-hidden"
          type="file"
          multiple
          accept="image/png,image/jpeg,image/webp,application/pdf,video/mp4,.txt,.log"
          @change="uploadAttachments"
        />
        <ElButton :disabled="saving || !!uploading" @click="fileInput?.click()">添加附件</ElButton>
        <p class="field-help">附件会立即保存到工作项；每次最多 8 个，合计不超过 20 MiB。</p>
        <p v-if="uploadedFiles.length" class="field-help">已保存：{{ uploadedFiles.join('、') }}</p>
      </div>
      <template #footer>
        <ElButton :disabled="saving || !!uploading" @click="closeTransition(() => (transitionDialog = false))"
          >取消</ElButton
        >
        <ElButton type="primary" :loading="saving" :disabled="!!uploading" @click="applyTransition"
          >确认流转</ElButton
        >
      </template>
    </ElDialog>
  </section>
</template>
