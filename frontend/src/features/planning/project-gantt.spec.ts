import { describe, expect, it } from 'vitest'
import {
  copyGraph,
  dayNumber,
  descendants,
  indentTask,
  newPlanTask,
  normalizeGraph,
  planRows,
  removeTask,
  reorderTask,
  scheduleDependencies,
  setTaskDate,
  shiftTask,
  taskDuration,
  validatePlan,
} from './project-gantt'
import type { PlanGraph, PlanTask } from './project-gantt-api'

const task = (id: string, patch: Partial<PlanTask> = {}): PlanTask => ({
  ...newPlanTask(id, '2026-10-02'),
  ...patch,
})
const graph = (...tasks: PlanTask[]): PlanGraph => ({ tasks, dependencies: [] })

describe('项目甘特的日期、层级和依赖', () => {
  it('自然日工期包含首尾日期，跨月和夏令时不会少算一天', () => {
    expect(taskDuration(task('a', { startDate: '2026-03-28', endDate: '2026-03-30' }))).toBe(3)
    expect(dayNumber('2026-11-01') - dayNumber('2026-10-31')).toBe(1)
    expect(taskDuration(task('m', { milestone: true, startDate: '2026-10-02', endDate: '2026-10-02' }))).toBe(
      0,
    )
  })
  it('汇总任务只从当前可见的叶子计算日期和加权进度', () => {
    const rows = planRows([
      task('group', { startDate: null, endDate: null, progress: 0 }),
      task('nested', { parentId: 'group', startDate: null, endDate: null }),
      task('a', { parentId: 'nested', startDate: '2026-10-02', endDate: '2026-10-03', progress: 100 }),
      task('b', { parentId: 'group', startDate: '2026-10-06', endDate: '2026-10-11', progress: 0 }),
    ])
    expect(rows[0]).toMatchObject({
      summary: true,
      startDate: '2026-10-02',
      endDate: '2026-10-11',
      duration: 10,
      progress: 25,
    })
    expect(
      planRows([task('group', { startDate: null, endDate: null, progress: 0 })])[0]!.startDate,
    ).toBeNull()
  })
  it('折叠不会改变保存的层级、顺序或下级数据', () => {
    const input = graph(
      task('a', { sortOrder: 0 }),
      task('b', { parentId: 'a', sortOrder: 1 }),
      task('c', { sortOrder: 2 }),
    )
    expect(planRows(input.tasks, new Set(['a'])).map((row) => row.task.id)).toEqual(['a', 'c'])
    const normalized = normalizeGraph(input)
    expect(normalized.tasks.map((row) => row.id)).toEqual(['a', 'b', 'c'])
    expect(normalized.tasks[0]!.startDate).toBeNull()
    expect(normalized.tasks[1]!.parentId).toBe('a')
  })
  it('移动汇总条整体平移所有已排期下级，未排期任务保留为空', () => {
    const input = graph(
      task('group'),
      task('a', { parentId: 'group' }),
      task('b', { parentId: 'group', startDate: null, endDate: null }),
    )
    shiftTask(input, 'group', 4)
    expect(input.tasks[1]).toMatchObject({ startDate: '2026-10-06', endDate: '2026-10-08' })
    expect(input.tasks[2]!.startDate).toBeNull()
  })
  it('改开始日期保持工期，清空日期成对处理，里程碑保持同日', () => {
    const row = task('a')
    setTaskDate(row, 'startDate', '2026-10-08')
    expect(row.endDate).toBe('2026-10-10')
    setTaskDate(row, 'endDate', '2026-10-06')
    expect(row.startDate).toBe('2026-10-06')
    setTaskDate(row, 'startDate', null)
    expect([row.startDate, row.endDate]).toEqual([null, null])
    const point = task('m', { milestone: true, endDate: '2026-10-02' })
    setTaskDate(point, 'endDate', '2026-10-20')
    expect(point.startDate).toBe(point.endDate)
  })
  it('升级、降级和同级移动保持整个子树，不能降级到里程碑下面', () => {
    const input = graph(
      task('a', { sortOrder: 0 }),
      task('b', { sortOrder: 1 }),
      task('c', { parentId: 'b', sortOrder: 2 }),
    )
    expect(indentTask(input, 'b')).toBeNull()
    expect(input.tasks[1]!.parentId).toBe('a')
    expect(descendants(input.tasks, 'b')).toEqual(new Set(['b', 'c']))
    expect(indentTask(input, 'b', true)).toBeNull()
    const normalized = normalizeGraph(input)
    expect(reorderTask(normalized, 'b', -1)).toBe(true)
    expect(normalizeGraph(normalized).tasks.map((row) => row.id)).toEqual(['b', 'c', 'a'])
    const milestone = graph(
      task('m', { milestone: true, endDate: '2026-10-02', sortOrder: 0 }),
      task('a', { sortOrder: 1 }),
    )
    expect(indentTask(milestone, 'a')).toContain('里程碑')
  })
  it('删除任务清理其子树和相关依赖，保留其他任务', () => {
    const input = graph(task('group'), task('child', { parentId: 'group' }), task('other'))
    input.dependencies = [{ predecessorId: 'child', successorId: 'other', lagDays: 0 }]
    removeTask(input, 'group')
    expect(input.tasks.map((row) => row.id)).toEqual(['other'])
    expect(input.dependencies).toEqual([])
  })
  it('结束到开始依赖按拓扑顺序排期，保留工期及里程碑零工期', () => {
    const input = graph(
      task('a', { endDate: '2026-10-04' }),
      task('b'),
      task('m', { milestone: true, endDate: '2026-10-02' }),
    )
    input.dependencies = [
      { predecessorId: 'b', successorId: 'm', lagDays: 0 },
      { predecessorId: 'a', successorId: 'b', lagDays: 2 },
    ]
    scheduleDependencies(input)
    expect(input.tasks[1]).toMatchObject({ startDate: '2026-10-07', endDate: '2026-10-09' })
    expect(input.tasks[2]).toMatchObject({ startDate: '2026-10-10', endDate: '2026-10-10' })
  })
  it('拒绝循环层级、循环依赖、无效日期和跨范围子任务', () => {
    expect(validatePlan(graph(task('a', { parentId: 'b' }), task('b', { parentId: 'a' })))).toContain('循环')
    const cycle = graph(task('a'), task('b'))
    cycle.dependencies = [
      { predecessorId: 'a', successorId: 'b', lagDays: 0 },
      { predecessorId: 'b', successorId: 'a', lagDays: 0 },
    ]
    expect(validatePlan(cycle)).toContain('循环')
    expect(validatePlan(graph(task('a', { startDate: '2026-02-30' })))).toContain('有效日期')
    expect(
      validatePlan(graph(task('parent', { subsystemId: 'private' }), task('child', { parentId: 'parent' }))),
    ).toContain('同一子系统')
  })
  it('复制图后编辑不修改原图，保存不包含汇总的隐含数值', () => {
    const original = graph(task('parent'), task('child', { parentId: 'parent', progress: 70 }))
    const copied = copyGraph(original)
    copied.tasks[1]!.progress = 80
    expect(original.tasks[1]!.progress).toBe(70)
    expect(normalizeGraph(copied).tasks[0]).toMatchObject({ progress: 0, startDate: null, endDate: null })
  })
})
