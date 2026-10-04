import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProjectSidebarTree from './ProjectSidebarTree.vue'
import { listProjectTreeSnapshot } from './api'
import type { Project } from './api'
vi.mock('../auth/store', () => ({
  useAuthStore: () => ({ user: { platformAdmin: false, activeRole: 'DEVELOPMENT' } }),
}))
vi.mock('./api', async (original) => ({
  ...(await original<typeof import('./api')>()),
  listProjectTreeSnapshot: vi.fn(),
}))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.clearAllMocks()
})
const project = (id: string, parentId: string | null): Project => ({
  id,
  parentId,
  name: id,
  projectKey: id,
  description: '',
  status: 'ACTIVE',
  priority: 2,
  ownerId: 'owner',
  targetDate: null,
  createdAt: '',
  revision: 0,
})
async function render() {
  vi.mocked(listProjectTreeSnapshot).mockResolvedValue({
    legacy: false,
    entries: [project('父项目', null), project('子项目', '父项目'), project('孙项目', '子项目')].map(
      (project) => ({ project, canCreateChild: false }),
    ),
  })
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:id', component: { template: '<div />' } },
      { path: '/projects/:id/board', component: { template: '<div />' } },
    ],
  })
  await router.push('/projects/孙项目/board')
  const wrapper = mount(ProjectSidebarTree, { global: { plugins: [router] } })
  wrappers.push(wrapper)
  await flushPromises()
  return { wrapper, router }
}
describe('项目目录只选中当前项目', () => {
  it('进入三级项目的看板时不高亮祖先', async () => {
    const { wrapper } = await render()
    expect(wrapper.findAll('.sidebar-tree-row.is-current')).toHaveLength(1)
    expect(wrapper.find('.sidebar-tree-row.is-current').text()).toContain('孙项目')
    expect(wrapper.findAll('.is-active-path')).toHaveLength(0)
    expect(wrapper.findAll('a[aria-current="page"]')).toHaveLength(1)
  })
  it('切换父项目后原孙项目取消选中', async () => {
    const { wrapper, router } = await render()
    await router.push('/projects/父项目')
    await flushPromises()
    expect(wrapper.findAll('.sidebar-tree-row.is-current')).toHaveLength(1)
    expect(wrapper.find('.sidebar-tree-row.is-current').text()).toContain('父项目')
    expect(
      wrapper
        .findAll('.sidebar-tree-row')
        .filter((row) => row.text().includes('孙项目'))[0]
        ?.classes(),
    ).not.toContain('is-current')
  })
})
