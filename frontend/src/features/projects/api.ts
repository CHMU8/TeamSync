import { ApiError, get, post, put, remove } from '../../shared/http'
import type { AccountOption } from '../accounts/api'
export interface Project {
  id: string
  parentId: string | null
  projectKey: string
  name: string
  description: string
  priority: number
  status: string
  ownerId: string
  targetDate: string | null
  createdAt: string
  revision: number
  creatorId?: string | null
  creatorName?: string | null
  canDelete?: boolean
}
export interface Page<T> {
  items: T[]
  total: number
  page: number
  size: number
}
export interface ProjectDetail {
  project: Project
  roles: string[]
}
export interface ProjectTreeEntry {
  project: Project
  canCreateChild: boolean
}
export interface ProjectTreeSnapshot {
  entries: ProjectTreeEntry[]
  legacy: boolean
}
export interface CreateProject {
  name: string
  parentId?: string | null
}
export interface ProjectMember {
  id: string
  username: string
  displayName: string
  enabled: boolean
  roles: string[]
  assignedRoles?: string[]
}
export interface Subsystem {
  id: string
  projectId: string
  name: string
  description: string
  ownerId: string | null
  restricted: boolean
  creatorId?: string | null
  creatorName?: string | null
  createdAt?: string | null
  canDelete?: boolean
}
export interface SubsystemSettings {
  subsystem: Subsystem
  memberIds: string[]
}
export interface SubsystemChange {
  name: string
  description: string
  ownerId: string | null
  restricted: boolean
  memberIds: string[]
}
export const listProjects = (page = 1) => get<Page<Project>>(`/projects?page=${page}&size=12`)
const treeFormatError = () =>
  new ApiError(200, 'PROJECT_TREE_INVALID', '项目目录数据格式不正确，请确认前后端版本一致')

function projectFromTree(value: unknown): { project: Project; legacy: boolean } {
  if (typeof value !== 'object' || value === null) throw treeFormatError()
  const row = value as Record<string, unknown>
  if (
    typeof row.id !== 'string' ||
    typeof row.name !== 'string' ||
    typeof row.projectKey !== 'string' ||
    typeof row.status !== 'string' ||
    (row.parentId != null && typeof row.parentId !== 'string')
  )
    throw treeFormatError()
  return {
    project: { ...(row as unknown as Project), parentId: (row.parentId as string | null) ?? null },
    legacy: !('parentId' in row),
  }
}

export function parseProjectTree(value: unknown): ProjectTreeSnapshot {
  if (!Array.isArray(value)) throw treeFormatError()
  let legacy = false
  const entries = value.map((item: unknown) => {
    if (typeof item !== 'object' || item === null) throw treeFormatError()
    const row = item as Record<string, unknown>
    if ('project' in row) {
      const parsed = projectFromTree(row.project)
      if (parsed.legacy || typeof row.canCreateChild !== 'boolean') legacy = true
      return { project: parsed.project, canCreateChild: row.canCreateChild === true }
    }
    const parsed = projectFromTree(row)
    legacy = true
    return { project: parsed.project, canCreateChild: false }
  })
  return { entries, legacy }
}

export const listProjectTreeSnapshot = async () => parseProjectTree(await get<unknown>('/projects/tree'))
export const listProjectTree = async () =>
  (await listProjectTreeSnapshot()).entries.map((entry) => entry.project)
export const getProject = (id: string) => get<ProjectDetail>(`/projects/${encodeURIComponent(id)}`)
export const createProject = (body: CreateProject) => post<ProjectDetail>('/projects', body)
const projectPath = (id: string) => `/projects/${encodeURIComponent(id)}`
const announceProjectChange = (result: ProjectDetail) => {
  globalThis.dispatchEvent(new Event('teamsync:projects-changed'))
  return result
}
export const updateProject = (
  id: string,
  body: {
    name: string
    description: string
    priority: number
    status: string
    ownerId: string
    targetDate: string | null
    revision: number
  },
) => put<ProjectDetail>(projectPath(id), body).then(announceProjectChange)
export const archiveProject = (id: string, revision: number) =>
  post<ProjectDetail>(`${projectPath(id)}/archive`, { revision }).then(announceProjectChange)
export const restoreProject = (id: string, revision: number) =>
  post<ProjectDetail>(`${projectPath(id)}/restore`, { revision }).then(announceProjectChange)
export const listMembers = (id: string) => get<ProjectMember[]>(`${projectPath(id)}/members`)
export const searchCandidates = (id: string, query: string) =>
  get<AccountOption[]>(`${projectPath(id)}/candidate-users?query=${encodeURIComponent(query)}`)
export const addMember = (id: string, userId: string, roles: string[]) =>
  post<ProjectMember>(`${projectPath(id)}/members`, { userId, roles })
export const setMemberRoles = (id: string, userId: string, roles: string[]) =>
  put<ProjectMember>(`${projectPath(id)}/members/${encodeURIComponent(userId)}/roles`, { roles })
export const removeMember = (id: string, userId: string) =>
  remove(`${projectPath(id)}/members/${encodeURIComponent(userId)}`)
export const listSubsystems = (id: string) => get<Subsystem[]>(`${projectPath(id)}/subsystems`)
export const listManagedSubsystems = (id: string) =>
  get<SubsystemSettings[]>(`${projectPath(id)}/subsystems/manage`)
export const getSubsystem = (id: string, subId: string) =>
  get<Subsystem>(`${projectPath(id)}/subsystems/${encodeURIComponent(subId)}`)
export const createSubsystem = (id: string, body: SubsystemChange) =>
  post<SubsystemSettings>(`${projectPath(id)}/subsystems`, body)
export const updateSubsystem = (id: string, subId: string, body: SubsystemChange) =>
  put<SubsystemSettings>(`${projectPath(id)}/subsystems/${encodeURIComponent(subId)}`, body)
export interface DeletionPreview {
  id: string
  name: string
  kind: 'PROJECT' | 'SUBSYSTEM'
  childProjectCount: number
  subsystemCount: number
  workItemCount: number
  documentCount: number
  attachmentCount: number
  ganttPlanCount: number
  ganttTaskCount: number
  releaseCount: number
  confirmationToken: string
}
const deletionPath = (projectId: string, subsystemId?: string) =>
  `${projectPath(projectId)}${subsystemId ? `/subsystems/${encodeURIComponent(subsystemId)}` : ''}`
export const previewEntityDeletion = (projectId: string, subsystemId?: string) =>
  get<DeletionPreview>(`${deletionPath(projectId, subsystemId)}/deletion-preview`)
export const deleteEntity = (
  projectId: string,
  subsystemId: string | undefined,
  body: { confirmName: string; confirmationToken: string },
) => remove(deletionPath(projectId, subsystemId), body)
export const priorityLabel = (priority: number) =>
  ['P0 · 最高', 'P1 · 高', 'P2 · 中', 'P3 · 低'][priority] || '未设置'
export const projectStatusLabel = (status: string) =>
  (
    ({
      PLANNING: '筹备中',
      ACTIVE: '进行中',
      PAUSED: '已暂停',
      COMPLETED: '已完成',
      ARCHIVED: '已归档',
    }) as Record<string, string>
  )[status] || status
export const projectStatusType = (status: string) =>
  (
    ({
      PLANNING: 'info',
      ACTIVE: 'primary',
      PAUSED: 'warning',
      COMPLETED: 'success',
      ARCHIVED: 'info',
    }) as Record<string, 'primary' | 'success' | 'warning' | 'info'>
  )[status] || 'info'

export interface WorkMetrics {
  completedLeafTasks: number
  effectiveLeafTasks: number
  openBugs: number
  blockedItems: number
  overdueItems: number
}
export interface ProjectSummaryEntry extends WorkMetrics {
  projectId: string
  projectName: string
  projectKey: string
}
export interface ProjectWorkSummary extends WorkMetrics {
  scope: 'self' | 'descendants'
  projectCount: number
  projects: ProjectSummaryEntry[]
}
export const getProjectSummary = (projectId: string, scope: 'self' | 'descendants' = 'descendants') =>
  get<ProjectWorkSummary>(`${projectPath(projectId)}/summary?scope=${scope}`)
