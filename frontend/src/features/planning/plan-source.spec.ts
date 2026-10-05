import { describe, expect, it } from 'vitest'
import { planTaskOwnerId, planTaskStatus, planTaskTitle, planTargetDiffers } from './plan-source'
import { graphPayload } from './project-gantt-api'
import type { PlanTask } from './project-gantt-api'

const task: PlanTask = {
  id: 'task',
  title: '原计划名称',
  ownerId: 'original-owner',
  sourceWorkId: 'work',
  parentId: null,
  subsystemId: null,
  notes: '',
  startDate: '2026-10-01',
  endDate: '2026-10-03',
  progress: 30,
  priority: null,
  actualStartDate: null,
  actualEndDate: null,
  status: 'PAUSED',
  milestone: false,
  sortOrder: 0,
  sourceWorkTitle: '最新业务名称',
  sourceWorkOwnerId: 'current-owner',
  sourceWorkOwnerName: '当前负责人',
  sourceWorkStatus: 'IN_ACCEPTANCE',
}

describe('关联计划的业务来源', () => {
  it('计划改期只改变计划日期，交付目标与正式工时元数据不会写回', () => {
    const linked = {
      ...task,
      sourceWorkTargetDate: '2026-10-02',
      sourceScheduledHours: 6,
      sourceScheduleFirstDate: '2026-10-01',
      sourceScheduleLastDate: '2026-10-02',
    }
    expect(planTargetDiffers(linked)).toBe(true)
    const revised = { ...linked, endDate: linked.sourceWorkTargetDate }
    expect(planTargetDiffers(revised)).toBe(false)
    const saved = graphPayload({ tasks: [revised], dependencies: [] }).tasks[0]!
    expect(saved.endDate).toBe('2026-10-02')
    expect(saved).not.toHaveProperty('sourceWorkTargetDate')
    expect(saved).not.toHaveProperty('sourceScheduledHours')
    expect(planTargetDiffers({ ...linked, sourceWorkTargetDate: null })).toBe(false)
  })
  it('显示当前来源，保存计划时保留原存储且不把来源元数据写回', () => {
    expect(planTaskTitle(task)).toBe('最新业务名称')
    expect(planTaskOwnerId(task)).toBe('current-owner')
    expect(planTaskStatus(task)).toBe('待验收')
    const saved = graphPayload({ tasks: [task], dependencies: [] }).tasks[0]!
    expect(saved).toMatchObject({
      title: '原计划名称',
      ownerId: 'original-owner',
      status: 'PAUSED',
      progress: 30,
    })
    expect(saved).not.toHaveProperty('sourceWorkTitle')
    expect(saved).not.toHaveProperty('sourceWorkOwnerId')
  })
  it('来源取消和未分配不冒充计划完成或沿用旧业务负责人', () => {
    expect(planTaskStatus({ ...task, sourceWorkStatus: 'CANCELLED' })).toBe('已取消')
    expect(planTaskOwnerId({ ...task, sourceWorkOwnerId: null })).toBeNull()
  })
  it('独立任务使用自己的名称、负责人和计划状态', () => {
    const manual = { ...task, sourceWorkId: null }
    expect(planTaskTitle(manual)).toBe('原计划名称')
    expect(planTaskOwnerId(manual)).toBe('original-owner')
    expect(planTaskStatus(manual)).toBe('暂停')
  })
})
