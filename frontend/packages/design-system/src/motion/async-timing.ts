import { useCallback, useEffect, useRef, useState } from 'react'

export interface SpinDelayOptions {
  /** Wait duration before showing a visual spinner so fast operations never flash. Default `120ms`. */
  readonly delayMs?: number
  /** Minimum time a visible spinner remains shown once revealed to prevent sub-100ms strobe. Default `260ms`. */
  readonly minDwellMs?: number
}

/**
 * Prevents loading indicator flicker on fast operations while guaranteeing calm dwell on slower ones:
 * - Operations finishing within `delayMs` keep click-locking intact without ever flashing a spinner.
 * - Once the spinner appears, it remains visible for at least `minDwellMs` before settling.
 */
export function useSpinDelay(loading: boolean, options: SpinDelayOptions = {}): boolean {
  const delayMs = options.delayMs ?? 120
  const minDwellMs = options.minDwellMs ?? 260

  const [visible, setVisible] = useState(() => Boolean(loading && delayMs <= 0))
  const shownAtRef = useRef<number | null>(loading && delayMs <= 0 ? Date.now() : null)
  const delayTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const dwellTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  const clearTimers = useCallback(() => {
    if (delayTimerRef.current !== null) {
      clearTimeout(delayTimerRef.current)
      delayTimerRef.current = null
    }
    if (dwellTimerRef.current !== null) {
      clearTimeout(dwellTimerRef.current)
      dwellTimerRef.current = null
    }
  }, [])

  useEffect(() => {
    clearTimers()

    if (loading) {
      if (shownAtRef.current !== null) {
        setVisible(true)
        return undefined
      }
      if (delayMs <= 0) {
        shownAtRef.current = Date.now()
        setVisible(true)
        return undefined
      }
      delayTimerRef.current = setTimeout(() => {
        delayTimerRef.current = null
        shownAtRef.current = Date.now()
        setVisible(true)
      }, delayMs)
      return () => clearTimers()
    }

    if (shownAtRef.current === null) {
      setVisible(false)
      return undefined
    }

    const elapsed = Date.now() - shownAtRef.current
    const remaining = Math.max(0, minDwellMs - elapsed)
    if (remaining === 0) {
      shownAtRef.current = null
      setVisible(false)
      return undefined
    }

    dwellTimerRef.current = setTimeout(() => {
      dwellTimerRef.current = null
      shownAtRef.current = null
      setVisible(false)
    }, remaining)

    return () => clearTimers()
  }, [clearTimers, delayMs, loading, minDwellMs])

  useEffect(() => () => clearTimers(), [clearTimers])

  return visible
}

export interface UseOptimisticToggleOptions {
  /** Authoritative persisted boolean value. */
  readonly value: boolean
  /** Async commit callback; throw/reject to trigger a calm rollback to `value`. */
  readonly onCommit: (next: boolean, signal: AbortSignal) => Promise<void> | void
  /** Invoked when commit fails (excluding superseded rapid taps); receives a `retry` helper. */
  readonly onRollback?: (error: unknown, attempted: boolean, retry: () => void) => void
}

export interface UseOptimisticToggleResult {
  readonly active: boolean
  readonly pending: boolean
  readonly toggle: () => void
  readonly setActive: (next: boolean) => void
}

/**
 * 0ms optimistic engagement hook (likes, bookmarks, Watch Later, follows):
 * - Flips UI state synchronously on pointer/keyboard activation.
 * - Supersedes stale in-flight mutations on rapid double-taps via `AbortController` + epoch guard.
 * - Rolls back gently to authoritative state on failure and hands the caller a one-tap `retry` callback.
 */
export function useOptimisticToggle({
  value,
  onCommit,
  onRollback,
}: UseOptimisticToggleOptions): UseOptimisticToggleResult {
  const [optimisticValue, setOptimisticValue] = useState<boolean | null>(null)
  const [pending, setPending] = useState(false)

  const epochRef = useRef(0)
  const abortRef = useRef<AbortController | null>(null)
  const latestValueRef = useRef(value)
  const onCommitRef = useRef(onCommit)
  const onRollbackRef = useRef(onRollback)

  latestValueRef.current = value
  onCommitRef.current = onCommit
  onRollbackRef.current = onRollback

  const active = optimisticValue ?? value

  useEffect(() => {
    if (!pending && optimisticValue !== null && optimisticValue === value) {
      setOptimisticValue(null)
    }
  }, [optimisticValue, pending, value])

  useEffect(() => {
    return () => {
      abortRef.current?.abort()
    }
  }, [])

  const setActive = useCallback((next: boolean) => {
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    const epoch = ++epochRef.current

    setOptimisticValue(next)
    setPending(true)

    void Promise.resolve()
      .then(() => onCommitRef.current(next, controller.signal))
      .then(() => {
        if (epochRef.current !== epoch || controller.signal.aborted) return
        setPending(false)
        setOptimisticValue(null)
      })
      .catch(error => {
        if (epochRef.current !== epoch || controller.signal.aborted) return
        setPending(false)
        setOptimisticValue(null)
        onRollbackRef.current?.(error, next, () => {
          setActive(next)
        })
      })
  }, [])

  const toggle = useCallback(() => {
    const current = optimisticValue ?? latestValueRef.current
    setActive(!current)
  }, [optimisticValue, setActive])

  return { active, pending, toggle, setActive }
}
