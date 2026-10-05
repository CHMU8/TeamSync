export type AIClient = 'codex' | 'claude'
export const tokenEnvironmentCommand = `printf '请粘贴合拍连接令牌：'
read -r -s TEAMSYNC_AI_TOKEN
printf '\\n'
export TEAMSYNC_AI_TOKEN`
export const macDesktopEnvironmentCommand = `${tokenEnvironmentCommand}
launchctl setenv TEAMSYNC_AI_TOKEN "$TEAMSYNC_AI_TOKEN"`
const shellQuote = (value: string) => `'${value.replace(/'/g, `'\\''`)}'`
export const codexRegistrationCommand = (endpoint: string) =>
  `codex mcp add teamsync --url ${shellQuote(endpoint)} --bearer-token-env-var TEAMSYNC_AI_TOKEN`

export function connectionConfig(client: AIClient, endpoint: string): string {
  if (client === 'codex')
    return `[mcp_servers.teamsync]\nurl = ${JSON.stringify(endpoint)}\nbearer_token_env_var = "TEAMSYNC_AI_TOKEN"`
  return JSON.stringify(
    {
      mcpServers: {
        teamsync: {
          type: 'http',
          url: endpoint,
          headers: { Authorization: 'Bearer ${TEAMSYNC_AI_TOKEN}' },
        },
      },
    },
    null,
    2,
  )
}

// The internal HTTP deployment may not have the asynchronous Clipboard API.
// Keep the fallback inside the user's click and remove its temporary field.
export async function copyConnectionText(text: string): Promise<void> {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return
    } catch {
      // Fall through when clipboard permissions or the secure context deny it.
    }
  }
  const previous = document.activeElement
  const field = document.createElement('textarea')
  field.value = text
  field.setAttribute('readonly', '')
  field.style.cssText = 'position:fixed;left:-9999px;top:0;opacity:0'
  document.body.append(field)
  try {
    field.select()
    if (!document.execCommand?.('copy')) throw new Error('复制失败，请手动选择并复制内容')
  } finally {
    field.value = ''
    field.remove()
    if (previous instanceof HTMLElement) previous.focus()
  }
}
