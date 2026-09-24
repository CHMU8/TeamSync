import { existsSync, mkdirSync, mkdtempSync, chmodSync, readFileSync, rmSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { parseArgs, parseEnv } from 'node:util'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { buildDevelopmentEnv, sshDestination, port, writePrivateEnv } from './dev-config.mjs'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
let temporary
try {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: { 'local-port': { type: 'string', default: '15433' } },
  })
  if (positionals.length !== 1)
    throw new Error('用法：npm run dev:configure -- 用户名@开发服务器 [--local-port 15433]')
  if (process.platform === 'win32')
    throw new Error('自动导入当前面向 macOS/Linux；Windows 请按 .env.example 手动配置')
  const destination = sshDestination(positionals[0])
  const localPort = port(values['local-port'])
  const envFile = path.join(root, '.env')
  if (existsSync(envFile)) throw new Error('.env 已存在，已保留原配置。更换环境前请先自行备份该文件')
  const runtime = path.join(root, '.runtime')
  mkdirSync(runtime, { recursive: true })
  temporary = mkdtempSync(path.join(runtime, 'configure-'))
  chmodSync(temporary, 0o700)
  const downloaded = path.join(temporary, 'database.env')
  console.log('请在本终端完成 SSH 认证；密码无需发送到聊天。')
  const result = spawnSync(
    'scp',
    ['-q', `${destination}:/root/.config/teamsync/dev-database.env`, downloaded],
    { stdio: 'inherit', shell: false },
  )
  if (result.error || result.status !== 0) throw new Error('读取开发库配置失败，未创建本地 .env')
  chmodSync(downloaded, 0o600)
  let source
  try {
    source = parseEnv(readFileSync(downloaded, 'utf8'))
  } catch {
    throw new Error('服务器配置格式不正确，未创建本地 .env')
  }
  writePrivateEnv(envFile, buildDevelopmentEnv(source, destination, localPort))
  console.log('本地 .env 已创建，权限为 600；数据库密码没有输出。')
  console.log('下一步：npm run dev:tunnel。首次初始化与启动步骤见 docs/running.md。')
  console.log('首次登录用户名：admin；初始登录密码保存在本机 .env 的 TEAMSYNC_BOOTSTRAP_PASSWORD 项。')
} catch (error) {
  console.error(error.message)
  process.exitCode = 1
} finally {
  if (temporary) rmSync(temporary, { recursive: true, force: true })
}
