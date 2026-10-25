<script setup lang="ts">
import { randomUuid } from '../../shared/uuid'
import StatusBadge from '../../shared/StatusBadge.vue'
import BugEvidencePanel from './BugEvidencePanel.vue'
import { announceInboxChange } from '../inbox/api'
import RequirementAcceptanceReview from './RequirementAcceptanceReview.vue'
import { useAcceptanceReview } from './useAcceptanceReview'
import ActionMenu from '../../shared/ActionMenu.vue'
import type { MenuAction } from '../../shared/icons'
import { safeWorkspaceReturn, workspaceReturnLabel } from '../../shared/project-scope'
import { personalReturnPath } from '../../shared/workspace-navigation'
import { useVisibleErrors } from '../../shared/useVisibleErrors'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { flushPendingInputs, registerContextLeaveCheck } from '../../shared/navigation-guards'
import {
  ElAlert,
  ElButton,
  ElDialog,
  ElEmpty,
  ElInput,
  ElMessageBox,
  ElMessage,
  ElOption,
  ElPagination,
  ElSelect,
  ElSkeleton,
  ElTag,
} from 'element-plus'
import { errorMessage } from '../../shared/http'
import { copyText } from '../../shared/clipboard'
import { renderMarkdown } from '../../shared/markdown'
import { useAuthStore } from '../auth/store'
import type { AccountOption } from '../accounts/api'
import { fixedVersionUrl, listAllDocuments, listVersions } from '../documents/api'
import type { DocumentSummary, Version } from '../documents/api'
import { getProject, listMembers, listSubsystems } from '../projects/api'
import type { ProjectDetail, ProjectMember, Subsystem } from '../projects/api'
import {
  addWorkDependency,
  createWorkComment,
  claimWork,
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
  workStatusLabel,
  workUrl,
  workLabel,
} from './api'
import type { TransitionInput, WorkComment, WorkDetail, WorkInput, WorkSummary } from './api'
import type { PendingWorkFile } from './pending'
import { transitionLabel, workHistoryLabel, workNextStep } from './workflow'
import CodeReferenceCards from '../code/CodeReferenceCards.vue'
import { linkWorkCode } from '../code/api'
import type { CodeScope } from '../code/api'
const RichTextEditor = defineAsyncComponent(() => import('../../shared/RichTextEditor.vue'))
const WorkEditor = defineAsyncComponent(() => import('./WorkEditor.vue'))
const WorkPlanPanel = defineAsyncComponent(() => import('./WorkPlanPanel.vue'))
const WorkCodePanel = defineAsyncComponent(() => import('../code/WorkCodePanel.vue'))
const CodeReferenceInput = defineAsyncComponent(() => import('../code/CodeReferenceInput.vue'))

const props = defineProps<{ context?: { projectId: string; itemId: string }; initialDetail?: WorkDetail }>()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const projectId = () => props.context?.projectId || String(route.params.id)
const itemId = () => props.context?.itemId || String(route.params.itemId)
const detail = ref<WorkDetail | null>(null)
const workPage = ref<HTMLElement | null>(null)
let stopCommentFocus = () => {}
const returnPath = computed(() => {
  const from = route.query.from || (route.fullPath && router.options.history.state.workReturn)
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
const codeRefresh = ref(0),
  codePanelBusy = ref(false),
  codePanelDirty = ref(false),
  codeResolveBusy = ref(false),
  codeLinkResolving = ref(false),
  codeInputInvalid = ref(false),
  codeLinkInvalid = ref(false)
const codeComment = ref<WorkComment | null>(null),
  codeSelection = ref<CodeScope[]>([]),
  codeManualSelection = ref<string[]>([]),
  focusedComment = ref('')
let codeLinkKey = randomUuid()
const busy = ref(true)
const saving = ref(false)
const error = ref('')
const dialogError = ref('')
useVisibleErrors(error, dialogError)
const editDialog = ref(false)
const editor = ref<{ confirmDiscard: () => Promise<boolean>; markSaved: () => void } | null>(null)
async function closeEditor(done: () => void) {
  if (!busySaving.value && (await (editor.value?.confirmDiscard() ?? true))) done()
}
const acceptance = useAcceptanceReview()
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
  requestKey: randomUuid(),
  codeReferences: [] as CodeScope[],
  manualCodeReferences: [] as string[],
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
watch(
  () => [transitionDialog.value, transitionForm.toStatus, detail.value?.item.id],
  () => {
    if (
      transitionDialog.value &&
      transitionForm.toStatus === 'DONE' &&
      detail.value?.item.type === 'REQUIREMENT'
    )
      void acceptance.load(projectId(), itemId())
    else acceptance.reset()
  },
)
const blockForm = reactive({ blocked: false, reason: '' })
const transitionBaseline = ref('')
const transitionSnapshot = () =>
  JSON.stringify({ ...transitionForm, revision: 0, exceptionReason: acceptance.state.exceptionReason })
const pendingUploads = ref(0)
const planSaving = ref(false)
const busySaving = computed(
  () =>
    saving.value ||
    pendingUploads.value > 0 ||
    planSaving.value ||
    codePanelBusy.value ||
    codeResolveBusy.value ||
    codeLinkResolving.value,
)
const actionDirty = computed(
  () =>
    (transitionDialog.value && transitionSnapshot() !== transitionBaseline.value) ||
    (blockedDialog.value && !!blockForm.reason.trim()) ||
    (linkDialog.value && !!selectedDocument.value) ||
    (dependencyDialog.value && !!selectedPredecessor.value) ||
    codePanelDirty.value ||
    (!!codeComment.value && (codeSelection.value.length > 0 || codeManualSelection.value.length > 0)),
)
const feedbackDirty = computed(
  () =>
    !!commentForm.body.trim() ||
    commentForm.mentionUserIds.length > 0 ||
    !!replyTo.value ||
    commentForm.codeReferences.length > 0 ||
    commentForm.manualCodeReferences.length > 0,
)
async function confirmDiscard(dirty: boolean) {
  if (busySaving.value) return false
  if (!dirty) return true
  try {
    await ElMessageBox.confirm('当前工作项的反馈或操作尚未提交，离开会丢弃这些输入。', '内容尚未提交', {
      confirmButtonText: '放弃输入',
      cancelButtonText: '继续填写',
      type: 'warning',
    })
    return true
  } catch {
    return false
  }
}
async function canLeave() {
  flushPendingInputs()
  if (busySaving.value) return false
  if (!(await confirmDiscard(actionDirty.value || feedbackDirty.value))) return false
  if (editDialog.value && !(await (editor.value?.confirmDiscard() ?? true))) return false
  return true
}
async function closeAction(done: () => void) {
  flushPendingInputs()
  if (await confirmDiscard(actionDirty.value)) done()
}
let optionsVersion = 0
let commentsVersion = 0
let disposed = false
function resetContext() {
  stopCommentFocus()
  optionsVersion++
  commentsVersion++
  editDialog.value =
    transitionDialog.value =
    blockedDialog.value =
    linkDialog.value =
    dependencyDialog.value =
      false
  editInput.value = null
  selectedDocument.value = selectedVersion.value = selectedPredecessor.value = ''
  documents.value = []
  versions.value = []
  dependencyOptions.value = []
  duplicateOptions.value = []
  replyTo.value = null
  Object.assign(commentForm, {
    body: '',
    mentionUserIds: [],
    codeReferences: [],
    manualCodeReferences: [],
    requestKey: randomUuid(),
  })
  codeComment.value = null
  codeSelection.value = []
  codeManualSelection.value = []
  focusedComment.value = ''
  codePanelDirty.value = false
  dialogError.value = ''
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(async (to, from) => {
  if (
    to.params.id === from.params.id &&
    to.params.itemId === from.params.itemId &&
    to.params.reference === from.params.reference
  )
    return
  if (!(await canLeave())) return false
  resetContext()
})
const unregister = registerContextLeaveCheck(canLeave)
function beforeUnload(event: BeforeUnloadEvent) {
  flushPendingInputs()
  if (busySaving.value || actionDirty.value || feedbackDirty.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
globalThis.addEventListener('beforeunload', beforeUnload)
onBeforeUnmount(() => {
  stopCommentFocus()
  disposed = true
  requestId++
  optionsVersion++
  commentsVersion++
  unregister()
  globalThis.removeEventListener('beforeunload', beforeUnload)
})
type WorkTarget = { projectId: string; itemId: string }
function currentTarget(): WorkTarget | null {
  const item = detail.value?.item
  return !disposed && item?.id === itemId() && item.projectId === projectId()
    ? { projectId: item.projectId, itemId: item.id }
    : null
}
const isCurrent = (target: WorkTarget) =>
  !disposed && target.projectId === projectId() && target.itemId === itemId()
const nameOf = (id: string | null) => members.value.find((m) => m.id === id)?.displayName || '未指定'
const archived = () => project.value?.project.status === 'ARCHIVED'
let requestId = 0
let initialConsumed = false
async function load() {
  const current = ++requestId
  const target = { projectId: projectId(), itemId: itemId() }
  busy.value = true
  error.value = ''
  const initial = !initialConsumed ? props.initialDetail : undefined
  initialConsumed = true
  try {
    const [currentDetail, currentProject, currentMembers, scopes, discussion] = await Promise.all([
      initial ? Promise.resolve(initial) : getWork(target.projectId, target.itemId),
      getProject(target.projectId),
      listMembers(target.projectId),
      listSubsystems(target.projectId),
      listWorkComments(
        target.projectId,
        target.itemId,
        commentPage.value,
        typeof route.query.commentId === 'string' ? route.query.commentId : undefined,
      ),
    ])
    const people = await eligibleWorkMembers(target.projectId, currentDetail.item.subsystemId)
    if (current === requestId) {
      detail.value = currentDetail
      project.value = currentProject
      members.value = currentMembers
      eligible.value = people
      subsystems.value = scopes
      comments.value = discussion.items
      commentTotal.value = discussion.total
      commentPage.value = discussion.page
    }
  } catch (cause) {
    if (current === requestId) {
      detail.value = null
      error.value = errorMessage(cause)
    }
  } finally {
    if (current === requestId) busy.value = false
  }
  if (current === requestId && typeof route.query.commentId === 'string')
    await focusComment(route.query.commentId)
}
async function loadScopeOptions(target: WorkTarget, version: number) {
  if (!detail.value) return false
  const scope = detail.value.item.subsystemId
  const [people, requirements, tasks] = await Promise.all([
    eligibleWorkMembers(target.projectId, scope),
    listAllWork(target.projectId, { type: 'REQUIREMENT' }),
    listAllWork(target.projectId, { type: 'TASK' }),
  ])
  if (!isCurrent(target) || version !== optionsVersion) return false
  eligible.value = people
  parents.value = [...requirements, ...tasks].filter((item) => item.subsystemId === scope)
  return true
}
async function openEdit() {
  const target = currentTarget()
  if (!detail.value || !target) return
  const version = ++optionsVersion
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
    if (await loadScopeOptions(target, version)) editDialog.value = true
  } catch (cause) {
    if (isCurrent(target) && version === optionsVersion) error.value = errorMessage(cause)
  }
}
async function saveEdit(input: WorkInput, files: PendingWorkFile[]) {
  const target = currentTarget()
  if (!target || !editDialog.value || busySaving.value) return
  saving.value = true
  dialogError.value = ''
  try {
    await updateWorkWithAttachments(target.projectId, target.itemId, input, files)
    editor.value?.markSaved()
    editDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function claim() {
  if (!detail.value?.canClaim || busySaving.value) return
  saving.value = true
  error.value = ''
  try {
    await claimWork(projectId(), itemId(), detail.value.item.revision)
    announceInboxChange()
    await load()
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function openTransition(status: string) {
  acceptance.reset()
  const target = currentTarget()
  if (!detail.value || !target) return
  const version = ++optionsVersion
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
  transitionBaseline.value = transitionSnapshot()
  dialogError.value = ''
  transitionDialog.value = true
  if (status === 'WONT_FIX') {
    try {
      const items = await listAllWork(target.projectId, { type: 'BUG' })
      if (isCurrent(target) && version === optionsVersion)
        duplicateOptions.value = items.filter((item) => item.id !== target.itemId)
    } catch (cause) {
      if (isCurrent(target) && version === optionsVersion) dialogError.value = errorMessage(cause)
    }
  }
}
async function applyTransition() {
  const target = currentTarget()
  if (!target || !transitionDialog.value || busySaving.value) return
  saving.value = true
  dialogError.value = ''
  try {
    await transitionWork(target.projectId, target.itemId, {
      ...transitionForm,
      ...(detail.value?.item.type === 'REQUIREMENT' && transitionForm.toStatus === 'DONE'
        ? acceptance.payload()
        : {}),
    })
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
  const target = currentTarget()
  if (!detail.value || !target || !blockedDialog.value || busySaving.value) return
  saving.value = true
  dialogError.value = ''
  try {
    await setWorkBlocked(
      target.projectId,
      target.itemId,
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
  const target = currentTarget()
  if (!detail.value || !target) return
  const version = ++optionsVersion
  dialogError.value = ''
  selectedDocument.value = ''
  selectedVersion.value = ''
  versions.value = []
  try {
    const result = await listAllDocuments(target.projectId, { state: 'published' })
    if (!isCurrent(target) || version !== optionsVersion) return
    documents.value = result.filter(
      (doc) =>
        doc.currentVersionId &&
        (doc.subsystemId === null || doc.subsystemId === detail.value?.item.subsystemId),
    )
    linkDialog.value = true
  } catch (cause) {
    if (isCurrent(target) && version === optionsVersion) error.value = errorMessage(cause)
  }
}
async function chooseDocument(id: string) {
  const target = currentTarget()
  if (!target) return
  const version = ++optionsVersion
  selectedDocument.value = id
  selectedVersion.value = ''
  try {
    const result = await listVersions(target.projectId, id)
    if (isCurrent(target) && version === optionsVersion && selectedDocument.value === id)
      versions.value = result
  } catch (cause) {
    if (isCurrent(target) && version === optionsVersion) dialogError.value = errorMessage(cause)
  }
}
async function saveLink() {
  const target = currentTarget()
  if (!target || !linkDialog.value || busySaving.value) return
  if (!selectedDocument.value || !selectedVersion.value) {
    dialogError.value = '请选择资料和固定版本'
    return
  }
  saving.value = true
  dialogError.value = ''
  try {
    await linkWorkDocument(target.projectId, target.itemId, selectedDocument.value, selectedVersion.value)
    linkDialog.value = false
    await load()
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function openDependency() {
  const target = currentTarget()
  if (!detail.value || !target) return
  const version = ++optionsVersion
  dialogError.value = ''
  selectedPredecessor.value = ''
  try {
    const result = await listAllWork(target.projectId)
    if (!isCurrent(target) || version !== optionsVersion) return
    dependencyOptions.value = result.filter(
      (item) => item.id !== itemId() && item.subsystemId === detail.value?.item.subsystemId,
    )
    dependencyDialog.value = true
  } catch (cause) {
    if (isCurrent(target) && version === optionsVersion) error.value = errorMessage(cause)
  }
}
async function saveDependency() {
  const target = currentTarget()
  if (!target || !dependencyDialog.value || busySaving.value) return
  if (!selectedPredecessor.value) {
    dialogError.value = '请选择前置工作项'
    return
  }
  saving.value = true
  dialogError.value = ''
  try {
    await addWorkDependency(target.projectId, target.itemId, selectedPredecessor.value)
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
  const target = currentTarget()
  if (!file || !detail.value || !target || busySaving.value) return
  if (file.size > 20 * 1024 * 1024) {
    error.value = '单个文件不能超过 20 MiB'
    input.value = ''
    return
  }
  saving.value = true
  error.value = ''
  try {
    await uploadWorkEvidence(target.projectId, target.itemId, detail.value.item.revision, file)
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
  const target = currentTarget()
  if (!target) return Promise.reject(new Error('工作项尚未加载完成'))
  pendingUploads.value++
  const operation = inlineUploadQueue
    .then(async () => {
      if (!isCurrent(target) || !detail.value) throw new Error('工作项已切换，请重新上传')
      const attachment = await uploadWorkEvidence(
        target.projectId,
        target.itemId,
        detail.value.item.revision,
        file,
      )
      const updated = await getWork(target.projectId, target.itemId)
      if (isCurrent(target)) {
        detail.value = updated
        if (transitionDialog.value) transitionForm.revision = updated.item.revision
      }
      return workPreviewUrl(target.projectId, target.itemId, attachment.id)
    })
    .finally(() => {
      pendingUploads.value--
    })
  inlineUploadQueue = operation.catch(() => undefined)
  return operation
}
async function focusComment(cid: string) {
  stopCommentFocus()
  focusedComment.value = cid
  await nextTick()
  const element = document.getElementById(`comment-${cid}`)
  if (!element || !workPage.value) return
  let frame = 0,
    stopped = false
  let timeout: ReturnType<typeof setTimeout> | undefined
  const align = () => {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(() => {
      if (!stopped) element.scrollIntoView?.({ block: 'center', behavior: 'instant' })
    })
  }
  // Async panels and inline images can change the height above the comment.
  // Keep the destination visible only during initial layout, never after user input.
  const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(align) : null
  const interactions = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const
  const stop = () => {
    stopped = true
    observer?.disconnect()
    cancelAnimationFrame(frame)
    clearTimeout(timeout)
    interactions.forEach((type) => globalThis.removeEventListener(type, stop, true))
  }
  stopCommentFocus = stop
  interactions.forEach((type) => globalThis.addEventListener(type, stop, { capture: true, passive: true }))
  observer?.observe(workPage.value)
  align()
  timeout = setTimeout(stop, 5000)
}
async function loadComments(focus?: string) {
  const target = currentTarget()
  if (!target) return
  const version = ++commentsVersion
  try {
    const result = await listWorkComments(target.projectId, target.itemId, commentPage.value, focus)
    if (!isCurrent(target) || version !== commentsVersion) return
    comments.value = result.items
    commentTotal.value = result.total
    commentPage.value = result.page
    if (focus) await focusComment(focus)
  } catch (cause) {
    if (isCurrent(target) && version === commentsVersion) error.value = errorMessage(cause)
  }
}
function reply(comment: WorkComment) {
  replyTo.value = comment.parentId
    ? comments.value.find((item) => item.id === comment.parentId) || comment
    : comment
  commentForm.requestKey = randomUuid()
}
async function postComment() {
  const target = currentTarget()
  if (!target || busySaving.value || codeInputInvalid.value) return
  if (!commentForm.body.trim()) {
    error.value = '请填写反馈内容'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const posted = await createWorkComment(target.projectId, target.itemId, {
      parentId: replyTo.value?.id || null,
      body: commentForm.body,
      requestKey: commentForm.requestKey,
      mentionUserIds: commentForm.mentionUserIds,
      ...(commentForm.codeReferences.length
        ? { codeReferences: commentForm.codeReferences.map((row) => row.id) }
        : {}),
      ...(commentForm.manualCodeReferences.length
        ? { manualCodeReferences: commentForm.manualCodeReferences }
        : {}),
    })
    Object.assign(commentForm, {
      body: '',
      mentionUserIds: [],
      codeReferences: [],
      manualCodeReferences: [],
      requestKey: randomUuid(),
    })
    replyTo.value = null
    codeRefresh.value++
    await loadComments(posted?.id)
  } catch (cause) {
    error.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
async function copyComment(comment: WorkComment) {
  try {
    await copyText(
      new URL(
        comment.sourceUrl ||
          `${workUrl(projectId(), itemId(), detail.value?.item.workNumber)}?commentId=${comment.id}`,
        globalThis.location.origin,
      ).href,
    )
    ElMessage.success('评论链接已复制')
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
async function copyCommitMarker(comment: WorkComment) {
  if (!detail.value?.item.workNumber) return
  try {
    await copyText(`TS-${detail.value.item.workNumber}\nTeamSync-Comment: ${comment.id}`)
    ElMessage.success('提交标记已复制，可粘贴到 Git 提交说明或 MR 描述')
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
function openCodeComment(comment: WorkComment) {
  if (busySaving.value) return
  codeComment.value = comment
  codeSelection.value = []
  codeManualSelection.value = []
  codeLinkKey = randomUuid()
  dialogError.value = ''
}
async function saveCommentCode() {
  if (
    busySaving.value ||
    codeLinkInvalid.value ||
    !codeComment.value ||
    !(codeSelection.value.length + codeManualSelection.value.length)
  )
    return
  saving.value = true
  dialogError.value = ''
  try {
    await linkWorkCode(projectId(), itemId(), {
      commentId: codeComment.value.id,
      codeReferences: codeSelection.value.map((row) => row.id),
      ...(codeManualSelection.value.length ? { manualCodeReferences: codeManualSelection.value } : {}),
      requestKey: codeLinkKey,
    })
    const cid = codeComment.value.id
    codeComment.value = null
    codeSelection.value = []
    codeManualSelection.value = []
    codeRefresh.value++
    await loadComments(cid)
  } catch (cause) {
    dialogError.value = errorMessage(cause)
  } finally {
    saving.value = false
  }
}
watch([codeSelection, codeManualSelection], () => {
  codeLinkKey = randomUuid()
})
watch(
  () => route.query.commentId,
  (value) => {
    if (typeof value === 'string' && detail.value) void loadComments(value)
  },
)
const preferredTransition = computed(() =>
  detail.value?.allowedTransitions.find((status) => !['CANCELLED', 'WONT_FIX'].includes(status)),
)
async function copyWork(value: 'number' | 'link') {
  if (!detail.value?.item.workNumber) return
  try {
    await copyText(
      value === 'number'
        ? String(detail.value.item.workNumber)
        : new URL(workUrl(projectId(), itemId(), detail.value.item.workNumber), globalThis.location.origin)
            .href,
    )
    ElMessage.success(value === 'number' ? '工单编号已复制' : '短链接已复制')
  } catch (cause) {
    error.value = errorMessage(cause)
  }
}
const canMarkBlocked = computed(
  () =>
    detail.value?.canManageBlock ??
    (!!detail.value?.canEdit &&
      (detail.value.item.ownerId === auth.user?.id || !!project.value?.roles.includes('MANAGER'))),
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
  () => [projectId(), itemId()],
  () => {
    commentPage.value = 1
    load()
  },
  { immediate: true },
)
watch(
  () => [
    commentForm.body,
    commentForm.mentionUserIds.join(','),
    commentForm.codeReferences.map((row) => row.id).join(','),
    JSON.stringify(commentForm.manualCodeReferences),
  ],
  () => {
    commentForm.requestKey = randomUuid()
  },
)
</script>
<template>
  <section ref="workPage">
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
          <span class="eyebrow"
            >{{ workLabel(detail.item) }} · <StatusBadge kind="work-type" :value="detail.item.type"
          /></span>
          <h1>{{ detail.item.title }}</h1>
          <p class="muted">{{ project?.project.name }}</p>
        </div>
        <div class="heading-actions">
          <ElButton v-if="detail.canClaim" type="primary" :loading="saving" @click="claim">我来接单</ElButton>
          <ElButton v-if="detail.item.workNumber" @click="copyWork('number')">复制编号</ElButton>
          <ElButton v-if="detail.item.workNumber" @click="copyWork('link')">复制短链接</ElButton>
          <StatusBadge kind="priority" :value="detail.item.priority" /><StatusBadge
            kind="work-status"
            :value="detail.item.status"
            class="`work-status--${detail.item.status.toLowerCase()}`"
          /><StatusBadge kind="risk" value="BLOCKED" v-if="detail.item.blocked" /><ElButton
            v-if="detail.canEdit"
            @click="openEdit"
            >编辑</ElButton
          >
          <RouterLink
            v-if="detail.item.type === 'REQUIREMENT' && detail.canCoordinate"
            :to="`/projects/${projectId()}/work-items?create=TASK&parentId=${itemId()}`"
            ><ElButton type="primary">拆分任务</ElButton></RouterLink
          >
        </div>
      </div>
      <ElAlert v-if="error" :title="error" type="error" :closable="false" show-icon class="form-alert" />
      <BugEvidencePanel v-if="detail.canSupplementEvidence" :item="detail.item" @saved="load" />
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
        <p v-if="detail.assignmentManagers" class="field-help">
          {{
            detail.assignmentManagers.length
              ? `待分派，当前范围处理人：${detail.assignmentManagers.join('、')}`
              : '当前范围没有可分派的经理，请联系项目经理补充子系统授权。'
          }}
        </p>
        <ElAlert
          v-if="detail.delegation"
          :title="`指定责任人：${detail.delegation.principalName}；你可作为${detail.delegation.roleLabel}代办。操作历史将记录你的代办身份。`"
          type="info"
          :closable="false"
          class="form-alert"
        />
        <div v-if="detail.item.blocked" class="heading-actions block-followup">
          <ElButton v-if="canMarkBlocked" type="warning" @click="openBlocked">解除阻塞</ElButton>
          <a href="#work-discussion">联系发起人与协作者协调</a>
          <span class="field-help"
            >发起人：{{ nameOf(detail.item.reporterId)
            }}{{
              detail.collaboratorIds.length
                ? ` · 协作者：${detail.collaboratorIds.map(nameOf).join('、')}`
                : ''
            }}</span
          >
        </div>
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
              <StatusBadge
                kind="work-status"
                :value="detail.item.status"
                class="`work-status--${detail.item.status.toLowerCase()}`"
                size="small"
              />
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
              <RouterLink :to="workUrl(projectId(), detail.parent.id, detail.parent.workNumber)">{{
                workLabel(detail.parent) + ' · ' + detail.parent.title
              }}</RouterLink>
            </dd>
          </div>
        </dl>
      </article>
      <WorkPlanPanel
        v-if="detail.item.type === 'TASK'"
        :key="detail.item.id"
        :item="detail.item"
        @busy="planSaving = $event"
      />
      <article v-if="detail.children.length" class="detail-panel section-panel">
        <h2>拆分工作项</h2>
        <div class="attachment-list">
          <RouterLink
            v-for="child in detail.children"
            :key="child.id"
            :to="workUrl(projectId(), child.id, child.workNumber)"
            class="attachment-link"
            >{{ workLabel(child) }} · {{ child.title }}
            <StatusBadge
              kind="work-status"
              :value="child.status"
              class="`work-status--${child.status.toLowerCase()}`"
              size="small"
          /></RouterLink>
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
            <dd><StatusBadge kind="severity" :value="detail.item.severity || ''" /></dd>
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
      <WorkCodePanel
        :key="itemId()"
        :project-id="projectId()"
        :item-id="itemId()"
        :subsystem-id="detail.item.subsystemId"
        :readonly="archived()"
        :refresh="codeRefresh"
        @busy="codePanelBusy = $event"
        @dirty="codePanelDirty = $event"
        @changed="loadComments()"
      />
      <article class="detail-panel section-panel" id="work-discussion">
        <h2 id="work-discussion">反馈讨论 · {{ commentTotal }}</h2>
        <ElEmpty v-if="!comments.length" description="暂无反馈" />
        <div v-else class="comment-list">
          <div
            v-for="comment in comments"
            :key="comment.id"
            :id="`comment-${comment.id}`"
            class="comment-item"
            :class="{ 'comment-reply': comment.parentId, 'comment-focused': focusedComment === comment.id }"
          >
            <div class="comment-meta">
              <strong>{{ comment.authorName }}</strong
              ><span>{{ new Date(comment.createdAt).toLocaleString('zh-CN') }}</span>
            </div>
            <div class="markdown-preview rich-content" v-html="renderMarkdown(comment.body)"></div>
            <CodeReferenceCards :items="comment.codeReferences || []" />
            <div class="comment-actions">
              <ElButton v-if="!archived()" text type="primary" @click="reply(comment)">回复</ElButton>
              <ElButton text @click="copyComment(comment)">复制评论链接</ElButton>
              <ElButton v-if="detail.item.workNumber" text @click="copyCommitMarker(comment)"
                >复制提交标记</ElButton
              >
              <ElButton v-if="!archived()" text :disabled="busySaving" @click="openCodeComment(comment)"
                >关联代码</ElButton
              >
            </div>
          </div>
        </div>
        <ElPagination
          v-if="commentTotal > 50"
          v-model:current-page="commentPage"
          :page-size="50"
          :total="commentTotal"
          layout="prev, pager, next"
          class="pagination"
          @current-change="loadComments()"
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
          <CodeReferenceInput
            v-model="commentForm.codeReferences"
            v-model:manual-references="commentForm.manualCodeReferences"
            :project-id="projectId()"
            :subsystem-id="detail.item.subsystemId"
            :disabled="saving"
            @busy="codeResolveBusy = $event"
            @invalid="codeInputInvalid = $event"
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
            ><ElButton
              type="primary"
              :loading="saving"
              :disabled="busySaving || codeInputInvalid"
              @click="postComment"
              >发表反馈</ElButton
            >
          </div>
        </div>
      </article>
      <ElDialog
        :model-value="!!codeComment"
        title="为已有评论关联代码"
        width="min(740px, 94vw)"
        :close-on-click-modal="false"
        :before-close="closeAction"
        @update:model-value="codeComment = null"
        ><ElAlert v-if="dialogError" :title="dialogError" type="error" :closable="false" />
        <p>关联到 {{ codeComment?.authorName }} 的评论，保留原评论正文。</p>
        <CodeReferenceInput
          v-if="codeComment"
          v-model="codeSelection"
          v-model:manual-references="codeManualSelection"
          :project-id="projectId()"
          :subsystem-id="detail.item.subsystemId"
          :disabled="saving"
          expanded
          @busy="codeLinkResolving = $event"
          @invalid="codeLinkInvalid = $event"
        /><template #footer
          ><ElButton
            type="primary"
            :disabled="busySaving || codeLinkInvalid || !(codeSelection.length + codeManualSelection.length)"
            :loading="saving"
            @click="saveCommentCode"
            >保存关联</ElButton
          ></template
        ></ElDialog
      >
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
        :roles="project?.roles || []"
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
      :before-close="closeAction"
      :close-on-press-escape="!busySaving"
      :close-on-click-modal="!busySaving"
      :show-close="!busySaving"
      ><ElAlert
        v-if="dialogError"
        :title="dialogError"
        type="error"
        :closable="false"
        show-icon
        class="form-alert"
      />
      <RequirementAcceptanceReview
        v-if="detail?.item.type === 'REQUIREMENT' && transitionForm.toStatus === 'DONE'"
        v-model="acceptance.state.exceptionReason"
        :preview="acceptance.state.preview"
        :busy="acceptance.state.busy"
        :error="acceptance.state.error"
        @retry="acceptance.load(projectId(), itemId())"
      />
      <p class="muted">状态流转会记录操作者和原因；回退、重开与取消须说明原因。</p>
      <ElAlert
        v-if="detail?.delegation"
        :title="`本次以${detail.delegation.roleLabel}身份代${detail.delegation.principalName}处理，操作记录保留你的账号。`"
        type="info"
        :closable="false"
      />
      <ElAlert
        v-if="detail?.item.blocked"
        title="开始或推进工作仍保留阻塞标记；解决原因后请明确解除阻塞。"
        type="warning"
        :closable="false"
      />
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
        ><ElButton :disabled="busySaving" @click="closeAction(() => (transitionDialog = false))"
          >取消</ElButton
        ><ElButton type="primary" :loading="saving" :disabled="pendingUploads > 0" @click="applyTransition"
          >确认流转</ElButton
        ></template
      ></ElDialog
    >
    <ElDialog
      v-model="blockedDialog"
      :title="blockForm.blocked ? '标记阻塞' : '解除阻塞'"
      width="min(500px, 92vw)"
      :before-close="closeAction"
      :close-on-click-modal="!busySaving"
      :close-on-press-escape="!busySaving"
      :show-close="!busySaving"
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
        placeholder="阻塞原因、需要协调的人及预计解除日期（未知可写待确认）"
        :disabled="saving"
        :image-upload="uploadInlineImage"
      /><template #footer
        ><ElButton :disabled="busySaving" @click="closeAction(() => (blockedDialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" :disabled="pendingUploads > 0" @click="saveBlocked"
          >保存</ElButton
        ></template
      ></ElDialog
    >
    <ElDialog
      v-model="linkDialog"
      title="关联固定资料版本"
      width="min(560px, 92vw)"
      :before-close="closeAction"
      :close-on-click-modal="!busySaving"
      :close-on-press-escape="!busySaving"
      :show-close="!busySaving"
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
        ><ElButton :disabled="busySaving" @click="closeAction(() => (linkDialog = false))">取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveLink">关联</ElButton></template
      ></ElDialog
    >
    <ElDialog
      v-model="dependencyDialog"
      title="添加前置依赖"
      width="min(560px, 92vw)"
      :before-close="closeAction"
      :close-on-click-modal="!busySaving"
      :close-on-press-escape="!busySaving"
      :show-close="!busySaving"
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
        ><ElButton :disabled="busySaving" @click="closeAction(() => (dependencyDialog = false))"
          >取消</ElButton
        ><ElButton type="primary" :loading="saving" @click="saveDependency">添加</ElButton></template
      ></ElDialog
    >
  </section>
</template>
