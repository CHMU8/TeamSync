import { createHash } from 'node:crypto'
import { cpSync, existsSync, mkdirSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
function run(command, args, options = {}) {
  const result = spawnSync(command, args, { cwd: root, stdio: 'inherit', ...options })
  if (result.error || result.status !== 0) throw new Error(`${command} 执行失败`)
  return result.stdout?.toString().trim()
}
function capture(command, args) {
  return run(command, args, { stdio: ['ignore', 'pipe', 'inherit'] })
}
function sha256(file) {
  return createHash('sha256').update(readFileSync(file)).digest('hex')
}
function files(directory, prefix = '') {
  return readdirSync(directory, { withFileTypes: true })
    .flatMap((entry) => {
      if (entry.isSymbolicLink()) throw new Error('发布包不能包含符号链接')
      const name = prefix ? `${prefix}/${entry.name}` : entry.name
      return entry.isDirectory() ? files(path.join(directory, entry.name), name) : [name]
    })
    .sort()
}
try {
  const { values } = parseArgs({
    options: { output: { type: 'string' }, 'allow-dirty': { type: 'boolean', default: false } },
  })
  const commit = capture('git', ['rev-parse', 'HEAD'])
  const dirty = !!capture('git', ['status', '--porcelain'])
  if (dirty && !values['allow-dirty']) throw new Error('发布包要求干净的 Git 工作区；先提交已完成的功能点。')
  const tag = `${commit.slice(0, 12)}${dirty ? '-dirty' : ''}`
  const output = path.resolve(root, values.output || `.runtime/releases/teamsync-${tag}`)
  if (existsSync(output) || existsSync(`${output}.tar.gz`))
    throw new Error('发布目标已存在，请使用新的 --output 路径')
  run('npm', ['run', 'verify:web'])
  run(path.join(root, 'scripts/maven.sh'), ['-B', 'verify'])
  const afterDirty = !!capture('git', ['status', '--porcelain'])
  if (afterDirty !== dirty || capture('git', ['rev-parse', 'HEAD']) !== commit)
    throw new Error('构建期间代码状态发生变化，请重新打包')
  mkdirSync(path.join(output, 'backend/healthcheck'), { recursive: true, mode: 0o755 })
  cpSync(
    path.join(root, 'backend/target/teamsync-server-0.1.0-SNAPSHOT.jar'),
    path.join(output, 'backend/teamsync.jar'),
  )
  cpSync(path.join(root, 'frontend/dist'), path.join(output, 'frontend'), { recursive: true })
  cpSync(path.join(root, 'infra'), path.join(output, 'infra'), { recursive: true })
  const candidates = [
    path.join(root, '.tools/jdk-21/Contents/Home/bin/javac'),
    path.join(root, '.tools/jdk-21/bin/javac'),
    process.env.JAVA_HOME && path.join(process.env.JAVA_HOME, 'bin/javac'),
  ].filter(Boolean)
  const javac = candidates.find((candidate) => existsSync(candidate)) || 'javac'
  run(javac, [
    '--release',
    '21',
    '-d',
    path.join(output, 'backend/healthcheck'),
    path.join(root, 'infra/HealthProbe.java'),
  ])
  const compose = readFileSync(path.join(root, 'compose.yml'), 'utf8')
    .replace('dockerfile: backend/Dockerfile', 'dockerfile: infra/runtime/backend.Dockerfile')
    .replace('dockerfile: frontend/Dockerfile', 'dockerfile: infra/runtime/frontend.Dockerfile')
    .replaceAll('${TEAMSYNC_RELEASE_TAG:-local}', tag)
  writeFileSync(path.join(output, 'compose.yml'), compose)
  mkdirSync(path.join(output, 'scripts'))
  for (const name of ['ops.py', 'verify-release.py', 'deploy-release.py']) {
    if (existsSync(path.join(root, 'scripts', name)))
      cpSync(path.join(root, 'scripts', name), path.join(output, 'scripts', name))
  }
  mkdirSync(path.join(output, 'docs'))
  for (const name of [
    'deployment.md',
    'backup-restore.md',
    'team-trial.md',
    'performance.md',
    'verification.md',
  ]) {
    if (existsSync(path.join(root, 'docs', name)))
      cpSync(path.join(root, 'docs', name), path.join(output, 'docs', name))
  }
  const checksums = Object.fromEntries(files(output).map((file) => [file, sha256(path.join(output, file))]))
  writeFileSync(
    path.join(output, 'release.json'),
    JSON.stringify(
      {
        schemaVersion: 1,
        gitCommit: commit,
        tag,
        dirty,
        createdAt: new Date().toISOString(),
        javaMajor: 21,
        files: checksums,
      },
      null,
      2,
    ) + '\n',
  )
  run('tar', ['-czf', `${output}.tar.gz`, '-C', path.dirname(output), path.basename(output)], {
    env: { ...process.env, COPYFILE_DISABLE: '1' },
  })
  writeFileSync(`${output}.tar.gz.sha256`, `${sha256(`${output}.tar.gz`)}  ${path.basename(output)}.tar.gz\n`)
  console.log(`发布包：${output}.tar.gz`)
  console.log(
    `提交：${commit}；文件数：${Object.keys(checksums).length}；大小：${statSync(`${output}.tar.gz`).size} 字节`,
  )
  if (dirty) console.log('此包包含未提交代码，只用于本地验证。')
} catch (error) {
  console.error(error.message)
  process.exitCode = 1
}
