import { get, post, put, remove, upload } from '../../shared/http'
import type { Page } from '../projects/api'
import type { AccountOption } from '../accounts/api'

export type DocumentType = 'PROTOTYPE' | 'UI' | 'MARKDOWN' | 'API'
export interface DocumentSummary {
  id: string
  projectId: string
  subsystemId: string | null
  type: DocumentType
  title: string
  summary: string
  authorId: string
  currentVersionId: string | null
  latestVersionNumber: number
  revision: number | null
  draftDirty: boolean
  updatedAt: string
}
export interface Attachment {
  id: string
  fileName: string
  mimeType: string
  byteSize: number
  sha256: string
  createdAt: string
}
export interface Draft {
  title: string
  summary: string
  body: string
  linkUrl: string | null
  linkKind: 'FIXED' | 'LIVE' | null
  openapiJson: string | null
  revision: number
  attachments: Attachment[]
}
export interface Version {
  id: string
  versionNumber: number
  versionLabel: string
  title: string
  summary: string
  body: string
  linkUrl: string | null
  linkKind: 'FIXED' | 'LIVE' | null
  openapiJson: string | null
  changeSummary: string
  publishedBy: string
  publishedAt: string
  attachments: Attachment[]
}
export interface DocumentDetail {
  document: DocumentSummary
  currentVersion: Version | null
  draft: Draft | null
  following: boolean
}
export interface DraftFields {
  title: string
  summary: string
  body: string
  linkUrl: string
  linkKind: 'FIXED' | 'LIVE' | null
  openApiSource: string
}
export interface Comment {
  id: string
  documentId: string
  versionId: string
  parentId: string | null
  anchorLine: number | null
  authorId: string
  authorName: string
  body: string
  resolved: boolean
  createdAt: string
}
const base = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/documents`
const path = (projectId: string, documentId: string) => `${base(projectId)}/${encodeURIComponent(documentId)}`
export const documentTypeLabel = (type: DocumentType) =>
  ({
    PROTOTYPE: '原型',
    UI: 'UI 设计',
    MARKDOWN: 'Markdown 文档',
    API: '接口文档',
  })[type]
export interface DocumentFilters {
  subsystemId?: string | null
  type?: string
  q?: string
  state?: string
}
export const listDocuments = (projectId: string, page = 1, filters: DocumentFilters = {}, size = 20) => {
  const query = new URLSearchParams({ page: String(page), size: String(size) })
  if (filters.subsystemId !== undefined) query.set('subsystemId', filters.subsystemId || '')
  for (const key of ['type', 'q', 'state'] as const) if (filters[key]) query.set(key, filters[key])
  return get<Page<DocumentSummary>>(`${base(projectId)}?${query}`)
}
export async function listAllDocuments(projectId: string, filters: DocumentFilters = {}) {
  const items: DocumentSummary[] = []
  for (let page = 1; ; page += 1) {
    const result = await listDocuments(projectId, page, filters, 100)
    items.push(...result.items)
    if (items.length >= result.total || !result.items.length) return items
  }
}
export const createDocument = (
  projectId: string,
  body: DraftFields & { type: DocumentType; subsystemId: string | null },
) => post<DocumentDetail>(base(projectId), body)
export const getDocument = (projectId: string, documentId: string) =>
  get<DocumentDetail>(path(projectId, documentId))
export const saveDraft = (projectId: string, documentId: string, body: DraftFields & { revision: number }) =>
  put<DocumentDetail>(`${path(projectId, documentId)}/draft`, body)
export const reuseDocumentAttachments = (
  projectId: string,
  documentId: string,
  versionId: string,
  revision: number,
) => post<DocumentDetail>(`${path(projectId, documentId)}/attachments/reuse`, { versionId, revision })
export const publishDocument = (
  projectId: string,
  documentId: string,
  body: {
    revision: number
    versionLabel: string
    changeSummary: string
    notifyUserIds: string[]
    confirmUserIds: string[]
  },
) => post<Version>(`${path(projectId, documentId)}/publish`, body)
export const listVersions = (projectId: string, documentId: string) =>
  get<Version[]>(`${path(projectId, documentId)}/versions`)
export const getVersion = (projectId: string, documentId: string, versionId: string) =>
  get<Version>(`${path(projectId, documentId)}/versions/${encodeURIComponent(versionId)}`)
export const fixedVersionUrl = (projectId: string, documentId: string, versionId: string) =>
  `/projects/${encodeURIComponent(projectId)}/documents/${encodeURIComponent(documentId)}/versions/${encodeURIComponent(versionId)}`
export const openApiUrl = (projectId: string, documentId: string, versionId: string) =>
  `/api/v1${path(projectId, documentId)}/versions/${encodeURIComponent(versionId)}/openapi`
export const attachmentUrl = (projectId: string, documentId: string, attachmentId: string) =>
  `/api/v1${path(projectId, documentId)}/attachments/${encodeURIComponent(attachmentId)}/download`
export const attachmentPreviewUrl = (projectId: string, documentId: string, attachmentId: string) =>
  `/api/v1${path(projectId, documentId)}/attachments/${encodeURIComponent(attachmentId)}/preview`
export const uploadAttachment = (projectId: string, documentId: string, revision: number, file: File) => {
  const form = new FormData()
  form.append('file', file)
  return upload<Attachment>(`${path(projectId, documentId)}/attachments?revision=${revision}`, form)
}
export const removeDraftAttachment = (
  projectId: string,
  documentId: string,
  revision: number,
  attachmentId: string,
) =>
  remove(
    `${path(projectId, documentId)}/attachments/${encodeURIComponent(attachmentId)}?revision=${revision}`,
  )
export const listMentionCandidates = (projectId: string, documentId: string) =>
  get<AccountOption[]>(`${path(projectId, documentId)}/mention-candidates`)
export const listComments = (projectId: string, documentId: string, versionId: string, page = 1) =>
  get<Page<Comment>>(
    `${path(projectId, documentId)}/comments?versionId=${encodeURIComponent(versionId)}&page=${page}&size=50`,
  )
export const createComment = (
  projectId: string,
  documentId: string,
  body: {
    versionId: string
    parentId: string | null
    anchorLine: number | null
    body: string
    requestKey: string
    mentionUserIds: string[]
  },
) => post<Comment>(`${path(projectId, documentId)}/comments`, body)
export const resolveComment = (projectId: string, documentId: string, commentId: string, resolved: boolean) =>
  post<Comment>(`${path(projectId, documentId)}/comments/${encodeURIComponent(commentId)}/resolve`, {
    resolved,
  })
export const setFollowing = (projectId: string, documentId: string, following: boolean) =>
  following
    ? post<void>(`${path(projectId, documentId)}/follow`)
    : remove(`${path(projectId, documentId)}/follow`)
