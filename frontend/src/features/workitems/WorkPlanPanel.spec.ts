import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { ApiError } from '../../shared/http'
import { confirmContextLeave } from '../../shared/navigation-guards'
import { newPlanTask } from '../planning/project-gantt'
import { getProjectGantt, saveProjectGantt } from '../planning/project-gantt-api'
import type { ProjectGanttPlan } from '../planning/project-gantt-api'
import type { WorkSummary } from './api'
import WorkPlanPanel from './WorkPlanPanel.vue'

vi.mock('../planning/project-gantt-api', async () => ({
  ...(await vi.importActual('../planning/project-gantt-api')),
  getProjectGantt: vi.fn(),
  saveProjectGantt: vi.fn(),
}))
const item = (id = 'work'): WorkSummary => ({
  id,
  projectId: 'p',
  subsystemId: null,
  itemKey: 'T-1',
  type: 'TASK',
  title: `业务任务 ${id}`,
  status: 'IN_PROGRESS',
  priority: 2,
  severity: null,
  ownerId: 'owner',
  reviewerId: null,
  parentId: null,
  blocked: false,
  targetDate: '2026-10-20',
  targetVersion: null,
  revision: 1,
  updatedAt: '',
})
const initial = (): ProjectGanttPlan => ({
  id: 'plan-a',
  name: '正式计划',
  status: 'ACTIVE',
  plans: [],
  activePlanId: 'plan-a',
  revision: 7,
  canEdit: true,
  updatedAt: null,
  updatedBy: null,
  tasks: [
    {
      ...newPlanTask('independent', '2026-10-12'),
      title: '独立开发计划',
      notes: '计划原备注',
      progress: 30,
      sortOrder: 0,
    },
    {
      ...newPlanTask('linked', '2026-10-16'),
      title: '旧存储名称',
      sourceWorkId: 'work',
      sourceWorkTitle: '业务任务 work',
      progress: 50,
      sortOrder: 1,
    },
    { ...newPlanTask('other', '2026-10-20'), title: '其他子系统计划', subsystemId: 's', sortOrder: 2 },
  ],
  dependencies: [{ predecessorId: 'independent', successorId: 'linked', lagDays: 1 }],
})
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.mocked(getProjectGantt)
    .mockReset()
    .mockImplementation(async () => initial())
  vi.mocked(saveProjectGantt)
    .mockReset()
    .mockImplementation(async (_pid, input) => ({
      ...initial(),
      ...input,
      revision: input.revision + 1,
    }))
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})
async function render() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/projects/:id/work-items/:itemId',
        component: WorkPlanPanel,
        props: (route) => ({ item: item(String(route.params.itemId)) }),
      },
      { path: '/projects/:id/plan/timeline', component: { template: '<p>计划时间线</p>' } },
    ],
  })
  await router.push('/projects/p/work-items/work')
  await router.isReady()
  const wrapper = mount(RouterView, {
    attachTo: document.body,
    global: { plugins: [router], stubs: { teleport: true, transition: false } },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}
async function click(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find((node) => node.text() === text)
  if (!button) throw new Error(`缺少按钮 ${text}`)
  await button.trigger('click')
  await flushPromises()
}
describe('任务详情关联计划', () => {
  it('切换到未使用计划后，关联和返回链接都绑定所选计划表', async () => {
    vi.mocked(getProjectGantt).mockImplementation(async (_pid, id) => ({
      ...initial(),
      id: id || 'plan-a',
      name: id === 'plan-b' ? '备用计划' : '正式计划',
      status: id === 'plan-b' ? 'INACTIVE' : 'ACTIVE',
      plans: [
        { id: 'plan-a', name: '正式计划', status: 'ACTIVE', revision: 7, updatedAt: null, updatedBy: null },
        { id: 'plan-b', name: '备用计划', status: 'INACTIVE', revision: 7, updatedAt: null, updatedBy: null },
      ],
    }))
    const { wrapper } = await render()
    await wrapper.get('select[aria-label="关联计划表"]').setValue('plan-b')
    await flushPromises()
    expect(getProjectGantt).toHaveBeenLastCalledWith('p', 'plan-b')
    expect(wrapper.get('a').attributes('href')).toContain('planId=plan-b')
    await click(wrapper, '添加到计划')
    await click(wrapper, '添加并关联')
    expect(vi.mocked(saveProjectGantt).mock.calls[0]?.[1].planId).toBe('plan-b')
  })
  it('反向展示计划排期、手动进度和目标差异，跳转指向对应任务', async () => {
    const { wrapper } = await render()
    expect(wrapper.text()).toContain('2026-10-16 — 2026-10-18')
    expect(wrapper.text()).toContain('计划进度：50%')
    expect(wrapper.text()).toContain('与任务目标日期 2026-10-20 不同')
    expect(wrapper.get('a').attributes('href')).toContain('taskId=linked&subsystemId=PUBLIC')
    expect(wrapper.get('a').attributes('href')).toContain('planId=plan-a')
  })
  it('关联现有计划保留整个图及修订号，服务端仍是唯一保存入口', async () => {
    const { wrapper } = await render()
    await click(wrapper, '关联已有任务')
    expect(wrapper.get('[role="radiogroup"]').text()).not.toContain('其他子系统计划')
    await wrapper.get('input[type="radio"][value="independent"]').setValue()
    await flushPromises()
    await click(wrapper, '确认关联')
    expect(saveProjectGantt).toHaveBeenCalledOnce()
    const [pid, input] = vi.mocked(saveProjectGantt).mock.calls[0]!
    expect(pid).toBe('p')
    expect(input.planId).toBe('plan-a')
    expect(input.revision).toBe(7)
    expect(input.tasks[0]).toMatchObject({
      sourceWorkId: 'work',
      startDate: '2026-10-12',
      endDate: '2026-10-14',
      notes: '计划原备注',
      progress: 30,
    })
    expect(input.tasks).toHaveLength(3)
    expect(input.dependencies).toEqual(initial().dependencies)
  })
  it('新建允许留空排期，网络重试沿用同一任务编号和请求编号', async () => {
    vi.mocked(saveProjectGantt).mockRejectedValueOnce(new ApiError(0, 'NETWORK_ERROR', '网络暂时不可用'))
    const { wrapper } = await render()
    await click(wrapper, '添加到计划')
    await wrapper.get('textarea[aria-label="新建计划备注"]').setValue('联调阶段')
    await click(wrapper, '添加并关联')
    expect(wrapper.text()).toContain('网络暂时不可用')
    const first = structuredClone(vi.mocked(saveProjectGantt).mock.calls[0]![1])
    await click(wrapper, '重试保存')
    expect(vi.mocked(saveProjectGantt).mock.calls[1]![1]).toEqual(first)
    expect(first.tasks.at(-1)).toMatchObject({
      sourceWorkId: 'work',
      startDate: null,
      endDate: null,
      progress: 0,
      notes: '联调阶段',
    })
  })
  it('只填写一项日期时阻止保存，补齐日期后创建关联任务', async () => {
    const { wrapper } = await render()
    await click(wrapper, '添加到计划')
    await wrapper.get('input[aria-label="计划开始日期"]').setValue('2026-10-12')
    await click(wrapper, '添加并关联')
    expect(saveProjectGantt).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('请同时填写开始日期和完成日期')
    await wrapper.get('input[aria-label="计划完成日期"]').setValue('2026-10-15')
    await click(wrapper, '添加并关联')
    expect(vi.mocked(saveProjectGantt).mock.calls[0]![1].tasks.at(-1)).toMatchObject({
      startDate: '2026-10-12',
      endDate: '2026-10-15',
    })
  })
  it('解除关联不删除原计划任务或依赖', async () => {
    const { wrapper } = await render()
    await click(wrapper, '解除关联')
    await click(wrapper, '确认解除')
    const input = vi.mocked(saveProjectGantt).mock.calls[0]![1]
    expect(input.tasks).toHaveLength(3)
    expect(input.tasks[1]).toMatchObject({
      id: 'linked',
      sourceWorkId: null,
      startDate: '2026-10-16',
      endDate: '2026-10-18',
      progress: 50,
    })
    expect(input.dependencies).toEqual(initial().dependencies)
  })
  it('修订冲突保留输入并阻止覆盖，重新加载后可重新选择', async () => {
    vi.mocked(saveProjectGantt).mockRejectedValueOnce(new ApiError(409, 'STALE_GANTT', '计划已被其他人更新'))
    const { wrapper } = await render()
    await click(wrapper, '添加到计划')
    await click(wrapper, '添加并关联')
    expect(wrapper.text()).toContain('计划已被其他人更新')
    expect(
      wrapper
        .findAll('button')
        .find((node) => node.text() === '添加并关联')!
        .attributes('disabled'),
    ).toBeDefined()
    vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as never)
    await click(wrapper, '重新加载')
    await click(wrapper, '添加到计划')
    await click(wrapper, '添加并关联')
    expect(saveProjectGantt).toHaveBeenCalledTimes(2)
  })
  it('待提交关联阻止路由和角色切换，继续填写后仍提交原工作项', async () => {
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    const { wrapper, router } = await render()
    await click(wrapper, '添加到计划')
    await wrapper.get('textarea[aria-label="新建计划备注"]').setValue('只属于原任务')
    expect(await confirmContextLeave()).toBe(false)
    await router.push('/projects/p/work-items/other-work')
    expect(router.currentRoute.value.params.itemId).toBe('work')
    await click(wrapper, '添加并关联')
    expect(vi.mocked(saveProjectGantt).mock.calls[0]![1].tasks.at(-1)?.sourceWorkId).toBe('work')
  })
  it('归档或无计划编辑权限时保留查看入口，隐藏关联操作', async () => {
    vi.mocked(getProjectGantt).mockResolvedValue({ ...initial(), canEdit: false })
    const { wrapper } = await render()
    expect(wrapper.text()).toContain('当前计划只读')
    expect(wrapper.text()).not.toContain('关联已有任务')
    expect(wrapper.text()).not.toContain('解除关联')
    expect(wrapper.get('a').attributes('href')).toContain('/plan/timeline')
  })
})
