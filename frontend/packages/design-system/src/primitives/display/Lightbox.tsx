import { Dialog as BaseDialog } from '@base-ui/react/dialog'
import { ChevronLeft, ChevronRight, RotateCcw, X, ZoomIn, ZoomOut } from 'lucide-react'
import {
  useEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
  type WheelEvent,
} from 'react'
import { SoftIconButton } from '../actions/SoftIconButton.tsx'

export interface LightboxItem {
  readonly id: string
  readonly title: string
  readonly subtitle?: string
  readonly renderMedia: () => ReactNode
}

export interface LightboxProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly items: readonly LightboxItem[]
  readonly activeIndex: number
  readonly onActiveIndexChange: (nextIndex: number) => void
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

/**
 * Immersive full-viewport borderless Lightbox for illustrations, 9-grid dynamic photos, and comment attachments:
 * - Pure GPU `transform: translate3d(...) scale(...)` wheel & button zoom (`1x–3.5x`) + pointer-capture pan.
 * - Keyboard `ArrowLeft / ArrowRight / + / - / 0 / Escape` shortcuts.
 */
export function Lightbox({
  open,
  onOpenChange,
  items,
  activeIndex,
  onActiveIndexChange,
  closeLabel = 'Close viewer',
  prevLabel = 'Previous image',
  nextLabel = 'Next image',
  zoomInLabel = 'Zoom in',
  zoomOutLabel = 'Zoom out',
  resetZoomLabel = 'Reset zoom',
  testId = 'lightbox',
}: LightboxProps) {
  const safeCount = Math.max(1, items.length)
  const clampedIdx = clamp(activeIndex, 0, safeCount - 1)
  const current = items[clampedIdx]

  const [zoom, setZoom] = useState(1)
  const [pan, setPan] = useState<{ x: number; y: number }>({ x: 0, y: 0 })
  const [panning, setPanning] = useState(false)
  const panOriginRef = useRef<{ startX: number; startY: number; baseX: number; baseY: number }>({
    startX: 0,
    startY: 0,
    baseX: 0,
    baseY: 0,
  })

  useEffect(() => {
    setZoom(1)
    setPan({ x: 0, y: 0 })
  }, [clampedIdx, open])

  const adjustZoom = (delta: number) => {
    setZoom(prev => {
      const next = Number(clamp(prev + delta, 1, 3.5).toFixed(2))
      if (next <= 1.01) setPan({ x: 0, y: 0 })
      return next
    })
  }

  const goPrev = () => {
    if (safeCount <= 1) return
    onActiveIndexChange((clampedIdx - 1 + safeCount) % safeCount)
  }

  const goNext = () => {
    if (safeCount <= 1) return
    onActiveIndexChange((clampedIdx + 1) % safeCount)
  }

  const handleWheel = (e: WheelEvent<HTMLDivElement>) => {
    e.preventDefault()
    adjustZoom(e.deltaY < 0 ? 0.25 : -0.25)
  }

  const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (zoom <= 1.01 || e.button !== 0) return
    e.preventDefault()
    e.currentTarget.setPointerCapture?.(e.pointerId)
    setPanning(true)
    panOriginRef.current = {
      startX: e.clientX,
      startY: e.clientY,
      baseX: pan.x,
      baseY: pan.y,
    }
  }

  const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!panning || !e.currentTarget.hasPointerCapture?.(e.pointerId)) return
    setPan({
      x: panOriginRef.current.baseX + (e.clientX - panOriginRef.current.startX),
      y: panOriginRef.current.baseY + (e.clientY - panOriginRef.current.startY),
    })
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
      adjustZoom(0.25)
    } else if (e.key === '-') {
      e.preventDefault()
      adjustZoom(-0.25)
    } else if (e.key === '0') {
      e.preventDefault()
      setZoom(1)
      setPan({ x: 0, y: 0 })
    }
  }

  return (
    <BaseDialog.Root open={open} onOpenChange={onOpenChange}>
      <BaseDialog.Portal>
        <BaseDialog.Popup
          data-testid={testId}
          className="dkf-lightbox-popup"
          style={{ transition: 'opacity 200ms var(--dkf-ease-out-max)' }}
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

            <div style={{ display: 'inline-flex', alignItems: 'center', gap: '6px' }}>
              <SoftIconButton
                size="sm"
                onTinted
                label={zoomOutLabel}
                disabled={zoom <= 1.01}
                data-testid={`${testId}-zoom-out`}
                onClick={() => adjustZoom(-0.5)}
              >
                <ZoomOut size={17} />
              </SoftIconButton>
              <span className="dkf-tabular" style={{ minWidth: '42px', textAlign: 'center', fontSize: '12.5px', fontWeight: 700 }}>
                {Math.round(zoom * 100)}%
              </span>
              <SoftIconButton
                size="sm"
                onTinted
                label={zoomInLabel}
                disabled={zoom >= 3.49}
                data-testid={`${testId}-zoom-in`}
                onClick={() => adjustZoom(0.5)}
              >
                <ZoomIn size={17} />
              </SoftIconButton>
              <SoftIconButton
                size="sm"
                onTinted
                label={resetZoomLabel}
                data-testid={`${testId}-zoom-reset`}
                onClick={() => {
                  setZoom(1)
                  setPan({ x: 0, y: 0 })
                }}
              >
                <RotateCcw size={16} />
              </SoftIconButton>
              <BaseDialog.Close
                render={
                  <SoftIconButton size="sm" onTinted label={closeLabel} data-testid={`${testId}-close`}>
                    <X size={18} />
                  </SoftIconButton>
                }
              />
            </div>
          </div>

          <div
            data-testid={`${testId}-stage`}
            className="dkf-lightbox__stage"
            onWheel={handleWheel}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={() => setPanning(false)}
            onPointerCancel={() => setPanning(false)}
            onDoubleClick={() => {
              if (zoom > 1.05) {
                setZoom(1)
                setPan({ x: 0, y: 0 })
              } else {
                setZoom(2)
              }
            }}
          >
            {safeCount > 1 ? (
              <SoftIconButton
                onTinted
                label={prevLabel}
                data-testid={`${testId}-prev`}
                onClick={goPrev}
                style={{ position: 'absolute', left: '18px', zIndex: 4, backgroundColor: 'rgb(255 255 255 / 0.14)' }}
              >
                <ChevronLeft size={22} />
              </SoftIconButton>
            ) : null}

            <div
              data-testid={`${testId}-media`}
              className="dkf-lightbox__media"
              style={{
                width: 'min(80vw, 860px)',
                transform: `translate3d(${pan.x.toFixed(1)}px, ${pan.y.toFixed(1)}px, 0) scale(${zoom})`,
                transition: panning ? 'none' : 'transform 180ms var(--dkf-ease-out-smooth)',
              }}
            >
              {current?.renderMedia()}
            </div>

            {safeCount > 1 ? (
              <SoftIconButton
                onTinted
                label={nextLabel}
                data-testid={`${testId}-next`}
                onClick={goNext}
                style={{ position: 'absolute', right: '18px', zIndex: 4, backgroundColor: 'rgb(255 255 255 / 0.14)' }}
              >
                <ChevronRight size={22} />
              </SoftIconButton>
            ) : null}
          </div>

          <div className="dkf-lightbox__footer">
            <span style={{ fontSize: '12px', color: 'rgb(255 255 255 / 0.65)' }}>
              ← / → · Double-click or scroll to zoom
            </span>
            <span />
          </div>
        </BaseDialog.Popup>
      </BaseDialog.Portal>
    </BaseDialog.Root>
  )
}
