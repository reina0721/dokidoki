import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { addRouteMiddleware } from '@nuxt/kit'
import type { NuxtPage } from 'nuxt/schema'

const rootDir = path.dirname(fileURLToPath(import.meta.url))

const DOMAIN_NAMES = [
  'overview',
  'identity',
  'site',
  'moderation',
  'video',
  'community',
  'commerce',
] as const

const PLATFORM_PAGE_OWNERS = ['auth', 'shell'] as const

const excludedDomains = new Set(
  (process.env.DOKIDOKI_EXCLUDE_DOMAINS ?? '')
    .split(',')
    .map(s => s.trim())
    .filter(Boolean),
)

const enabledDomainNames = DOMAIN_NAMES.filter(d => !excludedDomains.has(d))

function walkVuePages(dir: string): string[] {
  if (!fs.existsSync(dir)) return []
  const out: string[] = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) out.push(...walkVuePages(full))
    else if (entry.name.endsWith('.vue')) out.push(full)
  }
  return out.sort()
}

function collectPagesFromDir(pagesDir: string): NuxtPage[] {
  const files = walkVuePages(pagesDir)
  const relNoExts = new Set(
    files.map(f => path.relative(pagesDir, f).replaceAll('\\', '/').replace(/\.vue$/, '')),
  )

  return files.map((file) => {
    const relNoExt = path.relative(pagesDir, file).replaceAll('\\', '/').replace(/\.vue$/, '')
    const segments = relNoExt.split('/')
    const parentPrefix = segments.length > 1 ? `${segments.slice(0, -1).join('/')}/` : ''
    const hasSiblingIndex = relNoExts.has(`${parentPrefix}index`)

    const nameSegments = segments.filter(
      (s, idx) => !(s === 'index' && idx === segments.length - 1 && segments.length > 1),
    )
    const name = nameSegments
      .map(s => s.replace(/^\[\.\.\.(.+)\]$/, '$1').replace(/^\[(.+)\]$/, '$1'))
      .join('-')

    const routeSegments = segments
      .filter((s, idx) => !(s === 'index' && idx === segments.length - 1))
      .map((s) => {
        const catchAll = /^\[\.\.\.(.+)\]$/.exec(s)
        if (catchAll) return `:${catchAll[1]}(.*)*`
        const dyn = /^\[(.+)\]$/.exec(s)
        if (dyn) return hasSiblingIndex ? `:${dyn[1]}` : `:${dyn[1]}()`
        return s
      })

    return {
      name,
      path: `/${routeSegments.join('/')}`,
      file: file.replaceAll('\\', '/'),
    }
  })
}

const devHost = process.env.DOKIDOKI_CONSOLE_HOST || '127.0.0.1'
const devPort = Number.parseInt(process.env.DOKIDOKI_CONSOLE_PORT || '3100', 10) || 3100
const devHmrPort = Number.parseInt(process.env.DOKIDOKI_CONSOLE_HMR_PORT || '', 10)

export default defineNuxtConfig({
  compatibilityDate: '2026-04-01',
  ssr: false,
  pages: true,
  telemetry: false,
  devtools: { enabled: false },
  components: [],
  imports: {
    scan: false,
  },
  devServer: {
    host: devHost,
    port: devPort,
  },
  build: {
    transpile: ['vue-directive-ripple'],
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
  modules: [
    '@pinia/nuxt',
    (_options, nuxt) => {
      // Ensure specific ~/ui, ~/sdk, ~/platform, ~/domains aliases resolve BEFORE Nuxt's ~/ -> app/
      const specificAliases: Record<string, string> = {
        '~/ui/boot-script': path.join(rootDir, 'ui', 'tokens', 'boot-script.ts'),
        '~/ui': path.join(rootDir, 'ui'),
        '~/sdk': path.join(rootDir, 'sdk'),
        '~/platform': path.join(rootDir, 'platform'),
        '~/domains': path.join(rootDir, 'domains'),
      }
      const existingAliases = { ...nuxt.options.alias }
      for (const k of Object.keys(specificAliases)) {
        delete existingAliases[k]
      }
      nuxt.options.alias = {
        ...specificAliases,
        ...existingAliases,
      }

      // Register console shell default layout & global auth middleware from platform/
      const defaultLayoutPath = path.join(rootDir, 'platform', 'shell', 'layouts', 'default.vue')
      if (fs.existsSync(defaultLayoutPath)) {
        nuxt.hook('app:templates', (app) => {
          app.layouts.default = {
            name: 'default',
            file: defaultLayoutPath,
          }
        })
      }
      const authMiddlewarePath = path.join(rootDir, 'platform', 'auth', 'middleware', 'auth.global.ts')
      if (fs.existsSync(authMiddlewarePath)) {
        addRouteMiddleware({ name: 'auth', path: authMiddlewarePath, global: true })
      }

      // Configure Vite 8 / Rolldown chunk isolation per domain
      nuxt.hook('vite:extendConfig', (viteConfig, { isClient }) => {
        if (!isClient) return
        const cfgAny = viteConfig as Record<string, any>
        cfgAny.build = cfgAny.build || {}
        const buildAny = cfgAny.build as Record<string, any>
        buildAny.rolldownOptions = buildAny.rolldownOptions || {}
        buildAny.rolldownOptions.output = buildAny.rolldownOptions.output || {}

        const prevGroups = Array.isArray(buildAny.rolldownOptions.output.codeSplitting?.groups)
          ? buildAny.rolldownOptions.output.codeSplitting.groups
          : []

        const domainGroups = enabledDomainNames.map(domainName => ({
          name: `domain-${domainName}`,
          test: new RegExp(
            `[\\\\/]domains[\\\\/]${domainName}[\\\\/](?!extension\\.manifest\\.[jt]s(?:\\?|$)|access\\.[jt]s(?:\\?|$)|contributions[\\\\/]|locales[\\\\/])`,
          ),
          priority: 20,
        }))

        buildAny.rolldownOptions.output.chunkFileNames = '_nuxt/[name]-[hash].js'
        buildAny.rolldownOptions.output.codeSplitting = {
          ...buildAny.rolldownOptions.output.codeSplitting,
          groups: [
            ...prevGroups,
            {
              name: 'vendor-framework',
              test: /[\\/]node_modules[\\/](?:vue|@vue|vue-router|pinia|nuxt|@nuxt|ofetch|zod|lucide-vue-next|vue-directive-ripple|@material[\\/]material-color-utilities)[\\/]/,
              priority: 45,
            },
            {
              name: 'vendor-query',
              test: /[\\/]node_modules[\\/]@tanstack[\\/](?:vue-query|query-core)[\\/]/,
              priority: 40,
            },
            ...domainGroups,
          ],
        }
      })
    },
  ],
  hooks: {
    'pages:extend'(pages) {
      const seenPaths = new Set(pages.map(p => p.path))
      const pageRoots = [
        ...PLATFORM_PAGE_OWNERS.map(p => path.join(rootDir, 'platform', p, 'pages')),
        ...enabledDomainNames.map(d => path.join(rootDir, 'domains', d, 'pages')),
      ]
      for (const pagesDir of pageRoots) {
        for (const page of collectPagesFromDir(pagesDir)) {
          if (!seenPaths.has(page.path)) {
            seenPaths.add(page.path)
            pages.push(page)
          }
        }
      }
    },
  },
  css: [path.join(rootDir, 'ui', 'styles.css')],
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
    highSecSessionSecret: process.env.DOKIDOKI_HIGHSEC_SECRET || '',
    highSecTtlSeconds: Number.parseInt(process.env.DOKIDOKI_HIGHSEC_TTL_SECONDS || '900', 10) || 900,
    public: {
      appName: 'DokiDoki Console',
      communitySiteUrl: process.env.DOKIDOKI_COMMUNITY_URL || 'http://127.0.0.1:3000',
      defaultLocale: process.env.DOKIDOKI_DEFAULT_LOCALE || 'zh-Hans',
      environment: process.env.NODE_ENV === 'production' ? 'production' : 'development',
      excludedDomains: [...excludedDomains],
    },
  },
  routeRules: {
    '/**': {
      headers: {
        'cache-control': 'no-store',
        'x-content-type-options': 'nosniff',
        'x-frame-options': 'DENY',
        'referrer-policy': 'strict-origin-when-cross-origin',
        'x-robots-tag': 'noindex, nofollow',
      },
    },
    '/_nuxt/**': {
      headers: {
        'cache-control': 'public, max-age=31536000, immutable',
        'x-content-type-options': 'nosniff',
      },
    },
  },
  typescript: {
    strict: true,
    typeCheck: false,
    tsConfig: {
      include: [
        '../ui/**/*',
        '../sdk/**/*',
        '../platform/**/*',
        '../domains/**/*',
      ],
    },
  },
})
