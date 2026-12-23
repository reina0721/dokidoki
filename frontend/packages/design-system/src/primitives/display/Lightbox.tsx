import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { ChevronLeft, ChevronRight, RotateCcw, X, ZoomIn, ZoomOut } from 'lucide-react'
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent as ReactMouseEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
  type WheelEvent,
} from 'react'
import { rippleProps } from '../../motion/ripple.ts'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'
import { useDesignSystemMessages } from '../control-contract.ts'

export interface LightboxItem {
  readonly id: string
  readonly title: string
  readonly subtitle?: string
  readonly renderMedia: () => ReactNode
  readonly renderThumbnail?: () => ReactNode
}

export interface LightboxProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly items: readonly LightboxItem[]
  readonly activeIndex: number
  readonly onActiveIndexChange: (nextIndex: number) => void
  readonly actions?: ReactNode
  readonly closeLabel?: string
  readonly prevLabel?: string
  readonly nextLabel?: string
  readonly zoomInLabel?: string
  readonly zoomOutLabel?: string
  readonly resetZoomLabel?: string
  readonly testId?: string
}

function clamp(v: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, v))
}

interface TransformSnapshot {
  scale: number
  x: number
  y: number
}

/**
 * 60fps Compositor-Driven Full-Viewport Lightbox:
 * - Ref-driven direct `style.transform` during pan, focal-point wheel/double-click zoom,
 *   and 2-pointer touch pinch-to-zoom (zero React `useState` per pointermove frame).
 * - Clamps pan offsets against live stage & media dimensions so images can never be dragged off-screen.
 * - At `1x` resting scale, horizontal swipe gestures scrub smoothly to the previous/next image.
 * - Renders a bottom thumbnail filmstrip rail when `items.length > 1` and optional top `actions`.
 */
export function Lightbox({
  open,
  onOpenChange,
  items,
  activeIndex,
  onActiveIndexChange,
  actions,
  closeLabel,
  prevLabel,
  nextLabel,
  zoomInLabel,
  zoomOutLabel,
  resetZoomLabel,
  testId = 'lightbox',
}: LightboxProps) {
  const messages = useDesignSystemMessages()
  const safeCount = Math.max(1, items.length)
  const clampedIdx = clamp(activeIndex, 0, safeCount - 1)
  const current = items[clampedIdx]

  const stageRef = useRef<HTMLDivElement>(null)
  const mediaRef = useRef<HTMLDivElement>(null)
  const tfRef = useRef<TransformSnapshot>({ scale: 1, x: 0, y: 0 })
  const pointersRef = useRef<Map<number, { x: number; y: number }>>(new Map())
  const gestureRef = useRef<{
    mode: 'idle' | 'pan' | 'swipe' | 'pinch'
    startX: number
    startY: number
    baseX: number
    baseY: number
    initialPinchDist: number
    initialScale: number
  }>({
    mode: 'idle',
    startX: 0,
    startY: 0,
    baseX: 0,
    baseY: 0,
    initialPinchDist: 1,
    initialScale: 1,
  })

  // Only updated on discrete zoom steps / settle so topbar tabular readout renders without 60fps churn
  const [zoomPct, setZoomPct] = useState(100)

  const clampPan = useCallback((x: number, y: number, scale: number): { x: number; y: number } => {
    if (scale <= 1.01) return { x: 0, y: 0 }
    const stageRect = stageRef.current?.getBoundingClientRect()
    const mediaEl = mediaRef.current
    const baseW = mediaEl ? mediaEl.offsetWidth : (stageRect?.width ?? 800) * 0.8
    const baseH = mediaEl ? mediaEl.offsetHeight : (stageRect?.height ?? 600) * 0.72
    const stageW = stageRect?.width ?? baseW
    const stageH = stageRect?.height ?? baseH

    const maxX = Math.max((baseW * scale - stageW * 0.55) / 2, baseW * (scale - 1) * 0.5)
    const maxY = Math.max((baseH * scale - stageH * 0.55) / 2, baseH * (scale - 1) * 0.5)
    return {
      x: clamp(x, -maxX, maxX),
      y: clamp(y, -maxY, maxY),
    }
  }, [])

  const applyTransformToDom = useCallback((next: TransformSnapshot, animated: boolean) => {
    tfRef.current = next
    const el = mediaRef.current
    if (!el) return
    el.style.transition = animated ? 'transform 190ms var(--dkf-ease-out-smooth)' : 'none'
    el.style.transform = `translate3d(${next.x.toFixed(1)}px, ${next.y.toFixed(1)}px, 0) scale(${next.scale.toFixed(3)})`
  }, [])

  const resetView = useCallback(
    (animated = false) => {
      applyTransformToDom({ scale: 1, x: 0, y: 0 }, animated)
      setZoomPct(100)
    },
    [applyTransformToDom],
  )

  useEffect(() => {
    pointersRef.current.clear()
    gestureRef.current.mode = 'idle'
    resetView(false)
  }, [clampedIdx, open, resetView])

  const zoomAtFocalPoint = useCallback(
    (targetScaleRaw: number, focalClientX?: number, focalClientY?: number, animated = true) => {
      const prev = tfRef.current
      const nextScale = Number(clamp(targetScaleRaw, 1, 4).toFixed(3))
      if (nextScale <= 1.01) {
        resetView(animated)
        return
      }

      let nextX = prev.x
      let nextY = prev.y
      const stageRect = stageRef.current?.getBoundingClientRect()
      if (
        stageRect &&
        stageRect.width > 0 &&
        stageRect.height > 0 &&
        typeof focalClientX === 'number' &&
        typeof focalClientY === 'number'
      ) {
        const cx = stageRect.left + stageRect.width / 2
        const cy = stageRect.top + stageRect.height / 2
        const relX = focalClientX - cx
        const relY = focalClientY - cy
        const ratio = nextScale / Math.max(1, prev.scale)
        nextX = relX - (relX - prev.x) * ratio
        nextY = relY - (relY - prev.y) * ratio
      }

      const clamped = clampPan(nextX, nextY, nextScale)
      applyTransformToDom({ scale: nextScale, x: clamped.x, y: clamped.y }, animated)
      setZoomPct(Math.round(nextScale * 100))
    },
    [applyTransformToDom, clampPan, resetView],
  )

  const goPrev = useCallback(() => {
    if (safeCount <= 1) return
    onActiveIndexChange((clampedIdx - 1 + safeCount) % safeCount)
  }, [clampedIdx, onActiveIndexChange, safeCount])

  const goNext = useCallback(() => {
    if (safeCount <= 1) return
    onActiveIndexChange((clampedIdx + 1) % safeCount)
  }, [clampedIdx, onActiveIndexChange, safeCount])

  const handleWheel = (e: WheelEvent<HTMLDivElement>) => {
    e.preventDefault()
    const delta = e.deltaY < 0 ? 0.25 : -0.25
    zoomAtFocalPoint(tfRef.current.scale + delta, e.clientX, e.clientY, true)
  }

  const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 && e.pointerType === 'mouse') return
    if ((e.target as HTMLElement | null)?.closest('button')) return
    e.currentTarget.setPointerCapture?.(e.pointerId)
    pointersRef.current.set(e.pointerId, { x: e.clientX, y: e.clientY })

    if (pointersRef.current.size === 2) {
      const pts = [...pointersRef.current.values()]
      const dist = Math.max(12, Math.hypot(pts[1]!.x - pts[0]!.x, pts[1]!.y - pts[0]!.y))
      gestureRef.current = {
        mode: 'pinch',
        startX: (pts[0]!.x + pts[1]!.x) / 2,
        startY: (pts[0]!.y + pts[1]!.y) / 2,
        baseX: tfRef.current.x,
        baseY: tfRef.current.y,
        initialPinchDist: dist,
        initialScale: tfRef.current.scale,
      }
      return
    }

    gestureRef.current = {
      mode: tfRef.current.scale > 1.01 ? 'pan' : safeCount > 1 ? 'swipe' : 'idle',
      startX: e.clientX,
      startY: e.clientY,
      baseX: tfRef.current.x,
      baseY: tfRef.current.y,
      initialPinchDist: 1,
      initialScale: tfRef.current.scale,
    }
  }

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!pointersRef.current.has(e.pointerId)) return
    pointersRef.current.set(e.pointerId, { x: e.clientX, y: e.clientY })

    const g = gestureRef.current
    if (g.mode === 'pinch' && pointersRef.current.size >= 2) {
      const pts = [...pointersRef.current.values()]
      const dist = Math.max(12, Math.hypot(pts[1]!.x - pts[0]!.x, pts[1]!.y - pts[0]!.y))
      const midX = (pts[0]!.x + pts[1]!.x) / 2
      const midY = (pts[0]!.y + pts[1]!.y) / 2
      const nextScale = clamp((dist / g.initialPinchDist) * g.initialScale, 1, 4)
      const clamped = clampPan(g.baseX + (midX - g.startX), g.baseY + (midY - g.startY), nextScale)
      applyTransformToDom({ scale: nextScale, x: clamped.x, y: clamped.y }, false)
      return
    }

    if (g.mode === 'pan') {
      const rawX = g.baseX + (e.clientX - g.startX)
      const rawY = g.baseY + (e.clientY - g.startY)
      const clamped = clampPan(rawX, rawY, tfRef.current.scale)
      applyTransformToDom({ scale: tfRef.current.scale, x: clamped.x, y: clamped.y }, false)
    } else if (g.mode === 'swipe') {
      const dx = e.clientX - g.startX
      const dampedX = Math.sign(dx) * Math.min(140, Math.abs(dx) * 0.72)
      applyTransformToDom({ scale: 1, x: dampedX, y: 0 }, false)
    }
  }

  const handlePointerEnd = (e: ReactPointerEvent<HTMLDivElement>) => {
    pointersRef.current.delete(e.pointerId)
    const g = gestureRef.current
    if (g.mode === 'pinch') {
      setZoomPct(Math.round(tfRef.current.scale * 100))
      if (tfRef.current.scale <= 1.02) resetView(true)
    } else if (g.mode === 'swipe') {
      const dx = e.clientX - g.startX
      if (dx < -68) {
        resetView(false)
        goNext()
      } else if (dx > 68) {
        resetView(false)
        goPrev()
      } else {
        resetView(true)
      }
    }
    if (pointersRef.current.size === 0) {
      gestureRef.current.mode = 'idle'
    }
  }

  const handleDoubleClick = (e: ReactMouseEvent<HTMLDivElement>) => {
    if ((e.target as HTMLElement | null)?.closest('button')) return
    if (tfRef.current.scale > 1.05) {
      resetView(true)
    } else {
      zoomAtFocalPoint(2.2, e.clientX, e.clientY, true)
    }
  }

  const handleKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key === 'ArrowLeft') {
      e.preventDefault()
      goPrev()
    } else if (e.key === 'ArrowRight') {
      e.preventDefault()
      goNext()
    } else if (e.key === '+' || e.key === '=') {
      e.preventDefault()
      zoomAtFocalPoint(tfRef.current.scale + 0.25)
    } else if (e.key === '-') {
      e.preventDefault()
      zoomAtFocalPoint(tfRef.current.scale - 0.25)
    } else if (e.key === '0') {
      e.preventDefault()
      resetView(true)
    }
  }

  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Popup
          data-testid={testId}
          className="dkf-lightbox-popup"
          onKeyDown={handleKeyDown}
        >
          <div className="dkf-lightbox__topbar">
            <div style={{ display: 'flex', alignItems: 'center', gap: '12px', minWidth: 0 }}>
              <span
                className="dkf-tabular"
                style={{
                  padding: '4px 10px',
                  borderRadius: '99px',
                  backgroundColor: 'rgb(255 255 255 / 0.14)',
                  fontSize: '12.5px',
                  fontWeight: 700,
                }}
              >
                {clampedIdx + 1} / {safeCount}
              </span>
              <div style={{ minWidth: 0 }}>
                <BaseDialog.Title
                  style={{
                    margin: 0,
                    fontSize: '15px',
                    fontWeight: 700,
                    whiteSpace: 'nowrap',
                    overflow: 'hidden',
                    textOverflow: 'ellipsis',
                  }}
                >
                  {current?.title ?? ''}
                </BaseDialog.Title>
                {current?.subtitle ? (
                  <BaseDialog.Description
                    style={{ margin: 0, fontSize: '12px', color: 'rgb(255 255 255 / 0.72)' }}
                  >
                    {current.subtitle}
                  </BaseDialog.Description>
                ) : null}
              </div>
            </div>

            <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', flexShrink: 0 }}>
              {actions}
              <SoftIconButton
                size="sm"
                onTinted
                label={zoomOutLabel ?? messages.zoomOut}
                disabled={zoomPct <= 101}
                data-testid={`${testId}-zoom-out`}
                onClick={() => zoomAtFocalPoint(tfRef.current.scale - 0.5)}
              >
                <ZoomOut size={17} />
              </SoftIconButton>
              <span
                className="dkf-tabular"
                style={{ minWidth: '44px', textAlign: 'center', fontSize: '12.5px', fontWeight: 700 }}
              >
                {zoomPct}%
              </span>
              <SoftIconButton
                size="sm"
                onTinted
                label={zoomInLabel ?? messages.zoomIn}
                disabled={zoomPct >= 399}
                data-testid={`${testId}-zoom-in`}
                onClick={() => zoomAtFocalPoint(tfRef.current.scale + 0.5)}
              >
                <ZoomIn size={17} />
              </SoftIconButton>
              <SoftIconButton
                size="sm"
                onTinted
                label={resetZoomLabel ?? messages.resetZoom}
                data-testid={`${testId}-zoom-reset`}
                onClick={() => resetView(true)}
              >
                <RotateCcw size={16} />
              </SoftIconButton>
              <BaseDialog.Close
                render={
                  <SoftIconButton
                    size="sm"
                    onTinted
                    label={closeLabel ?? messages.close}
                    data-testid={`${testId}-close`}
                  >
                    <X size={18} />
                  </SoftIconButton>
                }
              />
            </div>
          </div>

          <div
            ref={stageRef}
            data-testid={`${testId}-stage`}
            className="dkf-lightbox__stage"
            onWheel={handleWheel}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={handlePointerEnd}
            onPointerCancel={handlePointerEnd}
            onDoubleClick={handleDoubleClick}
          >
            {safeCount > 1 ? (
              <SoftIconButton
                onTinted
                label={prevLabel ?? messages.prevPage}
                data-testid={`${testId}-prev`}
                onClick={goPrev}
                style={{ position: 'absolute', left: '18px', zIndex: 4, backgroundColor: 'rgb(255 255 255 / 0.14)' }}
              >
                <ChevronLeft size={22} />
              </SoftIconButton>
            ) : null}

            <div
              ref={mediaRef}
              data-testid={`${testId}-media`}
              className="dkf-lightbox__media"
              style={{
                width: 'min(80vw, 860px)',
              }}
            >
              {current?.renderMedia()}
            </div>

            {safeCount > 1 ? (
              <SoftIconButton
                onTinted
                label={nextLabel ?? messages.nextPage}
                data-testid={`${testId}-next`}
                onClick={goNext}
                style={{ position: 'absolute', right: '18px', zIndex: 4, backgroundColor: 'rgb(255 255 255 / 0.14)' }}
              >
                <ChevronRight size={22} />
              </SoftIconButton>
            ) : null}
          </div>

          <div className="dkf-lightbox__footer">
            <span className="dkf-lightbox__hint">
              {messages.lightboxHint}
            </span>

            {safeCount > 1 ? (
              <div className="dkf-lightbox__filmstrip" data-testid={`${testId}-filmstrip`}>
                {items.map((item, idx) => {
                  const active = idx === clampedIdx
                  return (
                    <button
                      {...rippleProps({ tone: 'tinted', layer: 'overlay' })}
                      key={item.id}
                      type="button"
                      aria-label={item.title}
                      aria-current={active ? 'true' : undefined}
                      data-active={active ? 'true' : undefined}
                      data-testid={`${testId}-thumb-${idx}`}
                      className="dkf-lightbox__thumb"
                      onClick={() => onActiveIndexChange(idx)}
                    >
                      {item.renderThumbnail ? item.renderThumbnail() : item.renderMedia()}
                    </button>
                  )
                })}
              </div>
            ) : (
              <span />
            )}

            <span aria-hidden="true" />
          </div>
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  )
}
