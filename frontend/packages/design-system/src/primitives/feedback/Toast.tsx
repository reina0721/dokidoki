import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from 'lucide-react'
import { useCallback, useRef, useState } from 'react'
import { Button } from '../actions/Button.tsx'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import { AcrylicSurface } from '../overlays/AcrylicSurface.tsx'

export type ToastTone = 'info' | 'success' | 'warning' | 'danger'
export type ToastLifecyclePhase = 'entering' | 'open' | 'exiting'

export interface ToastAction {
  readonly label: string
  readonly onClick: () => void
}

export interface ToastPushOptions {
  readonly durationMs?: number
  readonly action?: ToastAction
}

export interface ToastItem {
  readonly id: string
  readonly message: string
  readonly tone: ToastTone
  readonly durationMs: number
  readonly action?: ToastAction
  readonly phase: ToastLifecyclePhase
}

export function useToastQueue() {
  const [items, setItems] = useState<readonly ToastItem[]>([])
  const counterRef = useRef(0)
  const timersRef = useRef<Map<string, ReturnType<typeof setTimeout>>>(new Map())

  const dismissToast = useCallback((id: string) => {
    const existingTimer = timersRef.current.get(id)
    if (existingTimer) {
      clearTimeout(existingTimer)
      timersRef.current.delete(id)
    }

    setItems(prev =>
      prev.map(item => (item.id === id ? { ...item, phase: 'exiting' } : item)),
    )

    const removeTimer = setTimeout(() => {
      timersRef.current.delete(`rm:${id}`)
      setItems(prev => prev.filter(item => item.id !== id))
    }, 230)
    timersRef.current.set(`rm:${id}`, removeTimer)
  }, [])

  const pushToast = useCallback(
    (
      message: string,
      tone: ToastTone = 'info',
      durationOrOptions?: number | ToastPushOptions,
    ) => {
      const durationMs =
        typeof durationOrOptions === 'number'
          ? durationOrOptions
          : (durationOrOptions?.durationMs ?? 3600)
      const action =
        typeof durationOrOptions === 'object' ? durationOrOptions.action : undefined

      const id = `toast-${++counterRef.current}`
      const created: ToastItem = {
        id,
        message,
        tone,
        durationMs,
        action,
        phase: 'entering',
      }

      setItems(prev => {
        const next = [...prev, created]
        const active = next.filter(item => item.phase !== 'exiting')
        if (active.length <= 3) return next

        const overflowIds = new Set(active.slice(0, active.length - 3).map(item => item.id))
        for (const oldId of overflowIds) {
          const t = timersRef.current.get(oldId)
          if (t) {
            clearTimeout(t)
            timersRef.current.delete(oldId)
          }
          if (!timersRef.current.has(`rm:${oldId}`)) {
            const rm = setTimeout(() => {
              timersRef.current.delete(`rm:${oldId}`)
              setItems(curr => curr.filter(item => item.id !== oldId))
            }, 230)
            timersRef.current.set(`rm:${oldId}`, rm)
          }
        }
        return next.map(item => (overflowIds.has(item.id) ? { ...item, phase: 'exiting' } : item))
      })

      const promote = () => {
        setItems(prev =>
          prev.map(item =>
            item.id === id && item.phase === 'entering' ? { ...item, phase: 'open' } : item,
          ),
        )
      }

      if (typeof requestAnimationFrame === 'function') {
        requestAnimationFrame(() => requestAnimationFrame(promote))
      } else {
        setTimeout(promote, 16)
      }

      const autoTimer = setTimeout(() => {
        dismissToast(id)
      }, durationMs)
      timersRef.current.set(id, autoTimer)

      return id
    },
    [dismissToast],
  )

  return { items, pushToast, dismissToast }
}

export interface ToastStackProps {
  readonly items: readonly ToastItem[]
  readonly onDismiss: (id: string) => void
  readonly closeLabel?: string
}

function getToneColor(tone: ToastTone): string {
  switch (tone) {
    case 'success':
      return 'var(--dkf-success-text)'
    case 'warning':
      return 'var(--dkf-warning-text)'
    case 'danger':
      return 'var(--dkf-danger-text)'
    default:
      return 'var(--dkf-accent-text)'
  }
}

/**
 * Damped 3-layer micro-scale stacked notification viewport (Sonner + KIRAKIRA progress bar):
 * - Supports `info | success | warning | danger` semantic tones and inline reversible `action` buttons.
 * - Hovering smoothly fans all 3 cards apart; exiting cards immediately release `pointer-events`.
 */
export function ToastStack({ items, onDismiss, closeLabel = 'Close' }: ToastStackProps) {
  const [expanded, setExpanded] = useState(false)

  if (items.length === 0) return null

  const activeIdsNewestFirst = items
    .filter(item => item.phase !== 'exiting')
    .map(item => item.id)
    .toReversed()

  return (
    <div
      className="dkf-toast-region"
      role="status"
      aria-live="polite"
      data-testid="toast-stack-region"
      data-expanded={expanded ? 'true' : 'false'}
      onMouseEnter={() => setExpanded(true)}
      onMouseLeave={() => setExpanded(false)}
    >
      {items.map(item => {
        const frontIndex = activeIdsNewestFirst.indexOf(item.id)
        const isOverflow = frontIndex > 2
        const depth = Math.max(0, Math.min(2, frontIndex === -1 ? 0 : frontIndex))

        let inlineTransform: string | undefined
        let inlineOpacity: number | undefined
        if (item.phase === 'open') {
          if (isOverflow) {
            inlineTransform = 'translate3d(0, -34px, 0) scale(0.86)'
            inlineOpacity = 0
          } else if (expanded) {
            inlineTransform = `translate3d(0, ${-depth * 78}px, 0) scale(1)`
            inlineOpacity = 1
          } else {
            const offsetY = depth === 0 ? 0 : depth === 1 ? -15 : -28
            const scale = depth === 0 ? 1 : depth === 1 ? 0.95 : 0.9
            inlineTransform = `translate3d(0, ${offsetY}px, 0) scale(${scale})`
            inlineOpacity = depth === 0 ? 1 : depth === 1 ? 0.94 : 0.82
          }
        }

        return (
          <AcrylicSurface
            key={item.id}
            tier="floating"
            radius="md"
            data-testid="toast-card"
            data-tone={item.tone}
            data-phase={item.phase}
            data-depth={frontIndex}
            className="dkf-toast-card"
            style={{
              zIndex: 40 - (frontIndex === -1 ? 0 : frontIndex),
              transform: inlineTransform,
              opacity: inlineOpacity,
              pointerEvents: isOverflow || item.phase === 'exiting' ? 'none' : undefined,
              ['--dkf-toast-duration' as string]: `${item.durationMs}ms`,
            }}
          >
            <span
              aria-hidden="true"
              style={{
                color: getToneColor(item.tone),
                display: 'inline-flex',
                flexShrink: 0,
              }}
            >
              {item.tone === 'success' ? (
                <CheckCircle2 size={17} />
              ) : item.tone === 'warning' ? (
                <AlertTriangle size={17} />
              ) : item.tone === 'danger' ? (
                <AlertCircle size={17} />
              ) : (
                <Info size={17} />
              )}
            </span>
            <span style={{ flex: 1, fontSize: '13.5px', fontWeight: 560, color: 'var(--dkf-text-1)' }}>
              {item.message}
            </span>
            {item.action ? (
              <Button
                size="sm"
                variant="secondary"
                data-testid="toast-action-btn"
                onClick={() => {
                  item.action?.onClick()
                  onDismiss(item.id)
                }}
              >
                {item.action.label}
              </Button>
            ) : null}
            <SoftIconButton
              size="sm"
              label={closeLabel}
              onClick={() => onDismiss(item.id)}
              style={{ width: '26px', height: '26px' }}
            >
              <X size={13} />
            </SoftIconButton>
            <span aria-hidden="true" className="dkf-toast-card__progress" />
          </AcrylicSurface>
        )
      })}
    </div>
  )
}
