import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  getActiveHighSecNonce,
  initHighSecSyncListener,
  lockHighSec,
  onHighSecElevated,
  promptHighSecElevation,
  reconcileOrPromptHighSecElevation,
  refreshHighSecStatus,
  submitHighSecElevation,
  useHighSec,
} from '../composables/useHighSec'
const { requestRaw } = vi.hoisted(() => ({ requestRaw: vi.fn() }))
vi.mock('~/platform/data', () => ({ useApiClient: () => ({ requestRaw }) }))

afterEach(async () => { requestRaw.mockReset(); await lockHighSec(); vi.useRealTimers() })

describe('high security session lifetime', () => {
  it('locks immediately and never restores a stale status reply', async () => {
    const grant = { elevated: true, nonce: 'grant', expiresAt: new Date(Date.now() + 90_000).toISOString() }
    requestRaw.mockResolvedValueOnce(grant)
    await refreshHighSecStatus()
    let reply!: (value: unknown) => void
    requestRaw.mockImplementationOnce(() => new Promise(resolve => { reply = resolve }))
    const pending = refreshHighSecStatus()
    let finishLock!: () => void
    requestRaw.mockImplementationOnce(() => new Promise<void>(resolve => { finishLock = resolve }))
    const lock = lockHighSec()
    try { expect(getActiveHighSecNonce()).toBeNull() } finally { finishLock(); reply(grant); await Promise.all([pending, lock]) }
    expect(useHighSec().elevated.value).toBe(false)
  })
  it('rejects malformed expiry dates and missing nonces', async () => {
    requestRaw.mockResolvedValueOnce({ elevated: true, nonce: 'bad', expiresAt: 'invalid' })
    await refreshHighSecStatus()
    expect(getActiveHighSecNonce()).toBeNull()
    requestRaw.mockResolvedValueOnce({ elevated: true, expiresAt: new Date(Date.now() + 90_000).toISOString() })
    await refreshHighSecStatus()
    expect(useHighSec().elevated.value).toBe(false)
  })
  it('notifies onHighSecElevated subscribers on step-up elevation and clears stale grant on force prompt', async () => {
    const elevatedListener = vi.fn()
    const unsub = onHighSecElevated(elevatedListener)
    try {
      const grant = { elevated: true, nonce: 'grant-hs', expiresAt: new Date(Date.now() + 90_000).toISOString() }
      requestRaw.mockResolvedValueOnce(grant)
      const waiter = promptHighSecElevation()
      expect(useHighSec().modalOpen.value).toBe(true)
      await submitHighSecElevation({ password: 'secret' })
      await expect(waiter).resolves.toBe(true)
      expect(elevatedListener).toHaveBeenCalledTimes(1)
      expect(getActiveHighSecNonce()).toBe('grant-hs')

      // Force prompt on actual 401 clears stale local grant and reopens modal
      const forcedWaiter = promptHighSecElevation({ force: true })
      expect(getActiveHighSecNonce()).toBeNull()
      expect(useHighSec().modalOpen.value).toBe(true)
      useHighSec().modalOpen.value = false
      await expect(forcedWaiter).resolves.toBe(false)
    } finally {
      unsub()
    }
  })

  it('reconciles a rotated sibling-tab nonce on 401 without wiping valid grants or opening the modal', async () => {
    const staleGrant = { elevated: true, nonce: 'nonce-v1', expiresAt: new Date(Date.now() + 90_000).toISOString() }
    const freshGrant = { elevated: true, nonce: 'nonce-v2', expiresAt: new Date(Date.now() + 180_000).toISOString() }
    requestRaw.mockResolvedValueOnce(staleGrant)
    await refreshHighSecStatus()
    expect(getActiveHighSecNonce()).toBe('nonce-v1')

    // Case 1: failedNonce was null (e.g. unguarded route) while local grant is already valid -> instant true without modal
    const adoptedLocal = await reconcileOrPromptHighSecElevation({ force: true, failedNonce: null })
    expect(adoptedLocal).toBe(true)
    expect(getActiveHighSecNonce()).toBe('nonce-v1')
    expect(useHighSec().modalOpen.value).toBe(false)

    // Case 2: failedNonce matches stale local nonce-v1, but server already holds sibling-tab nonce-v2
    requestRaw.mockClear()
    requestRaw.mockResolvedValueOnce(freshGrant)
    const [r1, r2] = await Promise.all([
      reconcileOrPromptHighSecElevation({ force: true, failedNonce: 'nonce-v1' }),
      reconcileOrPromptHighSecElevation({ force: true, failedNonce: 'nonce-v1' }),
    ])
    expect(r1).toBe(true)
    expect(r2).toBe(true)
    expect(requestRaw).toHaveBeenCalledTimes(1) // deduplicated single reconcile status fetch
    expect(getActiveHighSecNonce()).toBe('nonce-v2')
    expect(useHighSec().modalOpen.value).toBe(false)
  })

  it('synchronizes elevation and lock state across tabs via BroadcastChannel', async () => {
    const listeners: Array<(ev: MessageEvent) => void> = []
    const posted: unknown[] = []
    class FakeBroadcastChannel {
      name: string
      constructor(name: string) {
        this.name = name
      }
      addEventListener(_type: string, fn: (ev: MessageEvent) => void) {
        listeners.push(fn)
      }
      postMessage(msg: unknown) {
        posted.push(msg)
      }
      close() {}
    }

    const originalBC = globalThis.BroadcastChannel
    vi.stubGlobal('BroadcastChannel', FakeBroadcastChannel)
    const cleanup = initHighSecSyncListener()
    try {
      const siblingGrant = { elevated: true, nonce: 'sibling-nonce', expiresAt: new Date(Date.now() + 120_000).toISOString() }
      const waiter = promptHighSecElevation()
      expect(useHighSec().modalOpen.value).toBe(true)

      // Sibling tab broadcasts elevation -> closes modal, resolves pending waiter, adopts nonce
      for (const fn of listeners) {
        fn({ data: { type: 'elevated', status: siblingGrant } } as MessageEvent)
      }
      await expect(waiter).resolves.toBe(true)
      expect(useHighSec().modalOpen.value).toBe(false)
      expect(getActiveHighSecNonce()).toBe('sibling-nonce')

      // Sibling tab broadcasts lock -> immediately clears local memory grant
      for (const fn of listeners) {
        fn({ data: { type: 'locked' } } as MessageEvent)
      }
      expect(getActiveHighSecNonce()).toBeNull()
      expect(useHighSec().elevated.value).toBe(false)

      // Local elevation broadcasts to peers
      const localGrant = { elevated: true, nonce: 'local-nonce', expiresAt: new Date(Date.now() + 120_000).toISOString() }
      requestRaw.mockResolvedValueOnce(localGrant)
      await submitHighSecElevation({ password: 'secret' })
      expect(posted.some((m: any) => m?.type === 'elevated' && m?.status?.nonce === 'local-nonce')).toBe(true)
    } finally {
      cleanup()
      vi.stubGlobal('BroadcastChannel', originalBC)
    }
  })
})
