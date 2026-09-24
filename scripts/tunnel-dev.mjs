import { existsSync } from 'node:fs'
import { spawn } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { tunnelArgs } from './dev-config.mjs'

try {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
  const file = path.join(root, '.env')
  if (!existsSync(file)) throw new Error('请先执行 npm run dev:configure 或配置本地 .env')
  process.loadEnvFile(file)
  const args = tunnelArgs(process.env)
  console.log('正在建立开发数据库隧道，请在本终端完成 SSH 认证。')
  console.log('连接成功后没有持续输出是正常的；请保持本终端打开，Ctrl+C 可关闭。')
  const child = spawn('ssh', args, { stdio: 'inherit', shell: false })
  child.on('error', () => {
    console.error('无法启动 SSH，请检查本机 SSH 客户端')
    process.exitCode = 1
  })
  child.on('exit', (code) => {
    process.exitCode = code ?? 1
  })
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => child.kill(signal))
} catch (error) {
  console.error(error.message)
  process.exitCode = 1
}
