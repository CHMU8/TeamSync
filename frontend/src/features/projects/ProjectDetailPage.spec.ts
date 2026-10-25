import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElMessageBox } from 'element-plus'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProjectDetailPage from './ProjectDetailPage.vue'
import { getProject, updateProject } from './api'
import { confirmContextLeave } from '../../shared/navigation-guards'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../auth/store', () => ({ useAuthStore: () => ({ user: { id: 'admin' } }) }))
vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  getProject: vi.fn(),
  updateProject: vi.fn().mockResolvedValue({}),
  listMembers: vi.fn().mockResolvedValue([]),
  listSubsystems: vi.fn().mockResolvedValue([]),
  listManagedSubsystems: vi.fn().mockResolvedValue([]),
  listProjectTree: vi.fn().mockResolvedValue([]),
}))
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(getProject).mockImplementation(async (id) => ({
    project: {
      id,
      name: `项目 ${id}`,
      description: '',
      priority: 2,
      status: 'ACTIVE',
      ownerId: 'admin',
      revision: 3,
      targetDate: null,
      parentId: null,
      projectKey: id,
      createdAt: '2026-10-01T00:00:00Z',
    },
    roles: ['MANAGER'],
  }))
})
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.restoreAllMocks()
})
async function render() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:id', component: ProjectDetailPage }],
  })
  await router.push('/projects/a')
  const wrapper = mount(
    { template: '<RouterView />' },
    {
      global: {
        plugins: [router],
        stubs: {
          ProjectNavigation: true,
          ProjectJoinPanel: true,
          ProjectSummaryPanel: true,
          ProjectLifecycle: true,
          RichTextEditor: true,
          ActionMenu: {
            props: ['label'],
            emits: ['select'],
            template:
              '<button v-if="label === \'项目设置\'" class="edit-project" @click="$emit(\'select\', \'edit\')">编辑项目</button>',
          },
          ElDialog: {
            props: ['modelValue', 'title'],
            template:
              '<div v-if="modelValue" class="dialog"><h2>{{ title }}</h2><slot/><slot name="footer"/></div>',
          },
        },
      },
    },
  )
  wrappers.push(wrapper)
  await flushPromises()
  await wrapper.get('.edit-project').trigger('click')
  await flushPromises()
  return { wrapper, router }
}
describe('项目编辑上下文', () => {
  it('取消离开时保留原项目与输入，保存仍写入原项目', async () => {
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    const { wrapper, router } = await render()
    await wrapper.get('.dialog input').setValue('项目 a 的修改')
    await router.push('/projects/b')
    expect(router.currentRoute.value.params.id).toBe('a')
    expect(await confirmContextLeave()).toBe(false)
    await wrapper
      .findAll('.dialog button')
      .find((b) => b.text() === '保存')!
      .trigger('click')
    await flushPromises()
    expect(updateProject).toHaveBeenCalledWith(
      'a',
      expect.objectContaining({ name: '项目 a 的修改', revision: 3 }),
    )
  })
  it('明确放弃后关闭旧表单，新项目重新打开自己的数据', async () => {
    vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as never)
    const { wrapper, router } = await render()
    await wrapper.get('.dialog input').setValue('项目 a 的修改')
    await router.push('/projects/b')
    await flushPromises()
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect(updateProject).not.toHaveBeenCalled()
    await wrapper.get('.edit-project').trigger('click')
    await flushPromises()
    expect((wrapper.get('.dialog input').element as HTMLInputElement).value).toBe('项目 b')
  })
})
