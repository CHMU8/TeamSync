import { existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { developmentSettings, tunnelArgs } from './dev-config.mjs'
import {
  DevelopmentProcesses,
  ensurePortFree,
  tcpReady,
  httpReady,
  installShutdownHandlers,
} from './dev-runtime.mjs'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const controller = new AbortController()
const processes = new DevelopmentProcesses(controller.signal)
const removeShutdownHandlers = installShutdownHandlers(controller, processes)
try {
  if (process.platform === 'win32') throw new Error('一键脚本当前支持 macOS/Linux；Windows 请使用 WSL。')
  const { values } = parseArgs({
    options: {
      'env-file': { type: 'string', default: '.env' },
      'no-tunnel': { type: 'boolean', default: false },
      'accounts-only': { type: 'boolean', default: false },
      'reset-accounts': { type: 'boolean', default: false },
    },
  })
  const envFile = path.resolve(root, values['env-file'])
  if (!existsSync(envFile))
    throw new Error(
      '请先执行 npm run dev:configure -- SSH别名或用户名@开发服务器，或按 .env.example 配置 .env。',
    )
  process.loadEnvFile(envFile)
  const settings = developmentSettings(process.env, { tunnel: !values['no-tunnel'] })
  const env = {
    ...process.env,
    TEAMSYNC_BIND_ADDRESS: '127.0.0.1',
    TEAMSYNC_MIGRATE: 'false',
    TEAMSYNC_BOOTSTRAP_ENABLED: 'false',
  }
  const binary = path.join(root, '.runtime/go/teamsync')
  env.TEAMSYNC_BACKEND_BINARY = binary
  const options = { cwd: root, env }
  let vite
  if (!values['accounts-only']) {
    const require = createRequire(path.join(root, 'frontend/package.json'))
    try {
      vite = require.resolve('vite/package.json')
    } catch {
      throw new Error('缺少前端依赖，请先在项目根目录执行 npm ci。')
    }
    await ensurePortFree(settings.apiPort, '后端')
    await ensurePortFree(settings.webPort, '前端')
  }
  if (settings.tunnel) {
    await ensurePortFree(settings.dbPort, '数据库隧道')
    console.log('正在使用本机 SSH 配置与密钥连接开发数据库；如需认证，请在当前终端完成。')
    processes.start('数据库隧道', 'ssh', tunnelArgs(env), { ...options, persistent: true, interactive: true })
  }
  await processes.ready(() => tcpReady(settings.dbPort), '数据库连接', settings.tunnel ? 300000 : 10000)
  console.log('正在构建 Go 后端……')
  await processes.run(
    'Go 后端构建',
    path.join(root, 'scripts/go.sh'),
    ['build', '-trimpath', '-o', binary, './cmd/teamsync'],
    options,
  )
  console.log('正在更新开发库表结构……')
  await processes.run('数据库迁移', path.join(root, 'scripts/migrate.sh'), [], {
    ...options,
    env: { ...env, TEAMSYNC_ALLOW_MIGRATIONS: 'yes' },
  })
  console.log('正在准备开发账号……')
  await processes.run(
    '开发账号初始化',
    binary,
    ['dev-accounts', ...(values['reset-accounts'] ? ['--reset'] : [])],
    options,
  )
  if (!values['accounts-only']) {
    processes.start('Go 后端', binary, ['serve'], { ...options, persistent: true })
    await processes.ready(
      () => httpReady(`http://127.0.0.1:${settings.apiPort}/actuator/health`, true),
      '后端服务',
    )
    processes.start(
      '前端',
      process.execPath,
      [
        path.join(path.dirname(vite), 'bin/vite.js'),
        '--host',
        '127.0.0.1',
        '--port',
        String(settings.webPort),
        '--strictPort',
      ],
      {
        cwd: path.join(root, 'frontend'),
        env: { ...env, TEAMSYNC_API_PROXY: `http://127.0.0.1:${settings.apiPort}` },
        persistent: true,
      },
    )
    await processes.ready(() => httpReady(`http://127.0.0.1:${settings.webPort}`), '前端页面', 30000)
    console.log(`\n合拍已启动： http://127.0.0.1:${settings.webPort}`)
    console.log(`后端服务：   http://127.0.0.1:${settings.apiPort}`)
    console.log('首次登录：admin / 123456；其他开发账号见 README。')
    console.log('保持当前终端打开；按 Ctrl+C 会一起停止本次启动的前后端和隧道。\n')
    await processes.wait(new Promise(() => {}))
  }
} catch (error) {
  if (!controller.signal.aborted) {
    console.error(error.message)
    process.exitCode = 1
  }
} finally {
  await processes.stop()
  removeShutdownHandlers()
  if (controller.signal.aborted) console.log('本次启动的服务已停止。')
}
