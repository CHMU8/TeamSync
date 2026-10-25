import { get, post, put, upload } from '../../shared/http'
import type { Page } from '../projects/api'
import type { AccountOption } from '../accounts/api'
import { prepareWorkUpload } from './pending'
import type { PendingWorkFile } from './pending'

export type WorkType = 'REQUIREMENT' | 'TASK' | 'BUG'
export interface WorkSummary {
  id: string
  workNumber?: number
  projectId: string
  subsystemId: string | null
  itemKey: string
  type: WorkType
  title: string
  status: string
  priority: number
  severity: string | null
  ownerId: string | null
  reviewerId: string | null
  parentId: string | null
  blocked: boolean
  targetDate: string | null
  targetVersion: string | null
  revision: number
  updatedAt: string
  projectName?: string
  responsibilityReasons?: string[]
  allowedTransitions?: string[]
  canEdit?: boolean
}
export interface WorkItem extends WorkSummary {
  description: string
  acceptanceCriteria: string
  reporterId: string
  duplicateOf: string | null
  estimatedHours: number | null
  blockReason: string
  detectedVersion: string | null
  environment: string | null
  stepsToReproduce: string | null
  expectedResult: string | null
  actualResult: string | null
  frequency: string | null
  fixSummary: string | null
  fixVersion: string | null
  verificationNote: string | null
  dispositionType: string | null
  dispositionReason: string | null
  createdAt: string
  statusChangedAt: string
}
export interface WorkTreeNode extends WorkSummary {
  matchesFilter: boolean
  children: WorkTreeNode[]
}
export interface WorkTreePage extends Page<WorkTreeNode> {
  matchedTotal: number
}
export interface WorkEvent {
  id: string
  actorId: string
  actorName: string
  action: string
  fromStatus: string | null
  toStatus: string | null
  note: string
  createdAt: string
}
export interface DocumentLink {
  documentId: string
  versionId: string
  versionLabel: string
  title: string
  versionNumber: number
  newerAvailable: boolean
}
export interface WorkAttachment {
  id: string
  fileName: string
  mimeType: string
  byteSize: number
  sha256: string
  createdAt: string
}
export interface WorkDetail {
  delegation?: { principalId: string; principalName: string; roleLabel: string } | null
  item: WorkItem
  parent: WorkSummary | null
  children: WorkSummary[]
  collaboratorIds: string[]
  history: WorkEvent[]
  documents: DocumentLink[]
  predecessorIds: string[]
  dependentIds: string[]
  attachments: WorkAttachment[]
  allowedTransitions: string[]
  canEdit: boolean
  canCoordinate: boolean
  canManageBlock?: boolean
  canClaim?: boolean
  assignmentManagers?: string[]
  canSupplementEvidence?: boolean
  acceptancePreview?: AcceptancePreview
}
export interface AcceptancePreview {
  unfinishedItems: number
  openBugs: number
  blockedItems: number
  items: WorkSummary[]
  partialAccess: boolean
  requiresException: boolean
  previewToken: string
}
export interface WorkInput {
  fixSummary?: string
  fixVersion?: string
  verificationNote?: string
  type: WorkType
  status?: string
  subsystemId: string | null
  title: string
  description: string
  acceptanceCriteria: string
  priority: number
  severity: string | null
  ownerId: string | null
  reviewerId: string | null
  parentId: string | null
  targetDate: string | null
  targetVersion: string
  estimatedHours: number | null
  collaboratorIds: string[]
  detectedVersion: string
  environment: string
  stepsToReproduce: string
  expectedResult: string
  actualResult: string
  frequency: string
  revision: number | null
}
export const emptyWorkInput = (
  type: WorkType = 'TASK',
  subsystemId: string | null = null,
  parentId: string | null = null,
): WorkInput => ({
  type,
  status: type === 'BUG' ? 'NEW' : undefined,
  subsystemId,
  title: '',
  description: '',
  acceptanceCriteria: '',
  priority: 2,
  severity: type === 'BUG' ? 'MAJOR' : null,
  ownerId: null,
  reviewerId: null,
  parentId,
  targetDate: null,
  targetVersion: '',
  estimatedHours: null,
  collaboratorIds: [],
  detectedVersion: '',
  environment: '',
  stepsToReproduce: '',
  expectedResult: '',
  actualResult: '',
  frequency: '',
  revision: null,
})
export interface TransitionInput {
  acceptanceToken?: string
  acceptanceExceptionReason?: string
  toStatus: string
  revision: number
  note: string
  fixSummary: string
  fixVersion: string
  verificationNote: string
  dispositionType: string
  dispositionReason: string
  duplicateOf: string | null
}
export interface WorkComment {
  id: string
  itemId: string
  parentId: string | null
  authorId: string
  authorName: string
  body: string
  createdAt: string
  codeReferences?: import('../code/api').CodeReference[]
  sourceUrl?: string
}
const base = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/work-items`
const path = (projectId: string, itemId: string) => `${base(projectId)}/${encodeURIComponent(itemId)}`
export const workTypeLabel = (type: WorkType) => ({ REQUIREMENT: '需求', TASK: '任务', BUG: 'BUG' })[type]
export const workStatusLabel = (status: string) =>
  (
    ({
      DRAFT: '草稿',
      IN_REVIEW: '待评审',
      CONFIRMED: '已确认',
      IN_PROGRESS: '进行中',
      IN_ACCEPTANCE: '待验收',
      DONE: '已完成',
      TODO: '待处理',
      NEW: '未修复',
      TRIAGE: '待分派',
      FIXING: '修复中',
      VERIFYING: '待测试',
      READY_TO_DEPLOY: '待部署',
      CLOSED: '已关闭',
      REOPENED: '重新打开',
      WONT_FIX: '不处理',
      CANCELLED: '已取消',
    }) as Record<string, string>
  )[status] || status
export const workStatusType = (status: string) =>
  (
    ({
      DRAFT: 'info',
      TODO: 'info',
      NEW: 'info',
      IN_REVIEW: 'warning',
      TRIAGE: 'warning',
      IN_ACCEPTANCE: 'warning',
      VERIFYING: 'warning',
      READY_TO_DEPLOY: 'warning',
      CONFIRMED: 'primary',
      IN_PROGRESS: 'primary',
      FIXING: 'primary',
      DONE: 'success',
      CLOSED: 'success',
      REOPENED: 'danger',
      WONT_FIX: 'info',
      CANCELLED: 'info',
    }) as Record<string, 'primary' | 'success' | 'warning' | 'danger' | 'info'>
  )[status] || 'info'
export const workSeverityLabel = (value: string | null) =>
  (
    ({
      BLOCKER: '阻断',
      CRITICAL: '严重',
      MAJOR: '主要',
      MINOR: '轻微',
    }) as Record<string, string>
  )[value || ''] || '未设置'
export const workDispositionLabel = (value: string | null) =>
  (
    ({
      DUPLICATE: '重复缺陷',
      NOT_BUG: '非缺陷',
      CANNOT_REPRODUCE: '无法复现',
      OTHER: '其他',
    }) as Record<string, string>
  )[value || ''] || '其他'
export const listWork = (
  projectId: string,
  filters: {
    type?: string
    status?: string
    ownerId?: string
    subsystemId?: string | null
    q?: string
    risk?: string
    targetVersion?: string
    state?: string
  },
  page = 1,
  size = 20,
) => {
  const query = new URLSearchParams({ page: String(page), size: String(size) })
  for (const key of ['q', 'risk', 'targetVersion', 'state'] as const)
    if (filters[key]) query.set(key, filters[key])
  if (filters.type) query.set('type', filters.type)
  if (filters.status) query.set('status', filters.status)
  if (filters.ownerId) query.set('ownerId', filters.ownerId)
  if (filters.subsystemId !== undefined) query.set('subsystemId', filters.subsystemId || '')
  return get<Page<WorkSummary>>(`${base(projectId)}?${query.toString()}`)
}
export async function listAllWork(
  projectId: string,
  filters: {
    type?: string
    status?: string
    ownerId?: string
    subsystemId?: string | null
    q?: string
    risk?: string
    targetVersion?: string
    state?: string
  } = {},
): Promise<WorkSummary[]> {
  const items: WorkSummary[] = []
  for (let page = 1; ; page += 1) {
    const result = await listWork(projectId, filters, page, 100)
    items.push(...result.items)
    if (items.length >= result.total || !result.items.length) return items
  }
}
export const listWorkTree = (projectId: string, filters: Parameters<typeof listWork>[1], page = 1) => {
  const query = new URLSearchParams({ page: String(page), size: '20' })
  for (const [key, value] of Object.entries(filters)) {
    if (key === 'subsystemId' && value !== undefined) query.set(key, value || '')
    else if (value) query.set(key, value)
  }
  return get<WorkTreePage>(`${base(projectId)}/tree?${query}`)
}
export const listMine = (page = 1, filters: Record<string, string> = {}) => {
  const query = new URLSearchParams({ page: String(page), size: '20' })
  for (const [key, value] of Object.entries(filters)) if (value) query.set(key, value)
  return get<Page<WorkSummary> & { canTriage?: boolean }>(`/work-items/mine?${query}`)
}
export const eligibleWorkMembers = (projectId: string, subsystemId: string | null) =>
  get<AccountOption[]>(
    `${base(projectId)}/eligible-members${subsystemId ? `?subsystemId=${encodeURIComponent(subsystemId)}` : ''}`,
  )
export const getWork = (projectId: string, itemId: string) => get<WorkDetail>(path(projectId, itemId))
export const getWorkByReference = (reference: string) =>
  get<WorkDetail>(`/work-items/${encodeURIComponent(reference)}`)
export interface WorkBatchInput {
  items: { id: string; revision: number }[]
  changes: { ownerId?: string | null; targetDate?: string | null; targetVersion?: string | null }
}
export interface WorkBatchResult {
  items: {
    id: string
    itemKey: string
    title: string
    revision: number
    changed: boolean
    before: { ownerId: string | null; targetDate: string | null; targetVersion: string | null }
    after: { ownerId: string | null; targetDate: string | null; targetVersion: string | null }
  }[]
  updated: number
  preview: boolean
}
export const previewWorkBatch = (projectId: string, input: WorkBatchInput) =>
  post<WorkBatchResult>(`${base(projectId)}/batch-preview`, input)
export const updateWorkBatch = (projectId: string, input: WorkBatchInput) =>
  post<WorkBatchResult>(`${base(projectId)}/batch`, input)
export const createWork = (projectId: string, input: WorkInput) => post<WorkDetail>(base(projectId), input)
function workUploadForm(prepared: ReturnType<typeof prepareWorkUpload>) {
  const form = new FormData()
  form.append(
    'payload',
    new Blob([JSON.stringify({ item: prepared.item, files: prepared.files })], { type: 'application/json' }),
    'payload.json',
  )
  for (const file of prepared.uploads) form.append('files', file, file.name)
  return form
}
export function createWorkWithAttachments(projectId: string, input: WorkInput, files: PendingWorkFile[]) {
  const prepared = prepareWorkUpload(input, files)
  return prepared.uploads.length
    ? upload<WorkDetail>(`${base(projectId)}/with-attachments`, workUploadForm(prepared))
    : createWork(projectId, prepared.item)
}
export const updateWork = (projectId: string, itemId: string, input: WorkInput) =>
  put<WorkDetail>(path(projectId, itemId), input)
export function updateWorkWithAttachments(
  projectId: string,
  itemId: string,
  input: WorkInput,
  files: PendingWorkFile[],
) {
  const prepared = prepareWorkUpload(input, files)
  return prepared.uploads.length
    ? upload<WorkDetail>(`${path(projectId, itemId)}/with-attachments`, workUploadForm(prepared), 'PUT')
    : updateWork(projectId, itemId, prepared.item)
}
export const transitionWork = (projectId: string, itemId: string, input: TransitionInput) =>
  post<WorkDetail>(`${path(projectId, itemId)}/transition`, input)
export const setWorkBlocked = (
  projectId: string,
  itemId: string,
  blocked: boolean,
  reason: string,
  revision: number,
) => put<WorkDetail>(`${path(projectId, itemId)}/blocked`, { blocked, reason, revision })
export const linkWorkDocument = (projectId: string, itemId: string, documentId: string, versionId: string) =>
  post<WorkDetail>(`${path(projectId, itemId)}/document-links`, { documentId, versionId })
export const addWorkDependency = (projectId: string, itemId: string, predecessorId: string) =>
  post<WorkDetail>(`${path(projectId, itemId)}/dependencies`, { predecessorId })
export const listWorkComments = (projectId: string, itemId: string, page = 1, commentId?: string) =>
  get<Page<WorkComment>>(
    `${path(projectId, itemId)}/comments?page=${page}&size=50${commentId ? `&commentId=${encodeURIComponent(commentId)}` : ''}`,
  )
export const createWorkComment = (
  projectId: string,
  itemId: string,
  body: {
    parentId: string | null
    body: string
    requestKey: string
    mentionUserIds: string[]
    codeReferences?: string[]
    manualCodeReferences?: string[]
  },
) => post<WorkComment>(`${path(projectId, itemId)}/comments`, body)
export const uploadWorkEvidence = (projectId: string, itemId: string, revision: number, file: File) => {
  const form = new FormData()
  form.append('file', file)
  return upload<WorkAttachment>(`${path(projectId, itemId)}/attachments?revision=${revision}`, form)
}
export const workAttachmentUrl = (projectId: string, itemId: string, attachmentId: string) =>
  `/api/v1${path(projectId, itemId)}/attachments/${encodeURIComponent(attachmentId)}/download`
export const workPreviewUrl = (projectId: string, itemId: string, attachmentId: string) =>
  `/api/v1${path(projectId, itemId)}/attachments/${encodeURIComponent(attachmentId)}/preview`
export const workUrl = (_projectId: string, itemId: string, workNumber?: number | null) =>
  `/tasks/${workNumber || encodeURIComponent(itemId)}`
export const workLocation = (
  projectId: string,
  itemId: string,
  workNumber?: number | null,
  from?: string,
) => ({ path: workUrl(projectId, itemId, workNumber), state: from ? { workReturn: from } : {} })
export const workLabel = (item: Pick<WorkSummary, 'workNumber' | 'itemKey'>) =>
  item.workNumber ? `#${item.workNumber} · ${item.itemKey}` : item.itemKey

export const claimWork = (projectId: string, itemId: string, revision: number) =>
  post<WorkDetail>(`${path(projectId, itemId)}/claim`, { revision })
export const getAcceptancePreview = (projectId: string, itemId: string) =>
  get<AcceptancePreview>(`${path(projectId, itemId)}/acceptance-preview`)
export const supplementBugEvidence = (
  projectId: string,
  itemId: string,
  input: {
    revision: number
    fixSummary: string
    fixVersion: string
    verificationNote: string
    evidenceSource: string
  },
) => put<WorkDetail>(`${path(projectId, itemId)}/bug-evidence`, input)
