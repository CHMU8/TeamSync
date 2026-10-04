import { afterEach, describe, expect, it, vi } from 'vitest'
import { connectionConfig, copyConnectionText } from './connection-config'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  document.body.innerHTML = ''
})

describe('客户端连接配置与内网复制', () => {
  it('两种配置均引用同一环境变量，URL 使用对应格式转义', () => {
    const endpoint = 'https://teamsync.example.internal/mcp'
    expect(connectionConfig('codex', endpoint)).toContain(`url = "${endpoint}"`)
    expect(JSON.parse(connectionConfig('claude', endpoint)).mcpServers.teamsync).toEqual({
      type: 'http',
      url: endpoint,
      headers: { Authorization: 'Bearer ${TEAMSYNC_AI_TOKEN}' },
    })
  })
  it('在没有 Clipboard API 的 HTTP 环境复制后清除临时字段并恢复焦点', async () => {
    vi.stubGlobal('navigator', { clipboard: undefined })
    const original = document.createElement('button')
    document.body.append(original)
    original.focus()
    const copy = vi.fn(() => {
      expect((document.querySelector('textarea') as HTMLTextAreaElement).value).toBe('test-only-secret')
      return true
    })
    Object.defineProperty(document, 'execCommand', { configurable: true, value: copy })
    try {
      await copyConnectionText('test-only-secret')
      expect(copy).toHaveBeenCalledExactlyOnceWith('copy')
      expect(document.querySelector('textarea')).toBeNull()
      expect(document.activeElement).toBe(original)
    } finally {
      Reflect.deleteProperty(document, 'execCommand')
    }
  })
})
