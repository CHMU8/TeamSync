import { spawn } from 'node:child_process'
import net from 'node:net'
import { setTimeout as delay } from 'node:timers/promises'

export async function ensurePortFree(port, label) {
  await new Promise((resolve, reject) => {
    const server = net.createServer()
    server.once('error', () => reject(new Error(`${label}端口 ${port} 已占用或无法监听，请检查已有服务。`)))
    server.listen({ host: '127.0.0.1', port, exclusive: true }, () => server.close(resolve))
  })
}

export function tcpReady(port) {
  return new Promise((resolve) => {
    const socket = net.createConnection({ host: '127.0.0.1', port })
    const finish = (ready) => {
      socket.destroy()
      resolve(ready)
    }
    socket.setTimeout(500)
    socket.once('connect', () => finish(true))
    socket.once('error', () => finish(false))
    socket.once('timeout', () => finish(false))
  })
}

export async function httpReady(url, health = false) {
  try {
    const response = await fetch(url, { signal: AbortSignal.timeout(2000) })
    if (!response.ok) {
      await response.body?.cancel()
      return false
    }
    if (health) return (await response.json()).status === 'UP'
    await response.body?.cancel()
    return true
  } catch {
    return false
  }
}

// Only processes launched here are tracked. Maven and Vite get owned process groups,
// so stopping also reaches their Java/Node children. SSH keeps the terminal for password input.
export class DevelopmentProcesses {
  children = []
  stopping = false
  constructor(signal) {
    this.signal = signal
    this.failure = new Promise((resolve) => {
      this.fail = resolve
    })
    this.interrupted = new Promise((resolve) => {
      if (signal.aborted) resolve(signal.reason)
      else signal.addEventListener('abort', () => resolve(signal.reason), { once: true })
    })
  }
  wait(promise) {
    return Promise.race([
      promise,
      this.failure.then((error) => {
        throw error
      }),
      this.interrupted.then((error) => {
        throw error
      }),
    ])
  }
  start(label, command, args, { cwd, env, persistent = false, interactive = false, stdio = 'inherit' } = {}) {
    this.signal.throwIfAborted()
    const child = spawn(command, args, { cwd, env, stdio, shell: false, detached: !interactive })
    const entry = { child, grouped: !interactive }
    this.children.push(entry)
    entry.finished = new Promise((resolve) => {
      child.once('error', () => {
        const error = new Error(`${label}无法启动，请检查运行环境。`)
        if (persistent && !this.stopping) this.fail(error)
        resolve({ error })
      })
      child.once('exit', (code, signal) => {
        entry.exited = true
        if (persistent && !this.stopping) this.fail(new Error(`${label}已退出（${code ?? signal}）。`))
        resolve({ code, signal })
      })
    })
    return entry
  }
  async run(label, command, args, options) {
    const entry = this.start(label, command, args, options)
    const result = await this.wait(entry.finished)
    if (result.error || result.code !== 0)
      throw result.error || new Error(`${label}失败（${result.code ?? result.signal}），请查看上方日志。`)
  }
  async ready(probe, label, timeout = 300000) {
    const deadline = Date.now() + timeout
    while (Date.now() < deadline) {
      if (await this.wait(probe())) return
      await this.wait(delay(250))
    }
    throw new Error(`${label}等待超时，请检查上方日志。`)
  }
  send(entry, signal) {
    if (!entry.child.pid || (!entry.grouped && entry.exited)) return
    try {
      process.kill(entry.grouped ? -entry.child.pid : entry.child.pid, signal)
    } catch (error) {
      if (error.code !== 'ESRCH') throw error
    }
  }
  terminate() {
    if (this.stopping) return
    this.stopping = true
    for (const entry of this.children.toReversed()) this.send(entry, 'SIGTERM')
  }
  stop() {
    this.terminate()
    this.shutdown ??= (async () => {
      // A parent may exit before its child; check the entire owned group after the grace period.
      if (this.children.length) await delay(1500)
      for (const entry of this.children.toReversed()) this.send(entry, 'SIGKILL')
      await Promise.all(this.children.map((entry) => entry.finished))
    })()
    return this.shutdown
  }
}

export function installShutdownHandlers(controller, processes) {
  const signals = ['SIGINT', 'SIGTERM', 'SIGHUP']
  const handle = () => {
    if (controller.signal.aborted) return
    processes.terminate()
    controller.abort(new Error('启动已取消'))
  }
  // npm can forward a signal already received from the terminal's process group.
  // Keep listeners installed throughout cleanup so a repeated signal cannot kill the supervisor.
  for (const signal of signals) process.on(signal, handle)
  return () => {
    for (const signal of signals) process.off(signal, handle)
  }
}
