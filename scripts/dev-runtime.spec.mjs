import test from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, rmSync } from 'node:fs'
import path from 'node:path'
import os from 'node:os'
import net from 'node:net'
import { setTimeout as delay } from 'node:timers/promises'
import { DevelopmentProcesses, ensurePortFree, tcpReady } from './dev-runtime.mjs'

const alive = (pid) => {
  try {
    process.kill(pid, 0)
    return true
  } catch {
    return false
  }
}

test('an occupied port is rejected without stopping its existing listener', async () => {
  const server = net.createServer((socket) => socket.end())
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const port = server.address().port
  try {
    await assert.rejects(ensurePortFree(port, '测试'), /端口/)
    assert.equal(await tcpReady(port), true)
  } finally {
    await new Promise((resolve) => server.close(resolve))
  }
  await ensurePortFree(port, '测试')
})

test(
  'shutdown reaches owned descendants even after their launcher exits',
  { skip: process.platform === 'win32' },
  async () => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'teamsync-process-test-'))
    const file = path.join(dir, 'pids.json')
    const controller = new AbortController()
    const processes = new DevelopmentProcesses(controller.signal)
    try {
      processes.start(
        '测试进程',
        process.execPath,
        [
          '-e',
          `
      const { spawn } = require('node:child_process');
      const { writeFileSync } = require('node:fs');
      const child = spawn(process.execPath, ['-e', 'setInterval(() => {}, 1000)'], { stdio: 'ignore' });
      writeFileSync(process.argv[1], JSON.stringify([process.pid, child.pid]));
      child.unref();
    `,
          file,
        ],
        { stdio: 'ignore' },
      )
      await processes.ready(() => existsSync(file), '测试进程', 5000)
      const [parent, child] = JSON.parse(readFileSync(file, 'utf8'))
      assert(alive(child))
      await processes.stop()
      for (let i = 0; i < 30 && (alive(parent) || alive(child)); i++) await delay(100)
      assert.equal(alive(parent), false)
      assert.equal(alive(child), false)
    } finally {
      await processes.stop()
      rmSync(dir, { recursive: true, force: true })
    }
  },
)

test('a failed service interrupts readiness instead of reporting startup success', async () => {
  const processes = new DevelopmentProcesses(new AbortController().signal)
  try {
    processes.start('失败服务', process.execPath, ['-e', 'process.exit(7)'], {
      persistent: true,
      stdio: 'ignore',
    })
    await assert.rejects(
      processes.ready(() => false, '测试服务', 10000),
      /失败服务已退出/,
    )
  } finally {
    await processes.stop()
  }
})

test('cancelling startup interrupts a pending readiness wait and cleans the child', async () => {
  const controller = new AbortController()
  const processes = new DevelopmentProcesses(controller.signal)
  const entry = processes.start('待启动服务', process.execPath, ['-e', 'setInterval(() => {}, 1000)'], {
    persistent: true,
    stdio: 'ignore',
  })
  try {
    controller.abort(new Error('测试取消'))
    await assert.rejects(
      processes.ready(() => false, '待启动服务', 10000),
      /测试取消/,
    )
  } finally {
    await processes.stop()
  }
  assert.equal(alive(entry.child.pid), false)
})

test(
  'repeated terminal signals keep the supervisor alive until its children are cleaned',
  { skip: process.platform === 'win32' },
  async () => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'teamsync-signal-test-'))
    const file = path.join(dir, 'pid')
    const processes = new DevelopmentProcesses(new AbortController().signal)
    try {
      const entry = processes.start(
        '信号测试',
        process.execPath,
        [
          '--input-type=module',
          '-e',
          `
      import { writeFileSync } from 'node:fs';
      import { DevelopmentProcesses, installShutdownHandlers } from ${JSON.stringify(new URL('./dev-runtime.mjs', import.meta.url).href)};
      const controller = new AbortController();
      const processes = new DevelopmentProcesses(controller.signal);
      const dispose = installShutdownHandlers(controller, processes);
      const child = processes.start('子进程', process.execPath, ['-e', 'setInterval(() => {}, 1000)'], { stdio: 'ignore' });
      writeFileSync(process.argv[1], String(child.child.pid));
      try { await processes.wait(new Promise(() => {})); }
      catch (error) { if (!controller.signal.aborted) throw error; }
      finally { await processes.stop(); dispose(); }
    `,
          file,
        ],
        { stdio: 'ignore' },
      )
      await processes.ready(() => existsSync(file), '信号测试', 5000)
      const childPid = Number(readFileSync(file, 'utf8'))
      process.kill(entry.child.pid, 'SIGINT')
      await delay(50)
      process.kill(entry.child.pid, 'SIGINT')
      const result = await processes.wait(entry.finished)
      assert.equal(result.code, 0)
      assert.equal(alive(childPid), false)
    } finally {
      await processes.stop()
      rmSync(dir, { recursive: true, force: true })
    }
  },
)
