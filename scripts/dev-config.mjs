import { parseEnv } from 'node:util'
import { randomBytes } from 'node:crypto'
import { writeFileSync } from 'node:fs'

export function sshDestination(value) {
  if (!/^[A-Za-z_][A-Za-z0-9_-]*@[A-Za-z0-9][A-Za-z0-9.-]*$/.test(value || '')) {
    throw new Error('SSH 地址应为 用户名@主机，例如 root@dev.example.com')
  }
  return value
}
export function port(value) {
  if (!/^\d+$/.test(String(value)) || Number(value) < 1 || Number(value) > 65535) {
    throw new Error('端口必须是 1—65535 的整数')
  }
  return String(Number(value))
}
function required(source, keys) {
  for (const key of keys) if (typeof source[key] === 'string' && source[key].length) return source[key]
  throw new Error(`配置缺少必要字段：${keys[0]}`)
}
export function buildDevelopmentEnv(
  source,
  destination,
  localPort = '15433',
  bootstrapPassword = randomBytes(24).toString('base64url'),
) {
  sshDestination(destination)
  const local = port(localPort)
  const remote = port(required(source, ['TEAMSYNC_DB_PORT']))
  if (
    !['127.0.0.1', 'localhost'].includes(source.TEAMSYNC_DB_HOST) ||
    source.TEAMSYNC_DB_NAME !== 'teamsync' ||
    source.TEAMSYNC_DB_SCHEMA !== 'teamsync'
  ) {
    throw new Error('配置不是预期的本机监听 TeamSync 开发库，已停止')
  }
  const initSql =
    source.TEAMSYNC_DB_MIGRATION_INIT_SQL || source.TEAMSYNC_MIGRATION_INIT_SQL || 'SET ROLE teamsync_owner'
  if (!/^SET ROLE [A-Za-z_][A-Za-z0-9_]*$/i.test(initSql))
    throw new Error('迁移初始化语句只能包含单条 SET ROLE')
  return {
    SPRING_PROFILES_ACTIVE: 'postgresql',
    TEAMSYNC_DEV_SSH: destination,
    TEAMSYNC_TUNNEL_LOCAL_PORT: local,
    TEAMSYNC_TUNNEL_REMOTE_PORT: remote,
    TEAMSYNC_DB_URL: `jdbc:postgresql://127.0.0.1:${local}/teamsync?currentSchema=teamsync&options=-c%20TimeZone%3DUTC`,
    TEAMSYNC_DB_USERNAME: required(source, ['TEAMSYNC_DB_USER', 'TEAMSYNC_DB_USERNAME']),
    TEAMSYNC_DB_PASSWORD: required(source, ['TEAMSYNC_DB_PASSWORD']),
    TEAMSYNC_MIGRATION_USERNAME: required(source, [
      'TEAMSYNC_DB_MIGRATION_USER',
      'TEAMSYNC_MIGRATION_USERNAME',
    ]),
    TEAMSYNC_MIGRATION_PASSWORD: required(source, [
      'TEAMSYNC_DB_MIGRATION_PASSWORD',
      'TEAMSYNC_MIGRATION_PASSWORD',
    ]),
    TEAMSYNC_MIGRATION_INIT_SQL: initSql,
    TEAMSYNC_ALLOW_MIGRATIONS: 'no',
    TEAMSYNC_MIGRATE: 'false',
    TEAMSYNC_BOOTSTRAP_ENABLED: 'false',
    TEAMSYNC_BOOTSTRAP_USERNAME: 'admin',
    TEAMSYNC_BOOTSTRAP_PASSWORD: bootstrapPassword,
    TEAMSYNC_BOOTSTRAP_DISPLAY_NAME: '平台管理员',
    TEAMSYNC_BIND_ADDRESS: '127.0.0.1',
    TEAMSYNC_PORT: '8080',
    TEAMSYNC_SECURE_COOKIE: 'false',
  }
}
export function serializeEnv(values) {
  return (
    '# Local private configuration. Never commit or share this file.\n' +
    Object.entries(values)
      .map(([key, value]) => {
        if (!/^[A-Z_][A-Z0-9_]*$/.test(key) || typeof value !== 'string' || /[\r\n\0]/.test(value))
          throw new Error('配置字段无法安全写入 .env')
        const candidates = [JSON.stringify(value), `'${value}'`, `"${value}"`, '`' + value + '`']
        const quoted = candidates.find((candidate) => parseEnv(`VALUE=${candidate}\n`).VALUE === value)
        if (!quoted) throw new Error('配置字段无法安全写入 .env')
        return `${key}=${quoted}`
      })
      .join('\n') +
    '\n'
  )
}
export function writePrivateEnv(filename, values) {
  writeFileSync(filename, serializeEnv(values), { flag: 'wx', mode: 0o600 })
}
export function tunnelArgs(env) {
  return [
    '-N',
    '-o',
    'ExitOnForwardFailure=yes',
    '-o',
    'ServerAliveInterval=30',
    '-o',
    'ServerAliveCountMax=3',
    '-L',
    `127.0.0.1:${port(env.TEAMSYNC_TUNNEL_LOCAL_PORT)}:127.0.0.1:${port(env.TEAMSYNC_TUNNEL_REMOTE_PORT)}`,
    sshDestination(env.TEAMSYNC_DEV_SSH),
  ]
}
