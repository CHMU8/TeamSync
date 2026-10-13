import { get, put } from '../../shared/http'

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
export interface ProjectGanttPlan extends PlanGraph {
  revision: number
  canEdit: boolean
  updatedAt: string | null
  updatedBy: string | null
}
export interface SaveProjectGantt extends PlanGraph {
  revision: number
  requestKey: string
}
const path = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/gantt`
export const getProjectGantt = (projectId: string) => get<ProjectGanttPlan>(path(projectId))
export const saveProjectGantt = (projectId: string, input: SaveProjectGantt) =>
  put<ProjectGanttPlan>(path(projectId), input)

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
