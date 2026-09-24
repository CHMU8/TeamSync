import test from 'node:test'
import assert from 'node:assert/strict'
import { parseEnv } from 'node:util'
import { mkdtempSync, readFileSync, statSync, rmSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { buildDevelopmentEnv, serializeEnv, writePrivateEnv, tunnelArgs } from './dev-config.mjs'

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
  const result = buildDevelopmentEnv(source, 'root@dev.example.invalid', '15433', 'test-only-bootstrap')
  assert.equal(result.TEAMSYNC_DB_USERNAME, 'teamsync_app')
  assert.equal(result.TEAMSYNC_MIGRATION_PASSWORD, source.TEAMSYNC_DB_MIGRATION_PASSWORD)
  assert.equal(result.TEAMSYNC_ALLOW_MIGRATIONS, 'no')
  assert.equal(result.TEAMSYNC_BOOTSTRAP_ENABLED, 'false')
  assert.match(result.TEAMSYNC_DB_URL, /^jdbc:postgresql:\/\/127\.0\.0\.1:15433\/teamsync\?/)
})
test('dotenv roundtrip preserves special password characters', () => {
  const values = buildDevelopmentEnv(source, 'root@dev.example.invalid', '15433', 'test-only-bootstrap')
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
  const env = buildDevelopmentEnv(source, 'root@dev.example.invalid', '15433', 'test-only-bootstrap')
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
