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

export { copyText as copyConnectionText } from '../../shared/clipboard'
