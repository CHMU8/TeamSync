<script setup lang="ts">
import ProjectNavigation from '../../shared/ProjectNavigation.vue'
import ProjectScopeSelector from '../../shared/ProjectScopeSelector.vue'
import { projectScope } from '../../shared/project-scope'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElInput,
  ElOption,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { getProject, listMembers, listSubsystems, priorityLabel } from '../projects/api'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  getWork,
  listAllWork,
  transitionWork,
  uploadWorkEvidence,
  workPreviewUrl,
  workStatusLabel,
  workStatusType,
  workTypeLabel,
  workUrl,
} from '../workitems/api'
import type { TransitionInput, WorkSummary } from '../workitems/api'
import { transitionLabel } from '../workitems/workflow'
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
const transitionDialog = ref(false)
const selectedCard = ref<BoardCard | null>(null)
const draggedCard = ref<BoardCard | null>(null)
const hoverColumn = ref('')
const filters = reactive({ type: '', subsystemId: '', ownerId: '', targetVersion: '' })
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
const columns = [
  { code: 'BACKLOG', label: '待处理', note: '待评审、待分派及尚未开始' },
  { code: 'IN_PROGRESS', label: '进行中', note: '实施或修复中' },
  { code: 'REVIEW', label: '待验收', note: '等待验收或回归' },
  { code: 'DONE', label: '已结束', note: '已完成、已关闭、已取消或不处理' },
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
const itemsIn = (code: string) => {
  if (!board.value) return []
  return code === 'BACKLOG'
    ? board.value.backlog
    : code === 'IN_PROGRESS'
      ? board.value.inProgress
      : code === 'REVIEW'
        ? board.value.review
        : board.value.done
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
    },
  })
}

function openTransition(card: BoardCard, nextStatus = '') {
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
    await transitionWork(projectId(), selectedCard.value.id, { ...transitionForm })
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
  <section>
    <RouterLink :to="`/projects/${projectId()}`" class="back-link">← 返回项目</RouterLink>
    <div class="page-heading">
      <div>
        <span class="eyebrow">{{ board?.projectKey || 'WORK BOARD' }}</span>
        <h1>任务状态看板</h1>
        <p class="muted">按实际工作项状态分列；拖动卡片时仍需确认合法流转及必要记录。</p>
      </div>
    </div>
    <ProjectNavigation :project-id="projectId()" />
    <ProjectScopeSelector :project-id="projectId()" :disabled="saving || !!uploading" />
    <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
    <div class="board-filters filter-toolbar section-panel">
      <ElSelect v-model="filters.type" @change="filterChanged" placeholder="全部类型">
        <ElOption value="" label="全部类型" />
        <ElOption value="REQUIREMENT" label="需求" />
        <ElOption value="TASK" label="任务" />
        <ElOption value="BUG" label="BUG" />
      </ElSelect>
      <ElSelect v-model="filters.ownerId" @change="filterChanged" filterable placeholder="全部负责人">
        <ElOption value="" label="全部负责人" />
        <ElOption
          v-for="person in members"
          :key="person.id"
          :value="person.id"
          :label="`${person.displayName} (${person.username})`"
        />
      </ElSelect>
      <ElSelect v-model="filters.targetVersion" @change="filterChanged" filterable placeholder="全部目标版本">
        <ElOption value="" label="全部目标版本" />
        <ElOption v-for="version in versions" :key="version" :value="version" :label="version" />
      </ElSelect>
    </div>
    <ElSkeleton v-if="busy" :rows="8" animated class="state-card" />
    <template v-else-if="board">
      <div class="board-risk-strip">
        <span
          >未关闭 BUG <strong>{{ board.openBugs }}</strong></span
        >
        <span
          >阻塞 <strong>{{ board.blockedItems }}</strong></span
        >
        <span
          >逾期 <strong>{{ board.overdueItems }}</strong></span
        >
        <span>当前仅统计可访问的工作项</span>
      </div>
      <div class="task-board-grid">
        <section
          v-for="column in columns"
          :key="column.code"
          class="task-board-column"
          :class="{ 'drop-target': hoverColumn === column.code }"
          @dragover.prevent="hoverColumn = column.code"
          @dragleave="hoverColumn = ''"
          @drop.prevent="dropOn(column.code)"
        >
          <header>
            <h2>
              {{ column.label }} <span>{{ itemsIn(column.code).length }}</span>
            </h2>
            <p>{{ column.note }}</p>
          </header>
          <ElEmpty v-if="!itemsIn(column.code).length" description="暂无工作项" :image-size="70" />
          <article
            v-for="card in itemsIn(column.code)"
            :key="card.id"
            class="task-board-card"
            :draggable="card.allowedTransitions.length > 0"
            @dragstart="draggedCard = card"
            @dragend="clearDrag"
          >
            <div class="task-board-card-top">
              <span class="project-key">{{ card.itemKey }}</span>
              <ElTag effect="plain" size="small">{{ workTypeLabel(card.type) }}</ElTag>
            </div>
            <RouterLink
              :to="{
                path: workUrl(projectId(), card.id),
                query: { from: route.fullPath, subsystemId: route.query.subsystemId },
              }"
              class="task-board-title"
              >{{ card.title }}</RouterLink
            >
            <div class="task-board-tags">
              <ElTag
                :type="workStatusType(card.status)"
                :class="`work-status--${card.status.toLowerCase()}`"
                effect="light"
                size="small"
                >{{ workStatusLabel(card.status) }}</ElTag
              >
              <ElTag v-if="card.blocked" type="danger" effect="plain" size="small">阻塞</ElTag>
              <span>{{ priorityLabel(card.priority) }}</span>
            </div>
            <p>负责人：{{ nameOf(card.ownerId) }}</p>
            <p v-if="card.targetVersion">目标版本：{{ card.targetVersion }}</p>
            <p v-if="card.targetDate">目标日期：{{ card.targetDate }}</p>
            <ElButton v-if="card.allowedTransitions.length" text type="primary" @click="openTransition(card)"
              >流转状态</ElButton
            >
          </article>
        </section>
      </div>
    </template>
    <ElDialog
      v-model="transitionDialog"
      :title="`${selectedCard?.itemKey || ''} · 状态流转`"
      width="min(570px, 94vw)"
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
        <ElButton :disabled="saving || !!uploading" @click="transitionDialog = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" :disabled="!!uploading" @click="applyTransition"
          >确认流转</ElButton
        >
      </template>
    </ElDialog>
  </section>
</template>
