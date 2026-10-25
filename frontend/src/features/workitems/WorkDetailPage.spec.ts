import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElMessageBox } from 'element-plus'
import { createMemoryHistory, createRouter } from 'vue-router'
import WorkDetailPage from './WorkDetailPage.vue'
import { createWorkComment, getWork, getAcceptancePreview, listWorkComments, transitionWork } from './api'
import CodeReferenceInput from '../code/CodeReferenceInput.vue'
import { linkWorkCode } from '../code/api'
import type { CodeScope } from '../code/api'
import { confirmContextLeave } from '../../shared/navigation-guards'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../code/api', async () => ({
  ...(await vi.importActual('../code/api')),
  getWorkCode: vi.fn().mockResolvedValue({ codeReferences: [] }),
  linkWorkCode: vi.fn().mockResolvedValue({ codeReferences: [] }),
}))
vi.mock('../auth/store', () => ({ useAuthStore: () => ({ user: { id: 'owner' } }) }))
vi.mock('../projects/api', async () => ({
  ...(await vi.importActual('../projects/api')),
  getProject: vi
    .fn()
    .mockResolvedValue({ project: { id: 'p', name: '项目', status: 'ACTIVE' }, roles: ['MANAGER'] }),
  listMembers: vi.fn().mockResolvedValue([]),
  listSubsystems: vi.fn().mockResolvedValue([]),
}))
vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  getWork: vi.fn(),
  getAcceptancePreview: vi.fn(),
  eligibleWorkMembers: vi.fn().mockResolvedValue([]),
  listWorkComments: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, size: 50 }),
  createWorkComment: vi.fn().mockResolvedValue({}),
  transitionWork: vi.fn().mockResolvedValue({}),
}))
vi.mock('../documents/api', async () => ({
  ...(await vi.importActual('../documents/api')),
  listAllDocuments: vi.fn().mockResolvedValue([]),
}))
vi.mock('../../shared/RichTextEditor.vue', () => ({
  __esModule: true,
  default: {
    props: ['modelValue', 'label'],
    emits: ['update:modelValue'],
    template:
      '<textarea :aria-label="label" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"/>',
  },
}))
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(listWorkComments).mockResolvedValue({ items: [], total: 0, page: 1, size: 50 })
  vi.mocked(getWork).mockImplementation(
    async (projectId, id) =>
      ({
        item: {
          id,
          projectId,
          title: `任务 ${id}`,
          itemKey: id,
          type: 'TASK',
          status: 'IN_PROGRESS',
          priority: 2,
          ownerId: 'owner',
          subsystemId: null,
          revision: 3,
          description: '',
          acceptanceCriteria: '',
          targetVersion: null,
        },
        parent: null,
        children: [],
        collaboratorIds: [],
        history: [],
        documents: [],
        attachments: [],
        predecessorIds: [],
        dependentIds: [],
        allowedTransitions: ['IN_ACCEPTANCE'],
        canEdit: true,
        canCoordinate: true,
      }) as never,
  )
})
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})
async function render() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:id/work-items/:itemId', component: WorkDetailPage }],
  })
  await router.push('/projects/p/work-items/a')
  const wrapper = mount(
    { template: '<RouterView />' },
    {
      global: {
        plugins: [router],
        stubs: {
          ActionMenu: true,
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
  return { wrapper, router }
}
const click = async (wrapper: ReturnType<typeof mount>, text: string) => {
  await wrapper
    .findAll('button')
    .find((b) => b.text() === text)!
    .trigger('click')
  await flushPromises()
}
describe('工作项反馈与流转上下文', () => {
  it('需求验收必须加载子项并填写例外原因，提交包含本次预览令牌', async () => {
    const normal = await getWork('p', 'a')
    vi.mocked(getWork).mockResolvedValue({
      ...normal,
      item: { ...normal.item, type: 'REQUIREMENT', status: 'IN_ACCEPTANCE' },
      allowedTransitions: ['DONE'],
    })
    vi.mocked(getAcceptancePreview).mockResolvedValue({
      unfinishedItems: 1,
      openBugs: 0,
      blockedItems: 0,
      items: [],
      partialAccess: false,
      requiresException: true,
      previewToken: 'review-token',
    })
    const { wrapper } = await render()
    await click(wrapper, '验收通过')
    expect(getAcceptancePreview).toHaveBeenCalledWith('p', 'a')
    await click(wrapper, '确认流转')
    expect(transitionWork).not.toHaveBeenCalled()
    await wrapper.get('textarea[aria-label="例外验收原因"]').setValue('子任务下阶段交付')
    await click(wrapper, '确认流转')
    expect(transitionWork).toHaveBeenCalledWith(
      'p',
      'a',
      expect.objectContaining({
        acceptanceToken: 'review-token',
        acceptanceExceptionReason: '子任务下阶段交付',
      }),
    )
  })

  it('已结束但仍阻塞的任务可按服务端授权解除，不能重新编辑内容', async () => {
    const normal = await getWork('p', 'a')
    vi.mocked(getWork).mockResolvedValue({
      ...normal,
      item: { ...normal.item, status: 'DONE', blocked: true, blockReason: '等待联调' },
      canEdit: false,
      canCoordinate: false,
      canManageBlock: true,
      allowedTransitions: [],
    })
    const { wrapper } = await render()
    expect(wrapper.text()).toContain('当前工作项已结束，但仍有阻塞标记')
    expect(wrapper.findAll('button').some((button) => button.text() === '编辑')).toBe(false)
    await click(wrapper, '解除阻塞')
    expect(wrapper.get('.dialog h2').text()).toBe('解除阻塞')
  })
  it('有需求协调权限但无阻塞权限时不显示解除入口', async () => {
    const normal = await getWork('p', 'a')
    vi.mocked(getWork).mockResolvedValue({
      ...normal,
      item: { ...normal.item, type: 'REQUIREMENT', blocked: true, blockReason: '等待协调' },
      canCoordinate: true,
      canManageBlock: false,
    })
    const { wrapper } = await render()
    expect(wrapper.findAll('button').some((button) => button.text() === '解除阻塞')).toBe(false)
  })
  it('新评论可以直接附带手动引用，保存失败时保留输入且离开会确认', async () => {
    const { wrapper, router } = await render()
    await click(wrapper, '关联代码（可选）')
    await wrapper.get('textarea[aria-label="手动代码引用"]').setValue('abcdef7')
    await flushPromises()
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    await router.push('/projects/p/work-items/b')
    expect(router.currentRoute.value.params.itemId).toBe('a')
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('人工记录代码修改')
    vi.mocked(createWorkComment).mockRejectedValueOnce(new Error('临时保存失败'))
    await click(wrapper, '发表反馈')
    expect(createWorkComment).toHaveBeenLastCalledWith(
      'p',
      'a',
      expect.objectContaining({ body: '人工记录代码修改', manualCodeReferences: ['abcdef7'] }),
    )
    expect((wrapper.get('textarea[aria-label="手动代码引用"]').element as HTMLTextAreaElement).value).toBe(
      'abcdef7',
    )
  })
  it('为已有评论输入引用即可保存，不需要选择任何仓库记录', async () => {
    vi.mocked(listWorkComments).mockResolvedValue({
      items: [
        {
          id: 'comment-a',
          itemId: 'a',
          parentId: null,
          authorId: 'member',
          authorName: 'ben',
          body: '原评论保持不变',
          createdAt: '2026-10-14T05:00:00Z',
        },
      ],
      total: 1,
      page: 1,
      size: 50,
    })
    const { wrapper } = await render()
    await click(wrapper, '关联代码')
    await wrapper
      .get('.dialog textarea[aria-label="手动代码引用"]')
      .setValue('https://git.example.com/repo/commit/abcdef7')
    await click(wrapper, '保存关联')
    expect(linkWorkCode).toHaveBeenCalledWith(
      'p',
      'a',
      expect.objectContaining({
        commentId: 'comment-a',
        codeReferences: [],
        manualCodeReferences: ['https://git.example.com/repo/commit/abcdef7'],
      }),
    )
    expect(wrapper.text()).toContain('原评论保持不变')
  })

  it('普通反馈不依赖代码引用；显式选择时附带真实 ID，失败保留正文和引用', async () => {
    const { wrapper } = await render()
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('讨论验收步骤')
    await click(wrapper, '发表反馈')
    expect(vi.mocked(createWorkComment).mock.calls[0]![2]).not.toHaveProperty('codeReferences')
    const reference = { id: 'scope-a', sha: 'a'.repeat(40), kind: 'COMMIT' } as CodeScope
    await wrapper.findComponent(CodeReferenceInput).vm.$emit('update:modelValue', [reference])
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('实际代码处理结果')
    vi.mocked(createWorkComment).mockRejectedValueOnce(new Error('关联范围已变化'))
    await click(wrapper, '发表反馈')
    expect(createWorkComment).toHaveBeenLastCalledWith(
      'p',
      'a',
      expect.objectContaining({ codeReferences: ['scope-a'], body: '实际代码处理结果' }),
    )
    expect(wrapper.get('textarea[aria-label="添加反馈"]').element).toHaveProperty('value', '实际代码处理结果')
    expect(wrapper.findComponent(CodeReferenceInput).props('modelValue')).toEqual([reference])
    expect(wrapper.text()).toContain('关联范围已变化')
  })
  it('HTTP 环境缺少 randomUUID 时仍可打开详情、切换任务并提交反馈', async () => {
    const getRandomValues = globalThis.crypto.getRandomValues.bind(globalThis.crypto)
    vi.stubGlobal('crypto', { getRandomValues })
    const { wrapper, router } = await render()
    expect(wrapper.text()).toContain('任务 a')
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('任务 a 的反馈')
    await click(wrapper, '发表反馈')
    const first = vi.mocked(createWorkComment).mock.calls[0]![2].requestKey
    expect(first).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
    await router.push('/projects/p/work-items/b')
    await flushPromises()
    expect(wrapper.text()).toContain('任务 b')
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('任务 b 的反馈')
    await click(wrapper, '发表反馈')
    expect(createWorkComment).toHaveBeenLastCalledWith(
      'p',
      'b',
      expect.objectContaining({ body: '任务 b 的反馈', requestKey: expect.not.stringMatching(`^${first}$`) }),
    )
  })
  it('继续填写时阻止路由和角色切换，原反馈只提交到原工作项', async () => {
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    const { wrapper, router } = await render()
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('任务 a 的反馈')
    await router.push('/projects/p/work-items/b')
    expect(router.currentRoute.value.params.itemId).toBe('a')
    expect(await confirmContextLeave()).toBe(false)
    await click(wrapper, '发表反馈')
    expect(createWorkComment).toHaveBeenCalledWith(
      'p',
      'a',
      expect.objectContaining({ body: '任务 a 的反馈' }),
    )
  })
  it('放弃切换后清空反馈和旧流转弹窗，之后的流转只写入新工作项', async () => {
    vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm' as never)
    const { wrapper, router } = await render()
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('任务 a 的反馈')
    await click(wrapper, '提交验收')
    await wrapper.get('textarea[aria-label="流转说明"]').setValue('任务 a 的交付结果')
    await router.push('/projects/p/work-items/b')
    await flushPromises()
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect((wrapper.get('textarea[aria-label="添加反馈"]').element as HTMLTextAreaElement).value).toBe('')
    expect(createWorkComment).not.toHaveBeenCalled()
    expect(transitionWork).not.toHaveBeenCalled()
    await click(wrapper, '提交验收')
    expect((wrapper.get('textarea[aria-label="流转说明"]').element as HTMLTextAreaElement).value).toBe('')
    await wrapper.get('textarea[aria-label="流转说明"]').setValue('任务 b 的结果')
    await click(wrapper, '确认流转')
    expect(transitionWork).toHaveBeenCalledWith(
      'p',
      'b',
      expect.objectContaining({ note: '任务 b 的结果', revision: 3 }),
    )
  })
})
