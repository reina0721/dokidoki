import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import { hexToHsv, hsvToHex, normalizeHexColor, type HsvColor } from '../tokens/palette.ts'
import { TextField } from './TextField.tsx'

export interface ColorPickerProps {
  readonly value: string
  readonly onValueChange: (hex: string) => void
  readonly hexPlaceholder?: string
}

function clamp01(v: number): number {
  return Math.max(0, Math.min(1, v))
}

/**
 * KIRAKIRA-Cerasus-inspired custom 2D HSB optical color picker:
 * - Interactive Saturation/Brightness spectrum plane with glowing dual-ring thumb.
 * - Smooth rainbow Hue slider rail with 1:1 pointer capture tracking.
 * - Live swatch preview + `#` HEX TextField input (100% free of OS native `<input type="color">`).
 */
export function ColorPicker({
  value,
  onValueChange,
  hexPlaceholder = 'F06E8E',
}: ColorPickerProps) {
  const normalized = normalizeHexColor(value)
  const [hsv, setHsv] = useState<HsvColor>(() => hexToHsv(normalized))
  const [hexDraft, setHexDraft] = useState<string>(() => normalized.slice(1).toUpperCase())
  const planeRef = useRef<HTMLDivElement>(null)
  const hueRef = useRef<HTMLDivElement>(null)
  const internalEmitRef = useRef<string>(normalized)

  useEffect(() => {
    if (normalized !== internalEmitRef.current) {
      internalEmitRef.current = normalized
      setHsv(hexToHsv(normalized))
      setHexDraft(normalized.slice(1).toUpperCase())
    }
  }, [normalized])

  const commitHsv = (next: HsvColor) => {
    setHsv(next)
    const nextHex = hsvToHex(next)
    internalEmitRef.current = nextHex
    setHexDraft(nextHex.slice(1).toUpperCase())
    onValueChange(nextHex)
  }

  const updateFromPlaneEvent = (clientX: number, clientY: number) => {
    const el = planeRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    const s = clamp01((clientX - rect.left) / rect.width)
    const v = clamp01(1 - (clientY - rect.top) / rect.height)
    commitHsv({ h: hsv.h, s, v })
  }

  const updateFromHueEvent = (clientX: number) => {
    const el = hueRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0) return
    const ratio = clamp01((clientX - rect.left) / rect.width)
    commitHsv({ h: Math.min(359.9, ratio * 360), s: hsv.s, v: hsv.v })
  }

  const handlePlanePointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    event.preventDefault()
    event.currentTarget.setPointerCapture?.(event.pointerId)
    updateFromPlaneEvent(event.clientX, event.clientY)
  }

  const handlePlanePointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (!event.currentTarget.hasPointerCapture?.(event.pointerId)) return
    updateFromPlaneEvent(event.clientX, event.clientY)
  }

  const handleHuePointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    event.preventDefault()
    event.currentTarget.setPointerCapture?.(event.pointerId)
    updateFromHueEvent(event.clientX)
  }

  const handleHuePointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (!event.currentTarget.hasPointerCapture?.(event.pointerId)) return
    updateFromHueEvent(event.clientX)
  }

  const pureHueHex = hsvToHex({ h: hsv.h, s: 1, v: 1 })
  const activeHex = hsvToHex(hsv)

  return (
    <div className="dkf-color-picker" data-testid="dkf-color-picker">
      <div
        ref={planeRef}
        role="slider"
        tabIndex={0}
        aria-label="Color saturation and brightness"
        aria-valuetext={activeHex}
        data-testid="color-picker-plane"
        className="dkf-color-picker__plane"
        style={{ backgroundColor: pureHueHex }}
        onPointerDown={handlePlanePointerDown}
        onPointerMove={handlePlanePointerMove}
      >
        <div className="dkf-color-picker__plane-white" />
        <div className="dkf-color-picker__plane-black" />
        <div
          className="dkf-color-picker__thumb"
          style={{
            left: `${hsv.s * 100}%`,
            top: `${(1 - hsv.v) * 100}%`,
          }}
        >
          <span className="dkf-color-picker__thumb-inner" style={{ backgroundColor: activeHex }} />
        </div>
      </div>

      <div
        ref={hueRef}
        role="slider"
        tabIndex={0}
        aria-label="Color hue"
        aria-valuemin={0}
        aria-valuemax={360}
        aria-valuenow={Math.round(hsv.h)}
        data-testid="color-picker-hue"
        className="dkf-color-picker__hue-rail"
        onPointerDown={handleHuePointerDown}
        onPointerMove={handleHuePointerMove}
      >
        <div
          className="dkf-color-picker__hue-thumb"
          style={{ left: `${(hsv.h / 360) * 100}%` }}
        >
          <span className="dkf-color-picker__thumb-inner" style={{ backgroundColor: pureHueHex }} />
        </div>
      </div>

      <div className="dkf-color-picker__footer">
        <span
          aria-hidden="true"
          className="dkf-color-picker__swatch"
          style={{ backgroundColor: activeHex }}
        />
        <div style={{ flex: 1 }}>
          <TextField
            value={hexDraft}
            prefix="#"
            hideClear
            maxLength={6}
            placeholder={hexPlaceholder}
            aria-label="HEX color"
            data-testid="color-picker-hex-input"
            onValueChange={raw => {
              const filtered = raw.replace(/[^0-9a-fA-F]/g, '').slice(0, 6).toUpperCase()
              setHexDraft(filtered)
              if (filtered.length === 6) {
                const validHex = `#${filtered.toLowerCase()}`
                internalEmitRef.current = validHex
                setHsv(hexToHsv(validHex))
                onValueChange(validHex)
              }
            }}
          />
        </div>
      </div>
    </div>
  )
}
