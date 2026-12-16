import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  getActiveHighSecNonce,
  lockHighSec,
  onHighSecElevated,
  promptHighSecElevation,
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
})
