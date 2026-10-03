import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import WorkItemsPage from './WorkItemsPage.vue'
import { getWork, listWork } from './api'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../auth/store', () => ({ useAuthStore: () => ({ user: { id: 'user' } }) }))
vi.mock('../projects/api', async () => ({
  ...(await vi.importActual('../projects/api')),
  getProject: vi.fn().mockResolvedValue({ project: { id: 'project', status: 'ACTIVE' }, roles: ['PRODUCT'] }),
  listMembers: vi.fn().mockResolvedValue([]),
  listSubsystems: vi.fn().mockResolvedValue([]),
  getSubsystem: vi.fn(),
}))
vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  listWork: vi.fn(),
  listAllWork: vi.fn().mockResolvedValue([]),
  eligibleWorkMembers: vi.fn().mockResolvedValue([]),
  getWork: vi.fn(),
}))
vi.mock('./WorkEditor.vue', () => ({
  __esModule: true,
  default: {
    props: ['initial'],
    template:
      '<p class="creation-form">{{ initial.parentId }} {{ initial.subsystemId }} {{ initial.targetVersion }}</p>',
  },
}))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => wrappers.splice(0).forEach((w) => w.unmount()))
const parent = {
  id: 'requirement',
  projectId: 'project',
  type: 'REQUIREMENT',
  subsystemId: 'scope',
  priority: 1,
  targetDate: '2026-10-20',
  targetVersion: 'v2',
}
async function render(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:id/work-items', component: WorkItemsPage },
      { path: '/projects/:id', component: { template: '<p>项目</p>' } },
      { path: '/elsewhere', component: { template: '<p>另一页</p>' } },
    ],
  })
  await router.push(path)
  const wrapper = mount(
    { template: '<RouterView />' },
    {
      global: {
        plugins: [router],
        stubs: {
          ElDialog: {
            props: ['modelValue'],
            template: '<div v-if="modelValue" class="creation-dialog"><slot /></div>',
          },
          ProjectNavigation: true,
          ActionMenu: true,
          EntityDeleteButton: true,
        },
      },
    },
  )
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}
beforeEach(() => {
  vi.mocked(getWork).mockResolvedValue({ item: parent } as never)
})
describe('从需求拆分任务的页面入口', () => {
  it('慢列表响应之后仍打开表单，并继承真实父需求与范围', async () => {
    let resolve!: (value: never) => void
    vi.mocked(listWork).mockImplementation(
      () =>
        new Promise((r) => {
          resolve = r
        }),
    )
    const { wrapper, router } = await render('/projects/project/work-items?create=TASK&parentId=requirement')
    expect(wrapper.find('.creation-dialog').exists()).toBe(false)
    resolve({ items: [], total: 0 } as never)
    await flushPromises()
    expect(wrapper.get('.creation-form').text()).toBe('requirement scope v2')
    expect(router.currentRoute.value.query.create).toBeUndefined()
    expect(listWork).toHaveBeenCalledTimes(1)
  })
  it('父需求迟到的响应不会在另一页面打开创建表单', async () => {
    vi.mocked(listWork).mockResolvedValue({ items: [], total: 0 } as never)
    let resolve!: (value: never) => void
    vi.mocked(getWork).mockImplementation(
      () =>
        new Promise((r) => {
          resolve = r
        }),
    )
    const { wrapper, router } = await render('/projects/project/work-items?create=TASK&parentId=requirement')
    await router.push('/elsewhere')
    resolve({ item: parent } as never)
    await flushPromises()
    expect(wrapper.text()).toContain('另一页')
    expect(wrapper.find('.creation-dialog').exists()).toBe(false)
  })
})
