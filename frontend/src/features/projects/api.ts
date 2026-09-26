import { get, post, put, remove } from '../../shared/http'
import type { AccountOption } from '../accounts/api'
export interface Project {
  id: string
  projectKey: string
  name: string
  description: string
  priority: number
  status: string
  ownerId: string
  targetDate: string | null
  createdAt: string
  revision: number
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
export interface CreateProject {
  key: string
  name: string
  description: string
  priority: number
}
export interface ProjectMember {
  id: string
  username: string
  displayName: string
  enabled: boolean
  roles: string[]
}
export interface Subsystem {
  id: string
  projectId: string
  name: string
  description: string
  ownerId: string | null
  restricted: boolean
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
export const getProject = (id: string) => get<ProjectDetail>(`/projects/${encodeURIComponent(id)}`)
export const createProject = (body: CreateProject) => post<ProjectDetail>('/projects', body)
const projectPath = (id: string) => `/projects/${encodeURIComponent(id)}`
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
) => put<ProjectDetail>(projectPath(id), body)
export const archiveProject = (id: string, revision: number) =>
  post<ProjectDetail>(`${projectPath(id)}/archive`, { revision })
export const restoreProject = (id: string, revision: number) =>
  post<ProjectDetail>(`${projectPath(id)}/restore`, { revision })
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
