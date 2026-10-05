import { afterEach, describe, expect, it, vi } from 'vitest'
import { checkAIConnection } from './connection-check'

const secret = 'ts_pat_' + 'x'.repeat(43)
const response = (body: unknown, status = 200) =>
  new Response(body === null ? null : JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
afterEach(() => vi.unstubAllGlobals())
describe('合拍 MCP 连接自检', () => {
  it('完成真实协议顺序，仅以令牌读取身份，不携带 Cookie 或执行写工具', async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(
        response({
          jsonrpc: '2.0',
          id: 1,
          result: { protocolVersion: '2025-11-25', serverInfo: { name: 'teamsync' } },
        }),
      )
      .mockResolvedValueOnce(response(null, 202))
      .mockResolvedValueOnce(
        response({
          jsonrpc: '2.0',
          id: 2,
          result: { tools: [{ name: 'get_current_user' }, { name: 'list_projects' }] },
        }),
      )
      .mockResolvedValueOnce(
        response({
          jsonrpc: '2.0',
          id: 3,
          result: {
            structuredContent: {
              data: {
                id: 'u',
                username: 'developer',
                displayName: '开发',
                activeRole: '',
                aiAccess: { name: '本机', canWrite: false, expiresAt: '2026-11-01' },
              },
            },
          },
        }),
      )
    vi.stubGlobal('fetch', fetcher)
    const progress = vi.fn()
    const result = await checkAIConnection(secret, new AbortController().signal, progress)
    expect(result).toMatchObject({ userId: 'u', canWrite: false, tokenName: '本机', toolCount: 2 })
    expect(progress.mock.calls.map((call) => call[0])).toEqual(['handshake', 'tools', 'identity'])
    const methods = fetcher.mock.calls.map(([url, init]) => {
      expect(url).toBe('/mcp')
      expect(init).toMatchObject({ credentials: 'omit', redirect: 'error', cache: 'no-store' })
      expect(init.headers.Authorization).toBe(`Bearer ${secret}`)
      return JSON.parse(init.body).method
    })
    expect(methods).toEqual(['initialize', 'notifications/initialized', 'tools/list', 'tools/call'])
    expect(JSON.parse(fetcher.mock.calls[3]![1].body).params).toEqual({
      name: 'get_current_user',
      arguments: {},
    })
  })
  it('无效或过期令牌不会借用登录身份，错误不回显密钥', async () => {
    const fetcher = vi.fn().mockResolvedValue(response({ message: secret }, 401))
    vi.stubGlobal('fetch', fetcher)
    await expect(checkAIConnection(secret, new AbortController().signal, vi.fn())).rejects.toThrow(
      '令牌无效、过期或已撤销',
    )
    expect(fetcher).toHaveBeenCalledTimes(1)
    fetcher.mockClear()
    await expect(checkAIConnection('ts_pat_prefix…', new AbortController().signal, vi.fn())).rejects.toThrow(
      '完整的合拍连接令牌',
    )
    expect(fetcher).not.toHaveBeenCalled()
  })
  it('中断时给出明确结果，不继续工具发现', async () => {
    const controller = new AbortController()
    const fetcher = vi.fn().mockImplementation(async () => {
      controller.abort()
      throw new DOMException('aborted', 'AbortError')
    })
    vi.stubGlobal('fetch', fetcher)
    await expect(checkAIConnection(secret, controller.signal, vi.fn())).rejects.toThrow('检测已取消或超时')
    expect(fetcher).toHaveBeenCalledTimes(1)
  })
  it('将本机主机校验拒绝与令牌失效区分开，并提供实际访问入口', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue(
          new Response('Forbidden: invalid Host header "audit.localhost:5173"', { status: 403 }),
        ),
    )
    await expect(checkAIConnection(secret, new AbortController().signal, vi.fn())).rejects.toThrow(
      '本机请使用 localhost 或 127.0.0.1',
    )
  })
})
