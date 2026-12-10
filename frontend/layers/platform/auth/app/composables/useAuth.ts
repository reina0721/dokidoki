import type {
  MyPermissions,
  OperatorProfile,
  SessionStatus,
  UserVisualSettings,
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
  get visualSettings() { return preferences.settings.value },
  reauthOpen: false,
  instanceInitialized: null,
})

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
  details?: Record<string, string>
}

export interface SetupStoreSummary {
  id: string
  driver: string
  kind: string
  locality: string
  target?: string
  database?: string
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
        clearAuthState()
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

export function clearAuthState(): void {
  resetHighSecSession()
  sessionRevision++
  bootstrapRequest = undefined
  authState.loading = false
  authState.authenticated = false
  authState.session = null
  authState.profile = null
  authState.permissions = null
  authState.reauthOpen = false
  preferences.bind(null)
}

export function bootstrapAuthSession(force = false): Promise<boolean> {
  if (!force && bootstrapRequest) return bootstrapRequest
  if (authState.initialized && !force) {
    return Promise.resolve(authState.authenticated)
  }
  const revision = ++sessionRevision
  bootstrapRequest = loadAuthSession(revision, force).finally(() => {
    if (revision === sessionRevision) {
      bootstrapRequest = undefined
      authState.loading = false
    }
  })
  return bootstrapRequest
}

async function loadAuthSession(revision: number, force: boolean): Promise<boolean> {
  const client = useApiClient()
  authState.loading = true
  try {
    const session = await client.requestData<SessionStatus>('/api/v1/auth/session', { noDedup: force })
    if (revision !== sessionRevision) return bootstrapRequest ?? authState.authenticated
    if (!session?.authenticated) {
      clearAuthState()
      authState.initialized = true
      return false
    }

    const accountId = session.accountId ?? String(session.uid ?? '')
    if (authState.session?.accountId !== session.accountId) {
      authState.authenticated = false
      authState.profile = null
      authState.permissions = null
    }
    authState.session = session
    const settingsRevision = preferences.bind(accountId)
    const [profileRes, permsRes, settingsRes] = await Promise.allSettled([
      client.requestData<Record<string, unknown>>('/api/v1/me', { noDedup: force }),
      client.requestData<MyPermissions>('/api/v1/me/permissions', { noDedup: force }),
      client.requestData<Partial<UserVisualSettings>>('/api/v1/me/settings', { noDedup: force }),
    ])

    if (revision !== sessionRevision) return bootstrapRequest ?? authState.authenticated
    const rawProfile = profileRes.status === 'fulfilled' ? profileRes.value : {}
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

    if (settingsRes.status === 'fulfilled' && settingsRes.value) {
      preferences.acceptRead(settingsRevision, settingsRes.value)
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
}): Promise<void> {
  const client = useApiClient()
  const isEmail = payload.identifier.includes('@')
  await client.request('/api/v1/auth/login', {
    method: 'POST',
    body: {
      email: isEmail ? payload.identifier.trim() : undefined,
      identifier: payload.identifier.trim(),
      password: payload.password,
      totpCode: payload.totpCode?.trim() || undefined,
      verificationCode: payload.verificationCode?.trim() || undefined,
    },
  })
  clearAuthState()
  await bootstrapAuthSession(true)
  broadcastAuthEvent('login')
}

export async function logoutSession(): Promise<void> {
  const client = useApiClient()
  clearAuthState()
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

export function initSystemAppearance(): () => void {
  return preferences.monitorSystem()
}

export function useAuth() {
  return {
    state: authState,
    authenticated: computed(() => authState.authenticated),
    profile: computed(() => authState.profile),
    permissions: computed(() => authState.permissions),
    visualSettings: computed(() => authState.visualSettings),
    isDark: preferences.isDark,
    reauthOpen: computed({
      get: () => authState.reauthOpen,
      set: (val: boolean) => {
        authState.reauthOpen = val
      },
    }),
    bootstrap: bootstrapAuthSession,
    login: loginWithPassword,
    logout: logoutSession,
    updateVisualSettings: updateLocalVisualSettings,
  }
}
