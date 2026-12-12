import { loadEnv } from 'vite'
import { readFileSync } from 'node:fs'
import { isIP } from 'node:net'
import { join } from 'node:path'
import { parseEnv } from 'node:util'

function port(env: Record<string, string | undefined>, key: string) {
  const raw = env[key] ?? ''
  const value = Number(raw)
  if (!/^\d+$/.test(raw) || value < 1 || value > 65535) {
    throw new Error(`${key} 必须是 1 到 65535 之间的整数端口。`)
  }
  return value
}

function bindHost(raw: string) {
  if (isIP(raw)) return raw
  if (
    raw.startsWith('[') &&
    raw.endsWith(']') &&
    isIP(raw.slice(1, -1)) === 6
  ) {
    return raw.slice(1, -1)
  }
  const label = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i
  if (
    raw.length <= 253 &&
    raw
      .replace(/\.$/, '')
      .split('.')
      .every((part) => label.test(part))
  ) {
    return raw
  }
  throw new Error(
    'DOKIDOKI_CONSOLE_HOST 需要填写监听 IP 或主机名，协议和端口单独配置。'
  )
}

function backendOrigin(raw: string) {
  const url = URL.parse(raw)
  if (
    !url ||
    !['http:', 'https:'].includes(url.protocol) ||
    url.username ||
    url.password ||
    url.pathname !== '/' ||
    url.search ||
    url.hash
  ) {
    throw new Error(
      'DOKIDOKI_BACKEND_ORIGIN 需要填写 HTTP(S) 源地址，例如 https://api.example.com。'
    )
  }
  return url
}

function optionalPort(env: Record<string, string | undefined>, key: string) {
  const raw = (env[key] ?? '').trim()
  if (!raw) return undefined
  return port({ [key]: raw }, key)
}

function optionalFlag(env: Record<string, string | undefined>, key: string) {
  const raw = (env[key] ?? '').trim()
  if (!raw) return undefined
  if (raw === '1') return true
  if (raw === '0') return false
  throw new Error(`${key} 仅支持留空、0 或 1。`)
}

export function readConsoleConfig(mode: string, dir: string) {
  const defaults = parseEnv(readFileSync(join(dir, '.env.example'), 'utf8'))
  const env = { ...defaults, ...loadEnv(mode, dir, 'DOKIDOKI_') }
  return {
    host: bindHost(env.DOKIDOKI_CONSOLE_HOST ?? ''),
    port: port(env, 'DOKIDOKI_CONSOLE_PORT'),
    previewPort: port(env, 'DOKIDOKI_CONSOLE_PREVIEW_PORT'),
    testPort: port(env, 'DOKIDOKI_CONSOLE_TEST_PORT'),
    hmrPort: optionalPort(env, 'DOKIDOKI_CONSOLE_HMR_PORT'),
    backend: backendOrigin(env.DOKIDOKI_BACKEND_ORIGIN ?? ''),
    allowInsecureBackendTls: optionalFlag(env, 'DOKIDOKI_BACKEND_INSECURE_TLS'),
  }
}
