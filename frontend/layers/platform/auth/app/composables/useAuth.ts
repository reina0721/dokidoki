import {
  ApiError,
  DEFAULT_ACCOUNT_GOVERNANCE_POLICY,
  type AccountGovernancePolicy,
  type AccountSettingsPayload,
  type AdminTargetActionPolicy,
  type ForcedLogoutNotice,
  type MyPermissions,
  type OperatorProfile,
  type SessionStatus,
  type UserVisualSettings,
} from '@dokidoki/contracts'
import { useApiClient } from '@dokidoki/platform-data'
import { computed, reactive } from 'vue'
import { resetHighSecSession } from './useHighSec.ts'
import { createVisualPreferences } from './visualPreferences.ts'

interface AuthState {
  initialized: boolean
  loading: boolean
  authenticated: boolean
  session: SessionStatus | null
  profile: OperatorProfile | null
  permissions: MyPermissions | null
  governancePolicy: AccountGovernancePolicy
  forcedLogoutNotice: ForcedLogoutNotice | null
  visualSettings: UserVisualSettings
  reauthOpen: boolean
  instanceInitialized: boolean | null
}

const preferences = createVisualPreferences()
const authState = reactive<AuthState>({
  initialized: false,
  loading: false,
  authenticated: false,
  session: null,
  profile: null,
  permissions: null,
  governancePolicy: { ...DEFAULT_ACCOUNT_GOVERNANCE_POLICY },
  forcedLogoutNotice: null,
  get visualSettings() { return preferences.settings.value },
  reauthOpen: false,
  instanceInitialized: null,
})

const sessionClearListeners = new Set<() => void>()
const sessionReauthListeners = new Set<() => void>()

export function onAuthSessionCleared(listener: () => void): () => void {
  sessionClearListeners.add(listener)
  return () => sessionClearListeners.delete(listener)
}

export function onAuthReauthenticated(listener: () => void): () => void {
  sessionReauthListeners.add(listener)
  return () => sessionReauthListeners.delete(listener)
}

function notifySessionCleared() {
  for (const listener of sessionClearListeners) {
    try {
      listener()
    } catch {
      // Ignore cleanup listener errors
    }
  }
}

function notifySessionReauthenticated() {
  for (const listener of sessionReauthListeners) {
    try {
      listener()
    } catch {
      // Ignore reauth listener errors
    }
  }
}

export interface SetupEndpointInput {
  id?: string
  driver: string
  kind?: string
  locality?: string
  uri?: string
  path?: string
  database?: string
  username?: string
  password?: string
  tlsCa?: string
  tlsCert?: string
  tlsKey?: string
  maxPoolSize?: number
  timeout?: string
  options?: Record<string, string>
}

export interface SetupProbeResult {
  storeId?: string
  driver: string
  kind?: string
  reachable: boolean
  latencyMs: number
  error?: string
  stage?: 'address' | 'network' | 'tls' | 'auth' | 'target' | 'ready'
  hintCode?: string
  hint?: string
  effectiveOptions?: Record<string, string>
  details?: Record<string, string>
}

export interface SetupStoreSummary {
  id: string
  driver: string
  kind: string
  locality: string
  target?: string
  database?: string
  username?: string
  hasSecret?: boolean
  hasTls?: boolean
  hasTlsKey?: boolean
  options?: Record<string, string>
  bootstrap?: boolean
}

export interface SetupTopologyResponse {
  topology?: {
    version: number
    clusterMode: string
    stores: SetupStoreSummary[]
    bindings: {
      config?: string
      default?: string
      jobs?: string
      audit?: string
      cache?: string
      ratelimit?: string
      blob?: string
      pubsub?: string
      search?: string
    }
  }
  cluster?: {
    storeId?: string
    driver?: string
    appliedSeq?: number
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function normalizeGovernancePolicy(raw: unknown): AccountGovernancePolicy {
  if (!isRecord(raw)) {
    return { ...DEFAULT_ACCOUNT_GOVERNANCE_POLICY }
  }
  const targetPolicy: AdminTargetActionPolicy
    = raw.adminTargetActionPolicy === 'allow_super_admin_direct'
      ? 'allow_super_admin_direct'
      : 'require_role_unassign'
  const minSuperAdmins = typeof raw.minActiveSuperAdmins === 'number' && Number.isFinite(raw.minActiveSuperAdmins)
    ? Math.max(0, Math.trunc(raw.minActiveSuperAdmins))
    : DEFAULT_ACCOUNT_GOVERNANCE_POLICY.minActiveSuperAdmins
  return {
    preventSelfLockout: typeof raw.preventSelfLockout === 'boolean'
      ? raw.preventSelfLockout
      : DEFAULT_ACCOUNT_GOVERNANCE_POLICY.preventSelfLockout,
    minActiveSuperAdmins: minSuperAdmins,
    protectSystemRoles: typeof raw.protectSystemRoles === 'boolean'
      ? raw.protectSystemRoles
      : DEFAULT_ACCOUNT_GOVERNANCE_POLICY.protectSystemRoles,
    enforcePrivilegeHierarchy: typeof raw.enforcePrivilegeHierarchy === 'boolean'
      ? raw.enforcePrivilegeHierarchy
      : DEFAULT_ACCOUNT_GOVERNANCE_POLICY.enforcePrivilegeHierarchy,
    adminTargetActionPolicy: targetPolicy,
    requireMemorialReason: typeof raw.requireMemorialReason === 'boolean'
      ? raw.requireMemorialReason
      : DEFAULT_ACCOUNT_GOVERNANCE_POLICY.requireMemorialReason,
  }
}

export async function refreshGovernancePolicy(force = true): Promise<AccountGovernancePolicy> {
  const client = useApiClient()
  try {
    const raw = await client.requestData<AccountGovernancePolicy>('/api/v1/admin/auth/governance-policy', {
      noDedup: force,
    })
    const normalized = normalizeGovernancePolicy(raw)
    authState.governancePolicy = normalized
    return normalized
  } catch {
    return authState.governancePolicy
  }
}

export function handleAccountFrozenLogout(err: ApiError): void {
  authState.forcedLogoutNotice = {
    code: err.code,
    message: err.message,
    requestId: err.requestId,
  }
  clearAuthState({ warmHandoff: true })
  broadcastAuthEvent('logout')
}

export function dismissForcedLogoutNotice(): void {
  authState.forcedLogoutNotice = null
}

export async function sendLoginEmailCode(email: string): Promise<void> {
  const client = useApiClient()
  await client.request('/api/v1/verification/email-codes', {
    method: 'POST',
    body: {
      email: email.trim(),
      purpose: 'login',
    },
  })
}

export async function fetchSetupStatus(force = false): Promise<{
  initialized: boolean
  unreachable: boolean
  error?: string
}> {
  if (authState.instanceInitialized === true && !force) {
    return { initialized: true, unreachable: false }
  }
  const client = useApiClient()
  try {
    const data = await client.requestData<{ initialized?: boolean }>('/api/v1/auth/setup/status', {
      noDedup: force,
    })
    if (typeof data?.initialized !== 'boolean') {
      return {
        initialized: false,
        unreachable: true,
        error: 'Unexpected response from /api/v1/auth/setup/status',
      }
    }
    const initialized = data.initialized
    authState.instanceInitialized = initialized
    return { initialized, unreachable: false }
  } catch (err) {
    const status = err && typeof err === 'object' && 'status' in err ? Number((err as { status?: number }).status) : 0
    const message = err instanceof Error ? err.message : undefined
    if (status === 0 || status >= 500) {
      return { initialized: false, unreachable: true, error: message }
    }
    return { initialized: true, unreachable: false }
  }
}

export async function fetchSetupTopology(): Promise<SetupTopologyResponse> {
  const client = useApiClient()
  return client.requestData<SetupTopologyResponse>('/api/v1/setup/topology', { noDedup: true })
}

export async function probeSetupEndpoint(endpoint: SetupEndpointInput): Promise<SetupProbeResult> {
  const client = useApiClient()
  return client.requestData<SetupProbeResult>('/api/v1/setup/probe', {
    method: 'POST',
    body: endpoint,
  })
}

export async function applySetupTopology(payload: {
  stores?: SetupEndpointInput[]
  bindings?: Record<string, string>
  forceNonEmpty?: boolean
  changeNote?: string
}): Promise<unknown> {
  const client = useApiClient()
  return client.requestData('/api/v1/setup/topology', {
    method: 'POST',
    body: payload,
  })
}

export async function initializeFirstAdmin(payload: {
  email: string
  username: string
  password: string
  nickname?: string
  registrationMode?: 'open' | 'invite_only' | 'quiz_pass'
}): Promise<void> {
  const client = useApiClient()
  const preSetupPreferences = preferences.getPreAuthAdoptionPayload()

  await client.request('/api/v1/auth/setup', {
    method: 'POST',
    body: {
      email: payload.email.trim(),
      username: payload.username.trim(),
      password: payload.password,
      nickname: payload.nickname?.trim() || undefined,
    },
  })
  authState.instanceInitialized = true
  preferences.clearPreAuthSessionPatch()

  // Seed the newly created admin account with the operator's setup-stage preferences.
  try {
    await client.requestData<AccountSettingsPayload>('/api/v1/me/settings', {
      method: 'PATCH',
      body: preSetupPreferences,
    })
  } catch {
    // Non-blocking: operator can adjust settings anytime after entering console
  }

  await bootstrapAuthSession(true)
  if (payload.registrationMode && payload.registrationMode !== 'invite_only') {
    try {
      await client.request('/api/v1/admin/auth/registration-policy', {
        method: 'PUT',
        body: { mode: payload.registrationMode },
      })
    } catch {
      // Non-blocking: operator can adjust admission mode anytime under Identity -> Admission
    }
  }
  broadcastAuthEvent('login')
}

let authChannel: BroadcastChannel | null = null

function broadcastAuthEvent(type: 'login' | 'logout' | 'refresh') {
  if (typeof BroadcastChannel === 'undefined') return
  try {
    authChannel ??= new BroadcastChannel('dokidoki:auth')
    authChannel.postMessage({ type, at: Date.now() })
  } catch {
    // Ignore restricted broadcast contexts
  }
}

export function initAuthBroadcastListener(onLogout: () => void): () => void {
  if (typeof BroadcastChannel === 'undefined') return () => {}
  try {
    authChannel ??= new BroadcastChannel('dokidoki:auth')
    const handler = (ev: MessageEvent<{ type?: string }>) => {
      if (ev.data?.type === 'logout') {
        clearAuthState({ warmHandoff: true })
        onLogout()
      } else if (ev.data?.type === 'login' || ev.data?.type === 'refresh') {
        if (ev.data.type === 'login') clearAuthState()
        void bootstrapAuthSession(true)
      }
    }
    authChannel.addEventListener('message', handler)
    return () => authChannel?.removeEventListener('message', handler)
  } catch {
    return () => {}
  }
}

let sessionRevision = 0
let bootstrapRequest: Promise<boolean> | undefined

export function clearAuthState(options: { warmHandoff?: boolean } = {}): void {
  const wasAuthenticated = authState.authenticated || Boolean(authState.session?.accountId)
  resetHighSecSession()
  sessionRevision++
  bootstrapRequest = undefined
  authState.loading = false
  authState.authenticated = false
  authState.session = null
  authState.profile = null
  authState.permissions = null
  authState.governancePolicy = { ...DEFAULT_ACCOUNT_GOVERNANCE_POLICY }
  authState.reauthOpen = false
  preferences.bind(null, { warmHandoff: options.warmHandoff })
  if (wasAuthenticated) {
    notifySessionCleared()
  }
}

export interface BootstrapAuthOptions {
  interactiveLogin?: boolean
  preLoginSnapshot?: UserVisualSettings
}

export function bootstrapAuthSession(force = false, options: BootstrapAuthOptions = {}): Promise<boolean> {
  if (!force && bootstrapRequest) return bootstrapRequest
  if (authState.initialized && !force) {
    return Promise.resolve(authState.authenticated)
  }
  const revision = ++sessionRevision
  bootstrapRequest = loadAuthSession(revision, force, options).finally(() => {
    if (revision === sessionRevision) {
      bootstrapRequest = undefined
      authState.loading = false
    }
  })
  return bootstrapRequest
}

async function loadAuthSession(revision: number, force: boolean, options: BootstrapAuthOptions): Promise<boolean> {
  const client = useApiClient()
  authState.loading = true
  try {
    const session = await client.requestData<SessionStatus>('/api/v1/auth/session', { noDedup: force })
    if (revision !== sessionRevision) return bootstrapRequest ?? authState.authenticated
    if (!session?.authenticated) {
      clearAuthState({ warmHandoff: preferences.hasStoredAuthenticatedOwner() })
      authState.initialized = true
      return false
    }

    const accountId = session.accountId ?? String(session.uid ?? '')
    const previousAccountId = authState.session?.accountId
    if (previousAccountId !== session.accountId) {
      if (previousAccountId) {
        notifySessionCleared()
      }
      authState.authenticated = false
      authState.profile = null
      authState.permissions = null
    }
    authState.session = session
    const settingsRevision = preferences.bind(accountId)
    const [profileRes, permsRes, settingsRes, policyRes] = await Promise.allSettled([
      client.requestData<Record<string, unknown>>('/api/v1/me', { noDedup: force }),
      client.requestData<MyPermissions>('/api/v1/me/permissions', { noDedup: force }),
      client.requestData<AccountSettingsPayload>('/api/v1/me/settings', { noDedup: force }),
      client.requestData<AccountGovernancePolicy>('/api/v1/admin/auth/governance-policy', { noDedup: force }),
    ])

    if (revision !== sessionRevision) return bootstrapRequest ?? authState.authenticated
    authState.governancePolicy = policyRes.status === 'fulfilled'
      ? normalizeGovernancePolicy(policyRes.value)
      : { ...DEFAULT_ACCOUNT_GOVERNANCE_POLICY }
    const rawMe = profileRes.status === 'fulfilled' && isRecord(profileRes.value) ? profileRes.value : {}
    const rawProfile = isRecord(rawMe.profile) ? rawMe.profile : rawMe
    const embeddedSettings = isRecord(rawMe.settings) ? (rawMe.settings as AccountSettingsPayload) : undefined
    const perms = permsRes.status === 'fulfilled'
      ? permsRes.value
      : {
          accountId: session.accountId ?? '',
          uid: session.uid ?? 0,
          roles: [],
          permissions: [],
        }

    authState.permissions = perms
    authState.profile = {
      accountId: String(rawProfile.accountId ?? session.accountId ?? perms.accountId ?? ''),
      uid: Number(rawProfile.uid ?? session.uid ?? perms.uid ?? 0),
      username: String(rawProfile.username ?? `uid:${session.uid ?? 0}`),
      nickname: typeof rawProfile.nickname === 'string' ? rawProfile.nickname : undefined,
      avatar: typeof rawProfile.avatar === 'string' ? rawProfile.avatar : undefined,
      roles: perms.roles,
    }

    const resolvedSettingsPayload = settingsRes.status === 'fulfilled' && settingsRes.value
      ? settingsRes.value
      : embeddedSettings

    if (resolvedSettingsPayload) {
      const profileCreatedAt = typeof rawProfile.createdAt === 'string' ? rawProfile.createdAt : undefined
      try {
        await preferences.acceptRead(settingsRevision, resolvedSettingsPayload, {
          interactiveLogin: options.interactiveLogin,
          profileCreatedAt,
          preLoginSnapshot: options.preLoginSnapshot,
        })
      } catch {
        // Non-blocking: login succeeds even if optional preference adoption PATCH fails
      }
    }

    authState.authenticated = true
    authState.reauthOpen = false
    authState.initialized = true
    return true
  } catch {
    if (revision !== sessionRevision) return bootstrapRequest ?? authState.authenticated
    clearAuthState()
    authState.initialized = true
    return false
  }
}

export async function loginWithPassword(payload: {
  identifier: string
  password: string
  totpCode?: string
  verificationCode?: string
  cancelDeactivation?: boolean
}): Promise<void> {
  const client = useApiClient()
  const isEmail = payload.identifier.includes('@')
  const preLoginSnapshot = preferences.getSnapshot()

  await client.request('/api/v1/auth/login', {
    method: 'POST',
    body: {
      email: isEmail ? payload.identifier.trim() : undefined,
      identifier: payload.identifier.trim(),
      password: payload.password,
      totpCode: payload.totpCode?.trim() || undefined,
      verificationCode: payload.verificationCode?.trim() || undefined,
      cancelDeactivation: payload.cancelDeactivation || undefined,
    },
  })
  authState.forcedLogoutNotice = null
  clearAuthState()
  await bootstrapAuthSession(true, {
    interactiveLogin: true,
    preLoginSnapshot,
  })
  broadcastAuthEvent('login')
}

export async function reauthenticateInPlace(payload: {
  identifier: string
  password: string
  totpCode?: string
  verificationCode?: string
  cancelDeactivation?: boolean
}): Promise<{ accountChanged: boolean }> {
  const client = useApiClient()
  const isEmail = payload.identifier.includes('@')
  const previousAccountId = authState.session?.accountId ?? null

  await client.request('/api/v1/auth/login', {
    method: 'POST',
    body: {
      email: isEmail ? payload.identifier.trim() : undefined,
      identifier: payload.identifier.trim(),
      password: payload.password,
      totpCode: payload.totpCode?.trim() || undefined,
      verificationCode: payload.verificationCode?.trim() || undefined,
      cancelDeactivation: payload.cancelDeactivation || undefined,
    },
  })
  authState.forcedLogoutNotice = null

  const nextSession = await client.requestData<SessionStatus>('/api/v1/auth/session', { noDedup: true })
  const nextAccountId = nextSession?.accountId ?? String(nextSession?.uid ?? '')

  if (previousAccountId && nextAccountId && previousAccountId === nextAccountId) {
    authState.session = nextSession
    authState.authenticated = true
    authState.reauthOpen = false
    try {
      const [perms, policy] = await Promise.all([
        client.requestData<MyPermissions>('/api/v1/me/permissions', { noDedup: true }),
        client.requestData<AccountGovernancePolicy>('/api/v1/admin/auth/governance-policy', { noDedup: true }).catch(() => null),
      ])
      authState.permissions = perms
      if (policy) {
        authState.governancePolicy = normalizeGovernancePolicy(policy)
      }
      if (authState.profile) {
        authState.profile = { ...authState.profile, roles: perms.roles }
      }
    } catch {
      // Keep existing permissions until the next successful check
    }
    notifySessionReauthenticated()
    broadcastAuthEvent('refresh')
    return { accountChanged: false }
  }

  clearAuthState()
  await bootstrapAuthSession(true)
  broadcastAuthEvent('login')
  return { accountChanged: true }
}

export async function logoutSession(): Promise<void> {
  const client = useApiClient()
  authState.forcedLogoutNotice = null
  clearAuthState({ warmHandoff: true })
  try {
    await Promise.allSettled([
      client.requestRaw('/_console/high-sec/lock', { method: 'POST' }),
      client.request('/api/v1/auth/logout', { method: 'POST' }),
    ])
  } finally {
    clearAuthState()
    broadcastAuthEvent('logout')
  }
}

export function triggerInPlaceReauth(): void {
  if (authState.authenticated) {
    authState.reauthOpen = true
  }
}

export function updateLocalVisualSettings(partial: Partial<UserVisualSettings>): Promise<void> {
  return preferences.update(partial)
}

export function resetConsolePreferences(): Promise<void> {
  return preferences.resetToDefaults()
}

export function initConsolePreferences(defaultLocale?: string): Promise<void> {
  return preferences.initialize(defaultLocale)
}

export function initSystemAppearance(): () => void {
  return preferences.monitorSystem()
}

export function initPreferenceSyncListener(onWorkbenchSync?: () => void): () => void {
  return preferences.listenCrossTab(onWorkbenchSync)
}

export function notifyWorkbenchPreferencesChanged(): void {
  preferences.broadcastWorkbenchChange()
}

export function useAuth() {
  return {
    state: authState,
    authenticated: computed(() => authState.authenticated),
    profile: computed(() => authState.profile),
    permissions: computed(() => authState.permissions),
    governancePolicy: computed(() => authState.governancePolicy),
    forcedLogoutNotice: computed(() => authState.forcedLogoutNotice),
    visualSettings: computed(() => authState.visualSettings),
    isDark: preferences.isDark,
    systemDark: preferences.systemDark,
    effectiveReducedMotion: preferences.effectiveReducedMotion,
    reauthOpen: computed({
      get: () => authState.reauthOpen,
      set: (val: boolean) => {
        authState.reauthOpen = val
      },
    }),
    bootstrap: bootstrapAuthSession,
    login: loginWithPassword,
    reauthenticateInPlace,
    logout: logoutSession,
    refreshGovernancePolicy,
    dismissForcedLogoutNotice,
    sendLoginEmailCode,
    updateVisualSettings: updateLocalVisualSettings,
    resetPreferences: resetConsolePreferences,
  }
}
