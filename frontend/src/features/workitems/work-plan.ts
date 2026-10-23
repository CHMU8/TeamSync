import type { WorkSummary } from './api'
import type { PlanGraph, PlanTask } from '../planning/project-gantt-api'
import { copyGraph, planRows, validatePlan } from '../planning/project-gantt'

export function availableWorkPlanTasks(plan: PlanGraph, item: WorkSummary) {
  return planRows(plan.tasks).filter(
    ({ task }) => !task.sourceWorkId && task.subsystemId === item.subsystemId,
  )
}

export function changeWorkPlan(
  plan: PlanGraph,
  item: WorkSummary,
  action:
    | { type: 'link' | 'unlink'; taskId: string }
    | { type: 'create'; taskId: string; startDate: string; endDate: string; notes: string },
): PlanGraph {
  if (item.type !== 'TASK') throw new Error('请从工作项任务关联计划')
  const graph = copyGraph(plan)
  if (action.type === 'create') {
    const task: PlanTask = {
      id: action.taskId,
      parentId: null,
      subsystemId: item.subsystemId,
      sourceWorkId: item.id,
      ownerId: null,
      title: item.title,
      notes: action.notes,
      startDate: action.startDate || null,
      endDate: action.endDate || null,
      progress: 0,
      priority: [1, 2, 3].includes(item.priority) ? item.priority : null,
      actualStartDate: null,
      actualEndDate: null,
      status: 'NOT_STARTED',
      milestone: false,
      sortOrder: Math.max(-1, ...graph.tasks.map((row) => row.sortOrder)) + 1,
    }
    graph.tasks.push(task)
  } else {
    const task = graph.tasks.find((row) => row.id === action.taskId)
    if (!task) throw new Error('计划任务已移除或当前不可访问，请刷新关联计划')
    if (action.type === 'link') {
      if (task.sourceWorkId) throw new Error('该计划任务已有工作项，请重新选择')
      if (task.subsystemId !== item.subsystemId) throw new Error('请选择同一子系统或公共区的计划任务')
      task.sourceWorkId = item.id
    } else {
      if (task.sourceWorkId !== item.id) throw new Error('该计划任务与当前工作项的关联已变化，请刷新')
      task.sourceWorkId = null
    }
  }
  const error = validatePlan(graph)
  if (error) throw new Error(error)
  return graph
}

export function workPlanTaskUrl(projectId: string, task: PlanTask, planId?: string | null) {
  const query = new URLSearchParams({ taskId: task.id, subsystemId: task.subsystemId || 'PUBLIC' })
  if (planId) query.set('planId', planId)
  return `/projects/${encodeURIComponent(projectId)}/plan/timeline?${query}`
}
