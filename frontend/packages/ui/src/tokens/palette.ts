import type {
  AccountPreferenceMirror,
  BootPreferenceSnapshot,
  ConsolePreferenceStorageV2,
  PendingPreferenceSync,
  SupportedLocale,
  UserVisualSettings,
  VisualSettingKey,
  WorkbenchDevicePreferences,
} from '@dokidoki/contracts'
import { argbFromHex, hexFromArgb, themeFromSourceColor, TonalPalette } from '@material/material-color-utilities'

export const PREFERENCE_STORAGE_KEY = 'dokidoki:console:prefs:v2'
export const PREFERENCE_COOKIE_KEY = 'dk_console_prefs'
const LEGACY_PREFERENCE_COOKIE_KEY = 'dk_prefs'
export const THEME_STORAGE_KEY = 'dokidoki:console:theme'
const LEGACY_GUEST_THEME_STORAGE_KEY = THEME_STORAGE_KEY + ':guest'
const LEGACY_LOCALE_STORAGE_KEY = 'dokidoki:console:locale'
const MAX_CACHED_ACCOUNTS = 5
const MAX_TABLE_PAGE_SIZES = 32
const SUPPORTED_LOCALE_SET = new Set<string>(['en', 'zh-Hans', 'zh-Hant', 'ja', 'ko'])

export const PRESET_THEME_SEEDS = [
  { id: 'sakura', label: 'Sakura Pink', hex: '#f06e8e' },
  { id: 'sky', label: 'Sky Blue', hex: '#3b82f6' },
  { id: 'mint', label: 'Mint Teal', hex: '#14b8a6' },
  { id: 'iris', label: 'Iris Violet', hex: '#6366f1' },
  { id: 'amber', label: 'Warm Amber', hex: '#d97706' },
] as const

const VALID_VISUAL_KEYS = new Set<string>([
  'locale',
  'timezone',
  'unitSystem',
  'reducedMotion',
  'themeType',
  'themeColor',
  'themeColorCustom',
  'coloredSidebar',
  'dataSaverMode',
  'sharpAppearanceMode',
  'flatAppearanceMode',
])

export function normalizeHexColor(raw?: string | null, fallback = '#f06e8e'): string {
  if (!raw) return fallback
  const trimmed = raw.trim()
  if (/^#[0-9a-f]{6}$/i.test(trimmed)) return trimmed
  const preset = PRESET_THEME_SEEDS.find(p => p.id === trimmed.toLowerCase())
  return preset ? preset.hex : fallback
}

export function generateMd3Tokens(seedHex: string, isDark: boolean): Record<string, string> {
  return schemeTokens(themeFromSourceColor(argbFromHex(normalizeHexColor(seedHex))), isDark)
}

function schemeTokens(theme: ReturnType<typeof themeFromSourceColor>, isDark: boolean): Record<string, string> {
  const scheme = isDark ? theme.schemes.dark : theme.schemes.light
  const neutral = TonalPalette.fromHueAndChroma(theme.palettes.neutral.hue, 1.5)

  const tokens: Record<string, string> = {}
  for (const [key, argb] of Object.entries(scheme.toJSON())) {
    const kebab = key.replace(/([a-z0-9])([A-Z])/g, '$1-$2').toLowerCase()
    tokens[`--md-sys-color-${kebab}`] = hexFromArgb(argb as number)
  }

  // Ordered from the lowest to the highest Material container role.
  const roles = ['-lowest', '-low', '', '-high', '-highest']
  const tones = isDark ? [4, 10, 12, 17, 22] : [100, 96, 94, 92, 90]
  roles.forEach((role, index) => {
    tokens[`--md-sys-color-surface-container${role}`] = hexFromArgb(neutral.tone(tones[index]!))
  })

  const tone = (value: number) => hexFromArgb(neutral.tone(value))
  for (const [role, value] of Object.entries({
    surface: isDark ? 10 : 98, background: isDark ? 10 : 98,
    'on-surface': isDark ? 93 : 12, 'on-background': isDark ? 93 : 12,
    'surface-variant': isDark ? 23 : 92, 'on-surface-variant': isDark ? 78 : 33,
    'secondary-container': isDark ? 25 : 91, 'on-secondary-container': isDark ? 91 : 23,
    'outline-variant': isDark ? 31 : 81, outline: isDark ? 63 : 46,
  })) tokens[`--md-sys-color-${role}`] = tone(value)
  return tokens
}

export function resolveEffectiveDarkMode(themeType: 'system' | 'light' | 'dark'): boolean {
  if (themeType === 'dark') return true
  if (themeType === 'light') return false
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  return false
}

export function resolveSystemReducedMotion(): boolean {
  if (typeof window !== 'undefined' && typeof window.matchMedia === 'function') {
    try {
      return window.matchMedia('(prefers-reduced-motion: reduce)').matches
    } catch {
      return false
    }
  }
  return false
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function normalizeStoredLocale(raw: unknown): SupportedLocale | undefined {
  if (typeof raw !== 'string') return undefined
  const trimmed = raw.trim()
  if (SUPPORTED_LOCALE_SET.has(trimmed)) return trimmed as SupportedLocale
  const lower = trimmed.toLowerCase().replaceAll('_', '-')
  if (lower.startsWith('zh-hant') || lower.startsWith('zh-tw') || lower.startsWith('zh-hk') || lower.startsWith('zh-mo')) {
    return 'zh-Hant'
  }
  if (lower.startsWith('zh')) return 'zh-Hans'
  if (lower.startsWith('ja')) return 'ja'
  if (lower.startsWith('ko')) return 'ko'
  if (lower.startsWith('en')) return 'en'
  return undefined
}

function sanitizeVisualPartial(raw: unknown): Partial<UserVisualSettings> {
  if (!isRecord(raw)) return {}
  const out: Record<string, unknown> = {}
  const { themeType, themeColor, themeColorCustom, seed, locale, unitSystem, timezone } = raw
  if (themeType === 'system' || themeType === 'light' || themeType === 'dark') out.themeType = themeType
  if (typeof themeColor === 'string' && themeColor.trim()) {
    out.themeColor = normalizeHexColor(themeColor)
  } else if (typeof seed === 'string' && seed.trim()) {
    out.themeColor = normalizeHexColor(seed)
  }
  if (typeof themeColorCustom === 'string') {
    const trimmed = themeColorCustom.trim()
    if (trimmed === '' || /^#[0-9a-f]{6}$/i.test(trimmed)) out.themeColorCustom = trimmed
  }
  const normalizedLocale = normalizeStoredLocale(locale)
  if (normalizedLocale) out.locale = normalizedLocale
  if (typeof timezone === 'string' && timezone.trim()) out.timezone = timezone.trim()
  if (unitSystem === 'metric' || unitSystem === 'imperial') out.unitSystem = unitSystem
  for (const key of ['sharpAppearanceMode', 'flatAppearanceMode', 'coloredSidebar', 'reducedMotion', 'dataSaverMode'] as const) {
    if (typeof raw[key] === 'boolean') out[key] = raw[key]
  }
  return out as Partial<UserVisualSettings>
}

function sanitizeExplicitFields(raw: unknown): VisualSettingKey[] {
  if (!Array.isArray(raw)) return []
  const seen = new Set<VisualSettingKey>()
  for (const item of raw) {
    if (typeof item === 'string' && VALID_VISUAL_KEYS.has(item)) {
      seen.add(item as VisualSettingKey)
    }
  }
  return [...seen]
}

function sanitizeWorkbench(raw: unknown): WorkbenchDevicePreferences {
  if (!isRecord(raw)) return { sidebarCollapsed: false, tablePageSizes: {} }
  const tablePageSizes: Record<string, number> = {}
  if (isRecord(raw.tablePageSizes)) {
    const entries = Object.entries(raw.tablePageSizes)
      .filter(([routePath, size]) => routePath.startsWith('/') && typeof size === 'number' && Number.isInteger(size) && size >= 5 && size <= 200)
      .slice(-MAX_TABLE_PAGE_SIZES)
    for (const [routePath, size] of entries) {
      tablePageSizes[routePath] = size as number
    }
  }
  return {
    sidebarCollapsed: raw.sidebarCollapsed === true,
    tablePageSizes,
  }
}

function sanitizeTokenMap(raw: unknown): Record<string, string> | undefined {
  if (!isRecord(raw)) return undefined
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(raw)) {
    if (/^--md-sys-color-[a-z-]+$/.test(k) && typeof v === 'string' && /^#[0-9a-f]{6}$/i.test(v)) {
      out[k] = v
    }
  }
  return Object.keys(out).length ? out : undefined
}

function sanitizeBootSnapshot(raw: unknown): Partial<BootPreferenceSnapshot> {
  if (!isRecord(raw)) return {}
  const base = sanitizeVisualPartial(raw)
  const ownerAccountId = typeof raw.ownerAccountId === 'string' && raw.ownerAccountId.trim()
    ? raw.ownerAccountId.trim()
    : raw.ownerAccountId === null
      ? null
      : undefined
  const light = sanitizeTokenMap(raw.light)
  const dark = sanitizeTokenMap(raw.dark)
  return {
    ...base,
    ...(ownerAccountId !== undefined ? { ownerAccountId } : {}),
    ...(typeof raw.sidebarCollapsed === 'boolean' ? { sidebarCollapsed: raw.sidebarCollapsed } : {}),
    ...(typeof raw.seed === 'string' && /^#[0-9a-f]{6}$/i.test(raw.seed) ? { seed: raw.seed } : {}),
    ...(raw.paletteVersion === 2 && light && dark ? { paletteVersion: 2 as const, light, dark } : {}),
  }
}

function sanitizePendingSync(raw: unknown): PendingPreferenceSync | null {
  if (!isRecord(raw) || typeof raw.accountId !== 'string' || !raw.accountId.trim()) return null
  const patch = sanitizeVisualPartial(raw.patch)
  if (!Object.keys(patch).length) return null
  return {
    accountId: raw.accountId.trim(),
    patch,
    updatedAt: typeof raw.updatedAt === 'number' ? raw.updatedAt : Date.now(),
  }
}

function emptyStorage(): ConsolePreferenceStorageV2 {
  return {
    schemaVersion: 2,
    active: {},
    guest: { values: {}, explicitFields: [], updatedAt: 0 },
    accounts: {},
    workbench: { sidebarCollapsed: false, tablePageSizes: {} },
    pendingSync: null,
  }
}

function readRawJson(key: string): Record<string, unknown> | null {
  if (typeof localStorage === 'undefined') return null
  try {
    const text = localStorage.getItem(key)
    if (!text) return null
    const parsed: unknown = JSON.parse(text)
    return isRecord(parsed) ? parsed : null
  } catch {
    return null
  }
}

function readLegacyLocale(): SupportedLocale | undefined {
  if (typeof localStorage === 'undefined') return undefined
  try {
    return normalizeStoredLocale(localStorage.getItem(LEGACY_LOCALE_STORAGE_KEY))
  } catch {
    return undefined
  }
}

function migrateLegacyStorage(): ConsolePreferenceStorageV2 {
  const legacyActive = readRawJson(THEME_STORAGE_KEY)
  const legacyGuest = readRawJson(LEGACY_GUEST_THEME_STORAGE_KEY)
  const legacyLocale = readLegacyLocale()

  if (!legacyActive && !legacyGuest && !legacyLocale) return emptyStorage()

  const accounts: Record<string, AccountPreferenceMirror> = {}
  let guestValues: Partial<UserVisualSettings>
  let activeSnapshot: Partial<BootPreferenceSnapshot>
  const now = Date.now()

  const activeAccountId = typeof legacyActive?.accountId === 'string' && legacyActive.accountId.trim()
    ? legacyActive.accountId.trim()
    : null

  if (activeAccountId && legacyActive) {
    const accValues = sanitizeVisualPartial(legacyActive)
    accounts[activeAccountId] = { values: accValues, updatedAt: now }
    activeSnapshot = { ...sanitizeBootSnapshot(legacyActive), ownerAccountId: activeAccountId }
    guestValues = sanitizeVisualPartial(legacyGuest)
    if (legacyLocale && !guestValues.locale) {
      guestValues = { ...guestValues, locale: legacyLocale }
    }
  } else {
    guestValues = sanitizeVisualPartial(legacyActive ?? legacyGuest)
    if (legacyLocale && !guestValues.locale) {
      guestValues = { ...guestValues, locale: legacyLocale }
    }
    activeSnapshot = {
      ...sanitizeBootSnapshot(legacyActive ?? legacyGuest),
      ...guestValues,
      ownerAccountId: null,
    }
  }

  return {
    schemaVersion: 2,
    active: activeSnapshot,
    guest: {
      values: guestValues,
      explicitFields: Object.keys(guestValues) as VisualSettingKey[],
      updatedAt: Object.keys(guestValues).length ? now : 0,
    },
    accounts,
    workbench: { sidebarCollapsed: false, tablePageSizes: {} },
  }
}

function pruneAccountsLru(
  accounts: Readonly<Record<string, AccountPreferenceMirror>>,
): Record<string, AccountPreferenceMirror> {
  const entries = Object.entries(accounts)
    .filter(([id, entry]) => Boolean(id.trim()) && isRecord(entry))
    .toSorted(([, a], [, b]) => (b.updatedAt || 0) - (a.updatedAt || 0))
    .slice(0, MAX_CACHED_ACCOUNTS)
  const out: Record<string, AccountPreferenceMirror> = {}
  for (const [id, entry] of entries) {
    out[id] = {
      values: sanitizeVisualPartial(entry.values),
      updatedAt: typeof entry.updatedAt === 'number' ? entry.updatedAt : 0,
    }
  }
  return out
}

function writePreferenceCookie(snapshot: Partial<BootPreferenceSnapshot>): void {
  if (typeof document === 'undefined') return
  try {
    const payload = JSON.stringify({
      l: snapshot.locale ?? 'zh-Hans',
      t: snapshot.themeType ?? 'system',
      tz: snapshot.timezone ?? 'UTC',
    })
    const secure = typeof location !== 'undefined' && location.protocol === 'https:' ? '; Secure' : ''
    document.cookie = `${PREFERENCE_COOKIE_KEY}=${encodeURIComponent(payload)}; Path=/; Max-Age=31536000; SameSite=Lax${secure}`
    if (document.cookie.includes(`${LEGACY_PREFERENCE_COOKIE_KEY}=`)) {
      document.cookie = `${LEGACY_PREFERENCE_COOKIE_KEY}=; Path=/; Max-Age=0; SameSite=Lax`
    }
  } catch {
    // Ignore restricted cookie contexts
  }
}

export function readPreferenceStorage(): ConsolePreferenceStorageV2 {
  const v2 = readRawJson(PREFERENCE_STORAGE_KEY)
  if (!v2 || v2.schemaVersion !== 2) {
    return migrateLegacyStorage()
  }
  const guestRaw = isRecord(v2.guest) ? v2.guest : {}
  const guestValues = sanitizeVisualPartial(guestRaw.values)
  const explicitFields = sanitizeExplicitFields(guestRaw.explicitFields)
  const rawAccounts = isRecord(v2.accounts) ? (v2.accounts as Record<string, AccountPreferenceMirror>) : {}

  return {
    schemaVersion: 2,
    active: sanitizeBootSnapshot(v2.active),
    guest: {
      values: guestValues,
      explicitFields: explicitFields.length ? explicitFields : (Object.keys(guestValues) as VisualSettingKey[]),
      updatedAt: typeof guestRaw.updatedAt === 'number' ? guestRaw.updatedAt : 0,
    },
    accounts: pruneAccountsLru(rawAccounts),
    workbench: sanitizeWorkbench(v2.workbench),
    pendingSync: sanitizePendingSync(v2.pendingSync),
  }
}

export function writePreferenceStorage(storage: ConsolePreferenceStorageV2): void {
  const bounded: ConsolePreferenceStorageV2 = {
    schemaVersion: 2,
    active: sanitizeBootSnapshot(storage.active),
    guest: {
      values: sanitizeVisualPartial(storage.guest.values),
      explicitFields: sanitizeExplicitFields(storage.guest.explicitFields),
      updatedAt: storage.guest.updatedAt || 0,
    },
    accounts: pruneAccountsLru(storage.accounts),
    workbench: sanitizeWorkbench(storage.workbench),
    pendingSync: sanitizePendingSync(storage.pendingSync),
  }

  if (typeof localStorage !== 'undefined') {
    try {
      localStorage.setItem(PREFERENCE_STORAGE_KEY, JSON.stringify(bounded))
      localStorage.removeItem?.(THEME_STORAGE_KEY)
      localStorage.removeItem?.(LEGACY_GUEST_THEME_STORAGE_KEY)
      localStorage.removeItem?.(LEGACY_LOCALE_STORAGE_KEY)
    } catch {
      // Ignore restricted storage contexts
    }
  }
  writePreferenceCookie(bounded.active)
}

export function readWorkbenchPreferences(): WorkbenchDevicePreferences {
  return readPreferenceStorage().workbench
}

export function updateWorkbenchPreferences(patch: {
  sidebarCollapsed?: boolean
  tablePageSizes?: Readonly<Record<string, number>>
}): WorkbenchDevicePreferences {
  const storage = readPreferenceStorage()
  const nextTableSizes = patch.tablePageSizes
    ? { ...storage.workbench.tablePageSizes, ...patch.tablePageSizes }
    : { ...storage.workbench.tablePageSizes }
  const nextWorkbench = sanitizeWorkbench({
    sidebarCollapsed: patch.sidebarCollapsed ?? storage.workbench.sidebarCollapsed,
    tablePageSizes: nextTableSizes,
  })
  const nextStorage: ConsolePreferenceStorageV2 = {
    ...storage,
    active: {
      ...storage.active,
      sidebarCollapsed: nextWorkbench.sidebarCollapsed,
    },
    workbench: nextWorkbench,
  }
  writePreferenceStorage(nextStorage)
  if (typeof document !== 'undefined') {
    document.documentElement.dataset.sidebarCollapsed = nextWorkbench.sidebarCollapsed ? 'true' : 'false'
  }
  return nextWorkbench
}

export function readPendingPreferenceSync(accountId: string): Partial<UserVisualSettings> | null {
  const pending = readPreferenceStorage().pendingSync
  if (!pending || pending.accountId !== accountId) return null
  return Object.keys(pending.patch).length ? pending.patch : null
}

export function writePendingPreferenceSync(
  accountId: string,
  patch: Partial<UserVisualSettings> | null,
): void {
  const storage = readPreferenceStorage()
  const sanitized = patch ? sanitizeVisualPartial(patch) : null
  const nextPending: PendingPreferenceSync | null = sanitized && Object.keys(sanitized).length
    ? { accountId, patch: sanitized, updatedAt: Date.now() }
    : null
  const nextActive = nextPending && storage.active.ownerAccountId === accountId
    ? { ...storage.active, ...nextPending.patch }
    : storage.active
  writePreferenceStorage({
    ...storage,
    active: nextActive,
    pendingSync: nextPending,
  })
}

export function readVisualSettingsMirror(accountId?: string | null): Partial<UserVisualSettings> {
  const storage = readPreferenceStorage()
  if (accountId === undefined) {
    const active = sanitizeVisualPartial(storage.active)
    return Object.keys(active).length ? active : storage.guest.values
  }
  if (accountId === null) {
    return storage.guest.values
  }
  const cached = storage.accounts[accountId]?.values
  if (cached && Object.keys(cached).length) return cached
  if (storage.active.ownerAccountId === accountId) {
    return sanitizeVisualPartial(storage.active)
  }
  return {}
}

export interface ApplyVisualSettingsOptions {
  accountId?: string | null
  persist?: boolean
  systemReducedMotion?: boolean
  explicitGuestFields?: readonly VisualSettingKey[]
  updateGuest?: boolean
  guestValues?: Partial<UserVisualSettings>
}

export function applyVisualSettingsToDocument(
  settings: Partial<UserVisualSettings>,
  {
    accountId = null,
    persist = true,
    systemReducedMotion,
    explicitGuestFields,
    updateGuest = false,
    guestValues,
  }: ApplyVisualSettingsOptions = {},
): void {
  const themeType = settings.themeType ?? 'system'
  const isDark = resolveEffectiveDarkMode(themeType)
  const effectiveReducedMotion = Boolean(settings.reducedMotion) || (systemReducedMotion ?? resolveSystemReducedMotion())
  const seed = normalizeHexColor(settings.themeColorCustom || settings.themeColor, '#f06e8e')
  const theme = themeFromSourceColor(argbFromHex(seed))
  const tokens = schemeTokens(theme, isDark)

  if (typeof document !== 'undefined') {
    const root = document.documentElement
    for (const [k, v] of Object.entries(tokens)) {
      root.style.setProperty(k, v)
    }
    root.dataset.theme = isDark ? 'dark' : 'light'
    root.dataset.sharp = settings.sharpAppearanceMode ? 'true' : 'false'
    root.dataset.flat = settings.flatAppearanceMode ? 'true' : 'false'
    root.dataset.coloredSidebar = settings.coloredSidebar ? 'true' : 'false'
    root.dataset.reducedMotion = effectiveReducedMotion ? 'true' : 'false'
    root.style.colorScheme = isDark ? 'dark' : 'light'
  }

  if (!persist) return

  const storage = readPreferenceStorage()
  const now = Date.now()
  const sanitized = sanitizeVisualPartial(settings)
  const light = isDark ? schemeTokens(theme, false) : tokens
  const dark = isDark ? tokens : schemeTokens(theme, true)

  const nextActive: Partial<BootPreferenceSnapshot> = {
    ...sanitized,
    themeType,
    ownerAccountId: accountId ?? null,
    sidebarCollapsed: storage.workbench.sidebarCollapsed,
    seed,
    paletteVersion: 2,
    light,
    dark,
  }

  const nextAccounts: Record<string, AccountPreferenceMirror> = { ...storage.accounts }
  let nextGuest = storage.guest

  if (accountId) {
    nextAccounts[accountId] = { values: sanitized, updatedAt: now }
  }
  if (!accountId || updateGuest) {
    const mergedGuestValues = guestValues ? sanitizeVisualPartial(guestValues) : { ...storage.guest.values, ...sanitized }
    const mergedExplicit = explicitGuestFields
      ? [...new Set([...storage.guest.explicitFields, ...explicitGuestFields])]
      : storage.guest.explicitFields
    nextGuest = {
      values: mergedGuestValues,
      explicitFields: mergedExplicit,
      updatedAt: now,
    }
  }

  writePreferenceStorage({
    schemaVersion: 2,
    active: nextActive,
    guest: nextGuest,
    accounts: nextAccounts,
    workbench: storage.workbench,
    pendingSync: storage.pendingSync,
  })
}

/** Applies the saved scheme, locale, accessibility and sidebar geometry before the console renders its first frame. */
export function getThemeHydrationInlineScript(): string {
  return `(function () {
  var root = document.documentElement, cfg = {}, sidebarCollapsed = false;
  root.dataset.booting = 'true';
  try {
    var v2 = JSON.parse(localStorage.getItem(${JSON.stringify(PREFERENCE_STORAGE_KEY)}) || 'null');
    if (v2 && v2.schemaVersion === 2 && v2.active && typeof v2.active === 'object') {
      cfg = Object.assign({}, v2.active);
      if (v2.pendingSync && v2.pendingSync.patch && v2.pendingSync.accountId && v2.pendingSync.accountId === cfg.ownerAccountId) {
        Object.assign(cfg, v2.pendingSync.patch);
      }
      sidebarCollapsed = !!(v2.workbench && v2.workbench.sidebarCollapsed === true) || cfg.sidebarCollapsed === true;
    } else {
      cfg = JSON.parse(localStorage.getItem(${JSON.stringify(THEME_STORAGE_KEY)}) || 'null') || {};
      var legacyLocale = localStorage.getItem(${JSON.stringify(LEGACY_LOCALE_STORAGE_KEY)});
      if (!cfg.locale && legacyLocale) cfg.locale = legacyLocale;
    }
  } catch (_) {}
  var supported = { en: 1, 'zh-Hans': 1, 'zh-Hant': 1, ja: 1, ko: 1 };
  function pickLang(raw) {
    if (!raw) return '';
    var s = String(raw).trim().toLowerCase().replace(/_/g, '-');
    if (s.indexOf('zh-hant') === 0 || s.indexOf('zh-tw') === 0 || s.indexOf('zh-hk') === 0 || s.indexOf('zh-mo') === 0) return 'zh-Hant';
    if (s.indexOf('zh') === 0) return 'zh-Hans';
    if (s.indexOf('ja') === 0) return 'ja';
    if (s.indexOf('ko') === 0) return 'ko';
    if (s.indexOf('en') === 0) return 'en';
    return '';
  }
  var lang = supported[cfg.locale] ? cfg.locale : '';
  if (!lang && typeof navigator !== 'undefined') {
    var list = Array.isArray(navigator.languages) ? navigator.languages : (navigator.language ? [navigator.language] : []);
    for (var i = 0; i < list.length && !lang; i++) lang = pickLang(list[i]);
  }
  root.lang = lang || 'zh-Hans';
  var dark = cfg.themeType === 'dark' || (cfg.themeType !== 'light' && window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
  var mode = dark ? 'dark' : 'light';
  var sysReduce = !!(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
  root.style.colorScheme = root.dataset.theme = mode;
  root.dataset.sharp = String(cfg.sharpAppearanceMode === true);
  root.dataset.flat = String(cfg.flatAppearanceMode === true);
  root.dataset.coloredSidebar = String(cfg.coloredSidebar === true);
  root.dataset.reducedMotion = String(cfg.reducedMotion === true || sysReduce);
  root.dataset.sidebarCollapsed = String(sidebarCollapsed === true);
  var colors = cfg.paletteVersion === 2 && cfg[mode] || {};
  Object.keys(colors).forEach(function (key) {
    if (/^--md-sys-color-[a-z-]+$/.test(key) && /^#[0-9a-f]{6}$/i.test(colors[key])) root.style.setProperty(key, colors[key]);
  });
})();`
}
