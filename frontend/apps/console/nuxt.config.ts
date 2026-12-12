import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const appDir = path.dirname(fileURLToPath(import.meta.url))
const layersRoot = path.resolve(appDir, '../../layers')

const excludedDomains = new Set(
  (process.env.DOKIDOKI_EXCLUDE_DOMAINS ?? '')
    .split(',')
    .map(s => s.trim())
    .filter(Boolean),
)

const PLATFORM_LAYERS = ['i18n', 'data', 'auth', 'shell']
const DOMAIN_LAYERS = ['overview', 'identity', 'site', 'moderation', 'video', 'community', 'commerce']

const enabledExtends: string[] = []
for (const p of PLATFORM_LAYERS) {
  const dir = path.join(layersRoot, 'platform', p)
  if (fs.existsSync(path.join(dir, 'nuxt.config.ts'))) {
    enabledExtends.push(dir)
  }
}
for (const d of DOMAIN_LAYERS) {
  if (excludedDomains.has(d)) continue
  const dir = path.join(layersRoot, 'domains', d)
  if (fs.existsSync(path.join(dir, 'nuxt.config.ts'))) {
    enabledExtends.push(dir)
  }
}

const devHost = process.env.DOKIDOKI_CONSOLE_HOST || '127.0.0.1'
const devPort = Number.parseInt(process.env.DOKIDOKI_CONSOLE_PORT || '3100', 10) || 3100
const devHmrPort = Number.parseInt(process.env.DOKIDOKI_CONSOLE_HMR_PORT || '', 10)

export default defineNuxtConfig({
  compatibilityDate: '2026-04-01',
  ssr: false,
  telemetry: false,
  devtools: { enabled: false },
  devServer: {
    host: devHost,
    port: devPort,
  },
  vite:
    Number.isInteger(devHmrPort) && devHmrPort > 0
      ? {
          server: {
            hmr: {
              clientPort: devHmrPort,
            },
          },
        }
      : undefined,
  extends: enabledExtends,
  modules: ['@pinia/nuxt', '@dokidoki/nuxt-kit'],
  dokidokiKit: {
    hostProfile: 'console',
  },
  css: ['@dokidoki/ui/styles'],
  app: {
    head: {
      title: 'DokiDoki Console',
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        { name: 'robots', content: 'noindex, nofollow' },
      ],
    },
  },
  runtimeConfig: {
    backendOrigin: process.env.DOKIDOKI_BACKEND_ORIGIN || 'https://127.0.0.1:30000',
    allowInsecureBackendTls:
      process.env.NODE_ENV !== 'production' && process.env.DOKIDOKI_BACKEND_INSECURE_TLS !== '0',
    allowInsecureNonLoopbackTls: process.env.DOKIDOKI_BACKEND_INSECURE_TLS === '1',
    highSecSessionSecret:
      process.env.DOKIDOKI_HIGHSEC_SECRET || 'dev-only-console-high-sec-ephemeral-secret',
    highSecTtlSeconds: Number.parseInt(process.env.DOKIDOKI_HIGHSEC_TTL_SECONDS || '900', 10) || 900,
    public: {
      appName: 'DokiDoki Console',
      communitySiteUrl: process.env.DOKIDOKI_COMMUNITY_URL || 'http://127.0.0.1:3000',
      defaultLocale: process.env.DOKIDOKI_DEFAULT_LOCALE || 'zh-Hans',
      environment: process.env.NODE_ENV === 'production' ? 'production' : 'development',
    },
  },
  routeRules: {
    '/**': {
      headers: {
        'cache-control': 'no-store',
      },
    },
  },
  typescript: {
    strict: true,
    typeCheck: false,
  },
})
