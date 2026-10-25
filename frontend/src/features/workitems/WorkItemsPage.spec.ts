import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import WorkItemsPage from './WorkItemsPage.vue'
import { createWorkWithAttachments, getWork, listWork, listWorkTree } from './api'
import type { WorkTreeNode } from './api'
import WorkItemTree from './WorkItemTree.vue'
import { getProject } from '../projects/api'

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
  listWorkTree: vi.fn(),
  listAllWork: vi.fn().mockResolvedValue([]),
  eligibleWorkMembers: vi.fn().mockResolvedValue([]),
  getWork: vi.fn(),
  createWorkWithAttachments: vi.fn(),
}))
vi.mock('./WorkEditor.vue', () => ({
  __esModule: true,
  default: {
    props: ['initial'],
    emits: ['submit'],
    methods: { markSaved: vi.fn(), confirmDiscard: () => Promise.resolve(true) },
    template:
      '<div><p class="creation-form">{{ initial.parentId }} {{ initial.subsystemId }} {{ initial.targetVersion }}</p><p class="creation-type">{{ initial.type }} {{ initial.status }}</p><button class="submit-creation" @click="$emit(\'submit\', initial, [])">创建</button></div>',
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
      { path: '/projects/:id/work-items/:itemId', component: { template: '<p>详情</p>' } },
      { path: '/tasks/:reference', component: { template: '<p>详情</p>' } },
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
  vi.mocked(getProject).mockResolvedValue({
    project: { id: 'project', status: 'ACTIVE' },
    roles: ['PRODUCT'],
  } as never)
  vi.mocked(getWork).mockResolvedValue({ item: parent } as never)
  vi.mocked(listWork).mockResolvedValue({ items: [], total: 0 } as never)
  vi.mocked(listWorkTree).mockResolvedValue({ items: [], total: 0, matchedTotal: 0 } as never)
})

describe('树形视图入口', () => {
  it.each([
    ['PRODUCT', '新建需求', 'REQUIREMENT'],
    ['TEST', '提交 BUG', 'BUG'],
  ])('为 %s 提供直接创建入口', async (role, label, type) => {
    vi.mocked(getProject).mockResolvedValue({
      project: { id: 'project', status: 'ACTIVE' },
      roles: [role],
    } as never)
    const { wrapper } = await render('/projects/project/work-items')
    const emptyAction = wrapper.get('.empty-card button')
    expect(emptyAction.text()).toBe(label)
    await emptyAction.trigger('click')
    await flushPromises()
    expect(wrapper.get('.creation-type').text()).toContain(type)
    const action = wrapper.findAll('button').find((button) => button.text() === label)!
    await action.trigger('click')
    await flushPromises()
    expect(wrapper.get('.creation-type').text()).toContain(type)
  })
  const defaults = {
    projectId: 'project',
    subsystemId: null,
    severity: null,
    ownerId: null,
    reviewerId: null,
    parentId: null,
    blocked: false,
    targetDate: null,
    targetVersion: null,
    revision: 0,
    updatedAt: '',
  }
  const tree: WorkTreeNode = {
    ...defaults,
    ...parent,
    type: 'REQUIREMENT',
    itemKey: 'P-1',
    title: '父需求',
    status: 'CONFIRMED',
    matchesFilter: false,
    canEdit: true,
    children: [
      {
        ...defaults,
        id: 'bug',
        itemKey: 'P-2',
        title: '匹配 BUG',
        type: 'BUG',
        status: 'NEW',
        priority: 2,
        matchesFilter: true,
        canEdit: true,
        children: [],
      },
    ],
  }
  it('切换视图保留筛选并重置分页，读取树形接口', async () => {
    vi.mocked(listWork).mockResolvedValue({ items: [], total: 40 } as never)
    const { wrapper, router } = await render('/projects/project/work-items?type=BUG&q=登录&page=2')
    await wrapper.findAll('.segmented-control button')[1]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query).toMatchObject({ view: 'tree', type: 'BUG', q: '登录' })
    expect(router.currentRoute.value.query.page).toBeUndefined()
    expect(listWorkTree).toHaveBeenLastCalledWith(
      'project',
      expect.objectContaining({ type: 'BUG', q: '登录' }),
      1,
    )
  })
  it('关联 BUG 打开 BUG 表单并继承真实父级，上下文不参加批量', async () => {
    vi.mocked(listWorkTree).mockResolvedValue({ items: [tree], total: 1, matchedTotal: 1 } as never)
    const { wrapper } = await render('/projects/project/work-items?view=tree&type=BUG')
    const component = wrapper.findComponent(WorkItemTree)
    expect(component.exists()).toBe(true)
    expect(wrapper.text()).toContain('匹配 1 项')
    await wrapper
      .findAll('button')
      .find((button) => button.text() === '批量处理')!
      .trigger('click')
    expect(wrapper.get('[aria-label="选择 P-1"]').attributes('disabled')).toBeDefined()
    component.vm.$emit('create', 'BUG', 'requirement')
    await flushPromises()
    expect(wrapper.get('.creation-type').text()).toBe('BUG NEW')
    expect(wrapper.get('.creation-form').text()).toBe('requirement scope v2')
  })
  it('保存中阻止离开，成功后进入新 BUG 详情并保留树形返回地址', async () => {
    let resolve!: (value: never) => void
    vi.mocked(createWorkWithAttachments).mockImplementation(
      () =>
        new Promise((done) => {
          resolve = done
        }),
    )
    const { wrapper, router } = await render(
      '/projects/project/work-items?view=tree&type=BUG&create=BUG&parentId=requirement',
    )
    await wrapper.get('.submit-creation').trigger('click')
    await router.push('/elsewhere')
    expect(router.currentRoute.value.path).toBe('/projects/project/work-items')
    resolve({ item: { id: 'created-bug', workNumber: 2977 } } as never)
    await flushPromises()
    expect(createWorkWithAttachments).toHaveBeenCalledWith(
      'project',
      expect.objectContaining({ type: 'BUG', parentId: 'requirement' }),
      [],
    )
    expect(router.currentRoute.value.path).toBe('/tasks/2977')
    expect(router.currentRoute.value.query).toEqual({})
    expect(router.options.history.state.workReturn).toBe('/projects/project/work-items?view=tree&type=BUG')
  })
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
