export type ConnectionCheckStep = 'handshake' | 'tools' | 'identity'
export interface ConnectionCheckResult {
  userId: string
  username: string
  displayName: string
  activeRole: string
  tokenName: string
  canWrite: boolean
  expiresAt: string
  toolCount: number
}
type RecordValue = Record<string, unknown>
const record = (value: unknown): RecordValue =>
  value && typeof value === 'object' && !Array.isArray(value) ? (value as RecordValue) : {}
const text = (value: unknown) => (typeof value === 'string' ? value : '')

// A browser check only talks to this instance. Never forward a pasted secret to
// an editable URL or carry ambient session cookies into bearer authentication.
export async function checkAIConnection(
  secret: string,
  signal: AbortSignal,
  progress: (step: ConnectionCheckStep) => void,
): Promise<ConnectionCheckResult> {
  if (!/^ts_pat_[A-Za-z0-9_-]{43}$/.test(secret.trim()))
    throw new Error('请粘贴完整的合拍连接令牌，不能使用列表中的前缀')
  let protocol = ''
  let serial = 0
  async function rpc(method: string, params?: RecordValue, notification = false): Promise<RecordValue> {
    const response = await fetch('/mcp', {
      method: 'POST',
      credentials: 'omit',
      cache: 'no-store',
      redirect: 'error',
      signal,
      headers: {
        'Content-Type': 'application/json',
        Accept: 'application/json, text/event-stream',
        Authorization: `Bearer ${secret.trim()}`,
        ...(protocol ? { 'MCP-Protocol-Version': protocol } : {}),
      },
      body: JSON.stringify({
        jsonrpc: '2.0',
        ...(notification ? {} : { id: ++serial }),
        method,
        ...(params ? { params } : {}),
      }),
    })
    if (!response.ok) {
      if (response.status === 401) throw new Error('令牌无效、过期或已撤销，请检查完整令牌或重新创建')
      if (response.status === 403) {
        const reason = await response.text()
        if (reason.includes('Forbidden: invalid Host header'))
          throw new Error(
            '当前域名被 MCP 的本机地址校验拒绝。本机请使用 localhost 或 127.0.0.1；代理部署请检查 MCP 转发的主机配置',
          )
        throw new Error('连接被拒绝，请检查访问地址与令牌权限')
      }
      if (response.status === 429) throw new Error('检测过于频繁，请稍后再试')
      throw new Error(`MCP 服务响应异常（HTTP ${response.status}），请检查后端与代理配置`)
    }
    if (notification) return {}
    let body: RecordValue
    try {
      body = record(await response.json())
    } catch {
      throw new Error('服务返回内容不是 MCP 响应，请检查地址和代理配置')
    }
    if (body.error || body.jsonrpc !== '2.0' || body.id !== serial)
      throw new Error('MCP 协议响应异常，请检查服务版本')
    return record(body.result)
  }
  try {
    const initialized = await rpc('initialize', {
      protocolVersion: '2025-11-25',
      capabilities: {},
      clientInfo: { name: 'teamsync-browser-check', version: '1.0' },
    })
    protocol = text(initialized.protocolVersion)
    if (!protocol || text(record(initialized.serverInfo).name) !== 'teamsync')
      throw new Error('当前地址未返回合拍 MCP 服务信息')
    await rpc('notifications/initialized', undefined, true)
    progress('handshake')
    const discovered = await rpc('tools/list', {})
    const tools = Array.isArray(discovered.tools) ? discovered.tools.map(record) : []
    if (!tools.some((tool) => tool.name === 'get_current_user'))
      throw new Error('服务未提供身份读取工具，请检查后端版本')
    progress('tools')
    const called = await rpc('tools/call', { name: 'get_current_user', arguments: {} })
    if (called.isError) throw new Error('令牌已通过握手，但无法读取身份，请检查账号状态和权限')
    let output = record(called.structuredContent)
    if (!output.data && Array.isArray(called.content)) {
      const content = called.content.map(record).find((item) => item.type === 'text')
      try {
        output = record(JSON.parse(text(content?.text)))
      } catch {
        /* Validate below without exposing raw response content. */
      }
    }
    const identity = record(output.data),
      access = record(identity.aiAccess)
    if (!text(identity.id) || !text(identity.username) || typeof access.canWrite !== 'boolean')
      throw new Error('身份响应缺少令牌权限信息，请检查后端版本')
    progress('identity')
    return {
      userId: text(identity.id),
      username: text(identity.username),
      displayName: text(identity.displayName),
      activeRole: text(identity.activeRole),
      tokenName: text(access.name),
      canWrite: access.canWrite,
      expiresAt: text(access.expiresAt),
      toolCount: tools.length,
    }
  } catch (cause) {
    if (signal.aborted) throw new Error('检测已取消或超时，请确认服务可达后重试', { cause })
    if (cause instanceof TypeError)
      throw new Error('无法连接当前合拍 MCP，请检查网络、访问地址与代理', { cause })
    throw cause
  }
}
