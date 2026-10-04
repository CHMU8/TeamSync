import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import ReleaseDetailPage from './ReleaseDetailPage.vue'
import { getRelease } from './api'

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../projects/api', () => ({
  getProject: vi.fn().mockResolvedValue({ project: { id: 'p1', projectKey: 'P1' }, roles: ['DEVELOPMENT'] }),
  listMembers: vi.fn().mockResolvedValue([]),
}))
vi.mock('./api', async (original) => ({ ...(await original<object>()), getRelease: vi.fn() }))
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
  const wrapper = mount(ReleaseDetailPage, { global: { plugins: [router] } })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
describe('固定发布清单', () => {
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
