import { get } from '../../shared/http'
import type { Page, Project, ProjectSummaryEntry } from '../projects/api'

export interface PortfolioCard {
  project: Project
  ownerName: string
  canManage: boolean
  completedLeafTasks: number
  effectiveLeafTasks: number
  openBugs: number
  blockedItems: number
  overdueItems: number
  scheduled: boolean
  projectCount: number
  projects: ProjectSummaryEntry[]
}
export interface BoardCard {
  id: string
  workNumber?: number
  itemKey: string
  type: 'REQUIREMENT' | 'TASK' | 'BUG'
  title: string
  status: string
  column: 'BACKLOG' | 'IN_PROGRESS' | 'REVIEW' | 'DONE'
  priority: number
  severity: string | null
  subsystemId: string | null
  ownerId: string | null
  targetVersion: string | null
  targetDate: string | null
  blocked: boolean
  revision: number
  allowedTransitions: string[]
}
export interface TaskBoard {
  projectId: string
  projectKey: string
  projectName: string
  backlog: BoardCard[]
  inProgress: BoardCard[]
  review: BoardCard[]
  done: BoardCard[]
  openBugs: number
  blockedItems: number
  overdueItems: number
}
export const getPortfolio = (page = 1, scope: 'self' | 'descendants' = 'self') =>
  get<Page<PortfolioCard>>(`/boards/projects?page=${page}&size=20&scope=${scope}`)
export const getTaskBoard = (
  projectId: string,
  filters: { type: string; subsystemId: string; ownerId: string; targetVersion: string },
) => {
  const query = new URLSearchParams()
  if (filters.type) query.set('type', filters.type)
  if (filters.subsystemId) query.set('subsystemId', filters.subsystemId)
  if (filters.ownerId) query.set('ownerId', filters.ownerId)
  if (filters.targetVersion) query.set('targetVersion', filters.targetVersion)
  return get<TaskBoard>(
    `/boards/projects/${encodeURIComponent(projectId)}/work-items${query.size ? `?${query}` : ''}`,
  )
}
