import { describe, expect, it } from 'vitest'
import { newPlanTask } from '../planning/project-gantt'
import { availableWorkPlanTasks, changeWorkPlan, workPlanTaskUrl } from './work-plan'
import type { WorkSummary } from './api'

const item: WorkSummary = {
  id: 'work',
  projectId: 'project',
  subsystemId: null,
  itemKey: 'T-1',
  type: 'TASK',
  title: '真实业务任务',
  status: 'IN_PROGRESS',
  priority: 2,
  severity: null,
  ownerId: 'owner',
  reviewerId: null,
  parentId: null,
  blocked: false,
  targetDate: '2026-10-20',
  targetVersion: null,
  revision: 3,
  updatedAt: '',
}
const task = (id: string) => ({
  ...newPlanTask(id, '2026-10-12'),
  title: `原计划 ${id}`,
  notes: '原计划备注',
  progress: 37,
})
describe('工作项与计划关联', () => {
  it('只提供同范围的独立计划任务，已关联任务与其他子系统任务不进入候选', () => {
    const graph = {
      tasks: [
        task('public'),
        { ...task('private'), subsystemId: 's' },
        { ...task('linked'), sourceWorkId: 'other' },
      ],
      dependencies: [],
    }
    expect(availableWorkPlanTasks(graph, item).map((row) => row.task.id)).toEqual(['public'])
    expect(availableWorkPlanTasks(graph, { ...item, subsystemId: 's' }).map((row) => row.task.id)).toEqual([
      'private',
    ])
    expect(() => changeWorkPlan(graph, item, { type: 'link', taskId: 'private' })).toThrow('同一子系统')
    expect(() => changeWorkPlan(graph, item, { type: 'link', taskId: 'linked' })).toThrow('已有工作项')
  })
  it('关联已有计划保留排期、工时进度、备注和依赖，解除不删除任务或改业务字段', () => {
    const graph = {
      tasks: [task('a'), task('b')],
      dependencies: [{ predecessorId: 'a', successorId: 'b', lagDays: 2 }],
    }
    const linked = changeWorkPlan(graph, item, { type: 'link', taskId: 'a' })
    expect(linked.tasks[0]).toEqual({ ...graph.tasks[0], sourceWorkId: item.id })
    expect(linked.dependencies).toEqual(graph.dependencies)
    expect(graph.tasks[0]!.sourceWorkId).toBeNull()
    expect(changeWorkPlan(linked, item, { type: 'unlink', taskId: 'a' })).toEqual(graph)
    expect(item).toMatchObject({
      status: 'IN_PROGRESS',
      revision: 3,
      targetDate: '2026-10-20',
      ownerId: 'owner',
    })
    expect(() => changeWorkPlan(graph, item, { type: 'unlink', taskId: 'a' })).toThrow('关联已变化')
  })
  it('同一工作项可关联多个计划阶段，新阶段不把业务状态或目标日期推断为实际排期', () => {
    const graph = { tasks: [{ ...task('a'), sourceWorkId: item.id }], dependencies: [] }
    const result = changeWorkPlan(
      graph,
      { ...item, status: 'DONE' },
      { type: 'create', taskId: 'b', startDate: '', endDate: '', notes: '第二阶段联调' },
    )
    expect(result.tasks.map((row) => row.sourceWorkId)).toEqual(['work', 'work'])
    expect(result.tasks[1]).toMatchObject({
      startDate: null,
      endDate: null,
      actualStartDate: null,
      actualEndDate: null,
      progress: 0,
      status: 'NOT_STARTED',
      notes: '第二阶段联调',
    })
    expect(() =>
      changeWorkPlan(graph, item, {
        type: 'create',
        taskId: 'b',
        startDate: '2026-10-12',
        endDate: '',
        notes: '',
      }),
    ).toThrow('同时填写')
  })
  it('跳转带上计划任务编号和所属范围，公共区明确标识', () => {
    expect(workPlanTaskUrl('p', task('a'))).toBe('/projects/p/plan/timeline?taskId=a&subsystemId=PUBLIC')
    expect(workPlanTaskUrl('p', { ...task('a'), subsystemId: 's' })).toBe(
      '/projects/p/plan/timeline?taskId=a&subsystemId=s',
    )
  })
})
