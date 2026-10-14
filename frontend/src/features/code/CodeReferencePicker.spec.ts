import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CodeReferencePicker from './CodeReferencePicker.vue'
import { getCodeSettings, listProjectCode, resolveCode } from './api'
import type { CodeScope, CodeSettings } from './api'

vi.mock('./api', () => ({ getCodeSettings: vi.fn(), listProjectCode: vi.fn(), resolveCode: vi.fn() }))
const config = (projectId = 'p'): CodeSettings => ({
  bindings: [
    {
      id: `${projectId}-binding`,
      projectId,
      subsystemId: null,
      repositoryId: 'repo',
      name: '学生端',
      branchPattern: 'main',
      directories: ['apps/student'],
      enabled: true,
      revision: 0,
    },
    {
      id: 'private-binding',
      projectId,
      subsystemId: 'private',
      repositoryId: 'repo',
      name: '受限系统',
      branchPattern: 'main',
      directories: ['apps/private'],
      enabled: true,
      revision: 0,
    },
  ],
  repositories: [
    {
      id: 'repo',
      name: '统一仓库',
      remoteUrl: 'https://git.example.com/company/repo.git',
      baseUrl: 'https://git.example.com',
      gitlabProjectId: '17',
      projectPath: 'company/repo',
      webUrl: 'https://git.example.com/company/repo',
      enabled: true,
      revision: 0,
      projectAccess: true,
      syncConfigured: true,
      identityLocked: true,
    },
  ],
  canManage: false,
  canManageRepositories: false,
  connectionConfigured: true,
})
const reference = {
  id: 'scope-a',
  bindingId: 'p-binding',
  projectId: 'p',
  subsystemId: null,
  kind: 'COMMIT',
  sha: 'a'.repeat(40),
  title: '修改学生页面',
} as CodeScope
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(getCodeSettings).mockImplementation(async (pid) => config(pid))
  vi.mocked(listProjectCode).mockResolvedValue({ items: [], total: 0, page: 1, size: 20 })
})
afterEach(() => wrappers.splice(0).forEach((wrapper) => wrapper.unmount()))
async function render(expanded = false) {
  const wrapper = mount(CodeReferencePicker, {
    props: { projectId: 'p', subsystemId: null, modelValue: [], expanded },
    global: { stubs: { RouterLink: { template: '<a><slot/></a>' } } },
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
async function click(wrapper: ReturnType<typeof mount>, text: string) {
  await wrapper
    .findAll('button')
    .find((node) => node.text() === text)!
    .trigger('click')
  await flushPromises()
}
describe('评论可选代码选择', () => {
  it('默认收起，不读取 Git 配置，也不添加空引用', async () => {
    const wrapper = await render()
    expect(wrapper.text()).toContain('关联代码（可选）')
    expect(getCodeSettings).not.toHaveBeenCalled()
    expect(resolveCode).not.toHaveBeenCalled()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
  it('只提供当前系统的映射，读取失败保留原选择且显示可继续填写', async () => {
    vi.mocked(resolveCode).mockRejectedValue(new Error('GitLab 暂时不可用'))
    const wrapper = await render(true)
    expect(listProjectCode).toHaveBeenCalledWith('p', { subsystemId: null })
    const options = wrapper.findAllComponents({ name: 'ElOption' }).map((node) => node.props('value'))
    expect(options).toContain('p-binding')
    expect(options).not.toContain('private-binding')
    await wrapper.get('input[aria-label="提交或合并请求"]').setValue('aaaaaaa')
    await click(wrapper, '核验并选择')
    expect(wrapper.text()).toContain('GitLab 暂时不可用')
    expect(wrapper.text()).toContain('代码关联可以留空')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(wrapper.emitted('busy')?.at(-1)).toEqual([false])
  })
  it('仅保存地址的仓库提示配置同步，不提供无法核验的映射', async () => {
    const saved = config()
    saved.repositories[0]!.syncConfigured = false
    saved.connectionConfigured = false
    vi.mocked(getCodeSettings).mockResolvedValue(saved)
    const wrapper = await render(true)
    expect(wrapper.text()).toContain('配置仓库与同步')
    expect(wrapper.find('input[aria-label="提交或合并请求"]').exists()).toBe(false)
    expect(resolveCode).not.toHaveBeenCalled()
  })
  it('核验成功采用真实记录 ID，切换上下文后的迟到响应不会加入新评论', async () => {
    let resolve!: (value: { reference: CodeScope }) => void
    vi.mocked(resolveCode).mockImplementation(
      () =>
        new Promise((done) => {
          resolve = done
        }),
    )
    const wrapper = await render(true)
    await wrapper.get('input[aria-label="提交或合并请求"]').setValue('aaaaaaa')
    await click(wrapper, '核验并选择')
    await wrapper.setProps({ projectId: 'other' })
    await flushPromises()
    resolve({ reference })
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    vi.mocked(resolveCode).mockResolvedValue({
      reference: { ...reference, id: 'other-scope', projectId: 'other' },
    })
    await click(wrapper, '核验并选择')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([
      [expect.objectContaining({ id: 'other-scope' })],
    ])
    expect(resolveCode).toHaveBeenLastCalledWith(
      'other',
      expect.objectContaining({ bindingId: 'other-binding', reference: 'aaaaaaa', branch: 'main' }),
    )
  })
})
