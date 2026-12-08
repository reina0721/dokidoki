import { DEFAULT_VISUAL_SETTINGS } from '@dokidoki/config'
import type {
  MyPermissions,
  OperatorProfile,
  SessionStatus,
  UserVisualSettings,
} from '@dokidoki/contracts'
import { useApiClient } from '@dokidoki/platform-data'
import { setConsoleRegionalPrefs } from '@dokidoki/platform-i18n'
import { applyVisualSettingsToDocument } from '@dokidoki/ui'
import { computed, reactive } from 'vue'

interface AuthState {
  initialized: boolean
  loading: boolean
  authenticated: boolean
  session: SessionStatus | null
  profile: OperatorProfile | null
  permissions: MyPermissions | null
  visualSettings: UserVisualSettings
  reauthOpen: boolean
}

const authState = reactive<AuthState>({
  initialized: false,
  loading: false,
  authenticated: false,
  session: null,
  profile: null,
  permissions: null,
  visualSettings: { ...DEFAULT_VISUAL_SETTINGS },
  reauthOpen: false,
})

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
        void bootstrapAuthSession(true)
      }
    }
    authChannel.addEventListener('message', handler)
    return () => authChannel?.removeEventListener('message', handler)
  } catch {
    return () => {}
  }
}

export function clearAuthState(): void {
  authState.authenticated = false
  authState.session = null
  authState.profile = null
  authState.permissions = null
  authState.reauthOpen = false
}

export async function bootstrapAuthSession(force = false): Promise<boolean> {
  if (authState.initialized && !force) {
    return authState.authenticated
  }
  const client = useApiClient()
  authState.loading = true
  try {
    const session = await client.requestData<SessionStatus>('/api/v1/auth/session', { noDedup: force })
    authState.session = session
    if (!session?.authenticated) {
      clearAuthState()
      authState.initialized = true
      return false
    }

    const [profileRes, permsRes, settingsRes] = await Promise.allSettled([
      client.requestData<Record<string, unknown>>('/api/v1/me', { noDedup: force }),
      client.requestData<MyPermissions>('/api/v1/me/permissions', { noDedup: force }),
      client.requestData<Partial<UserVisualSettings>>('/api/v1/me/settings', { noDedup: force }),
    ])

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
      const merged: UserVisualSettings = {
        ...DEFAULT_VISUAL_SETTINGS,
        ...settingsRes.value,
      }
      authState.visualSettings = merged
      applyVisualSettingsToDocument(merged)
      setConsoleRegionalPrefs({
        locale: merged.locale,
        timezone: merged.timezone,
        unitSystem: merged.unitSystem,
      })
    }

    authState.authenticated = true
    authState.reauthOpen = false
    authState.initialized = true
    return true
  } catch {
    clearAuthState()
    authState.initialized = true
    return false
  } finally {
    authState.loading = false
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
  await bootstrapAuthSession(true)
  broadcastAuthEvent('login')
}

export async function logoutSession(): Promise<void> {
  const client = useApiClient()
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

export function updateLocalVisualSettings(partial: Partial<UserVisualSettings>): void {
  authState.visualSettings = {
    ...authState.visualSettings,
    ...partial,
  }
  applyVisualSettingsToDocument(authState.visualSettings)
}

export function useAuth() {
  return {
    state: authState,
    authenticated: computed(() => authState.authenticated),
    profile: computed(() => authState.profile),
    permissions: computed(() => authState.permissions),
    visualSettings: computed(() => authState.visualSettings),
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
