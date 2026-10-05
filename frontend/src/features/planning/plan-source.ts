import type { PlanTask } from './project-gantt-api'
import { workStatusLabel } from '../workitems/api'

export const planTaskTitle = (task: PlanTask) =>
  task.sourceWorkId ? task.sourceWorkTitle || task.title : task.title
export const planTaskOwnerId = (task: PlanTask) =>
  task.sourceWorkId && task.sourceWorkOwnerId !== undefined ? task.sourceWorkOwnerId : task.ownerId
export function planTaskStatus(task: PlanTask) {
  if (task.sourceWorkId)
    return task.sourceWorkStatus ? workStatusLabel(task.sourceWorkStatus) : '来源状态待刷新'
  return { NOT_STARTED: '未开始', IN_PROGRESS: '进行中', PAUSED: '暂停', DONE: '完成' }[task.status]
}
export const planBusinessFieldsEditable = (task: PlanTask) => !task.sourceWorkId
export const planTargetDiffers = (task: PlanTask) =>
  Boolean(
    task.sourceWorkId &&
    task.endDate &&
    task.sourceWorkTargetDate &&
    task.endDate !== task.sourceWorkTargetDate,
  )
