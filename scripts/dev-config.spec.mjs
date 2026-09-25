import test from 'node:test'
import assert from 'node:assert/strict'
import { parseEnv } from 'node:util'
import { mkdtempSync, readFileSync, statSync, rmSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import {
  buildDevelopmentEnv,
  serializeEnv,
  writePrivateEnv,
  tunnelArgs,
  developmentSettings,
  sshDestination,
} from './dev-config.mjs'

const source = {
  TEAMSYNC_DB_HOST: '127.0.0.1',
  TEAMSYNC_DB_PORT: '5433',
  TEAMSYNC_DB_NAME: 'teamsync',
  TEAMSYNC_DB_SCHEMA: 'teamsync',
  TEAMSYNC_DB_USER: 'teamsync_app',
  TEAMSYNC_DB_PASSWORD: 'test-only #a&b=c',
  TEAMSYNC_DB_MIGRATION_USER: 'teamsync_migrator',
  TEAMSYNC_DB_MIGRATION_PASSWORD: 'test-only-migration',
  TEAMSYNC_DB_MIGRATION_INIT_SQL: 'SET ROLE teamsync_owner',
}
test('maps server credentials without enabling migrations or automatic bootstrap', () => {
  const result = buildDevelopmentEnv(source, 'root@dev.example.invalid', '15433')
  assert.equal(result.TEAMSYNC_DB_USERNAME, 'teamsync_app')
  assert.equal(result.TEAMSYNC_MIGRATION_PASSWORD, source.TEAMSYNC_DB_MIGRATION_PASSWORD)
  assert.equal(result.TEAMSYNC_ALLOW_MIGRATIONS, 'no')
  assert.equal(result.TEAMSYNC_BOOTSTRAP_ENABLED, 'false')
  assert.equal(result.TEAMSYNC_ENVIRONMENT, 'development')
  assert.equal(result.TEAMSYNC_BOOTSTRAP_PASSWORD, '')
  assert.match(result.TEAMSYNC_DB_URL, /^jdbc:postgresql:\/\/127\.0\.0\.1:15433\/teamsync\?/)
})
test('dotenv roundtrip preserves special password characters', () => {
  const values = buildDevelopmentEnv(source, 'root@dev.example.invalid', '15433')
  assert.deepEqual({ ...parseEnv(serializeEnv(values)) }, values)
  assert.throws(() => serializeEnv({ SECRET: 'line1\nline2' }))
})
test('rejects mismatched database scope and arbitrary migration SQL', () => {
  assert.throws(() =>
    buildDevelopmentEnv({ ...source, TEAMSYNC_DB_NAME: 'other_database' }, 'root@dev.example.invalid'),
  )
  assert.throws(() =>
    buildDevelopmentEnv({ ...source, TEAMSYNC_DB_HOST: '192.0.2.1' }, 'root@dev.example.invalid'),
  )
  assert.throws(() =>
    buildDevelopmentEnv(
      { ...source, TEAMSYNC_DB_MIGRATION_INIT_SQL: 'DROP DATABASE anything' },
      'root@dev.example.invalid',
    ),
  )
})
test('private config refuses to overwrite an existing file', () => {
  const folder = mkdtempSync(path.join(os.tmpdir(), 'teamsync-env-test-'))
  const file = path.join(folder, '.env')
  try {
    writePrivateEnv(file, { SECRET: 'test-only' })
    if (process.platform !== 'win32') assert.equal(statSync(file).mode & 0o777, 0o600)
    assert.throws(() => writePrivateEnv(file, { SECRET: 'changed' }))
    assert.equal(parseEnv(readFileSync(file, 'utf8')).SECRET, 'test-only')
  } finally {
    rmSync(folder, { recursive: true, force: true })
  }
})
test('tunnel binds only loopback and rejects option injection', () => {
  const env = buildDevelopmentEnv(source, 'root@dev.example.invalid', '15433')
  const args = tunnelArgs(env)
  assert(args.includes('127.0.0.1:15433:127.0.0.1:5433'))
  assert(!args.some((arg) => arg.includes('StrictHostKeyChecking=no')))
  assert.throws(() => tunnelArgs({ ...env, TEAMSYNC_DEV_SSH: '-oProxyCommand=anything' }))
  assert.throws(() => tunnelArgs({ ...env, TEAMSYNC_TUNNEL_LOCAL_PORT: '0' }))
})

test('an explicit command environment keeps precedence over the disabled migration default', () => {
  const folder = mkdtempSync(path.join(os.tmpdir(), 'teamsync-env-precedence-'))
  const file = path.join(folder, '.env')
  const key = 'TEAMSYNC_TEST_ENV_PRECEDENCE'
  const before = process.env[key]
  try {
    writeFileSync(file, `${key}=no\n`)
    process.env[key] = 'yes'
    process.loadEnvFile(file)
    assert.equal(process.env[key], 'yes')
  } finally {
    if (before === undefined) delete process.env[key]
    else process.env[key] = before
    rmSync(folder, { recursive: true, force: true })
  }
})

test('development startup validates environment, database type, and tunnel destination', () => {
  const env = buildDevelopmentEnv(source, 'root@dev.example.invalid')
  assert.deepEqual(developmentSettings(env), {
    vendor: 'postgresql',
    dbPort: 15433,
    apiPort: 8080,
    webPort: 5173,
    tunnel: true,
  })
  assert.equal(developmentSettings(env, { tunnel: false }).tunnel, false)
  for (const overrides of [
    { TEAMSYNC_ENVIRONMENT: 'production' },
    { TEAMSYNC_ENVIRONMENT: '' },
    { SPRING_PROFILES_ACTIVE: 'postgresql,production' },
    { TEAMSYNC_DB_URL: 'jdbc:mysql://127.0.0.1:15433/teamsync' },
    { TEAMSYNC_DB_URL: 'jdbc:postgresql://192.0.2.1:15433/teamsync' },
    { TEAMSYNC_DB_URL: 'jdbc:postgresql://user:secret@127.0.0.1:15433/teamsync' },
    { TEAMSYNC_TUNNEL_LOCAL_PORT: '15434' },
    { TEAMSYNC_PORT: '5173' },
  ])
    assert.throws(() => developmentSettings({ ...env, ...overrides }))
})
test('direct local MySQL and custom application ports are supported', () => {
  const env = {
    ...buildDevelopmentEnv(source, 'root@dev.example.invalid'),
    SPRING_PROFILES_ACTIVE: 'mysql',
    TEAMSYNC_DB_URL: 'jdbc:mysql://localhost:13306/teamsync',
    TEAMSYNC_DEV_SSH: '',
    TEAMSYNC_PORT: '18080',
    TEAMSYNC_WEB_PORT: '15173',
  }
  assert.deepEqual(developmentSettings(env), {
    vendor: 'mysql',
    dbPort: 13306,
    apiPort: 18080,
    webPort: 15173,
    tunnel: false,
  })
})

test('SSH aliases are preserved for both configuration import and port forwarding', () => {
  for (const destination of ['dev-server', 'txy', 'dev_server.internal', 'root@dev-server']) {
    const env = buildDevelopmentEnv(source, destination)
    assert.equal(env.TEAMSYNC_DEV_SSH, destination)
    assert.equal(tunnelArgs(env).at(-1), destination)
    assert.equal(developmentSettings(env).tunnel, true)
    assert.equal(parseEnv(serializeEnv(env)).TEAMSYNC_DEV_SSH, destination)
  }
})
test('SSH aliases cannot inject options, shell syntax, paths, or SCP destinations', () => {
  for (const destination of [
    '',
    '-oProxyCommand=anything',
    'dev host',
    'dev;id',
    'dev$(id)',
    'dev`id`',
    'dev\nother',
    'dev:/tmp/file',
    '../dev',
    'ssh://dev',
    'root@-dev',
    'root@@dev',
  ]) {
    assert.throws(() => sshDestination(destination))
  }
})
