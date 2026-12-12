import assert from 'node:assert/strict'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import { readConsoleConfig } from '../tools/local-config.ts'

const defaults = {
  DOKIDOKI_CONSOLE_HOST: '127.0.0.2',
  DOKIDOKI_CONSOLE_PORT: '4201',
  DOKIDOKI_CONSOLE_PREVIEW_PORT: '4202',
  DOKIDOKI_CONSOLE_TEST_PORT: '4203',
  DOKIDOKI_BACKEND_ORIGIN: 'https://127.0.0.1:43000',
}

function fixture(t) {
  const dir = mkdtempSync(join(tmpdir(), 'dokidoki-console-config-'))
  t.after(() => rmSync(dir, { recursive: true, force: true }))
  for (const key of [
    ...Object.keys(defaults),
    'DOKIDOKI_CONSOLE_HMR_PORT',
    'DOKIDOKI_BACKEND_INSECURE_TLS',
  ]) {
    const original = process.env[key]
    delete process.env[key]
    t.after(() => {
      if (original === undefined) delete process.env[key]
      else process.env[key] = original
    })
  }
  const write = (name, values) =>
    writeFileSync(
      join(dir, name),
      Object.entries(values)
        .map(([key, value]) => `${key}=${value}\n`)
        .join('')
    )
  write('.env.example', defaults)
  return { write, read: (mode = 'development') => readConsoleConfig(mode, dir) }
}

test('the example supplies every default and an existing backend-only .env can select a local mock', (t) => {
  const config = fixture(t)
  const original = config.read()
  assert.deepEqual(
    [
      original.host,
      original.port,
      original.previewPort,
      original.testPort,
      original.backend.origin,
    ],
    ['127.0.0.2', 4201, 4202, 4203, 'https://127.0.0.1:43000']
  )
  config.write('.env', { DOKIDOKI_BACKEND_ORIGIN: 'http://localhost:4999' })
  assert.deepEqual(config.read(), {
    ...original,
    backend: new URL('http://localhost:4999'),
  })
})

test('process and matching mode overrides take precedence, with other fields inherited', (t) => {
  const config = fixture(t)
  for (const [name, port] of [
    ['.env', 5101],
    ['.env.local', 5102],
    ['.env.development', 5103],
    ['.env.development.local', 5104],
  ]) {
    config.write(name, { DOKIDOKI_CONSOLE_PORT: port })
    assert.equal(config.read().port, port, name)
  }
  assert.equal(config.read('production').port, 5102)
  process.env.DOKIDOKI_CONSOLE_PORT = '5105'
  assert.equal(config.read().port, 5105)
  assert.equal(config.read().previewPort, 4202)
})

test('localhost and IPv6 addresses pair with the inclusive TCP port bounds', (t) => {
  const config = fixture(t)
  for (const host of ['localhost', '::1']) {
    config.write('.env', {
      DOKIDOKI_CONSOLE_HOST: host,
      DOKIDOKI_CONSOLE_PORT: 1,
      DOKIDOKI_CONSOLE_TEST_PORT: 65535,
    })
    const { host: loadedHost, port, testPort } = config.read()
    assert.equal(loadedHost, host)
    assert.equal(port, 1)
    assert.equal(testPort, 65535)
  }
})

test('invalid ports, bind hosts and backend origins are rejected without disclosing credentials', (t) => {
  const config = fixture(t)
  for (const [key, value] of [
    ['DOKIDOKI_CONSOLE_PORT', '0'],
    ['DOKIDOKI_CONSOLE_PREVIEW_PORT', '65536'],
    ['DOKIDOKI_CONSOLE_TEST_PORT', '3.5'],
    ['DOKIDOKI_CONSOLE_PORT', 'abc'],
    ['DOKIDOKI_CONSOLE_HOST', 'http://localhost'],
    ['DOKIDOKI_CONSOLE_HOST', 'localhost:3101'],
    ['DOKIDOKI_CONSOLE_HOST', 'bad host'],
    ['DOKIDOKI_BACKEND_ORIGIN', 'not-an-origin'],
    ['DOKIDOKI_BACKEND_ORIGIN', 'ftp://localhost'],
    ['DOKIDOKI_BACKEND_ORIGIN', 'https://user:fixture-password@localhost'],
    ['DOKIDOKI_CONSOLE_HMR_PORT', '0'],
    ['DOKIDOKI_CONSOLE_HMR_PORT', '65536'],
    ['DOKIDOKI_BACKEND_INSECURE_TLS', 'yes'],
  ]) {
    config.write('.env', { [key]: value })
    assert.throws(
      () => config.read(),
      (error) => {
        assert.doesNotMatch(error.message, /fixture-password/)
        return true
      },
      key
    )
  }
})

test('optional container bridge TLS and HMR port settings parse when configured', (t) => {
  const config = fixture(t)
  assert.equal(config.read().hmrPort, undefined)
  assert.equal(config.read().allowInsecureBackendTls, undefined)

  config.write('.env', {
    DOKIDOKI_BACKEND_ORIGIN: 'https://backend:30000',
    DOKIDOKI_BACKEND_INSECURE_TLS: '1',
    DOKIDOKI_CONSOLE_HMR_PORT: '4101',
  })
  const loaded = config.read()
  assert.equal(loaded.backend.origin, 'https://backend:30000')
  assert.equal(loaded.allowInsecureBackendTls, true)
  assert.equal(loaded.hmrPort, 4101)

  config.write('.env.local', { DOKIDOKI_BACKEND_INSECURE_TLS: '0' })
  assert.equal(config.read().allowInsecureBackendTls, false)
})
