import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView, RouterLink } from 'vue-router'
import ProjectGanttPage from './ProjectGanttPage.vue'
import { getProjectGantt, saveProjectGantt } from './project-gantt-api'
import { newPlanTask } from './project-gantt'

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
  vi.mocked(getProjectGantt).mockResolvedValue({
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
  vi.mocked(saveProjectGantt).mockClear()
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
      state: { workReturn: '/projects/p/plan/timeline?taskId=target&subsystemId=s' },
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
