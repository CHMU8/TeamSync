import { describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../shared/http'
import { newPlanTask } from './project-gantt'
import { PlanSaveQueue } from './project-gantt-save'
import type { ProjectGanttPlan, SaveProjectGantt } from './project-gantt-api'

const initial = (): ProjectGanttPlan => ({
  revision: 0,
  canEdit: true,
  updatedAt: null,
  updatedBy: null,
  tasks: [],
  dependencies: [],
})
const response = (input: SaveProjectGantt): ProjectGanttPlan => ({
  ...input,
  revision: input.revision + 1,
  canEdit: true,
  updatedAt: null,
  updatedBy: null,
})

describe('项目甘特保存队列', () => {
  it('保存期间的后续编辑按新的修订号继续提交，旧响应不会覆盖新内容', async () => {
    let resolve!: (plan: ProjectGanttPlan) => void
    const save = vi
      .fn<(input: SaveProjectGantt) => Promise<ProjectGanttPlan>>()
      .mockImplementationOnce(
        () =>
          new Promise((done) => {
            resolve = done
          }),
      )
      .mockImplementation(async (input) => response(input))
    const applied = vi.fn()
    const queue = new PlanSaveQueue(initial(), save, applied, vi.fn())
    queue.update({ tasks: [newPlanTask('a', '2026-10-02')], dependencies: [] })
    const flight = queue.flush()
    const newer = newPlanTask('a', '2026-10-02')
    newer.title = '保存期间继续改名'
    queue.update({ tasks: [newer], dependencies: [] })
    resolve(response(save.mock.calls[0]![0]))
    expect(await flight).toBe(true)
    expect(save).toHaveBeenCalledTimes(2)
    expect(save.mock.calls[1]![0]).toMatchObject({ revision: 1, tasks: [{ title: '保存期间继续改名' }] })
    expect(applied).toHaveBeenCalledTimes(1)
    expect(applied.mock.calls[0]![0].revision).toBe(2)
  })
  it('网络结果未知时使用同一请求编号重试，再保存后续编辑', async () => {
    const save = vi
      .fn<(input: SaveProjectGantt) => Promise<ProjectGanttPlan>>()
      .mockRejectedValueOnce(new Error('连接中断'))
      .mockImplementation(async (input) => response(input))
    const queue = new PlanSaveQueue(initial(), save, vi.fn(), vi.fn())
    queue.update({ tasks: [newPlanTask('a', '2026-10-02')], dependencies: [] })
    expect(await queue.flush()).toBe(false)
    const newer = newPlanTask('a', '2026-10-02')
    newer.progress = 40
    queue.update({ tasks: [newer], dependencies: [] })
    expect(await queue.flush()).toBe(true)
    expect(save.mock.calls[1]![0].requestKey).toBe(save.mock.calls[0]![0].requestKey)
    expect(save.mock.calls[2]![0]).toMatchObject({ revision: 1, tasks: [{ progress: 40 }] })
  })
  it('多人修改冲突后保留未保存状态并停止自动覆盖', async () => {
    const save = vi.fn().mockRejectedValue(new ApiError(409, 'STALE_GANTT', '计划已变化'))
    const queue = new PlanSaveQueue(initial(), save, vi.fn(), vi.fn())
    queue.update({ tasks: [newPlanTask('a', '2026-10-02')], dependencies: [] })
    expect(await queue.flush()).toBe(false)
    expect(queue.state).toMatchObject({ dirty: true, blocked: true, saving: false })
    queue.update({ tasks: [newPlanTask('b', '2026-10-02')], dependencies: [] })
    expect(await queue.flush()).toBe(false)
    expect(save).toHaveBeenCalledTimes(1)
  })
  it('空名称不发请求，页面退出后忽略迟到响应', async () => {
    let resolve!: (plan: ProjectGanttPlan) => void
    const save = vi.fn<(input: SaveProjectGantt) => Promise<ProjectGanttPlan>>().mockImplementation(
      () =>
        new Promise((done) => {
          resolve = done
        }),
    )
    const applied = vi.fn()
    const queue = new PlanSaveQueue(initial(), save, applied, vi.fn())
    const empty = newPlanTask('a', '2026-10-02')
    empty.title = ''
    queue.update({ tasks: [empty], dependencies: [] })
    expect(await queue.flush()).toBe(false)
    expect(save).not.toHaveBeenCalled()
    queue.update({ tasks: [newPlanTask('a', '2026-10-02')], dependencies: [] })
    const flight = queue.flush()
    queue.dispose()
    resolve(response(save.mock.calls[0]![0]))
    await flight
    expect(applied).not.toHaveBeenCalled()
  })
})
