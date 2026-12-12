import crypto from 'node:crypto'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { SUPPORTED_LOCALES } from '@dokidoki/contracts'
import { addTemplate, defineNuxtModule, getLayerDirectories, updateTemplates } from '@nuxt/kit'

type NuxtInstance = Parameters<typeof getLayerDirectories>[0]

export interface DokiDokiKitOptions {
  hostProfile: 'console' | 'web'
}

interface DiscoveredManifest {
  name: string
  filePath: string
  kind: 'domain' | 'platform'
}

interface DiscoveredLocale {
  namespace: string
  locale: string
  filePath: string
}

function scanLayerMetadata(nuxt: NuxtInstance): {
  manifests: DiscoveredManifest[]
  locales: DiscoveredLocale[]
  localeDirs: string[]
} {
  const layerDirs = getLayerDirectories(nuxt)
  const manifests: DiscoveredManifest[] = []
  const locales: DiscoveredLocale[] = []
  const localeDirs: string[] = []
  const seenManifestFiles = new Set<string>()
  const seenLocaleKeys = new Set<string>()
  const seenLocaleDirs = new Set<string>()

  for (const layer of layerDirs) {
    const rootDir = layer.root
    const normalized = rootDir.replaceAll('\\', '/')
    const manifestPath = path.join(rootDir, 'extension.manifest.ts')

    if (fs.existsSync(manifestPath) && !seenManifestFiles.has(manifestPath)) {
      seenManifestFiles.add(manifestPath)
      const name = path.basename(rootDir)
      const kind = normalized.includes('/layers/domains/') ? 'domain' : 'platform'
      manifests.push({ name, filePath: manifestPath, kind })
    }

    const localesDir = path.join(rootDir, 'locales')
    if (fs.existsSync(localesDir)) {
      if (!seenLocaleDirs.has(localesDir)) {
        seenLocaleDirs.add(localesDir)
        localeDirs.push(localesDir)
      }
      const namespace = path.basename(rootDir)
      for (const locale of SUPPORTED_LOCALES) {
        const localeFile = path.join(localesDir, `${locale}.json`)
        const key = `${namespace}:${locale}`
        if (fs.existsSync(localeFile) && !seenLocaleKeys.has(key)) {
          seenLocaleKeys.add(key)
          locales.push({ namespace, locale, filePath: localeFile })
        }
      }
    }
  }

  manifests.sort((a, b) => a.name.localeCompare(b.name))
  locales.sort((a, b) => `${a.namespace}:${a.locale}`.localeCompare(`${b.namespace}:${b.locale}`))
  return { manifests, locales, localeDirs }
}

function resolveRealModuleSrcDir(): string | null {
  try {
    return fs.realpathSync(path.dirname(fileURLToPath(import.meta.url)))
  } catch {
    return null
  }
}

function hashFile(filePath: string): string | null {
  try {
    return crypto.createHash('sha256').update(fs.readFileSync(filePath)).digest('hex')
  } catch {
    return null
  }
}

function snapshotModuleHashes(dir: string | null): Map<string, string> {
  const out = new Map<string, string>()
  if (!dir || !fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (!entry.isFile()) continue
    const full = path.join(dir, entry.name)
    const digest = hashFile(full)
    if (digest) out.set(full.replaceAll('\\', '/'), digest)
  }
  return out
}

export default defineNuxtModule<DokiDokiKitOptions>({
  meta: {
    name: '@dokidoki/nuxt-kit',
    configKey: 'dokidokiKit',
  },
  defaults: {
    hostProfile: 'console',
  },
  setup(options, nuxt) {
    // 1. Register @material/web md-* custom elements & transpile vue-directive-ripple (?inline CSS)
    nuxt.options.build = nuxt.options.build || {}
    nuxt.options.build.transpile = nuxt.options.build.transpile || []
    if (!nuxt.options.build.transpile.includes('vue-directive-ripple')) {
      nuxt.options.build.transpile.push('vue-directive-ripple')
    }
    nuxt.options.vue = nuxt.options.vue || {}
    nuxt.options.vue.compilerOptions = nuxt.options.vue.compilerOptions || {}
    const prevIsCustomElement = nuxt.options.vue.compilerOptions.isCustomElement
    nuxt.options.vue.compilerOptions.isCustomElement = (tag: string) =>
      tag.startsWith('md-') || (prevIsCustomElement ? prevIsCustomElement(tag) : false)

    // 2. Discover enabled layer manifests & locale bundles across explicitly extended layers
    const initialScan = scanLayerMetadata(nuxt)

    // Watch realpath module sources & layer locales directories (never exact manifest files,
    // which would trigger spurious soft restarts on Compose Watch initial_sync mtime updates).
    nuxt.options.watch = nuxt.options.watch || []
    const moduleSrcDir = resolveRealModuleSrcDir()
    const watchCandidates = [
      ...(moduleSrcDir ? [moduleSrcDir] : []),
      ...initialScan.localeDirs,
    ]
    for (const candidate of watchCandidates) {
      if (!nuxt.options.watch.includes(candidate)) {
        nuxt.options.watch.push(candidate)
      }
    }

    const moduleHashes = snapshotModuleHashes(moduleSrcDir)
    const localeDirPrefixes = initialScan.localeDirs.map(dir => `${path.resolve(dir).replaceAll('\\', '/')}/`)
    const moduleSrcPrefix = moduleSrcDir ? `${path.resolve(moduleSrcDir).replaceAll('\\', '/')}/` : null

    nuxt.hook('builder:watch', async (event, relativePath) => {
      const changedPath = path.resolve(nuxt.options.srcDir, relativePath).replaceAll('\\', '/')
      if (moduleSrcPrefix && changedPath.startsWith(moduleSrcPrefix)) {
        const nextHash = hashFile(changedPath)
        const prevHash = moduleHashes.get(changedPath) ?? null
        if (nextHash === prevHash) return
        if (nextHash) moduleHashes.set(changedPath, nextHash)
        else moduleHashes.delete(changedPath)
        await nuxt.callHook('restart', { hard: true })
        return
      }
      if (event !== 'add' && event !== 'unlink') return
      const isLocaleFile =
        changedPath.endsWith('.json') && localeDirPrefixes.some(prefix => changedPath.startsWith(prefix))
      if (isLocaleFile) {
        await updateTemplates({
          filter: template => template.filename === 'dokidoki-extensions.mjs',
        })
      }
    })

    // 3. Emit typed virtual extension & lazy locale registry (#dokidoki/extensions)
    const manifestTemplate = addTemplate({
      filename: 'dokidoki-extensions.mjs',
      write: true,
      getContents: () => {
        const { manifests: discoveredManifests, locales: discoveredLocales } = scanLayerMetadata(nuxt)
        const imports = discoveredManifests
          .map((m, idx) => `import manifest_${idx} from ${JSON.stringify(m.filePath.replaceAll('\\', '/'))}`)
          .join('\n')

        const list = discoveredManifests.map((_, idx) => `manifest_${idx}`).join(', ')

        const byLocale: Record<string, string[]> = {}
        for (const loc of SUPPORTED_LOCALES) byLocale[loc] = []
        for (const entry of discoveredLocales) {
          byLocale[entry.locale]?.push(
            `  ${JSON.stringify(entry.namespace)}: () => import(${JSON.stringify(entry.filePath.replaceAll('\\', '/'))}).then(m => m.default ?? m)`,
          )
        }

        const localeMap = SUPPORTED_LOCALES.map(
          loc => `  ${JSON.stringify(loc)}: {\n${byLocale[loc]!.join(',\n')}\n  }`,
        ).join(',\n')

        return [
          imports,
          '',
          `export const hostProfile = ${JSON.stringify(options.hostProfile)}`,
          `export const enabledExtensions = [${list}]`,
          `export const domainLocaleLoaders = {\n${localeMap}\n}`,
          '',
        ].join('\n')
      },
    })

    addTemplate({
      filename: 'dokidoki-extensions.d.ts',
      write: true,
      getContents: () => `declare module '#dokidoki/extensions' {
  import type { ExtensionManifest, HostProfile, SupportedLocale } from '@dokidoki/contracts'
  export const hostProfile: HostProfile
  export const enabledExtensions: readonly ExtensionManifest[]
  export const domainLocaleLoaders: Record<SupportedLocale, Record<string, () => Promise<Record<string, unknown>>>>
}
`,
    })

    nuxt.options.alias = nuxt.options.alias || {}
    nuxt.options.alias['#dokidoki/extensions'] = manifestTemplate.dst

    // 4. Configure Vite 8 / Rolldown chunk isolation per domain layer
    const enabledDomainNames = initialScan.manifests
      .filter(m => m.kind === 'domain')
      .map(m => m.name)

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
        test: new RegExp(`[\\\\/]layers[\\\\/]domains[\\\\/]${domainName}[\\\\/]`),
        priority: 20,
      }))

      buildAny.rolldownOptions.output.chunkFileNames = '_nuxt/[name]-[hash].js'
      buildAny.rolldownOptions.output.codeSplitting = {
        ...buildAny.rolldownOptions.output.codeSplitting,
        groups: [
          ...prevGroups,
          {
            name: 'vendor-framework',
            test: /[\\/]node_modules[\\/](?:vue|@vue|vue-router|pinia|nuxt|@nuxt|ofetch|zod|lucide-vue-next|dompurify|vue-directive-ripple|@material[\\/]material-color-utilities)[\\/]/,
            priority: 45,
          },
          {
            name: 'vendor-material-web',
            test: /[\\/]node_modules[\\/]@material[\\/]web[\\/]/,
            priority: 40,
          },
          {
            name: 'vendor-reka-ui',
            test: /[\\/]node_modules[\\/]reka-ui[\\/]/,
            priority: 40,
          },
          {
            name: 'vendor-tanstack',
            test: /[\\/]node_modules[\\/]@tanstack[\\/]/,
            priority: 40,
          },
          {
            name: 'dk-ui',
            test: /[\\/]packages[\\/]ui[\\/]/,
            priority: 35,
          },
          ...domainGroups,
        ],
      }
    })
  },
})
