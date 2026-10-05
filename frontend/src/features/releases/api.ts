import { get, post, put, remove } from '../../shared/http'
import type { Page } from '../projects/api'
import type { WorkSummary } from '../workitems/api'
export type ReleaseStatus = 'PLANNED' | 'READY' | 'RELEASED'
export interface Release {
  checkTotal?: number
  checkPassed?: number
  checkFailed?: number
  blockedItems?: number
  partialAccess?: boolean
  id: string
  projectId: string
  versionLabel: string
  title: string
  ownerId: string
  ownerName: string
  targetDate: string | null
  description: string
  releaseNotes: string
  status: ReleaseStatus
  revision: number
  publishedAt: string | null
  createdAt: string
  updatedAt: string
}
export interface ReleaseInput {
  versionLabel: string
  title: string
  ownerId: string
  targetDate: string | null
  description: string
  releaseNotes: string
  status: 'PLANNED' | 'READY'
  revision?: number
}
export interface ReleaseWork extends WorkSummary {
  fixSummary: string | null
  fixVersion: string | null
  verificationNote: string | null
  blockReason: string
}
export interface ReleaseDocument {
  documentId: string
  versionId: string
  subsystemId: string | null
  type: string
  title: string
  versionLabel: string
  versionNumber: number
  publishedAt: string
}
export interface ReleaseCheck {
  itemId: string
  itemKey: string
  title: string
  passed: boolean
  message: string
}
export interface ReleasePublication {
  releaseNotes: string
  exceptionReason: string
  publishedBy: string
  publisherName: string
  publishedAt: string
}
export interface ReleaseDetail {
  release: Release
  workItems: ReleaseWork[]
  documents: ReleaseDocument[]
  checks: ReleaseCheck[]
  partialAccess: boolean
  canManage: boolean
  publication: ReleasePublication | null
}
export interface ReleaseOption {
  id: string
  versionLabel: string
  title: string
  status: ReleaseStatus
}
export const releaseStatusLabel = (status: ReleaseStatus) =>
  ({ PLANNED: '计划中', READY: '待发布', RELEASED: '已发布' })[status]
const base = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/releases`
const path = (projectId: string, releaseId: string) => `${base(projectId)}/${encodeURIComponent(releaseId)}`
export const releaseUrl = (projectId: string, releaseId: string) => path(projectId, releaseId)
export const listReleases = (projectId: string, page = 1, filters: { q?: string; status?: string } = {}) => {
  const query = new URLSearchParams({ page: String(page), size: '20' })
  if (filters.q) query.set('q', filters.q)
  if (filters.status) query.set('status', filters.status)
  return get<Page<Release>>(`${base(projectId)}?${query}`)
}
export const releaseOptions = (projectId: string) => get<ReleaseOption[]>(`${base(projectId)}/options`)
export const getRelease = (projectId: string, releaseId: string) =>
  get<ReleaseDetail>(path(projectId, releaseId))
export const createRelease = (projectId: string, input: ReleaseInput) =>
  post<ReleaseDetail>(base(projectId), input)
export const updateRelease = (projectId: string, releaseId: string, input: ReleaseInput) =>
  put<ReleaseDetail>(path(projectId, releaseId), input)
export const linkReleaseWork = (
  projectId: string,
  releaseId: string,
  itemId: string,
  itemRevision: number,
  revision: number,
) => post<ReleaseDetail>(`${path(projectId, releaseId)}/work-items`, { itemId, itemRevision, revision })
export const linkReleaseWorkBatch = (
  projectId: string,
  releaseId: string,
  items: { id: string; revision: number }[],
  revision: number,
) => post<ReleaseDetail>(`${path(projectId, releaseId)}/work-items/batch`, { items, revision })
export const removeReleaseWork = (
  projectId: string,
  releaseId: string,
  itemId: string,
  itemRevision: number,
  revision: number,
) =>
  remove<ReleaseDetail>(`${path(projectId, releaseId)}/work-items/${encodeURIComponent(itemId)}`, {
    itemRevision,
    revision,
  })
export const linkReleaseDocument = (
  projectId: string,
  releaseId: string,
  documentId: string,
  versionId: string,
  revision: number,
) => post<ReleaseDetail>(`${path(projectId, releaseId)}/documents`, { documentId, versionId, revision })
export const removeReleaseDocument = (
  projectId: string,
  releaseId: string,
  documentId: string,
  revision: number,
) =>
  remove<ReleaseDetail>(`${path(projectId, releaseId)}/documents/${encodeURIComponent(documentId)}`, {
    revision,
  })
export const publishRelease = (
  projectId: string,
  releaseId: string,
  input: { revision: number; releaseNotes: string; exceptionReason: string; requestKey: string },
) => post<ReleaseDetail>(`${path(projectId, releaseId)}/publish`, input)
export const releaseInput = (release: Release): ReleaseInput => ({
  versionLabel: release.versionLabel,
  title: release.title,
  ownerId: release.ownerId,
  targetDate: release.targetDate,
  description: release.description,
  releaseNotes: release.releaseNotes,
  status: release.status === 'READY' ? 'READY' : 'PLANNED',
  revision: release.revision,
})
