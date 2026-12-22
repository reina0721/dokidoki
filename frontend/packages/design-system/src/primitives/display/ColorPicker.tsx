import { useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from 'react'
import {
  PRESET_THEME_PALETTES,
  formatHexWithAlpha,
  hexToHsv,
  hexWithAlpha,
  hsvToHex,
  parseHexWithAlpha,
  type HsvColor,
} from '../../tokens/palette.ts'
import { TextField } from '../forms/TextField.tsx'

export interface ColorPickerProps {
  readonly value: string
  readonly onValueChange: (hex: string) => void
  readonly enableAlpha?: boolean
  readonly showPresets?: boolean
  readonly hexPlaceholder?: string
}

function clamp01(v: number): number {
  return Math.max(0, Math.min(1, v))
}

/**
 * KIRAKIRA-Cerasus-inspired custom 2D HSB optical color picker:
 * - Interactive Saturation/Brightness spectrum plane with glowing dual-ring thumb.
 * - Smooth rainbow Hue slider rail + optional checkerboard Alpha rail (`enableAlpha`).
 * - Optional 7 character palette quick-pick dots (`showPresets`) + `#` HEX TextField input.
 * - 100% free of OS native `<input type="color">`.
 */
export function ColorPicker({
  value,
  onValueChange,
  enableAlpha = false,
  showPresets = false,
  hexPlaceholder = 'F06E8E',
}: ColorPickerProps) {
  const parsed = parseHexWithAlpha(value)
  const [hsv, setHsv] = useState<HsvColor>(() => hexToHsv(parsed.hex))
  const [alpha, setAlpha] = useState<number>(() => (enableAlpha ? parsed.alpha : 1))
  const [hexDraft, setHexDraft] = useState<string>(() =>
    (enableAlpha ? formatHexWithAlpha(parsed.hex, parsed.alpha) : parsed.hex).slice(1).toUpperCase(),
  )

  const planeRef = useRef<HTMLDivElement>(null)
  const hueRef = useRef<HTMLDivElement>(null)
  const alphaRef = useRef<HTMLDivElement>(null)
  const internalEmitRef = useRef<string>(
    enableAlpha ? formatHexWithAlpha(parsed.hex, parsed.alpha) : parsed.hex,
  )

  useEffect(() => {
    const incoming = enableAlpha ? formatHexWithAlpha(parsed.hex, parsed.alpha) : parsed.hex
    if (incoming !== internalEmitRef.current) {
      internalEmitRef.current = incoming
      setHsv(hexToHsv(parsed.hex))
      setAlpha(enableAlpha ? parsed.alpha : 1)
      setHexDraft(incoming.slice(1).toUpperCase())
    }
  }, [enableAlpha, parsed.alpha, parsed.hex])

  const emitColor = (nextHsv: HsvColor, nextAlpha: number) => {
    setHsv(nextHsv)
    setAlpha(nextAlpha)
    const baseHex = hsvToHex(nextHsv)
    const out = enableAlpha ? formatHexWithAlpha(baseHex, nextAlpha) : baseHex
    internalEmitRef.current = out
    setHexDraft(out.slice(1).toUpperCase())
    onValueChange(out)
  }

  const updateFromPlaneEvent = (clientX: number, clientY: number) => {
    const el = planeRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0 || rect.height <= 0) return
    const s = clamp01((clientX - rect.left) / rect.width)
    const v = clamp01(1 - (clientY - rect.top) / rect.height)
    emitColor({ h: hsv.h, s, v }, alpha)
  }

  const updateFromHueEvent = (clientX: number) => {
    const el = hueRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0) return
    const ratio = clamp01((clientX - rect.left) / rect.width)
    emitColor({ h: Math.min(359.9, ratio * 360), s: hsv.s, v: hsv.v }, alpha)
  }

  const updateFromAlphaEvent = (clientX: number) => {
    const el = alphaRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    if (rect.width <= 0) return
    const nextAlpha = Math.round(clamp01((clientX - rect.left) / rect.width) * 100) / 100
    emitColor(hsv, nextAlpha)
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

  const handleAlphaPointerDown = (event: ReactPointerEvent<HTMLDivElement>) => {
    event.preventDefault()
    event.currentTarget.setPointerCapture?.(event.pointerId)
    updateFromAlphaEvent(event.clientX)
  }

  const handleAlphaPointerMove = (event: ReactPointerEvent<HTMLDivElement>) => {
    if (!event.currentTarget.hasPointerCapture?.(event.pointerId)) return
    updateFromAlphaEvent(event.clientX)
  }

  const pureHueHex = hsvToHex({ h: hsv.h, s: 1, v: 1 })
  const activeHex = hsvToHex(hsv)
  const activeRgba = hexWithAlpha(activeHex, enableAlpha ? alpha : 1)
  const maxHexChars = enableAlpha ? 8 : 6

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

      {enableAlpha ? (
        <div
          ref={alphaRef}
          role="slider"
          tabIndex={0}
          aria-label="Color opacity"
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(alpha * 100)}
          data-testid="color-picker-alpha"
          className="dkf-color-picker__alpha-rail"
          onPointerDown={handleAlphaPointerDown}
          onPointerMove={handleAlphaPointerMove}
        >
          <div
            className="dkf-color-picker__alpha-gradient"
            style={{
              background: `linear-gradient(to right, ${hexWithAlpha(activeHex, 0)}, ${activeHex})`,
            }}
          />
          <div
            className="dkf-color-picker__hue-thumb"
            style={{ left: `${alpha * 100}%` }}
          >
            <span className="dkf-color-picker__thumb-inner" style={{ backgroundColor: activeRgba }} />
          </div>
        </div>
      ) : null}

      {showPresets ? (
        <div className="dkf-color-picker__presets">
          {PRESET_THEME_PALETTES.map(preset => (
            <button
              key={preset.id}
              type="button"
              aria-label={preset.subtitle}
              data-testid={`color-picker-preset-${preset.id}`}
              className="dkf-color-picker__preset-dot"
              style={{
                backgroundColor: preset.hex,
                boxShadow:
                  activeHex.toLowerCase() === preset.hex.toLowerCase()
                    ? `0 0 0 2px var(--dkf-bg), 0 0 0 4px ${preset.hex}`
                    : undefined,
              }}
              onClick={() => emitColor(hexToHsv(preset.hex), alpha)}
            />
          ))}
        </div>
      ) : null}

      <div className="dkf-color-picker__footer">
        <span
          aria-hidden="true"
          className="dkf-color-picker__swatch"
          style={{ backgroundColor: activeRgba }}
        />
        <div style={{ flex: 1 }}>
          <TextField
            value={hexDraft}
            prefix="#"
            hideClear
            maxLength={maxHexChars}
            suffix={enableAlpha ? `${Math.round(alpha * 100)}%` : undefined}
            placeholder={hexPlaceholder}
            aria-label="HEX color"
            data-testid="color-picker-hex-input"
            onValueChange={raw => {
              const filtered = raw.replace(/[^0-9a-fA-F]/g, '').slice(0, maxHexChars).toUpperCase()
              setHexDraft(filtered)
              if (filtered.length === 6 || (enableAlpha && filtered.length === 8)) {
                const p = parseHexWithAlpha(`#${filtered.toLowerCase()}`)
                const nextOut = enableAlpha ? formatHexWithAlpha(p.hex, p.alpha) : p.hex
                internalEmitRef.current = nextOut
                setHsv(hexToHsv(p.hex))
                if (enableAlpha) setAlpha(p.alpha)
                onValueChange(nextOut)
              }
            }}
          />
        </div>
      </div>
    </div>
  )
}
