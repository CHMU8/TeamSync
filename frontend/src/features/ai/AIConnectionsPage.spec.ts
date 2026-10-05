import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ElButton } from 'element-plus'
import AIConnectionsPage from './AIConnectionsPage.vue'
import { createAIConnection, listAIConnections, revokeAIConnection } from './api'
import type { AIConnectionToken } from './api'
import { checkAIConnection } from './connection-check'

const { auth } = vi.hoisted(() => ({
  auth: { user: { id: 'owner', username: 'admin', displayName: '管理员', activeRole: 'MANAGER' } },
}))
vi.mock('../auth/store', () => ({ useAuthStore: () => auth }))
vi.mock('./connection-check', () => ({ checkAIConnection: vi.fn() }))

vi.mock('./api', () => ({
  createAIConnection: vi.fn(),
  listAIConnections: vi.fn(),
  revokeAIConnection: vi.fn(),
}))
const token: AIConnectionToken = {
  id: 'token-one',
  name: '工作电脑',
  tokenPrefix: 'ts_pat_preview',
  canWrite: false,
  activeRole: '',
  createdAt: '2026-10-04T01:00:00Z',
  expiresAt: '2026-11-03T01:00:00Z',
  lastUsedAt: null,
  revokedAt: null,
  status: 'ACTIVE',
}
const wrappers: ReturnType<typeof mount>[] = []
beforeEach(() => {
  auth.user = { id: 'owner', username: 'admin', displayName: '管理员', activeRole: 'MANAGER' }
  vi.mocked(checkAIConnection).mockReset().mockResolvedValue({
    userId: 'owner',
    username: 'admin',
    displayName: '管理员',
    activeRole: 'MANAGER',
    tokenName: '工作电脑',
    canWrite: false,
    expiresAt: '2026-11-03T00:00:00Z',
    toolCount: 10,
  })
  vi.mocked(listAIConnections)
    .mockReset()
    .mockResolvedValue({
      items: [{ ...token }],
      mcpPath: '/mcp',
      publicUrl: 'https://teamsync.example.internal',
    })
  vi.mocked(createAIConnection)
    .mockReset()
    .mockResolvedValue({
      secret: 'test-only-new-secret',
      token: { ...token, id: 'new-token', name: '我的 Codex' },
    })
  vi.mocked(revokeAIConnection).mockReset().mockResolvedValue(undefined)
})
afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  document.body.innerHTML = ''
  vi.restoreAllMocks()
})
const button = (wrapper: ReturnType<typeof mount>, label: string) => {
  const found = wrapper.findAllComponents(ElButton).find((item) => item.text() === label)
  expect(found).toBeDefined()
  return found!
}
async function open() {
  const wrapper = mount(AIConnectionsPage, { attachTo: document.body })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

describe('AI 连接管理', () => {
  it('使用服务器公布的地址生成配置，列表仅展示令牌前缀', async () => {
    const wrapper = await open()
    expect(wrapper.get('#ai-mcp-endpoint').element).toHaveProperty(
      'value',
      'https://teamsync.example.internal/mcp',
    )
    expect(wrapper.get('.ai-config').text()).toContain('bearer_token_env_var = "TEAMSYNC_AI_TOKEN"')
    expect(wrapper.text()).toContain('ts_pat_preview…')
    expect(wrapper.text()).toContain('1 / 10 个有效连接')
    const claude = wrapper.findAll('button').find((node) => node.text() === 'Claude Code')!
    await claude.trigger('click')
    expect(JSON.parse(wrapper.get('.ai-config').text()).mcpServers.teamsync.headers.Authorization).toBe(
      'Bearer ${TEAMSYNC_AI_TOKEN}',
    )
  })

  it('创建默认只读连接，完整令牌只在本次结果中出现且不会写入客户端配置', async () => {
    const wrapper = await open()
    await button(wrapper, '创建连接令牌').trigger('click')
    await flushPromises()
    expect(wrapper.get('.ai-create-scope').text()).toContain('研发经理')
    expect(wrapper.get('.ai-create-scope').text()).toContain('只读')
    const name = wrapper.get('input[aria-label="连接名称"]')
    await name.setValue('  我的 Codex  ')
    await button(wrapper, '生成令牌').trigger('click')
    await flushPromises()
    expect(createAIConnection).toHaveBeenCalledExactlyOnceWith({
      name: '我的 Codex',
      accessMode: 'read',
      expiresInDays: 30,
    })
    expect(wrapper.get('input[aria-label="新连接令牌"]').element).toHaveProperty(
      'value',
      'test-only-new-secret',
    )
    expect(wrapper.get('input[aria-label="新连接令牌"]').attributes('type')).toBe('password')
    expect(wrapper.get('.ai-config').text()).not.toContain('test-only-new-secret')
    await button(wrapper, '我已保存，隐藏令牌').trigger('click')
    expect(wrapper.find('input[aria-label="新连接令牌"]').exists()).toBe(false)
  })

  it('自检显示真实身份与权限，输入立即清空且不会写进配置', async () => {
    const wrapper = await open()
    const secret = 'ts_pat_' + 'x'.repeat(43)
    await wrapper.get('input[aria-label="待检测的完整令牌"]').setValue(secret)
    await button(wrapper, '开始自检').trigger('click')
    await flushPromises()
    expect(checkAIConnection).toHaveBeenCalledWith(secret, expect.any(AbortSignal), expect.any(Function))
    expect(wrapper.get('input[aria-label="待检测的完整令牌"]').element).toHaveProperty('value', '')
    expect(wrapper.get('.ai-check-result').text()).toContain('10 个可用工具')
    expect(wrapper.get('.ai-check-result').text()).toContain('研发经理 · 只读')
    expect(wrapper.get('.ai-config').text()).not.toContain(secret)
    expect(wrapper.text()).toContain('浏览器自检不代表桌面客户端已连接')
  })

  it('创建前账号角色变化会阻止按旧身份说明生成令牌', async () => {
    const wrapper = await open()
    await button(wrapper, '创建连接令牌').trigger('click')
    await flushPromises()
    await wrapper.get('input[aria-label="连接名称"]').setValue('我的连接')
    auth.user.activeRole = 'ALL'
    await button(wrapper, '生成令牌').trigger('click')
    await flushPromises()
    expect(createAIConnection).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('当前账号或角色已变化')
  })

  it('等待创建时不重复提交，失败后保留用户填写内容', async () => {
    let reject!: (error: Error) => void
    vi.mocked(createAIConnection).mockImplementation(
      () =>
        new Promise((_, failure) => {
          reject = failure
        }),
    )
    const wrapper = await open()
    await button(wrapper, '创建连接令牌').trigger('click')
    await flushPromises()
    await wrapper.get('input[aria-label="连接名称"]').setValue('保留名称')
    await button(wrapper, '生成令牌').trigger('click')
    await button(wrapper, '生成令牌').trigger('click')
    expect(createAIConnection).toHaveBeenCalledTimes(1)
    reject(new Error('网络暂不可用'))
    await flushPromises()
    expect(wrapper.get('input[aria-label="连接名称"]').element).toHaveProperty('value', '保留名称')
    expect(document.body.textContent).toContain('网络暂不可用')
  })

  it('取消撤销不会发送请求，确认后只撤销所选令牌', async () => {
    const wrapper = await open()
    await wrapper.get('button[aria-label="撤销 工作电脑"]').trigger('click')
    await flushPromises()
    await button(wrapper, '取消').trigger('click')
    expect(revokeAIConnection).not.toHaveBeenCalled()
    await wrapper.get('button[aria-label="撤销 工作电脑"]').trigger('click')
    await flushPromises()
    vi.mocked(listAIConnections).mockResolvedValue({
      items: [{ ...token, status: 'REVOKED' }],
      mcpPath: '/mcp',
      publicUrl: 'https://teamsync.example.internal',
    })
    await button(wrapper, '确认撤销').trigger('click')
    await flushPromises()
    expect(revokeAIConnection).toHaveBeenCalledExactlyOnceWith('token-one')
    expect(wrapper.find('button[aria-label="撤销 工作电脑"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('已撤销')
  })
})
