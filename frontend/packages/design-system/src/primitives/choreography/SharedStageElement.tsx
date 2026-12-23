import { ViewTransition, useEffect, useId, useLayoutEffect, useState, type ReactNode } from 'react'
import { isReducedMotionPreferred } from '../../motion/ripple.ts'
import { useDesignSystemRuntime } from '../control-contract.ts'

const useIsomorphicLayoutEffect = typeof window !== 'undefined' ? useLayoutEffect : useEffect
const activeSharedElementOwners = new Map<string, string>()

function sanitizeSharedKey(raw: string): string {
  return `dkf-sh-${raw.replace(/[^a-zA-Z0-9_-]/g, '-').slice(0, 56)}`
}

export interface SharedStageElementProps {
  /** Globally unique cross-view / cross-route element key (e.g. `work-cover-${work.id}`). */
  readonly sharedKey: string
  readonly disabled?: boolean
  readonly children: ReactNode
}

/**
 * Cross-route & card-to-detail shared-element transition primitive powered by React 19.3 `<ViewTransition>`:
 * - Enforces runtime key uniqueness atomically via `useLayoutEffect` ownership before paint so two
 *   simultaneously mounted nodes NEVER commit duplicate `<ViewTransition name="...">` tags.
 * - Automatically bypasses synthetic ViewTransition snapshots during browser `popstate` / back-swipe
 *   gestures via `DesignSystemProvider`'s `runtime.shouldBypassViewTransition()` hook.
 */
export function SharedStageElement({
  sharedKey,
  disabled = false,
  children,
}: SharedStageElementProps) {
  const runtime = useDesignSystemRuntime()
  const ownerId = useId()
  const safeName = sanitizeSharedKey(sharedKey)
  const [ownsName, setOwnsName] = useState(false)

  useIsomorphicLayoutEffect(() => {
    if (disabled) {
      setOwnsName(false)
      return undefined
    }
    const existing = activeSharedElementOwners.get(safeName)
    if (!existing || existing === ownerId) {
      activeSharedElementOwners.set(safeName, ownerId)
      setOwnsName(true)
    } else {
      setOwnsName(false)
    }
    return () => {
      if (activeSharedElementOwners.get(safeName) === ownerId) {
        activeSharedElementOwners.delete(safeName)
      }
    }
  }, [disabled, ownerId, safeName])

  const bypassed =
    disabled ||
    !ownsName ||
    Boolean(runtime.shouldBypassViewTransition?.()) ||
    (typeof document !== 'undefined' && isReducedMotionPreferred(document))

  if (bypassed) {
    return <>{children}</>
  }

  return (
    <ViewTransition name={safeName} default="none" share="dkf-vt-shared-stage">
      {children}
    </ViewTransition>
  )
}
