import type { HighSecStatus, components } from '~/sdk'
import { useApiClient } from '~/platform/data'
import { computed, reactive } from 'vue'

type PasskeyBeginCeremonyData = components['schemas']['PasskeyBeginCeremonyData']

interface HighSecState {
  elevated: boolean
  nonce: string | null
  expiresAt: string | null
  modalOpen: boolean
  reauthenticating: boolean
  explicitLockCount: number
  remainingSeconds: number
}

const highSecState = reactive<HighSecState>({
  elevated: false,
  nonce: null,
  expiresAt: null,
  modalOpen: false,
  reauthenticating: false,
  explicitLockCount: 0,
  remainingSeconds: 0,
})

let tickTimer: ReturnType<typeof setInterval> | null = null
let pendingWaiters: Array<(ok: boolean) => void> = []
const elevatedListeners = new Set<() => void>()

let revision = 0
let locking = false
let activeReconcilePromise: Promise<boolean> | null = null
let syncChannel: BroadcastChannel | null = null

const HIGH_SEC_SYNC_CHANNEL = 'dokidoki:highsec'

type HighSecSyncMessage =
  | { type: 'elevated'; status: HighSecStatus }
  | { type: 'locked' }

function broadcastHighSecSync(message: HighSecSyncMessage): void {
  if (typeof BroadcastChannel === 'undefined') return
  try {
    if (syncChannel) {
      syncChannel.postMessage(message)
      return
    }
    const transient = new BroadcastChannel(HIGH_SEC_SYNC_CHANNEL)
    transient.postMessage(message)
    transient.close()
  } catch {
    // Ignore BroadcastChannel unavailability or closed channel errors
  }
}

export function initHighSecSyncListener(): () => void {
  if (typeof window === 'undefined') return () => {}

  let localChannel: BroadcastChannel | null = null
  if (typeof BroadcastChannel !== 'undefined') {
    try {
      localChannel = new BroadcastChannel(HIGH_SEC_SYNC_CHANNEL)
      syncChannel = localChannel
      localChannel.addEventListener('message', (event: MessageEvent<HighSecSyncMessage>) => {
        const data = event.data
        if (!data || typeof data !== 'object') return
        if (data.type === 'elevated' && data.status) {
          revision++
          const applied = applyStatus(data.status)
          if (applied.elevated) {
            highSecState.modalOpen = false
            resolveWaiters(true)
            notifyHighSecElevated()
          }
          return
        }
        if (data.type === 'locked') {
          resetHighSecSession()
        }
      })
    } catch {
      localChannel = null
    }
  }

  const onVisibilityChange = () => {
    if (document.visibilityState === 'visible' && !locking && !highSecState.modalOpen) {
      void refreshHighSecStatus()
    }
  }
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', onVisibilityChange)
  }

  return () => {
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
    if (localChannel) {
      try {
        localChannel.close()
      } catch {
        // Ignore close errors
      }
      if (syncChannel === localChannel) {
        syncChannel = null
      }
    }
  }
}

export function onHighSecElevated(listener: () => void): () => void {
  elevatedListeners.add(listener)
  return () => elevatedListeners.delete(listener)
}

function notifyHighSecElevated() {
  for (const listener of elevatedListeners) {
    try {
      listener()
    } catch {
      // Ignore subscriber errors
    }
  }
}

function base64UrlToBytes(input: string): Uint8Array<ArrayBuffer> {
  const normalized = input.replace(/-/g, '+').replace(/_/g, '/')
  const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, '=')
  const binary = atob(padded)
  const out = new Uint8Array(new ArrayBuffer(binary.length))
  for (let i = 0; i < binary.length; i++) {
    out[i] = binary.charCodeAt(i)
  }
  return out
}

function bytesToBase64Url(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer)
  let binary = ''
  for (const byte of bytes) {
    binary += String.fromCharCode(byte)
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '')
}

export function isPasskeyStepUpSupported(): boolean {
  return (
    typeof window !== 'undefined'
    && typeof window.PublicKeyCredential !== 'undefined'
    && typeof globalThis.navigator?.credentials?.get === 'function'
  )
}

function clearGrant() {
  if (tickTimer) clearInterval(tickTimer)
  tickTimer = null
  highSecState.elevated = false
  highSecState.nonce = null
  highSecState.expiresAt = null
  highSecState.remainingSeconds = 0
}

export function resetHighSecSession() {
  revision++
  clearGrant()
  highSecState.modalOpen = false
  highSecState.reauthenticating = false
  highSecState.explicitLockCount++
  resolveWaiters(false)
}

function applyStatus(status: HighSecStatus): HighSecStatus {
  const expires = Date.parse(status.expiresAt ?? '')
  if (!status.elevated || !status.nonce || !Number.isFinite(expires) || expires <= Date.now()) {
    clearGrant()
    return { elevated: false }
  }
  if (highSecState.elevated && highSecState.nonce !== status.nonce) clearGrant()
  if (tickTimer) clearInterval(tickTimer)
  highSecState.nonce = status.nonce
  highSecState.expiresAt = status.expiresAt!
  highSecState.elevated = true
  const tick = () => {
    highSecState.remainingSeconds = Math.max(0, Math.ceil((expires - Date.now()) / 1000))
    if (!highSecState.remainingSeconds) clearGrant()
  }
  tick()
  tickTimer = setInterval(tick, 1000)
  return status
}

function resolveWaiters(ok: boolean) {
  highSecState.reauthenticating = false
  const list = pendingWaiters
  pendingWaiters = []
  for (const fn of list) fn(ok)
}

export function getActiveHighSecNonce(): string | null {
  if (highSecState.elevated && Date.parse(highSecState.expiresAt ?? '') <= Date.now()) clearGrant()
  return highSecState.elevated ? highSecState.nonce : null
}

export async function refreshHighSecStatus(): Promise<HighSecStatus> {
  if (locking) return { elevated: false }
  const current = ++revision
  const client = useApiClient()
  try {
    const status = await client.requestRaw<HighSecStatus>('/_console/high-sec/status', {
      noDedup: true,
    })
    return current === revision ? applyStatus(status) : { elevated: false }
  } catch {
    if (current === revision) clearGrant()
    return { elevated: false }
  }
}

export async function submitHighSecElevation(payload: {
  password: string
  totpCode?: string
  verificationCode?: string
}): Promise<HighSecStatus> {
  if (locking) return { elevated: false }
  const current = ++revision
  const client = useApiClient()
  const status = await client.requestRaw<HighSecStatus>('/_console/high-sec/elevate', {
    method: 'POST',
    body: {
      password: payload.password,
      totpCode: payload.totpCode?.trim() || undefined,
      verificationCode: payload.verificationCode?.trim() || undefined,
    },
  })
  if (current !== revision) return { elevated: false }
  const applied = applyStatus(status)
  highSecState.modalOpen = false
  resolveWaiters(applied.elevated)
  if (applied.elevated) {
    broadcastHighSecSync({ type: 'elevated', status: applied })
    notifyHighSecElevated()
  }
  return applied
}

export async function submitHighSecPasskeyElevation(): Promise<HighSecStatus> {
  if (locking || !isPasskeyStepUpSupported()) return { elevated: false }
  const current = ++revision
  const client = useApiClient()
  const ceremony = await client.requestData<PasskeyBeginCeremonyData>(
    '/api/v1/auth/passkeys/elevate/begin',
    { method: 'POST', body: {} },
  )

  const rawOptions = (
    (ceremony.publicKey as Record<string, unknown>).publicKey ?? ceremony.publicKey
  ) as Record<string, unknown>

  const rawAllow = Array.isArray(rawOptions.allowCredentials)
    ? (rawOptions.allowCredentials as Array<Record<string, unknown>>)
    : undefined

  const publicKey: PublicKeyCredentialRequestOptions = {
    challenge: base64UrlToBytes(String(rawOptions.challenge ?? '')),
    rpId: typeof rawOptions.rpId === 'string' ? rawOptions.rpId : undefined,
    timeout: typeof rawOptions.timeout === 'number' ? rawOptions.timeout : undefined,
    userVerification:
      typeof rawOptions.userVerification === 'string'
        ? (rawOptions.userVerification as UserVerificationRequirement)
        : undefined,
    allowCredentials: rawAllow?.map(item => ({
      type: 'public-key' as const,
      id: base64UrlToBytes(String(item.id ?? '')),
      transports: Array.isArray(item.transports)
        ? (item.transports as AuthenticatorTransport[])
        : undefined,
    })),
  }

  const assertion = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null
  if (!assertion) {
    return { elevated: false }
  }

  const response = assertion.response as AuthenticatorAssertionResponse
  const credential = {
    id: assertion.id,
    rawId: bytesToBase64Url(assertion.rawId),
    type: assertion.type,
    authenticatorAttachment: assertion.authenticatorAttachment ?? undefined,
    clientExtensionResults: assertion.getClientExtensionResults?.() ?? {},
    response: {
      authenticatorData: bytesToBase64Url(response.authenticatorData),
      clientDataJSON: bytesToBase64Url(response.clientDataJSON),
      signature: bytesToBase64Url(response.signature),
      userHandle: response.userHandle ? bytesToBase64Url(response.userHandle) : undefined,
    },
  }

  const status = await client.requestRaw<HighSecStatus>('/_console/high-sec/elevate-passkey', {
    method: 'POST',
    body: {
      challengeId: ceremony.challengeId,
      credential,
    },
  })
  if (current !== revision) return { elevated: false }
  const applied = applyStatus(status)
  highSecState.modalOpen = false
  resolveWaiters(applied.elevated)
  if (applied.elevated) {
    broadcastHighSecSync({ type: 'elevated', status: applied })
    notifyHighSecElevated()
  }
  return applied
}

export async function lockHighSec(): Promise<void> {
  if (locking) return
  const client = useApiClient()
  locking = true
  resetHighSecSession()
  broadcastHighSecSync({ type: 'locked' })
  try {
    await client.requestRaw('/_console/high-sec/lock', { method: 'POST' })
  } finally {
    locking = false
  }
}

export function reconcileOrPromptHighSecElevation(options?: {
  force?: boolean
  failedNonce?: string | null
}): Promise<boolean> {
  if (locking) return Promise.resolve(false)
  const failedNonce = options?.failedNonce ?? null
  const currentNonce = getActiveHighSecNonce()
  if (currentNonce && currentNonce !== failedNonce && highSecState.remainingSeconds > 2) {
    return Promise.resolve(true)
  }
  if (activeReconcilePromise) {
    return activeReconcilePromise
  }
  const task = (async () => {
    if (highSecState.modalOpen) {
      return new Promise<boolean>((resolve) => {
        pendingWaiters.push(resolve)
      })
    }
    const serverStatus = await refreshHighSecStatus()
    const postNonce = getActiveHighSecNonce()
    if (
      serverStatus.elevated
      && postNonce
      && postNonce !== failedNonce
      && highSecState.remainingSeconds > 2
    ) {
      return true
    }
    if (postNonce && postNonce !== failedNonce && highSecState.remainingSeconds > 2) {
      return true
    }
    return promptHighSecElevation({ force: options?.force ?? true })
  })()
  activeReconcilePromise = task.finally(() => {
    if (activeReconcilePromise === task) {
      activeReconcilePromise = null
    }
  })
  return activeReconcilePromise
}

export function promptHighSecElevation(options?: { force?: boolean }): Promise<boolean> {
  if (locking) return Promise.resolve(false)
  if (options?.force) {
    highSecState.reauthenticating = true
    clearGrant()
  } else if (getActiveHighSecNonce() && highSecState.remainingSeconds > 5) {
    return Promise.resolve(true)
  } else {
    highSecState.reauthenticating = true
  }
  highSecState.modalOpen = true
  return new Promise<boolean>((resolve) => {
    pendingWaiters.push(resolve)
  })
}

export function cancelHighSecPrompt(): void {
  if (highSecState.modalOpen) revision++
  highSecState.modalOpen = false
  resolveWaiters(false)
}

export function useHighSec() {
  return {
    state: highSecState,
    elevated: computed(() => highSecState.elevated),
    reauthenticating: computed(() => highSecState.reauthenticating),
    explicitLockCount: computed(() => highSecState.explicitLockCount),
    remainingSeconds: computed(() => highSecState.remainingSeconds),
    passkeySupported: isPasskeyStepUpSupported(),
    modalOpen: computed({
      get: () => highSecState.modalOpen,
      set: (val: boolean) => {
        if (!val) cancelHighSecPrompt()
        else highSecState.modalOpen = true
      },
    }),
    refresh: refreshHighSecStatus,
    elevate: submitHighSecElevation,
    elevateWithPasskey: submitHighSecPasskeyElevation,
    lock: lockHighSec,
    ensureElevated: promptHighSecElevation,
  }
}
