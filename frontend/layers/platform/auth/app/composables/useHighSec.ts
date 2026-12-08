import type { HighSecStatus } from '@dokidoki/contracts'
import { useApiClient } from '@dokidoki/platform-data'
import { computed, reactive } from 'vue'

interface HighSecState {
  elevated: boolean
  nonce: string | null
  expiresAt: string | null
  modalOpen: boolean
  remainingSeconds: number
}

const highSecState = reactive<HighSecState>({
  elevated: false,
  nonce: null,
  expiresAt: null,
  modalOpen: false,
  remainingSeconds: 0,
})

let tickTimer: ReturnType<typeof setInterval> | null = null
let pendingWaiters: Array<(ok: boolean) => void> = []

function startCountdown() {
  if (tickTimer) clearInterval(tickTimer)
  const update = () => {
    if (!highSecState.expiresAt) {
      highSecState.remainingSeconds = 0
      highSecState.elevated = false
      highSecState.nonce = null
      return
    }
    const diff = Math.max(0, Math.floor((Date.parse(highSecState.expiresAt) - Date.now()) / 1000))
    highSecState.remainingSeconds = diff
    if (diff <= 0) {
      highSecState.elevated = false
      highSecState.nonce = null
      highSecState.expiresAt = null
      if (tickTimer) {
        clearInterval(tickTimer)
        tickTimer = null
      }
    }
  }
  update()
  if (typeof setInterval === 'function') {
    tickTimer = setInterval(update, 1000)
  }
}

function resolveWaiters(ok: boolean) {
  const list = pendingWaiters
  pendingWaiters = []
  for (const fn of list) fn(ok)
}

export function getActiveHighSecNonce(): string | null {
  return highSecState.elevated ? highSecState.nonce : null
}

export async function refreshHighSecStatus(): Promise<HighSecStatus> {
  const client = useApiClient()
  try {
    const status = await client.requestRaw<HighSecStatus>('/_console/high-sec/status', {
      noDedup: true,
    })
    highSecState.elevated = Boolean(status.elevated)
    highSecState.nonce = status.nonce ?? null
    highSecState.expiresAt = status.expiresAt ?? null
    if (highSecState.elevated) {
      startCountdown()
    } else {
      highSecState.remainingSeconds = 0
    }
    return status
  } catch {
    highSecState.elevated = false
    highSecState.nonce = null
    highSecState.expiresAt = null
    highSecState.remainingSeconds = 0
    return { elevated: false }
  }
}

export async function submitHighSecElevation(payload: {
  password: string
  totpCode?: string
  verificationCode?: string
}): Promise<HighSecStatus> {
  const client = useApiClient()
  const status = await client.requestRaw<HighSecStatus>('/_console/high-sec/elevate', {
    method: 'POST',
    body: {
      password: payload.password,
      totpCode: payload.totpCode?.trim() || undefined,
      verificationCode: payload.verificationCode?.trim() || undefined,
    },
  })
  highSecState.elevated = Boolean(status.elevated)
  highSecState.nonce = status.nonce ?? null
  highSecState.expiresAt = status.expiresAt ?? null
  highSecState.modalOpen = false
  if (highSecState.elevated) {
    startCountdown()
  }
  resolveWaiters(highSecState.elevated)
  return status
}

export async function lockHighSec(): Promise<void> {
  const client = useApiClient()
  try {
    await client.requestRaw('/_console/high-sec/lock', { method: 'POST' })
  } finally {
    highSecState.elevated = false
    highSecState.nonce = null
    highSecState.expiresAt = null
    highSecState.remainingSeconds = 0
  }
}

export function promptHighSecElevation(): Promise<boolean> {
  if (highSecState.elevated && highSecState.remainingSeconds > 5) {
    return Promise.resolve(true)
  }
  highSecState.modalOpen = true
  return new Promise<boolean>((resolve) => {
    pendingWaiters.push(resolve)
  })
}

export function cancelHighSecPrompt(): void {
  highSecState.modalOpen = false
  resolveWaiters(false)
}

export function useHighSec() {
  return {
    state: highSecState,
    elevated: computed(() => highSecState.elevated),
    remainingSeconds: computed(() => highSecState.remainingSeconds),
    modalOpen: computed({
      get: () => highSecState.modalOpen,
      set: (val: boolean) => {
        if (!val) cancelHighSecPrompt()
        else highSecState.modalOpen = true
      },
    }),
    refresh: refreshHighSecStatus,
    elevate: submitHighSecElevation,
    lock: lockHighSec,
    ensureElevated: promptHighSecElevation,
  }
}
