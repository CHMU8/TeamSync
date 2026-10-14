import { get, post, put } from '../../shared/http'
import type { Page } from '../projects/api'

export interface CodeRepository {
  id: string
  name: string
  remoteUrl: string
  baseUrl: string
  gitlabProjectId: string | null
  projectPath: string
  webUrl: string
  syncConfigured: boolean
  identityLocked: boolean
  webhookUrl?: string
  enabled: boolean
  revision: number
  projectAccess: boolean
}
export interface CodeBinding {
  id: string
  projectId: string
  subsystemId: string | null
  repositoryId: string
  name: string
  branchPattern: string
  directories: string[]
  enabled: boolean
  revision: number
}
export interface CodeScope {
  id: string
  bindingId: string
  projectId: string
  subsystemId: string | null
  repositoryId: string
  repositoryName: string
  kind: 'COMMIT' | 'MR'
  externalId: string
  sha: string
  title: string
  authorName: string
  sourceTime: string
  branchName: string
  sourceBranch: string
  targetBranch: string
  state: string
  matchedPaths: string[]
  mapping: CodeBinding
  url: string
  source: string
  mergeSha?: string
  squashSha?: string
  fetchedAt: string
  verification?: 'VERIFIED'
  workItems?: { id: string; workNumber: number; title: string; commentId?: string; sourceUrl: string }[]
}
interface CodeReferenceLink {
  referenceId: string
  commentId: string | null
  linkedBy: string | null
  linkedByName: string | null
  linkSource: string
  linkedAt: string
  sourceUrl: string
}
export interface VerifiedCodeReference extends CodeScope, CodeReferenceLink {}
export interface ManualCodeReference extends CodeReferenceLink {
  id: string
  kind: 'MANUAL'
  manualInput: string
  url: string
  verification: 'UNVERIFIED'
}
export type CodeReference = VerifiedCodeReference | ManualCodeReference
export interface CodeSettings {
  bindings: CodeBinding[]
  repositories: CodeRepository[]
  canManage: boolean
  canManageRepositories: boolean
  connectionConfigured: boolean
  canResolve?: boolean
}
export interface CodeJob {
  id: string
  repositoryId: string
  eventType: string
  status: string
  attempts: number
  lastError: string
  createdAt: string
  updatedAt: string
  processed: number
  total: number
}
const projectPath = (id: string) => `/projects/${encodeURIComponent(id)}`
const workPath = (pid: string, item: string) =>
  `${projectPath(pid)}/work-items/${encodeURIComponent(item)}/code-references`
export const getCodeSettings = (pid: string) => get<CodeSettings>(`${projectPath(pid)}/code-settings`)
export const listProjectCode = (
  pid: string,
  query: { page?: number; subsystemId?: string | null; bindingId?: string; unlinked?: boolean } = {},
) => {
  const params = new URLSearchParams({ size: '20' })
  for (const [key, value] of Object.entries(query)) params.set(key, value == null ? '' : String(value))
  return get<Page<CodeScope>>(`${projectPath(pid)}/code?${params}`)
}
export const resolveCode = (
  pid: string,
  body: { bindingId: string; kind: string; reference: string; branch?: string; requestKey: string },
) => post<{ reference: CodeScope }>(`${projectPath(pid)}/code/resolve`, body)
export const getWorkCode = (pid: string, item: string) =>
  get<{ codeReferences: CodeReference[] }>(workPath(pid, item))
export const linkWorkCode = (
  pid: string,
  item: string,
  body: {
    commentId?: string | null
    codeReferences?: string[]
    manualCodeReferences?: string[]
    requestKey: string
  },
) => post<{ codeReferences: CodeReference[] }>(workPath(pid, item), body)
export const unlinkWorkCode = (
  pid: string,
  item: string,
  reference: string,
  body: { reason: string; requestKey: string },
) =>
  post<{ codeReferences: CodeReference[] }>(
    `${workPath(pid, item)}/${encodeURIComponent(reference)}/unlink`,
    body,
  )
export const getCodeHistory = (pid: string, item: string) =>
  get<
    Page<{
      id: string
      action: string
      source: string
      note: string
      created_at: string
      actor_name: string | null
    }>
  >(`${workPath(pid, item)}/events?size=50`)
export const saveBinding = (pid: string, body: Partial<CodeBinding>) =>
  body.id
    ? put<CodeSettings>(`${projectPath(pid)}/code-bindings/${encodeURIComponent(body.id)}`, body)
    : post<CodeSettings>(`${projectPath(pid)}/code-bindings`, body)
export const saveRepository = (
  pid: string,
  body: {
    id?: string
    name: string
    remoteUrl: string
    baseUrl: string
    accessToken: string
    revision?: number
    enabled: boolean
  },
) =>
  body.id
    ? put<{ repository: CodeRepository; webhookSecret?: string }>(
        `/code/repositories/${encodeURIComponent(body.id)}`,
        { ...body, projectId: pid },
      )
    : post<{ repository: CodeRepository; webhookSecret?: string; reused?: boolean }>('/code/repositories', {
        ...body,
        projectId: pid,
      })
export const setRepositoryAccess = (pid: string, rid: string, enabled: boolean) =>
  put<CodeSettings>(`${projectPath(pid)}/code-repositories/${encodeURIComponent(rid)}/access`, { enabled })
export const rotateWebhook = (rid: string) =>
  post<{ webhookSecret: string; repository: CodeRepository }>(
    `/code/repositories/${encodeURIComponent(rid)}/rotate-webhook`,
    {},
  )
export const listCodeJobs = (pid: string) => get<{ items: CodeJob[] }>(`${projectPath(pid)}/code-jobs`)
export const retryCodeJob = (pid: string, jid: string) =>
  post(`${projectPath(pid)}/code-jobs/${encodeURIComponent(jid)}/retry`, {})
export const findByCommit = (sha: string) =>
  get<{
    items: {
      reference: CodeScope | ManualCodeReference
      item: { id: string; title: string; workNumber: number }
      commentId: string | null
      sourceUrl: string
    }[]
    truncated: boolean
  }>(`/code/search?sha=${encodeURIComponent(sha)}`)
