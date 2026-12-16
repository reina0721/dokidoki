import { humanizeIdentifier, translateKey, useConsoleI18n } from '~/platform/i18n'
import { normalizeSupportedLocale, type SupportedLocale } from '~/sdk'
import { shallowReactive } from 'vue'
import type { RuntimeConfigFieldSpec } from '../types/site.ts'

export type RuntimeNamespaceCategory = 'domains' | 'integrations' | 'system'

export interface RuntimeNamespaceMeta {
  readonly category: RuntimeNamespaceCategory
  readonly icon: string
}

export interface RuntimeConfigLocaleCatalog {
  readonly ownerFallback: string
  readonly unitCoins: string
  readonly unitExp: string
  readonly units: Readonly<Record<string, string>>
  readonly nsTitle: Readonly<Record<string, string>>
  readonly nsSummary: Readonly<Record<string, string>>
  readonly owners: Readonly<Record<string, string>>
  readonly groups: Readonly<Record<string, string>>
  readonly fields: Readonly<Record<string, string>>
  readonly tokens: Readonly<Record<string, string>>
}

type CatalogDictSection = 'units' | 'nsTitle' | 'nsSummary' | 'owners' | 'groups' | 'fields' | 'tokens'
type CatalogScalarKey = 'ownerFallback' | 'unitCoins' | 'unitExp'

const localeModules = import.meta.glob<{
  default?: { site?: { rcCatalog?: RuntimeConfigLocaleCatalog } }
  site?: { rcCatalog?: RuntimeConfigLocaleCatalog }
}>('../locales/*.json')

const loadedCatalogs = shallowReactive<Partial<Record<SupportedLocale, RuntimeConfigLocaleCatalog>>>({})
const loadingCatalogs = new Map<SupportedLocale, Promise<void>>()
const activeI18n = useConsoleI18n()

/**
 * Lazily loads the per-locale RuntimeConfig catalog slice from `domains/site/locales/<locale>.json`
 * so non-active locales are never eagerly bundled into the Runtime Config view.
 */
export async function loadRuntimeConfigCatalogLocale(locale: string): Promise<void> {
  const norm = normalizeSupportedLocale(locale)
  if (loadedCatalogs[norm]) return
  const existing = loadingCatalogs.get(norm)
  if (existing) return existing

  const loader = localeModules[`../locales/${norm}.json`]
  if (!loader) return

  const task = (async () => {
    const mod = await loader()
    const rc = mod?.default?.site?.rcCatalog ?? mod?.site?.rcCatalog
    if (rc) {
      loadedCatalogs[norm] = rc
    }
  })().finally(() => {
    loadingCatalogs.delete(norm)
  })

  loadingCatalogs.set(norm, task)
  return task
}

function lookupDict(section: CatalogDictSection, key: string, locale: string): string | undefined {
  const norm = normalizeSupportedLocale(locale)
  const direct = loadedCatalogs[norm]?.[section]
  if (direct && Object.prototype.hasOwnProperty.call(direct, key)) {
    return direct[key]
  }
  if (norm === activeI18n.locale.value) {
    const fullKey = `site.rcCatalog.${section}.${key}`
    const val = translateKey(fullKey)
    if (val !== fullKey) return val
  }
  const enFallback = loadedCatalogs.en?.[section]
  if (enFallback && Object.prototype.hasOwnProperty.call(enFallback, key)) {
    return enFallback[key]
  }
  return undefined
}

function lookupScalar(scalarKey: CatalogScalarKey, locale: string): string | undefined {
  const norm = normalizeSupportedLocale(locale)
  const direct = loadedCatalogs[norm]?.[scalarKey]
  if (typeof direct === 'string') return direct
  if (norm === activeI18n.locale.value) {
    const fullKey = `site.rcCatalog.${scalarKey}`
    const val = translateKey(fullKey)
    if (val !== fullKey) return val
  }
  return loadedCatalogs.en?.[scalarKey]
}

export const RUNTIME_NAMESPACE_CATALOG: Readonly<Record<string, RuntimeNamespaceMeta>> = Object.freeze({
  accounts: { category: 'domains', icon: 'shield-alert' },
  analytics: { category: 'domains', icon: 'trending-up' },
  'assets.gc': { category: 'domains', icon: 'trash' },
  auditquery: { category: 'domains', icon: 'shield-check' },
  circles: { category: 'domains', icon: 'users' },
  cocreate: { category: 'domains', icon: 'message-square' },
  danmaku: { category: 'domains', icon: 'film' },
  discovery: { category: 'domains', icon: 'sparkles' },
  federation: { category: 'domains', icon: 'globe' },
  feed: { category: 'domains', icon: 'layers' },
  growth: { category: 'domains', icon: 'award' },
  'integrations.captcha': { category: 'integrations', icon: 'shield' },
  'integrations.embedding': { category: 'integrations', icon: 'bot' },
  'integrations.geoip': { category: 'integrations', icon: 'globe' },
  'integrations.imageupload': { category: 'integrations', icon: 'image' },
  'integrations.maildelivery': { category: 'integrations', icon: 'bell' },
  'integrations.mediaproc': { category: 'integrations', icon: 'video' },
  'integrations.realname': { category: 'integrations', icon: 'user-check' },
  'integrations.releasefeed': { category: 'integrations', icon: 'download' },
  'integrations.secretreader': { category: 'integrations', icon: 'key-round' },
  'integrations.speechasr': { category: 'integrations', icon: 'file-text' },
  'integrations.translate': { category: 'integrations', icon: 'globe' },
  'integrations.videoupload': { category: 'integrations', icon: 'upload' },
  'integrations.webpush': { category: 'integrations', icon: 'bell' },
  library: { category: 'domains', icon: 'book-open' },
  moderation: { category: 'domains', icon: 'scale' },
  monetization: { category: 'domains', icon: 'coins' },
  notifications: { category: 'domains', icon: 'bell' },
  oembed: { category: 'domains', icon: 'external-link' },
  openplatform: { category: 'domains', icon: 'terminal' },
  operations: { category: 'domains', icon: 'sliders' },
  passkeys: { category: 'domains', icon: 'key' },
  pats: { category: 'domains', icon: 'key-round' },
  'platform.upload.policy': { category: 'system', icon: 'upload' },
  'platform.webpolicy': { category: 'system', icon: 'shield' },
  playgrounds: { category: 'domains', icon: 'sparkles' },
  promotions: { category: 'domains', icon: 'shopping-bag' },
  qa: { category: 'domains', icon: 'message-square' },
  relationships: { category: 'domains', icon: 'heart' },
  riskcontrol: { category: 'domains', icon: 'shield-alert' },
  search: { category: 'domains', icon: 'search' },
  'security.headers': { category: 'system', icon: 'lock' },
  storefront: { category: 'domains', icon: 'wallet' },
  studio: { category: 'domains', icon: 'video' },
  'system.async.policy': { category: 'system', icon: 'activity' },
  'system.backup.policy': { category: 'system', icon: 'archive' },
  'system.cache.policy': { category: 'system', icon: 'zap' },
  'system.migrations': { category: 'system', icon: 'arrow-right-left' },
  'system.topology': { category: 'system', icon: 'database' },
  systemupdate: { category: 'domains', icon: 'refresh-cw' },
  tags: { category: 'domains', icon: 'tag' },
  topics: { category: 'domains', icon: 'flag' },
  translation: { category: 'domains', icon: 'globe' },
  vanity: { category: 'domains', icon: 'link' },
  visualworks: { category: 'domains', icon: 'image' },
  wiki: { category: 'domains', icon: 'book-open' },
})

const UNIT_SUFFIX_RULES: ReadonlyArray<{
  readonly id: string
  readonly suffixRe: RegExp
}> = [
  { id: 'minutes', suffixRe: /(?:_minutes|Minutes)$/ },
  { id: 'seconds', suffixRe: /(?:_seconds|Seconds)$/ },
  { id: 'hours', suffixRe: /(?:_hours|Hours)$/ },
  { id: 'days', suffixRe: /(?:_days|Days)$/ },
  { id: 'ms', suffixRe: /(?:_ms|Ms)$/ },
  { id: 'bytes', suffixRe: /(?:_bytes|Bytes)$/ },
  { id: 'bps', suffixRe: /(?:_bps|Bps)$/ },
  { id: 'cents', suffixRe: /(?:_cents|Cents)$/ },
  { id: 'percent', suffixRe: /(?:_percent|Percent)$/ },
  { id: 'runes', suffixRe: /(?:_runes|Runes)$/ },
]

function splitFieldTokens(key: string): string[] {
  const leaf = key.includes('.') ? key.split('.').pop()! : key
  return leaf
    .replace(/^cfg_/, '')
    .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1_$2')
    .toLowerCase()
    .split(/[_\s-]+/)
    .filter(Boolean)
}

export function resolveNamespaceTitle(namespace: string, locale: string): string {
  const title = lookupDict('nsTitle', namespace, locale)
  if (title) return title
  return humanizeIdentifier(namespace)
}

export function resolveNamespaceSummary(namespace: string, locale: string): string {
  return lookupDict('nsSummary', namespace, locale) ?? ''
}

export function resolveNamespaceCategory(namespace: string, owner?: string): RuntimeNamespaceCategory {
  const meta = RUNTIME_NAMESPACE_CATALOG[namespace]
  if (meta) return meta.category
  if (namespace.startsWith('integrations.') || owner?.startsWith('integrations.')) return 'integrations'
  if (
    namespace.startsWith('system.')
    || namespace.startsWith('platform.')
    || namespace.startsWith('security.')
    || owner?.startsWith('system.')
  ) {
    return 'system'
  }
  return 'domains'
}

export function resolveNamespaceIcon(namespace: string): string {
  return RUNTIME_NAMESPACE_CATALOG[namespace]?.icon ?? 'sliders'
}

export function resolveOwnerLabel(owner: string | undefined, locale: string): string {
  if (!owner) {
    return lookupScalar('ownerFallback', locale) ?? 'Integration Extension'
  }
  const direct = lookupDict('owners', owner, locale)
  if (direct) return direct
  if (owner.startsWith('integrations.')) {
    const sub = owner.slice('integrations.'.length)
    const nsTitle = lookupDict('nsTitle', `integrations.${sub}`, locale)
    if (nsTitle) return nsTitle
  }
  return humanizeIdentifier(owner)
}

export function resolveGroupLabel(group: string | undefined, locale: string, fallbackGeneral: string): string {
  if (!group) return fallbackGeneral
  const norm = group.trim().toLowerCase()
  const label = lookupDict('groups', norm, locale)
  if (label) return label
  return humanizeIdentifier(group)
}

export function detectFieldUnit(field: Pick<RuntimeConfigFieldSpec, 'key' | 'type'>, locale: string): string {
  if (field.type !== 'int' && field.type !== 'float') return ''
  const leaf = field.key.includes('.') ? field.key.split('.').pop()! : field.key
  for (const item of UNIT_SUFFIX_RULES) {
    if (item.suffixRe.test(leaf)) {
      return lookupDict('units', item.id, locale) ?? ''
    }
  }
  if (/(?:Coins|_coins)$/.test(leaf)) {
    return lookupScalar('unitCoins', locale) ?? 'coins'
  }
  if (/(?:Exp|ExpReward|_exp)$/.test(leaf)) {
    return lookupScalar('unitExp', locale) ?? 'EXP'
  }
  return ''
}

export function resolveFieldTitle(
  namespace: string,
  field: Pick<RuntimeConfigFieldSpec, 'key' | 'type'>,
  locale: string,
): string {
  const normLoc = normalizeSupportedLocale(locale)
  const leaf = field.key.includes('.') ? field.key.split('.').pop()! : field.key
  const scopedExact = lookupDict('fields', `${namespace}.${leaf}`, normLoc) ?? lookupDict('fields', leaf, normLoc)
  if (scopedExact) return scopedExact

  if (normLoc === 'en') {
    return humanizeIdentifier(leaf)
  }

  let stripped = leaf
  for (const item of UNIT_SUFFIX_RULES) {
    if (item.suffixRe.test(stripped)) {
      stripped = stripped.replace(item.suffixRe, '')
      break
    }
  }
  stripped = stripped.replace(/(?:TTL|Ttl)$/, 'Expiry')

  const tokens = splitFieldTokens(stripped)
  if (tokens.length === 0) return humanizeIdentifier(leaf)

  const sep = normLoc === 'ko' ? ' ' : ''
  const parts: string[] = []

  for (let i = 0; i < tokens.length; i++) {
    const cur = tokens[i]!
    const next = tokens[i + 1]
    const pair = next ? `${cur}_${next}` : ''
    if (pair) {
      const pairText = lookupDict('tokens', pair, normLoc)
      if (pairText !== undefined) {
        parts.push(pairText || humanizeIdentifier(pair))
        i += 1
        continue
      }
    }
    const mapped = lookupDict('tokens', cur, normLoc)
    if (mapped !== undefined) {
      if (mapped) parts.push(mapped)
    } else {
      parts.push(humanizeIdentifier(cur))
    }
  }

  const joined = parts.join(sep).replace(/\s+/g, ' ').trim()
  return joined || humanizeIdentifier(leaf)
}
