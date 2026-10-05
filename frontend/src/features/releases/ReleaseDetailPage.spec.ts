import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import { ElSelect } from 'element-plus'
import ReleaseDetailPage from './ReleaseDetailPage.vue'
import { getRelease, linkReleaseWorkBatch } from './api'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../projects/api', () => ({
  getProject: vi.fn().mockResolvedValue({ project: { id: 'p1', projectKey: 'P1' }, roles: ['DEVELOPMENT'] }),
  listMembers: vi.fn().mockResolvedValue([]),
}))
vi.mock('./api', async (original) => ({
  ...(await original<object>()),
  getRelease: vi.fn(),
  linkReleaseWorkBatch: vi.fn(),
}))
vi.mock('../workitems/api', async (original) => ({
  ...(await original<object>()),
  listAllWork: vi.fn().mockResolvedValue([
    { id: 'a', itemKey: 'P-1', title: '任务一', status: 'TODO', targetVersion: null, revision: 2 },
    { id: 'b', itemKey: 'P-2', title: '任务二', status: 'DONE', targetVersion: 'older', revision: 4 },
  ]),
}))
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))
const detail = () => ({
  release: {
    id: 'r1',
    projectId: 'p1',
    versionLabel: 'v1.0',
    title: '已交付版本',
    ownerName: '原交付负责人',
    targetDate: null,
    status: 'RELEASED',
    releaseNotes: '固定说明',
    description: '',
    revision: 1,
  },
  workItems: [
    {
      id: 'bug1',
      projectId: 'p1',
      subsystemId: null,
      itemKey: 'P1-1',
      type: 'BUG',
      title: '发布时的缺陷',
      status: 'READY_TO_DEPLOY',
      fixVersion: 'build-1',
      fixSummary: '发布时修复说明',
      verificationNote: '本次测试已通过',
    },
  ],
  documents: [],
  checks: [{ itemId: 'bug1', passed: true, message: '验收或回归已通过' }],
  partialAccess: false,
  canManage: false,
  publication: {
    publishedBy: 'manager',
    publisherName: '实际发布人',
    publishedAt: '2026-10-03T12:00:00Z',
    releaseNotes: '固定说明',
    exceptionReason: '',
  },
})
async function render(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:id/releases/:releaseId', component: ReleaseDetailPage },
      { path: '/search', component: { template: '<p>搜索</p>' } },
    ],
  })
  await router.push(path)
  await router.isReady()
  const wrapper = mount(
    { template: '<RouterView />' },
    {
      global: {
        plugins: [router],
        stubs: {
          ElSelect: true,
          ActionMenu: true,
          ProjectNavigation: true,
          ElDialog: {
            props: ['modelValue'],
            template: '<div v-if="modelValue"><slot/><slot name="footer"/></div>',
          },
        },
      },
    },
  )
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
describe('固定发布清单', () => {
  it('一次预览并加入多个工作项，提交各工作项与交付版本的修订号', async () => {
    const editable = {
      ...detail(),
      release: { ...detail().release, status: 'READY', revision: 5 },
      publication: null,
      canManage: true,
    }
    vi.mocked(getRelease).mockResolvedValue(editable as never)
    vi.mocked(linkReleaseWorkBatch).mockResolvedValue(editable as never)
    const wrapper = await render('/projects/p1/releases/r1')
    await wrapper
      .findAll('button')
      .find((b) => b.text() === '加入工作项')!
      .trigger('click')
    await flushPromises()
    const select = wrapper
      .findAllComponents(ElSelect)
      .find((s) => s.attributes('aria-label') === '选择加入版本的工作项')!
    expect(select.props('multiple')).toBe(true)
    select.vm.$emit('update:modelValue', ['a', 'b'])
    await flushPromises()
    expect(wrapper.text()).toContain('将修改 2 个工作项的目标版本')
    await wrapper
      .findAll('button')
      .find((b) => b.text() === '确认加入 2 项')!
      .trigger('click')
    await flushPromises()
    expect(linkReleaseWorkBatch).toHaveBeenCalledWith(
      'p1',
      'r1',
      [
        { id: 'a', revision: 2 },
        { id: 'b', revision: 4 },
      ],
      5,
    )
  })
  it('展示发布时状态、证据和实际发布人，冻结后隐藏管理动作', async () => {
    vi.mocked(getRelease).mockResolvedValue(detail() as never)
    const wrapper = await render('/projects/p1/releases/r1')
    expect(wrapper.text()).toContain('发布时的工作清单')
    expect(wrapper.text()).toContain('待部署')
    expect(wrapper.text()).toContain('本次测试已通过')
    expect(wrapper.text()).toContain('实际发布人')
    const actions = wrapper.findAll('button').map((button) => button.text().trim())
    expect(actions).not.toContain('登记发布')
    expect(actions).not.toContain('加入工作项')
  })
  it('从搜索进入时返回原搜索页，受限内容保持可见范围提示', async () => {
    vi.mocked(getRelease).mockResolvedValue({
      ...detail(),
      workItems: [],
      checks: [],
      partialAccess: true,
    } as never)
    const wrapper = await render('/projects/p1/releases/r1?from=%2Fsearch%3Fq%3Dv1.0')
    expect(wrapper.get('a.back-link').attributes('href')).toBe('/search?q=v1.0')
    expect(wrapper.get('a.back-link').text()).toContain('返回搜索结果')
    expect(wrapper.text()).toContain('部分关联内容不在当前可见范围内')
    expect(wrapper.text()).not.toContain('发布时的缺陷')
  })
})
