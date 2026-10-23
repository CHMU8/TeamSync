import { get, post, put } from '../../shared/http'

export type PlanStatus = 'NOT_STARTED' | 'IN_PROGRESS' | 'PAUSED' | 'DONE'
export interface PlanTask {
  id: string
  parentId: string | null
  subsystemId: string | null
  sourceWorkId: string | null
  ownerId: string | null
  title: string
  notes: string
  startDate: string | null
  endDate: string | null
  progress: number
  priority: number | null
  actualStartDate: string | null
  actualEndDate: string | null
  status: PlanStatus
  milestone: boolean
  sortOrder: number
  sourceWorkNumber?: number | null
  sourceWorkKey?: string | null
  sourceWorkStatus?: string | null
  sourceWorkTitle?: string | null
  sourceWorkOwnerId?: string | null
  sourceWorkOwnerName?: string | null
  sourceWorkTargetDate?: string | null
  sourceScheduledHours?: number
  sourceScheduleFirstDate?: string | null
  sourceScheduleLastDate?: string | null
}
export interface PlanDependency {
  predecessorId: string
  successorId: string
  lagDays: number
}
export interface PlanGraph {
  tasks: PlanTask[]
  dependencies: PlanDependency[]
}
export interface PlanTableSummary {
  id: string
  name: string
  status: 'ACTIVE' | 'INACTIVE'
  revision: number
  updatedAt: string | null
  updatedBy: string | null
}
export interface ProjectPlanTables {
  plans: PlanTableSummary[]
  activePlanId: string | null
  canEdit: boolean
}
export interface ProjectGanttPlan extends PlanGraph {
  id: string | null
  name: string
  status: PlanTableSummary['status'] | null
  plans: PlanTableSummary[]
  activePlanId: string | null
  revision: number
  canEdit: boolean
  updatedAt: string | null
  updatedBy: string | null
}
export interface SaveProjectGantt extends PlanGraph {
  planId?: string | null
  revision: number
  requestKey: string
}
const path = (projectId: string, planId?: string | null) =>
  `/projects/${encodeURIComponent(projectId)}/gantt${planId ? `/plans/${encodeURIComponent(planId)}` : ''}`
export const getProjectGantt = (projectId: string, planId?: string | null) =>
  get<ProjectGanttPlan>(path(projectId, planId))
export const saveProjectGantt = (projectId: string, input: SaveProjectGantt) =>
  put<ProjectGanttPlan>(path(projectId, input.planId), input)
export const createProjectPlan = (
  projectId: string,
  input: { id: string; name: string; sourcePlanId?: string; sourceRevision?: number },
) => post<ProjectGanttPlan>(`${path(projectId)}/plans`, input)
export const renameProjectPlan = (projectId: string, planId: string, name: string, revision: number) =>
  put<ProjectGanttPlan>(`${path(projectId, planId)}/name`, { name, revision })
export const activateProjectPlan = (
  projectId: string,
  planId: string,
  revision: number,
  expectedActivePlanId: string | null,
) => post<ProjectGanttPlan>(`${path(projectId, planId)}/activate`, { revision, expectedActivePlanId })

export function graphPayload(graph: PlanGraph): PlanGraph {
  return {
    tasks: graph.tasks.map((task) => ({
      id: task.id,
      parentId: task.parentId,
      subsystemId: task.subsystemId,
      sourceWorkId: task.sourceWorkId,
      ownerId: task.ownerId,
      title: task.title,
      notes: task.notes,
      startDate: task.startDate,
      endDate: task.endDate,
      progress: task.progress,
      priority: task.priority,
      actualStartDate: task.actualStartDate,
      actualEndDate: task.actualEndDate,
      status: task.status,
      milestone: task.milestone,
      sortOrder: task.sortOrder,
    })),
    dependencies: graph.dependencies.map((edge) => ({ ...edge })),
  }
}
