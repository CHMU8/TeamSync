<script setup lang="ts">
import ActionMenu from '../../shared/ActionMenu.vue'
import type { MenuAction } from '../../shared/icons'
import { safeWorkspaceReturn, workspaceReturnLabel } from '../../shared/project-scope'
import { personalReturnPath } from '../../shared/workspace-navigation'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'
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
import { renderMarkdown } from '../../shared/markdown'
import { useAuthStore } from '../auth/store'
import type { AccountOption } from '../accounts/api'
import { fixedVersionUrl, listAllDocuments, listVersions } from '../documents/api'
import type { DocumentSummary, Version } from '../documents/api'
import { getProject, listMembers, listSubsystems, priorityLabel } from '../projects/api'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  addWorkDependency,
  createWorkComment,
  eligibleWorkMembers,
  getWork,
  linkWorkDocument,
  listAllWork,
  listWorkComments,
  setWorkBlocked,
  transitionWork,
  updateWorkWithAttachments,
  uploadWorkEvidence,
  workAttachmentUrl,
  workDispositionLabel,
  workPreviewUrl,
  workSeverityLabel,
  workStatusLabel,
  workStatusType,
  workTypeLabel,
  workUrl,
} from './api'
import type { TransitionInput, WorkComment, WorkDetail, WorkInput, WorkSummary } from './api'
import type { PendingWorkFile } from './pending'
import { transitionLabel, workHistoryLabel, workNextStep } from './workflow'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))
const WorkEditor = defineAsyncComponent(() => import('./WorkEditor.vue'))

const route = useRoute()
const auth = useAuthStore()
const projectId = () => String(route.params.id)
const itemId = () => String(route.params.itemId)
const detail = ref<WorkDetail | null>(null)
const returnPath = computed(() => {
  const from = route.query.from
  const workspace = personalReturnPath(from)
  if (workspace) return workspace
  const list = `/projects/${projectId()}/work-items`
  const scope = detail.value?.item.subsystemId
  const subsystemList = scope ? `/projects/${projectId()}/subsystems/${scope}` : ''
  const projectReturn = safeWorkspaceReturn(from, projectId())
  if (projectReturn) return projectReturn
  return typeof from === 'string' &&
    (from === '/work-items/mine' ||
      from === list ||
      from.startsWith(`${list}?`) ||
      Boolean(subsystemList && (from === subsystemList || from.startsWith(`${subsystemList}?`))))
    ? from
    : subsystemList || list
})
const project = ref<ProjectDetail | null>(null)
const members = ref<ProjectMember[]>([])
const eligible = ref<AccountOption[]>([])
const subsystems = ref<Subsystem[]>([])
const parents = ref<WorkSummary[]>([])
const documents = ref<DocumentSummary[]>([])
const versions = ref<Version[]>([])
const dependencyOptions = ref<WorkSummary[]>([])
const duplicateOptions = ref<WorkSummary[]>([])
const comments = ref<WorkComment[]>([])
const commentTotal = ref(0)
const commentPage = ref(1)
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const dialogError = ref('')
useVisibleErrors(error, dialogError)
const editDialog = ref(false)
const editor = ref<{ confirmDiscard: () => Promise<boolean>; markSaved: () => void } | null>(null)
const canLeave = () => !editDialog.value || (!saving.value && (editor.value?.confirmDiscard() ?? true))
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async () => {
  if (!(await canLeave())) return false
  editDialog.value = false
})
async function closeEditor(done: () => void) {
  if (await canLeave()) done()
}
const transitionDialog = ref(false)
const linkDialog = ref(false)
const dependencyDialog = ref(false)
const blockedDialog = ref(false)
const editInput = ref<WorkInput | null>(null)
const fileInput = ref<HTMLInputElement | null>(null)
const selectedDocument = ref('')
const selectedVersion = ref('')
const selectedPredecessor = ref('')
const replyTo = ref<WorkComment | null>(null)
const commentForm = reactive({
  body: '',
  mentionUserIds: [] as string[],
  requestKey: globalThis.crypto.randomUUID(),
})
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
watch(
  () => transitionForm.dispositionType,
  (type) => {
    if (type !== 'DUPLICATE') transitionForm.duplicateOf = null
  },
)
const blockForm = reactive({ blocked: false, reason: '' })
const nameOf = (id: string | null) => members.value.find((m) => m.id === id)?.displayName || '未指定'
const archived = () => project.value?.project.status === 'ARCHIVED'
let requestId = 0
async function load() {
  const current = ++requestId
  busy.value = true
  error.value = ''
  try {
    const [currentDetail, currentProject, currentMembers, scopes, discussion] = await Promise.all([
      getWork(projectId(), itemId()),
      getProject(projectId()),
      listMembers(projectId()),
      listSubsystems(projectId()),
      listWorkComments(projectId(), itemId(), commentPage.value),
    ])
    const people = await eligibleWorkMembers(projectId(), currentDetail.item.subsystemId)
    if (current === requestId) {
      detail.value = currentDetail
      project.value = currentProject
      members.value = currentMembers
      eligible.value = people
      subsystems.value = scopes
      comments.value = discussion.items
      commentTotal.value = discussion.total
    }
  } catch (cause) {
    if (current === requestId) {
      detail.value = null
      error.value = errorMessage(cause)
    }
  } finally {
    if (current === requestId) busy.value = false
  }
}
async function loadScopeOptions() {
  if (!detail.value) return
  const scope = detail.value.item.subsystemId
  const [people, requirements, tasks] = await Promise.all([
    eligibleWorkMembers(projectId(), scope),
    listAllWork(projectId(), { type: 'REQUIREMENT' }),
    listAllWork(projectId(), { type: 'TASK' }),
  ])
  eligible.value = people
  parents.value = [...requirements, ...tasks].filter((item) => item.subsystemId === scope)
}
async function openEdit() {
  if (!detail.value) return
  const item = detail.value.item
  editInput.value = {
    type: item.type,
    subsystemId: item.subsystemId,
    title: item.title,
    description: item.description,
    acceptanceCriteria: item.acceptanceCriteria,
    priority: item.priority,
    severity: item.severity,
    ownerId: item.ownerId,
    reviewerId: item.reviewerId,
    parentId: item.parentId,
    targetDate: item.targetDate,
    targetVersion: item.targetVersion || '',
    estimatedHours: item.estimatedHours,
    collaboratorIds: [...detail.value.collaboratorIds],
    detectedVersion: item.detectedVersion || '',
    environment: item.environment || '',
    stepsToReproduce: item.stepsToReproduce || '',
    expectedResult: item.expectedResult || '',
    actualResult: item.actualResult || '',
    frequency: item.frequency || '',
    revision: item.revision,
    status: item.status,
  }
  dialogError.value = ''
  try {
    await loadScopeOptions()
    editDialog.value = true
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function saveEdit(input: WorkInput, files: PendingWorkFile[]) {
  saving.value = true
  dialogError.value = ''
  try {
    await updateWorkWithAttachments(projectId(), itemId(), input, files)
    editor.value?.markSaved()
    editDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function openTransition(status: string) {
  if (!detail.value) return
  Object.assign(transitionForm, {
    toStatus: status,
    revision: detail.value.item.revision,
    note: '',
    fixSummary: detail.value.item.fixSummary || '',
    fixVersion: detail.value.item.fixVersion || '',
    verificationNote: '',
    dispositionType: '',
    dispositionReason: '',
    duplicateOf: null,
  })
  dialogError.value = ''
  transitionDialog.value = true
  if (status === 'WONT_FIX') {
    try {
      duplicateOptions.value = (await listAllWork(projectId(), { type: 'BUG' })).filter(
        (item) => item.id !== itemId(),
      )
    } catch (cause) {
      dialogError.value = errorMessage(cause)
    }
  }
}
async function applyTransition() {
  saving.value = true
  dialogError.value = ''
  try {
    await transitionWork(projectId(), itemId(), { ...transitionForm })
    transitionDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
function openBlocked() {
  if (!detail.value) return
  Object.assign(blockForm, { blocked: !detail.value.item.blocked, reason: '' })
  dialogError.value = ''
  blockedDialog.value = true
}
async function saveBlocked() {
  if (!detail.value) return
  saving.value = true
  dialogError.value = ''
  try {
    await setWorkBlocked(
      projectId(),
      itemId(),
      blockForm.blocked,
      blockForm.reason,
      detail.value.item.revision,
    )
    blockedDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function openLink() {
  if (!detail.value) return
  dialogError.value = ''
  selectedDocument.value = ''
  selectedVersion.value = ''
  versions.value = []
  try {
    const result = await listAllDocuments(projectId(), { state: 'published' })
    documents.value = result.filter(
      (doc) =>
        doc.currentVersionId &&
        (doc.subsystemId === null || doc.subsystemId === detail.value?.item.subsystemId),
    )
    linkDialog.value = true
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function chooseDocument(id: string) {
  selectedDocument.value = id
  selectedVersion.value = ''
  try {
    versions.value = await listVersions(projectId(), id)
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  }
}
async function saveLink() {
  if (!selectedDocument.value || !selectedVersion.value) {
    dialogError.value = '请选择资料和固定版本'
    return
  }
  saving.value = true
  dialogError.value = ''
  try {
    await linkWorkDocument(projectId(), itemId(), selectedDocument.value, selectedVersion.value)
    linkDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function openDependency() {
  if (!detail.value) return
  dialogError.value = ''
  selectedPredecessor.value = ''
  try {
    const result = await listAllWork(projectId())
    dependencyOptions.value = result.filter(
      (item) => item.id !== itemId() && item.subsystemId === detail.value?.item.subsystemId,
    )
    dependencyDialog.value = true
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function saveDependency() {
  if (!selectedPredecessor.value) {
    dialogError.value = '请选择前置工作项'
    return
  }
  saving.value = true
  dialogError.value = ''
  try {
    await addWorkDependency(projectId(), itemId(), selectedPredecessor.value)
    dependencyDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function uploadEvidence(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file || !detail.value) return
  if (file.size > 20 * 1024 * 1024) {
    error.value = '单个文件不能超过 20 MiB'
    input.value = ''
    return
  }
  saving.value = true
  error.value = ''
  try {
    await uploadWorkEvidence(projectId(), itemId(), detail.value.item.revision, file)
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
    input.value = ''
  }
}
let inlineUploadQueue: Promise<unknown> = Promise.resolve()
function uploadInlineImage(file: File): Promise<string> {
  const operation = inlineUploadQueue.then(async () => {
    if (!detail.value) throw new Error('工作项尚未加载完成')
    const attachment = await uploadWorkEvidence(projectId(), itemId(), detail.value.item.revision, file)
    detail.value = await getWork(projectId(), itemId())
    if (transitionDialog.value) transitionForm.revision = detail.value.item.revision
    return workPreviewUrl(projectId(), itemId(), attachment.id)
  })
  inlineUploadQueue = operation.catch(() => undefined)
  return operation
}
async function loadComments() {
  try {
    const result = await listWorkComments(projectId(), itemId(), commentPage.value)
    comments.value = result.items
    commentTotal.value = result.total
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
function reply(comment: WorkComment) {
  replyTo.value = comment.parentId
    ? comments.value.find((item) => item.id === comment.parentId) || comment
    : comment
  commentForm.requestKey = globalThis.crypto.randomUUID()
}
async function postComment() {
  if (!commentForm.body.trim()) {
    error.value = '请填写反馈内容'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await createWorkComment(projectId(), itemId(), {
      parentId: replyTo.value?.id || null,
      body: commentForm.body,
      requestKey: commentForm.requestKey,
      mentionUserIds: commentForm.mentionUserIds,
    })
    Object.assign(commentForm, { body: '', mentionUserIds: [], requestKey: globalThis.crypto.randomUUID() })
    replyTo.value = null
    await loadComments()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
const preferredTransition = computed(() =>
  detail.value?.allowedTransitions.find((status) => !['CANCELLED', 'WONT_FIX'].includes(status)),
)
const canMarkBlocked = computed(
  () =>
    !!detail.value?.canEdit &&
    (detail.value.item.ownerId === auth.user?.id || !!project.value?.roles.includes('MANAGER')),
)
const otherWorkActions = computed<MenuAction[]>(() => {
  const current = detail.value
  if (!current) return []
  const actions: MenuAction[] = current.allowedTransitions
    .filter((status) => status !== preferredTransition.value)
    .map((status) => ({
      key: status,
      label: transitionLabel(current.item.status, status),
      danger: ['CANCELLED', 'WONT_FIX'].includes(status),
    }))
  if (canMarkBlocked.value)
    actions.push({
      key: 'blocked',
      label: current.item.blocked ? '解除阻塞' : '标记阻塞',
      divided: !!actions.length,
    })
  return actions
})
watch(
  () => [route.params.id, route.params.itemId],
  () => {
    commentPage.value = 1
    load()
  },
  { immediate: true },
)
watch(
  () => [commentForm.body, commentForm.mentionUserIds.join(',')],
  () => {
    commentForm.requestKey = globalThis.crypto.randomUUID()
  },
)
</script>
<template>
  <section>
    <RouterLink :to="returnPath" class="back-link">← {{ workspaceReturnLabel(returnPath) }}</RouterLink>
    <ElSkeleton v-if="busy" :rows="9" animated class="state-card" />
    <div v-else-if="error && !detail" class="state-card">
      <ElAlert :title="error" type="error" :closable="false" show-icon /><ElButton @click="load"
        >重试</ElButton
      >
    </div>
    <template v-else-if="detail"
      ><div class="page-heading">
        <div>
          <span class="eyebrow">{{ detail.item.itemKey }} · {{ workTypeLabel(detail.item.type) }}</span>
          <h1>{{ detail.item.title }}</h1>
          <p class="muted">{{ project?.project.name }}</p>
        </div>
        <div class="heading-actions">
          <ElTag effect="plain">{{ priorityLabel(detail.item.priority) }}</ElTag
          ><ElTag
            :type="workStatusType(detail.item.status)"
            :class="`work-status--${detail.item.status.toLowerCase()}`"
            effect="light"
            >{{ workStatusLabel(detail.item.status) }}</ElTag
          ><ElTag v-if="detail.item.blocked" type="danger" effect="light">阻塞</ElTag
          ><ElButton v-if="detail.canEdit" @click="openEdit">编辑</ElButton>
          <RouterLink
            v-if="detail.item.type === 'REQUIREMENT' && detail.canCoordinate"
            :to="`/projects/${projectId()}/work-items?create=TASK&parentId=${itemId()}`"
            ><ElButton type="primary">拆分任务</ElButton></RouterLink
          >
        </div>
      </div>
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
      <article class="detail-panel section-panel">
        <div class="section-title">
          <h2>工作项信息</h2>
          <div v-if="!archived()" class="heading-actions">
            <ElButton
              v-if="preferredTransition"
              type="primary"
              @click="openTransition(preferredTransition)"
              >{{ transitionLabel(detail.item.status, preferredTransition) }}</ElButton
            >
            <ActionMenu
              v-if="otherWorkActions.length"
              label="更多工作项操作"
              :actions="otherWorkActions"
              @select="$event === 'blocked' ? openBlocked() : openTransition($event)"
            />
          </div>
        </div>
        <p class="workflow-next-step">{{ workNextStep(detail.item, nameOf(detail.item.reviewerId)) }}</p>
        <div
          v-if="detail.item.description"
          class="markdown-preview rich-content"
          v-html="renderMarkdown(detail.item.description)"
        ></div>
        <p v-else class="muted">暂无说明</p>
        <dl class="project-facts">
          <div>
            <dt>状态 / 负责人</dt>
            <dd>
              <ElTag
                :type="workStatusType(detail.item.status)"
                :class="`work-status--${detail.item.status.toLowerCase()}`"
                effect="light"
                size="small"
                >{{ workStatusLabel(detail.item.status) }}</ElTag
              >
              · {{ nameOf(detail.item.ownerId) }}
            </dd>
          </div>
          <div>
            <dt>{{ detail.item.type === 'BUG' ? '验证人' : '验收人' }}</dt>
            <dd>
              {{
                detail.item.reviewerId
                  ? nameOf(detail.item.reviewerId)
                  : detail.item.type === 'TASK'
                    ? '项目经理（未单独指定）'
                    : detail.item.type === 'BUG'
                      ? '测试或项目经理'
                      : '产品或项目经理'
              }}
            </dd>
          </div>
          <div>
            <dt>归属</dt>
            <dd>
              {{
                detail.item.subsystemId
                  ? subsystems.find((item) => item.id === detail?.item.subsystemId)?.name || '子系统'
                  : '项目公共区'
              }}
            </dd>
          </div>
          <div v-if="detail.item.targetDate">
            <dt>目标日期</dt>
            <dd>{{ detail.item.targetDate }}</dd>
          </div>
          <div v-if="detail.item.targetVersion">
            <dt>目标版本</dt>
            <dd>{{ detail.item.targetVersion }}</dd>
          </div>
          <div v-if="detail.item.estimatedHours != null">
            <dt>估算工时</dt>
            <dd>{{ detail.item.estimatedHours }} 小时</dd>
          </div>
          <div v-if="detail.item.blocked">
            <dt>阻塞原因</dt>
            <dd class="markdown-preview rich-content" v-html="renderMarkdown(detail.item.blockReason)"></dd>
          </div>
          <div v-if="detail.parent">
            <dt>所属需求或任务</dt>
            <dd>
              <RouterLink :to="workUrl(projectId(), detail.parent.id)">{{
                detail.parent.itemKey + ' · ' + detail.parent.title
              }}</RouterLink>
            </dd>
          </div>
        </dl>
      </article>
      <article v-if="detail.children.length" class="detail-panel section-panel">
        <h2>拆分工作项</h2>
        <div class="attachment-list">
          <RouterLink
            v-for="child in detail.children"
            :key="child.id"
            :to="workUrl(projectId(), child.id)"
            class="attachment-link"
            >{{ child.itemKey }} · {{ child.title }}
            <ElTag
              :type="workStatusType(child.status)"
              :class="`work-status--${child.status.toLowerCase()}`"
              effect="light"
              size="small"
              >{{ workStatusLabel(child.status) }}</ElTag
            ></RouterLink
          >
        </div>
      </article>
      <article
        v-if="detail.item.type === 'REQUIREMENT' && detail.item.acceptanceCriteria"
        class="detail-panel section-panel"
      >
        <h2>验收标准</h2>
        <div
          v-if="detail.item.acceptanceCriteria"
          class="markdown-preview rich-content"
          v-html="renderMarkdown(detail.item.acceptanceCriteria)"
        ></div>
        <p v-else class="muted">暂无单独验收标准</p>
      </article>
      <article v-if="detail.item.type === 'BUG'" class="detail-panel section-panel">
        <h2>BUG 复现与回归</h2>
        <dl class="project-facts">
          <div>
            <dt>严重程度</dt>
            <dd>{{ workSeverityLabel(detail.item.severity) }}</dd>
          </div>
          <div>
            <dt>发现版本 / 环境</dt>
            <dd>{{ detail.item.detectedVersion || '未知' }} · {{ detail.item.environment || '未知' }}</dd>
          </div>
          <div>
            <dt>复现步骤</dt>
            <dd
              class="markdown-preview rich-content"
              v-html="renderMarkdown(detail.item.stepsToReproduce || '')"
            ></dd>
          </div>
          <div>
            <dt>预期结果</dt>
            <dd
              class="markdown-preview rich-content"
              v-html="renderMarkdown(detail.item.expectedResult || '')"
            ></dd>
          </div>
          <div>
            <dt>实际结果</dt>
            <dd
              class="markdown-preview rich-content"
              v-html="renderMarkdown(detail.item.actualResult || '')"
            ></dd>
          </div>
          <div v-if="detail.item.frequency">
            <dt>发生频率</dt>
            <dd>{{ detail.item.frequency }}</dd>
          </div>
          <div v-if="detail.item.fixSummary">
            <dt>修复说明 / 版本</dt>
            <dd>
              <div
                class="markdown-preview rich-content"
                v-html="renderMarkdown(detail.item.fixSummary || '')"
              ></div>
              <span v-if="detail.item.fixVersion" class="muted">版本：{{ detail.item.fixVersion }}</span>
            </dd>
          </div>
          <div v-if="detail.item.verificationNote">
            <dt>回归记录</dt>
            <dd
              class="markdown-preview rich-content"
              v-html="renderMarkdown(detail.item.verificationNote)"
            ></dd>
          </div>
          <div v-if="detail.item.dispositionReason">
            <dt>不处理类别 / 原因</dt>
            <dd>
              <span>{{ workDispositionLabel(detail.item.dispositionType) }}</span>
              <div
                class="markdown-preview rich-content"
                v-html="renderMarkdown(detail.item.dispositionReason)"
              ></div>
            </dd>
          </div>
          <div v-if="detail.item.duplicateOf">
            <dt>原 BUG</dt>
            <dd>
              <RouterLink :to="workUrl(projectId(), detail.item.duplicateOf)">查看原 BUG</RouterLink>
            </dd>
          </div>
        </dl>
      </article>
      <article v-if="detail.item.type !== 'TASK'" class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>固定资料版本</h2>
            <p class="muted">引用不会随资料更新自动改到新版。</p>
          </div>
          <ElButton v-if="detail.canCoordinate" @click="openLink">关联正式资料</ElButton>
        </div>
        <ElEmpty v-if="!detail.documents.length" description="尚未关联资料版本" />
        <div v-else class="attachment-list">
          <RouterLink
            v-for="link in detail.documents"
            :key="link.versionId"
            :to="fixedVersionUrl(projectId(), link.documentId, link.versionId)"
            class="attachment-link"
            ><strong>{{ link.title }} · {{ link.versionLabel }}</strong
            ><ElTag v-if="link.newerAvailable" type="warning" effect="plain"
              >有较新版本，引用仍指向旧版</ElTag
            ></RouterLink
          >
        </div>
      </article>
      <article v-if="detail.item.type !== 'TASK'" class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>前置依赖</h2>
            <p class="muted">依赖只允许同项目、同子系统，且不能成环。</p>
          </div>
          <ElButton v-if="detail.canCoordinate" @click="openDependency">添加前置项</ElButton>
        </div>
        <div v-if="detail.predecessorIds.length" class="inbox-actions">
          <RouterLink v-for="id in detail.predecessorIds" :key="id" :to="workUrl(projectId(), id)"
            ><ElButton>{{ id.slice(0, 8) }}…</ElButton></RouterLink
          >
        </div>
        <ElEmpty v-else description="暂无前置依赖" />
      </article>
      <article class="detail-panel section-panel">
        <div class="section-title">
          <div>
            <h2>{{ detail.item.type === 'BUG' ? '复现材料与附件' : '附件' }}</h2>
            <p class="muted">图片、PDF、MP4 或 UTF-8 日志；每个文件不超过 20 MiB。</p>
          </div>
          <div
            v-if="!archived() && !['DONE', 'CLOSED', 'CANCELLED', 'WONT_FIX'].includes(detail.item.status)"
          >
            <input
              ref="fileInput"
              class="visually-hidden"
              type="file"
              accept="image/png,image/jpeg,image/webp,application/pdf,video/mp4,.txt,.log"
              @change="uploadEvidence"
            /><ElButton :loading="saving" @click="fileInput?.click()">上传材料</ElButton>
          </div>
        </div>
        <p v-if="!detail.attachments.length && detail.item.type === 'TASK'" class="muted">暂无附件</p>
        <ElEmpty v-else-if="!detail.attachments.length" description="暂无附件" />
        <div v-else>
          <div class="image-preview-grid">
            <a
              v-for="attachment in detail.attachments.filter((item) => item.mimeType.startsWith('image/'))"
              :key="attachment.id"
              :href="workAttachmentUrl(projectId(), itemId(), attachment.id)"
              class="image-preview-card"
              ><img
                :src="workPreviewUrl(projectId(), itemId(), attachment.id)"
                :alt="attachment.fileName"
                loading="lazy"
              /><span>{{ attachment.fileName }} · 下载原图</span></a
            >
          </div>
          <div class="attachment-list">
            <a
              v-for="attachment in detail.attachments"
              :key="attachment.id"
              :href="workAttachmentUrl(projectId(), itemId(), attachment.id)"
              class="attachment-link"
              ><strong>{{ attachment.fileName }}</strong
              ><span>{{ Math.ceil(attachment.byteSize / 1024) }} KiB · 下载</span></a
            >
          </div>
        </div>
      </article>
      <article class="detail-panel section-panel" id="work-discussion">
        <h2>反馈讨论 · {{ commentTotal }}</h2>
        <ElEmpty v-if="!comments.length" description="暂无反馈" />
        <div v-else class="comment-list">
          <div
            v-for="comment in comments"
            :key="comment.id"
            class="comment-item"
            :class="{ 'comment-reply': comment.parentId }"
          >
            <div class="comment-meta">
              <strong>{{ comment.authorName }}</strong
              ><span>{{ new Date(comment.createdAt).toLocaleString('zh-CN') }}</span>
            </div>
            <div class="markdown-preview rich-content" v-html="renderMarkdown(comment.body)"></div>
            <ElButton v-if="!archived()" text type="primary" @click="reply(comment)">回复</ElButton>
          </div>
        </div>
        <ElPagination
          v-if="commentTotal > 50"
          v-model:current-page="commentPage"
          :page-size="50"
          :total="commentTotal"
          layout="prev, pager, next"
          class="pagination"
          @current-change="loadComments"
        />
        <div v-if="!archived()" class="comment-compose">
          <h3>{{ replyTo ? `回复 ${replyTo.authorName}` : '添加反馈' }}</h3>
          <ElButton v-if="replyTo" text @click="replyTo = null">取消回复</ElButton
          ><RichTextEditor
            v-model="commentForm.body"
            label="添加反馈"
            compact
            placeholder="反馈复现、实现或回归结果"
            :disabled="saving"
            :image-upload="uploadInlineImage"
          />
          <div class="comment-compose-actions">
            <ElSelect
              v-model="commentForm.mentionUserIds"
              multiple
              filterable
              clearable
              placeholder="@ 项目成员"
              ><ElOption
                v-for="person in eligible.filter((m) => m.id !== auth.user?.id)"
                :key="person.id"
                :value="person.id"
                :label="`${person.displayName} (${person.username})`" /></ElSelect
            ><ElButton type="primary" :loading="saving" @click="postComment">发表反馈</ElButton>
          </div>
        </div>
      </article>
      <article class="detail-panel section-panel">
        <h2>操作历史</h2>
        <div class="work-history">
          <div v-for="entry in detail.history" :key="entry.id" class="work-history-row">
            <strong>{{ entry.actorName }}</strong
            ><span>{{ workHistoryLabel(entry.action) }}</span
            ><span v-if="entry.toStatus && entry.fromStatus !== entry.toStatus"
              >{{ entry.fromStatus ? workStatusLabel(entry.fromStatus) : '创建' }} →
              {{ workStatusLabel(entry.toStatus) }}</span
            >
            <div
              v-if="entry.note"
              class="markdown-preview rich-content"
              v-html="renderMarkdown(entry.note)"
            ></div>
            <small>{{ new Date(entry.createdAt).toLocaleString('zh-CN') }}</small>
          </div>
        </div>
      </article>
    </template>
    <ElDialog
      v-model="editDialog"
      title="编辑工作项"
      width="min(760px, 95vw)"
      :close-on-click-modal="false"
      :close-on-press-escape="!saving"
      :show-close="!saving"
      destroy-on-close
      :before-close="closeEditor"
      ><ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert" /><WorkEditor
        ref="editor"
        v-if="editInput"
        :initial="editInput"
        :project-id="projectId()"
        :members="eligible"
        :subsystems="subsystems"
        :parents="parents"
        :project-members="members"
        :allowed-types="[editInput.type]"
        :current-user-id="auth.user?.id"
        :bug-reporter-id="detail?.item.reporterId"
        :busy="saving"
        mode="edit"
        @submit="saveEdit"
        @cancel="closeEditor(() => (editDialog = false))"
    /></ElDialog>
    <ElDialog
      v-model="transitionDialog"
      :title="transitionLabel(detail?.item.status || '', transitionForm.toStatus)"
      width="min(560px, 92vw)"
      :close-on-click-modal="!saving"
      :show-close="!saving"
      ><ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <p class="muted">状态流转会记录操作者和原因；回退、重开与取消须说明原因。</p>
      <RichTextEditor
        v-model="transitionForm.note"
        label="流转说明"
        compact
        placeholder="流转说明或退回原因"
        :disabled="saving"
        :image-upload="uploadInlineImage"
      /><template v-if="detail?.item.type === 'BUG' && transitionForm.toStatus === 'VERIFYING'"
        ><p>修复说明</p>
        <RichTextEditor
          v-model="transitionForm.fixSummary"
          label="修复说明"
          compact
          :disabled="saving"
          :image-upload="uploadInlineImage" />
        <p>修复版本</p>
        <ElInput v-model="transitionForm.fixVersion" placeholder="可验证的构建或版本" /></template
      ><template
        v-if="
          detail?.item.type === 'BUG' &&
          detail.item.status === 'VERIFYING' &&
          ['READY_TO_DEPLOY', 'NEW'].includes(transitionForm.toStatus)
        "
        ><p>测试回归记录</p>
        <RichTextEditor
          v-model="transitionForm.verificationNote"
          label="测试回归记录"
          compact
          :disabled="saving"
          :image-upload="uploadInlineImage" /></template
      ><template v-if="transitionForm.toStatus === 'WONT_FIX'"
        ><p>不处理类别</p>
        <ElSelect v-model="transitionForm.dispositionType" placeholder="请选择不处理类别"
          ><ElOption value="DUPLICATE" label="重复缺陷" /><ElOption value="NOT_BUG" label="非缺陷" /><ElOption
            value="CANNOT_REPRODUCE"
            label="无法复现" /><ElOption value="OTHER" label="其他"
        /></ElSelect>
        <p>不处理原因</p>
        <RichTextEditor
          v-model="transitionForm.dispositionReason"
          label="不处理原因"
          compact
          :disabled="saving"
          :image-upload="uploadInlineImage" />
        <template v-if="transitionForm.dispositionType === 'DUPLICATE'"
          ><p>关联原 BUG</p>
          <ElSelect v-model="transitionForm.duplicateOf" filterable placeholder="选择原 BUG"
            ><ElOption
              v-for="candidate in duplicateOptions"
              :key="candidate.id"
              :value="candidate.id"
              :label="`${candidate.itemKey} · ${candidate.title}`" /></ElSelect></template></template
      ><template #footer
        ><ElButton :disabled="saving" @click="transitionDialog = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="applyTransition">确认流转</ElButton></template
      ></ElDialog
    >
    <ElDialog
      v-model="blockedDialog"
      :title="blockForm.blocked ? '标记阻塞' : '解除阻塞'"
      width="min(500px, 92vw)"
      ><ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      /><RichTextEditor
        v-if="blockForm.blocked"
        v-model="blockForm.reason"
        label="阻塞原因"
        compact
        placeholder="阻塞原因"
        :disabled="saving"
        :image-upload="uploadInlineImage"
      /><template #footer
        ><ElButton @click="blockedDialog = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveBlocked">保存</ElButton></template
      ></ElDialog
    >
    <ElDialog v-model="linkDialog" title="关联固定资料版本" width="min(560px, 92vw)"
      ><ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <p>选择资料</p>
      <ElSelect v-model="selectedDocument" filterable placeholder="选择已发布资料" @change="chooseDocument"
        ><ElOption v-for="doc in documents" :key="doc.id" :value="doc.id" :label="doc.title"
      /></ElSelect>
      <p>选择固定版本</p>
      <ElSelect v-model="selectedVersion" placeholder="选择发布版本"
        ><ElOption
          v-for="version in versions"
          :key="version.id"
          :value="version.id"
          :label="`${version.versionLabel} · ${version.changeSummary}`" /></ElSelect
      ><template #footer
        ><ElButton @click="linkDialog = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveLink">关联</ElButton></template
      ></ElDialog
    >
    <ElDialog v-model="dependencyDialog" title="添加前置依赖" width="min(560px, 92vw)"
      ><ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      /><ElSelect v-model="selectedPredecessor" filterable placeholder="选择前置工作项"
        ><ElOption
          v-for="candidate in dependencyOptions"
          :key="candidate.id"
          :value="candidate.id"
          :label="`${candidate.itemKey} · ${candidate.title}`" /></ElSelect
      ><template #footer
        ><ElButton @click="dependencyDialog = false">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveDependency">添加</ElButton></template
      ></ElDialog
    >
  </section>
</template>
