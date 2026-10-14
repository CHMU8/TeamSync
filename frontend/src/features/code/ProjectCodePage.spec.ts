import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createMemoryHistory, createRouter } from 'vue-router'
import ProjectCodePage from './ProjectCodePage.vue'
import { getCodeSettings, listCodeJobs, listProjectCode, saveRepository } from './api'
import type { CodeRepository, CodeSettings } from './api'
import { getProject, listSubsystems } from '../projects/api'

vi.mock('./api', async () => ({
  ...(await vi.importActual('./api')),
  getCodeSettings: vi.fn(),
  listProjectCode: vi.fn(),
  listCodeJobs: vi.fn(),
  saveRepository: vi.fn(),
}))
vi.mock('../projects/api', () => ({ getProject: vi.fn(), listSubsystems: vi.fn() }))
let settings: CodeSettings
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.clearAllMocks()
  settings = {
    bindings: [],
    repositories: [],
    canManage: true,
    canManageRepositories: true,
    connectionConfigured: false,
    canResolve: true,
  }
  vi.mocked(getProject).mockResolvedValue({ project: { name: '测试项目' }, roles: ['MANAGER'] } as Awaited<
    ReturnType<typeof getProject>
  >)
  vi.mocked(listSubsystems).mockResolvedValue([])
  vi.mocked(getCodeSettings).mockImplementation(async () => settings)
  vi.mocked(listProjectCode).mockResolvedValue({ items: [], total: 0, page: 1, size: 20 })
  vi.mocked(listCodeJobs).mockResolvedValue({ items: [] })
})
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))
async function render() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/projects/:id/code', component: ProjectCodePage }],
  })
  await router.push('/projects/project-a/code')
  const wrapper = mount(
    { template: '<RouterView />' },
    {
      global: {
        plugins: [router],
        stubs: {
          ProjectNavigation: true,
          CodeReferenceCards: true,
          CodeReferencePicker: true,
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
  return wrapper
}
async function click(wrapper: ReturnType<typeof mount>, label: string) {
  const button = wrapper.findAll('button').find((button) => button.text() === label)!
  expect(button.exists()).toBe(true)
  expect(button.attributes('disabled')).toBeUndefined()
  await button.trigger('click')
  await flushPromises()
}
describe('管理员直接配置 Git 仓库', () => {
  it('服务器未配置 GitLab 时仍可打开入口，仅凭远程地址保存仓库', async () => {
    const repository: CodeRepository = {
      id: 'repo',
      name: 'demo',
      remoteUrl: 'https://git.example.com/team/demo.git',
      baseUrl: 'https://git.example.com',
      gitlabProjectId: null,
      projectPath: 'team/demo',
      webUrl: 'https://git.example.com/team/demo',
      enabled: true,
      revision: 0,
      projectAccess: true,
      syncConfigured: false,
      identityLocked: false,
    }
    vi.mocked(saveRepository).mockImplementation(async () => {
      settings = { ...settings, repositories: [repository] }
      return { repository }
    })
    const wrapper = await render()
    await click(wrapper, '添加仓库')
    await wrapper.get('input[aria-label="Git 远程仓库地址"]').setValue(repository.remoteUrl)
    expect(wrapper.text()).not.toContain('GitLab 项目数字 ID')
    await click(wrapper, '保存仓库')
    expect(saveRepository).toHaveBeenCalledWith(
      'project-a',
      expect.objectContaining({
        remoteUrl: repository.remoteUrl,
        baseUrl: '',
        accessToken: '',
      }),
    )
    expect(wrapper.find('.dialog').exists()).toBe(false)
    expect(wrapper.text()).toContain('地址已保存 · 尚未配置 GitLab 同步')
  })
  it('可选同步验证失败保留输入，清空令牌仍可只保存地址', async () => {
    vi.mocked(saveRepository).mockRejectedValue(new Error('GitLab 暂时不可用'))
    const wrapper = await render()
    await click(wrapper, '添加仓库')
    const remote = wrapper.get('input[aria-label="Git 远程仓库地址"]')
    const token = wrapper.get('input[aria-label="GitLab 访问令牌"]')
    await remote.setValue('git@git.example.com:team/demo.git')
    await token.setValue('fixture-token')
    await click(wrapper, '验证并保存')
    expect(wrapper.text()).toContain('GitLab 暂时不可用')
    expect((remote.element as HTMLInputElement).value).toBe('git@git.example.com:team/demo.git')
    expect((token.element as HTMLInputElement).value).toBe('fixture-token')
    await token.setValue('')
    expect(
      wrapper
        .findAll('button')
        .some((button) => button.text() === '保存仓库' && button.attributes('disabled') === undefined),
    ).toBe(true)
  })
})
