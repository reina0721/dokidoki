import { useEffect, useRef, useState, type ReactNode } from 'react'

export interface MorphSwapProps {
  /** Key identifying the currently displayed visual state; transitions trigger only when this changes. */
  readonly stateKey: string | number | boolean
  readonly className?: string
  readonly testId?: string
  readonly children: ReactNode
}

interface OutgoingSnapshot {
  readonly key: string
  readonly node: ReactNode
}

const MORPH_DURATION_MS = 175

/**
 * In-place optical micro-blur cross-morph container (`grid-area: 1 / 1`, zero layout jump):
 * - Initial mount renders cleanly at `0ms` with no ambient entrance.
 * - State changes stack outgoing and incoming layers briefly (`opacity` + `scale(0.88 <-> 1)` +
 *   transient `blur(1.5px) -> none`), leaving `filter: none` at rest so no GPU layer lingers.
 * - Under `reducedMotion`, CSS degrades smoothly to a calm `110ms` opacity crossfade.
 */
export function MorphSwap({ stateKey, className, testId, children }: MorphSwapProps) {
  const keyStr = String(stateKey)
  const prevRef = useRef<{ key: string; node: ReactNode }>({ key: keyStr, node: children })
  const [outgoing, setOutgoing] = useState<OutgoingSnapshot | null>(null)
  const [animating, setAnimating] = useState(false)
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)

  useEffect(() => {
    if (prevRef.current.key !== keyStr) {
      setOutgoing({ key: prevRef.current.key, node: prevRef.current.node })
      setAnimating(true)
      if (timerRef.current !== null) clearTimeout(timerRef.current)
      timerRef.current = setTimeout(() => {
        timerRef.current = null
        setOutgoing(null)
        setAnimating(false)
      }, MORPH_DURATION_MS)
    }
    prevRef.current = { key: keyStr, node: children }
  }, [children, keyStr])

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) clearTimeout(timerRef.current)
    }
  }, [])

  return (
    <span
      data-testid={testId}
      data-morph-state={keyStr}
      data-morphing={animating ? 'true' : undefined}
      className={['dkf-morph-swap', className].filter(Boolean).join(' ')}
    >
      {outgoing ? (
        <span
          key={`out-${outgoing.key}`}
          aria-hidden="true"
          className="dkf-morph-swap__layer dkf-morph-swap__layer--out"
        >
          {outgoing.node}
        </span>
      ) : null}
      <span
        key={`in-${keyStr}`}
        className={[
          'dkf-morph-swap__layer',
          animating ? 'dkf-morph-swap__layer--in' : null,
        ]
          .filter(Boolean)
          .join(' ')}
      >
        {children}
      </span>
    </span>
  )
}
