import { afterEach, describe, expect, it, vi } from 'vitest'
import { getActiveHighSecNonce, lockHighSec, refreshHighSecStatus, useHighSec } from '../app/composables/useHighSec'
const { requestRaw } = vi.hoisted(() => ({ requestRaw: vi.fn() }))
vi.mock('@dokidoki/platform-data', () => ({ useApiClient: () => ({ requestRaw }) }))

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
})
