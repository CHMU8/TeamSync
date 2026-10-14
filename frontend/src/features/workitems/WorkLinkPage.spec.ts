import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter, RouterView } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import WorkLinkPage from './WorkLinkPage.vue'
import { createWorkComment, getWork, getWorkByReference, listWorkComments, workLocation } from './api'
import type { WorkDetail } from './api'
import { ApiError } from '../../shared/http'
import { copyText } from '../../shared/clipboard'
import { confirmContextLeave } from '../../shared/navigation-guards'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../code/api', async () => ({
  ...(await vi.importActual('../code/api')),
  getWorkCode: vi.fn().mockResolvedValue({ codeReferences: [] }),
}))
vi.mock('../../shared/clipboard', () => ({ copyText: vi.fn().mockResolvedValue(undefined) }))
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
  getWorkByReference: vi.fn(),
  eligibleWorkMembers: vi.fn().mockResolvedValue([]),
  listWorkComments: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, size: 50 }),
  createWorkComment: vi.fn().mockResolvedValue({}),
}))
vi.mock('./WorkPlanPanel.vue', () => ({ __esModule: true, default: { template: '<p>关联计划</p>' } }))
vi.mock('../../shared/RichTextEditor.vue', () => ({
  __esModule: true,
  default: {
    props: ['modelValue', 'label'],
    emits: ['update:modelValue'],
    template:
      '<textarea :aria-label="label" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)"/>',
  },
}))
const data = (number = 2977): WorkDetail =>
  ({
    item: {
      id: `work-${number}`,
      projectId: 'p',
      workNumber: number,
      itemKey: `P-${number - 2976}`,
      title: `工单 ${number}`,
      type: 'TASK',
      status: 'IN_PROGRESS',
      priority: 2,
      ownerId: 'owner',
      subsystemId: null,
      revision: 3,
      description: '真实任务说明',
      acceptanceCriteria: '',
      targetVersion: null,
      severity: null,
      reviewerId: null,
      parentId: null,
      blocked: false,
      targetDate: null,
      updatedAt: '',
      reporterId: 'owner',
      duplicateOf: null,
      estimatedHours: null,
      blockReason: '',
      detectedVersion: null,
      environment: null,
      stepsToReproduce: null,
      expectedResult: null,
      actualResult: null,
      frequency: null,
      fixSummary: null,
      fixVersion: null,
      verificationNote: null,
      dispositionType: null,
      dispositionReason: null,
      createdAt: '',
      statusChangedAt: '',
    },
    parent: null,
    children: [],
    collaboratorIds: [],
    history: [],
    documents: [],
    attachments: [],
    predecessorIds: [],
    dependentIds: [],
    allowedTransitions: [],
    canEdit: true,
    canCoordinate: true,
  }) as WorkDetail
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.clearAllMocks()
  vi.mocked(getWorkByReference).mockImplementation(async (reference) => data(Number(reference)))
  vi.mocked(getWork).mockResolvedValue(data())
})
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.restoreAllMocks()
})
async function render(path = '/tasks/2977', returnTo?: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/tasks/:reference', component: WorkLinkPage },
      { path: '/projects/:id/work-items/:itemId', component: WorkLinkPage },
      { path: '/projects/:id/board', component: { template: '<p>任务看板</p>' } },
    ],
  })
  await router.push(returnTo ? { path, state: { workReturn: returnTo } } : path)
  await router.isReady()
  const wrapper = mount(RouterView, {
    global: {
      plugins: [router],
      stubs: { teleport: true, ActionMenu: true, ElSelect: true, ElOption: true },
    },
  })
  wrappers.push(wrapper)
  await flushPromises()
  await flushPromises()
  return { wrapper, router }
}
async function click(wrapper: ReturnType<typeof mount>, text: string) {
  const button = wrapper.findAll('button').find((node) => node.text() === text)!
  await button.trigger('click')
  await flushPromises()
}
describe('数字工单短链接', () => {
  it('短链接和旧链接保留评论 ID，加载对应分页并标出评论', async () => {
    const cid = '7ed30000-0000-4000-8000-000000000021'
    vi.mocked(listWorkComments).mockResolvedValueOnce({
      items: [
        {
          id: cid,
          itemId: 'work-2977',
          parentId: null,
          authorId: 'owner',
          authorName: '作者',
          body: '需要定位的评论',
          createdAt: '2026-10-14T01:00:00Z',
        },
      ],
      total: 65,
      page: 2,
      size: 50,
    })
    const { wrapper, router } = await render(
      `/projects/p/work-items/work-2977?commentId=${cid}&from=/projects/p/board`,
    )
    expect(router.currentRoute.value.fullPath).toBe(`/tasks/2977?commentId=${cid}`)
    expect(listWorkComments).toHaveBeenCalledWith('p', 'work-2977', 1, cid)
    expect(wrapper.find(`#comment-${cid}`).classes()).toContain('comment-focused')
    await click(wrapper, '复制评论链接')
    expect(copyText).toHaveBeenLastCalledWith(`${location.origin}/tasks/2977?commentId=${cid}`)
  })
  it('通过数字打开真实详情，复制编号和链接不携带来源或范围参数', async () => {
    const { wrapper, router } = await render('/tasks/2977', '/projects/p/board?subsystemId=PUBLIC')
    expect(wrapper.get('h1').text()).toBe('工单 2977')
    expect(wrapper.text()).toContain('#2977 · P-1')
    expect(router.currentRoute.value.fullPath).toBe('/tasks/2977')
    expect(wrapper.get('.back-link').attributes('href')).toBe('/projects/p/board?subsystemId=PUBLIC')
    expect(getWorkByReference).toHaveBeenCalledWith('2977')
    expect(getWork).not.toHaveBeenCalled()
    await click(wrapper, '复制编号')
    expect(copyText).toHaveBeenLastCalledWith('2977')
    await click(wrapper, '复制短链接')
    expect(copyText).toHaveBeenLastCalledWith(`${location.origin}/tasks/2977`)
  })
  it('旧 UUID 长链接及重复范围参数自动归一，保留正确的看板返回入口', async () => {
    const { wrapper, router } = await render(
      '/projects/p/work-items/work-2977?from=/projects/p/board?subsystemId=PUBLIC&subsystemId=PUBLIC',
    )
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/tasks/2977')
    expect(router.options.history.state.workReturn).toBe('/projects/p/board?subsystemId=PUBLIC')
    expect(wrapper.get('.back-link').attributes('href')).toBe('/projects/p/board?subsystemId=PUBLIC')
  })
  it('历史来源不进入可分享地址，直接打开时可返回所属项目工作列表', async () => {
    const { wrapper, router } = await render()
    expect(router.currentRoute.value.query).toEqual({})
    expect(wrapper.get('.back-link').attributes('href')).toBe('/projects/p/work-items')
    expect(workLocation('p', 'uuid', 2977, '/projects/p/board')).toEqual({
      path: '/tasks/2977',
      state: { workReturn: '/projects/p/board' },
    })
  })
  it('已有数字链接中的来源参数也会清除，正文锚点跳转不会重载或丢弃反馈', async () => {
    const { wrapper, router } = await render('/tasks/2977?from=/projects/p/board?subsystemId=PUBLIC')
    expect(router.currentRoute.value.fullPath).toBe('/tasks/2977')
    expect(wrapper.get('h1').text()).toBe('工单 2977')
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('锚点跳转后保留')
    await router.push('/tasks/2977#work-discussion')
    await flushPromises()
    expect(getWorkByReference).toHaveBeenCalledTimes(1)
    expect(wrapper.get('textarea[aria-label="添加反馈"]').element).toHaveProperty('value', '锚点跳转后保留')
    await click(wrapper, '复制短链接')
    expect(copyText).toHaveBeenLastCalledWith(`${location.origin}/tasks/2977`)
  })
  it('短链接切换工单仍保护未提交反馈，反馈始终提交到原 UUID', async () => {
    vi.spyOn(ElMessageBox, 'confirm').mockRejectedValue('cancel')
    const { wrapper, router } = await render()
    await wrapper.get('textarea[aria-label="添加反馈"]').setValue('只属于 2977 的反馈')
    expect(await confirmContextLeave()).toBe(false)
    await router.push('/tasks/2978')
    expect(router.currentRoute.value.fullPath).toBe('/tasks/2977')
    await click(wrapper, '发表反馈')
    expect(createWorkComment).toHaveBeenCalledWith(
      'p',
      'work-2977',
      expect.objectContaining({ body: '只属于 2977 的反馈' }),
    )
    await router.push('/tasks/2978')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('工单 2978')
  })
  it('旧查找响应到达时不会把后来打开的工单替换掉', async () => {
    let resolve!: (value: WorkDetail) => void
    vi.mocked(getWorkByReference).mockImplementation(async (reference) =>
      reference === '2977'
        ? new Promise((done) => {
            resolve = done
          })
        : data(2978),
    )
    const { wrapper, router } = await render()
    await router.push('/tasks/2978')
    await flushPromises()
    resolve(data(2977))
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/tasks/2978')
    expect(wrapper.get('h1').text()).toBe('工单 2978')
  })
  it('不可访问的编号显示统一错误，不展示任务内容', async () => {
    vi.mocked(getWorkByReference).mockRejectedValue(
      new ApiError(404, 'RESOURCE_NOT_FOUND', '资源不存在或无权访问'),
    )
    const { wrapper } = await render()
    expect(wrapper.text()).toContain('资源不存在或无权访问')
    expect(wrapper.text()).not.toContain('真实任务说明')
    expect(wrapper.find('.heading-actions').exists()).toBe(false)
  })
})
