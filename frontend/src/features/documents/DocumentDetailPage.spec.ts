import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElInput } from 'element-plus'
import { createMemoryHistory, createRouter } from 'vue-router'
import DocumentDetailPage from './DocumentDetailPage.vue'
import DocumentEditor from './DocumentEditor.vue'
import { getDocument, getVersion, listVersions, saveDraft } from './api'
import type { DocumentDetail } from './api'
import { completeTodo, listTodos } from '../inbox/api'
vi.mock('../inbox/api', async () => ({
  ...(await vi.importActual('../inbox/api')),
  listTodos: vi.fn(),
  completeTodo: vi.fn(),
}))

vi.mock('../../shared/useVisibleErrors', () => ({ useVisibleErrors: () => {} }))
vi.mock('../auth/store', () => ({ useAuthStore: () => ({ user: { id: 'author' } }) }))
vi.mock('../projects/api', () => ({
  getProject: vi
    .fn()
    .mockResolvedValue({ project: { projectKey: 'P', status: 'ACTIVE' }, roles: ['MANAGER'] }),
}))
vi.mock('../../shared/RichTextEditor.vue', () => ({
  __esModule: true,
  default: { props: ['modelValue'], template: '<textarea :value="modelValue" />' },
}))
vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  getDocument: vi.fn(),
  getVersion: vi.fn(),
  listVersions: vi.fn(),
  saveDraft: vi.fn(),
}))
const original = {
  document: { type: 'MARKDOWN', title: '资料', summary: '', draftDirty: true, latestVersionNumber: 0 },
  currentVersion: null,
  following: false,
  draft: {
    title: '资料',
    summary: '',
    body: '正文',
    linkUrl: null,
    linkKind: null,
    openapiJson: null,
    revision: 4,
    attachments: [],
  },
} as unknown as DocumentDetail
const wrappers: ReturnType<typeof mount>[] = []
afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  document.body.innerHTML = ''
})
beforeEach(() => {
  vi.mocked(listTodos).mockResolvedValue({ items: [], total: 0, page: 1, size: 20 })
  vi.mocked(completeTodo).mockResolvedValue(undefined)
  vi.mocked(completeTodo).mockClear()
  vi.mocked(getDocument).mockResolvedValue(structuredClone(original))
  vi.mocked(listVersions).mockResolvedValue([])
})
async function render() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/projects/:id/documents/:documentId', component: DocumentDetailPage },
      { path: '/projects/:id/documents', component: { template: '<p>资料中心</p>' } },
      { path: '/my-work', component: { template: '<p>我的工作</p>' } },
    ],
  })
  await router.push('/projects/project/documents/document')
  const wrapper = mount(
    { template: '<RouterView />' },
    { global: { plugins: [router], stubs: { teleport: true, ActionMenu: true } } },
  )
  wrappers.push(wrapper)
  await flushPromises()
  await wrapper.getComponent(DocumentEditor).findAllComponents(ElInput)[0]!.get('input').setValue('本地标题')
  return { wrapper, router }
}
const button = (wrapper: ReturnType<typeof mount>, text: string) =>
  wrapper.findAll('button').find((b) => b.text() === text)!
describe('资料页面切换保护', () => {
  async function publishedPage(path = '/projects/p/documents/d') {
    const version = {
      id: 'v1',
      title: '正式标题',
      summary: '正式摘要',
      versionLabel: 'v1',
      body: '正式正文',
      attachments: [],
    } as never
    vi.mocked(getDocument).mockResolvedValue({
      ...structuredClone(original),
      document: { ...original.document, title: '草稿标题', summary: '草稿摘要' },
      currentVersion: version,
      draft: { ...original.draft!, title: '草稿标题', summary: '草稿摘要' },
    })
    vi.mocked(getVersion).mockResolvedValue(version)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/projects/:id/documents/:documentId', component: DocumentDetailPage },
        { path: '/projects/:id/documents/:documentId/versions/:versionId', component: DocumentDetailPage },
        { path: '/my-work', component: { template: '<p>我的资料待办</p>' } },
      ],
    })
    await router.push(path)
    const wrapper = mount(
      { template: '<RouterView />' },
      { global: { plugins: [router], stubs: { teleport: true, VersionReader: true, ActionMenu: true } } },
    )
    wrappers.push(wrapper)
    await flushPromises()
    return { wrapper, router }
  }
  it('正式视图与草稿视图的页头各自使用对应版本', async () => {
    const { wrapper } = await publishedPage()
    expect(wrapper.get('h1').text()).toBe('正式标题')
    expect(wrapper.get('.document-lead').text()).toBe('正式摘要')
    await button(wrapper, '编辑草稿 · 待发布').trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('草稿标题')
    expect(wrapper.get('.document-lead').text()).toBe('草稿摘要')
    await button(wrapper, '正式内容').trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('正式标题')
  })
  it('从第 3 页资料待办阅读后保留返回路径，只确认当前版本的阅读待办', async () => {
    const todo = {
      id: 'confirmation',
      projectId: 'p',
      documentId: 'd',
      versionId: 'v1',
      kind: 'VERSION_CONFIRM',
      status: 'OPEN',
    }
    vi.mocked(listTodos).mockResolvedValue({
      items: [
        todo,
        { ...todo, id: 'other-version', versionId: 'v2' },
        { ...todo, id: 'mention', kind: 'MENTION' },
      ],
    } as never)
    const { wrapper, router } = await publishedPage(
      '/projects/p/documents/d/versions/v1?from=%2Fmy-work%3Ftab%3Dtodos%26page%3D3',
    )
    expect(wrapper.get('.back-link').attributes('href')).toBe('/my-work?tab=todos&page=3')
    await button(wrapper, '确认已阅读此版本').trigger('click')
    await flushPromises()
    expect(completeTodo).toHaveBeenCalledExactlyOnceWith('confirmation')
    expect(wrapper.text()).toContain('已确认阅读此固定版本')
    await wrapper.get('.back-link').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/my-work?tab=todos&page=3')
  })
  it('读取确认待办失败时仍可阅读已加载的正式资料', async () => {
    vi.mocked(listTodos).mockRejectedValue(new Error('待办暂不可用'))
    const { wrapper } = await publishedPage()
    expect(wrapper.get('h1').text()).toBe('正式标题')
    expect(wrapper.text()).toContain('读取阅读确认待办失败')
  })
  it.each(['旧版本摘要', ''])('固定版本使用发布时的摘要，包括空摘要：%s', async (summary) => {
    vi.mocked(getDocument).mockResolvedValue({
      ...structuredClone(original),
      document: { ...original.document, title: '新标题', summary: '最新摘要' },
    })
    vi.mocked(getVersion).mockResolvedValue({
      id: 'v1',
      title: '旧标题',
      summary,
      versionLabel: 'v1.0',
      body: '旧正文',
      attachments: [],
    } as never)
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/projects/:id/documents/:documentId/versions/:versionId', component: DocumentDetailPage },
      ],
    })
    await router.push('/projects/p/documents/d/versions/v1')
    const wrapper = mount(
      { template: '<RouterView />' },
      { global: { plugins: [router], stubs: { VersionReader: true, ActionMenu: true } } },
    )
    wrappers.push(wrapper)
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('旧标题')
    expect(wrapper.get('.document-lead').text()).toBe(summary || '暂无摘要')
    expect(wrapper.get('.document-lead').text()).not.toContain('最新摘要')
  })
  it('切换版本历史可继续编辑，路由离开需明确放弃', async () => {
    const { wrapper, router } = await render()
    await button(wrapper, '版本历史').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('草稿尚未保存')
    await button(wrapper, '继续编辑').trigger('click')
    await flushPromises()
    expect(wrapper.getComponent(DocumentEditor).findAllComponents(ElInput)[0]!.props('modelValue')).toBe(
      '本地标题',
    )
    const navigation = router.push('/my-work')
    await flushPromises()
    expect(router.currentRoute.value.path).toContain('/documents/document')
    await button(wrapper, '放弃修改').trigger('click')
    await navigation
    expect(router.currentRoute.value.path).toBe('/my-work')
  })
  it('保存并切换后停留版本历史，不被保存后的重载改回草稿', async () => {
    const { wrapper } = await render()
    const saved = structuredClone(original)
    saved.draft!.title = '本地标题'
    saved.draft!.revision = 5
    vi.mocked(saveDraft).mockResolvedValue(saved)
    vi.mocked(getDocument).mockResolvedValue(saved)
    await button(wrapper, '版本历史').trigger('click')
    await flushPromises()
    await button(wrapper, '保存并继续').trigger('click')
    await flushPromises()
    expect(saveDraft).toHaveBeenCalledWith(
      'project',
      'document',
      expect.objectContaining({ title: '本地标题', revision: 4 }),
    )
    expect(wrapper.findComponent(DocumentEditor).exists()).toBe(false)
    expect(wrapper.text()).toContain('每个正式版本都保留发布时')
  })
})
