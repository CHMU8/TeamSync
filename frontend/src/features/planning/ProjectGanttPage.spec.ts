import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView, RouterLink } from 'vue-router'
import ProjectGanttPage from './ProjectGanttPage.vue'
import { getProjectGantt, saveProjectGantt } from './project-gantt-api'
import { newPlanTask } from './project-gantt'
import type { ProjectGanttPlan } from './project-gantt-api'

vi.mock('../auth/store', () => ({ useAuthStore: () => ({ user: { id: 'member' } }) }))
vi.mock('../projects/api', async () => ({
  ...(await vi.importActual('../projects/api')),
  getProject: vi.fn().mockResolvedValue({
    project: { id: 'p', name: '真实项目', status: 'ACTIVE', targetDate: null },
    roles: ['DEVELOPMENT'],
  }),
  listMembers: vi.fn().mockResolvedValue([]),
  listSubsystems: vi.fn().mockResolvedValue([{ id: 's', name: '子系统' }]),
}))
vi.mock('../workitems/api', async () => ({
  ...(await vi.importActual('../workitems/api')),
  listAllWork: vi.fn().mockResolvedValue([]),
}))
vi.mock('./project-gantt-api', async () => ({
  ...(await vi.importActual('./project-gantt-api')),
  getProjectGantt: vi.fn(),
  saveProjectGantt: vi.fn(),
}))
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.mocked(getProjectGantt)
    .mockReset()
    .mockResolvedValue({
      id: 'plan-a',
      name: '正式计划',
      status: 'ACTIVE',
      plans: [],
      activePlanId: 'plan-a',
      revision: 1,
      canEdit: false,
      updatedAt: null,
      updatedBy: null,
      tasks: [
        {
          ...newPlanTask('parent', '2026-10-12'),
          title: '交付阶段',
          startDate: null,
          endDate: null,
          sortOrder: 0,
        },
        {
          ...newPlanTask('target', '2026-10-16', 'parent', 's'),
          title: '关联任务',
          sourceWorkId: 'work',
          sourceWorkTitle: '当前业务名称',
          sortOrder: 1,
        },
        { ...newPlanTask('other', '2026-10-20', 'parent', 's'), title: '其他任务', sortOrder: 2 },
      ],
      dependencies: [],
    })
  vi.mocked(saveProjectGantt).mockReset()
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  localStorage.clear()
})
async function render(query: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:id/plan/timeline', component: ProjectGanttPage }],
  })
  await router.push(`/projects/p/plan/timeline${query}`)
  await router.isReady()
  const wrapper = mount(RouterView, {
    global: {
      plugins: [router],
      stubs: {
        ProjectNavigation: true,
        PlanNavigation: true,
        PlanTableToolbar: true,
        ActionMenu: true,
        ElSelect: true,
        ElOption: true,
        ElPopover: true,
      },
    },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}
describe('关联计划跳转定位', () => {
  it('计划表链接指定编号，切换后重新读取对应表并保留其任务定位', async () => {
    const original = await getProjectGantt('p')
    vi.mocked(getProjectGantt)
      .mockReset()
      .mockImplementation(async (_pid, id) => ({
        ...original,
        id: id || 'plan-a',
        name: id === 'plan-b' ? '备选计划' : '正式计划',
        tasks: original.tasks.map((task) => ({
          ...task,
          title: id === 'plan-b' ? `备选${task.title}` : task.title,
        })),
      }))
    const { wrapper, router } = await render('?planId=plan-a&taskId=other&subsystemId=s')
    await router.push('/projects/p/plan/timeline?planId=plan-b&taskId=other&subsystemId=s')
    await flushPromises()
    expect(getProjectGantt).toHaveBeenLastCalledWith('p', 'plan-b')
    expect(wrapper.get('input[aria-label="属性任务名称"]').element).toHaveProperty('value', '备选其他任务')
    expect(saveProjectGantt).not.toHaveBeenCalled()
  })
  it('切换表先等待旧表保存，保存请求始终绑定旧表编号', async () => {
    const original = await getProjectGantt('p')
    vi.mocked(getProjectGantt)
      .mockReset()
      .mockImplementation(async (_pid, id) => ({ ...original, id: id || 'plan-a', canEdit: true }))
    let resolve!: (data: ProjectGanttPlan) => void
    vi.mocked(saveProjectGantt).mockImplementationOnce(
      () =>
        new Promise((done) => {
          resolve = done
        }),
    )
    const { wrapper, router } = await render('?planId=plan-a&taskId=other&subsystemId=s')
    await wrapper.get('input[aria-label="属性任务名称"]').setValue('只修改原表任务')
    const navigation = router.push('/projects/p/plan/timeline?planId=plan-b')
    await flushPromises()
    expect(router.currentRoute.value.query.planId).toBe('plan-a')
    const [, input] = vi.mocked(saveProjectGantt).mock.calls[0]!
    expect(input.planId).toBe('plan-a')
    expect(input.tasks.find((task) => task.id === 'other')?.title).toBe('只修改原表任务')
    expect(vi.mocked(getProjectGantt).mock.calls.some(([, id]) => id === 'plan-b')).toBe(false)
    resolve({ ...original, ...input, id: 'plan-a', revision: input.revision + 1 })
    await navigation
    await flushPromises()
    expect(getProjectGantt).toHaveBeenLastCalledWith('p', 'plan-b')
    expect(saveProjectGantt).toHaveBeenCalledTimes(1)
  })
  it('在指定子系统定位来源任务、保留可见父级并打开属性面板，全程不保存计划', async () => {
    const { wrapper } = await render('?taskId=target&subsystemId=s')
    expect(wrapper.findAll('.gantt-grid-row.selected').map((row) => row.attributes('data-task-id'))).toEqual([
      'target',
      'target',
    ])
    expect(wrapper.get('.gantt-properties-body input').element).toHaveProperty('value', '当前业务名称')
    expect(wrapper.text()).toContain('交付阶段')
    expect(wrapper.get('.gantt-source-link').attributes('href')).toBe('/tasks/work')
    const link = wrapper
      .findAllComponents(RouterLink)
      .find((node) => node.classes().includes('gantt-source-link'))!
    expect(link.props('to')).toMatchObject({
      state: { workReturn: '/projects/p/plan/timeline?taskId=target&subsystemId=s&planId=plan-a' },
    })
    expect(saveProjectGantt).not.toHaveBeenCalled()
  })
  it('同项目切换任务定位参数也会切换选中行和属性', async () => {
    const { wrapper, router } = await render('?taskId=target&subsystemId=s')
    await router.push('/projects/p/plan/timeline?taskId=other&subsystemId=s')
    await flushPromises()
    expect(
      wrapper.findAll('.gantt-grid-row.selected').every((row) => row.attributes('data-task-id') === 'other'),
    ).toBe(true)
    expect(wrapper.get('.gantt-properties-body input').element).toHaveProperty('value', '其他任务')
    expect(saveProjectGantt).not.toHaveBeenCalled()
  })
  it('已删除或不属于当前范围的定位任务显示提示', async () => {
    const { wrapper } = await render('?taskId=target&subsystemId=PUBLIC')
    expect(wrapper.text()).toContain('关联计划任务已移除或当前不可访问')
    expect(wrapper.find('.gantt-properties').exists()).toBe(false)
  })
})
