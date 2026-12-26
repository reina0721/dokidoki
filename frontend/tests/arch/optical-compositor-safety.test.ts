import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const frontendRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')

interface FileSnapshot {
  readonly relPath: string
  readonly content: string
}

function stripCssComments(css: string): string {
  return css.replace(/\/\*[\s\S]*?\*\//g, '')
}

/**
 * Scans CSS rule blocks to enforce two GPU-compositor & WebKit optical invariants:
 * 1. Any selector declaring an active `backdrop-filter` MUST also declare `-webkit-backdrop-filter`.
 * 2. Any selector declaring an active `backdrop-filter` MUST NOT animate/transition `border-radius`,
 *    `width`, `height`, or `all` (to prevent offscreen blur-mask re-rasterization jank).
 */
export function findCompositorCssViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const body = match[2] ?? ''
      const hasActiveBackdrop = /(?:^|;)\s*backdrop-filter\s*:\s*(?!none\b)[^;]+/i.test(body)
      if (!hasActiveBackdrop) continue

      const hasWebkitPrefix = /(?:^|;)\s*-webkit-backdrop-filter\s*:\s*(?!none\b)[^;]+/i.test(body)
      if (!hasWebkitPrefix) {
        violations.push(`${file.relPath} [${selector}]: active backdrop-filter must pair with -webkit-backdrop-filter`)
      }

      const transitionMatches = [...body.matchAll(/(?:^|;)\s*transition(?:-property)?\s*:([^;]+)/gi)]
      for (const tm of transitionMatches) {
        const value = tm[1] ?? ''
        if (/\b(?:border-radius|width|height|all)\b/i.test(value)) {
          violations.push(
            `${file.relPath} [${selector}]: backdrop-filter surface forbids transitioning border-radius/width/height/all (${value.trim()})`,
          )
        }
      }
    }
  }
  return violations
}

/**
 * Forbids `border-radius` transitions that use overshooting `linear(...)` springs or
 * interpolate against `>= 100px` (`999px`/`9999px`) sentinel capsule radii (which cause
 * dead-zone delays and negative-clamped `0px` square-brick glitches).
 */
export function findCornerMorphViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const body = match[2] ?? ''
      const transitions = [...body.matchAll(/(?:^|;)\s*transition(?:-property)?\s*:([^;]+)/gi)]
      const transitionsRadius = transitions.some(tm => /\bborder-radius\b/i.test(tm[1] ?? ''))
      if (!transitionsRadius) continue

      for (const tm of transitions) {
        const val = tm[1] ?? ''
        if (/border-radius[^,]*linear\s*\(/i.test(val)) {
          violations.push(
            `${file.relPath} [${selector}]: border-radius transition must never use overshooting linear() spring curves`,
          )
        }
      }

      const radiusDecl = body.match(/(?:^|;)\s*border-radius\s*:\s*([^;]+)/i)?.[1] ?? ''
      const pxValues = [...radiusDecl.matchAll(/(\d+(?:\.\d+)?)px\b/gi)].map(m => Number(m[1]))
      if (pxValues.some(px => px >= 100) || /--dkf-radius-pill\b/.test(radiusDecl)) {
        violations.push(
          `${file.relPath} [${selector}]: transitioning border-radius must use real geometric pixel radii (< 100px), never 999px/pill sentinels`,
        )
      }
    }
  }
  return violations
}

const BORDERLESS_BLOCK_SELECTOR_PREFIXES = [
  '.dkf-acrylic',
  '.dkf-btn',
  '.dkf-soft-icon-btn',
  '.dkf-fab',
  '.dkf-toggle-btn',
  '.dkf-field',
  '.dkf-textarea',
  '.dkf-otp-slot',
  '.dkf-number-field',
  '.dkf-tag-input',
  '.dkf-dropzone',
  '.dkf-switch',
  '.dkf-checkbox',
  '.dkf-check-card',
  '.dkf-radio-card',
  '.dkf-radio',
  '.dkf-select-trigger',
  '.dkf-option-item',
  '.dkf-combobox',
  '.dkf-capsule-slider',
  '.dkf-tabbar',
  '.dkf-tab-item',
  '.dkf-segmented',
  '.dkf-pagination',
  '.dkf-accordion',
  '.dkf-drawer-popup',
  '.dkf-menu-popup',
  '.dkf-menu-item',
  '.dkf-tooltip-popup',
  '.dkf-hover-card',
  '.dkf-inline-alert',
  '.dkf-skeleton',
  '.dkf-badge',
  '.dkf-tag',
  '.dkf-thumb-card',
  '.dkf-palette-card',
  '.dkf-scheme-card',
  '.dkf-toast-card',
  '.dkf-datetime-trigger',
  '.dkf-cropper',
  '.dkf-rich-comment',
  '.dkf-status-stage',
  '.dkf-mini-stage',
  '.dkf-route-progress',
  '.dkf-alert-modal',
  '.dkf-shading-icon',
  '.dkf-dev-ramp-swatch',
  '.dkf-dev-font-stage',
  '.dkf-media-image',
  '.dkf-input-shell',
  '.dkf-hold-btn',
  '.dkf-cover-scope',
  '.dkf-boot-veil',
  '.dkf-async-stage',
  '.dkf-feed-footer',
]

/**
 * Enforces the KIRAKIRA block-without-outline rule: core block surfaces, buttons,
 * inputs, switches, tabs, cards, and toasts must never wrap themselves in 1px solid borders.
 */
export function findBlockBorderViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const targetsBlock = BORDERLESS_BLOCK_SELECTOR_PREFIXES.some(prefix =>
        selector
          .split(',')
          .map(s => s.trim())
          .some(
            s =>
              s === prefix ||
              s.startsWith(`${prefix}:`) ||
              s.startsWith(`${prefix}[`) ||
              s.startsWith(`${prefix}--`),
          ),
      )
      if (!targetsBlock) continue

      const body = match[2] ?? ''
      for (const bm of body.matchAll(/(?:^|;)\s*border(?:-(?:top|right|bottom|left))?(?:-width)?\s*:\s*([^;]+)/gi)) {
        const value = (bm[1] ?? '').trim()
        if (!/^(?:0(?:px)?|none)\b/i.test(value)) {
          violations.push(
            `${file.relPath} [${selector}]: block element forbids outer border stroke (${value}); separate layers via pure luminance & soft air shadow`,
          )
        }
      }
    }
  }
  return violations
}

const RAW_COLOR_REGEX = /#[0-9a-fA-F]{3,8}\b|\brgba?\s*\(|\bhsla?\s*\(/

/**
 * Enforces semantic token consumption outside packages/design-system.
 */
export function findRawColorViolations(consumerFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of consumerFiles) {
    if (file.relPath.startsWith('packages/design-system/')) continue
    if (file.relPath.startsWith('packages/host-ports/')) continue
    if (file.relPath.startsWith('packages/contracts-sdk/')) continue
    if (file.relPath.startsWith('packages/i18n/')) continue
    const stripped = file.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    if (RAW_COLOR_REGEX.test(stripped)) {
      violations.push(
        `${file.relPath}: raw hex/rgb/hsl color literal detected; consume --dkf-* tokens or @dokidoki/design-system presets`,
      )
    }
  }
  return violations
}

const DEBUG_JARGON_REGEX = /\b(?:WAAPI|OKLCH|Tier\s*[12]|Proxy\s*Probe|IME\s*Enter\s*Guard)\b/i

/**
 * Prevents engineering debug jargon from leaking into user-facing community routes or locale files.
 */
/**
 * Enforces named motion curve tokens (`--dkf-ease-*`): anonymous `cubic-bezier(...)` literals
 * are only permitted inside `:root` custom property definitions (`--dkf-*: cubic-bezier(...)`).
 */
export function findAnonymousCubicBezierViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    const lines = cleaned.split(/\r?\n/)
    for (let i = 0; i < lines.length; i += 1) {
      const line = lines[i] ?? ''
      if (!/cubic-bezier\s*\(/i.test(line)) continue
      if (/^\s*--dkf-[a-z0-9-]+\s*:\s*cubic-bezier\s*\(/i.test(line)) continue
      violations.push(
        `${file.relPath}:${i + 1}: anonymous cubic-bezier(...) literal detected outside --dkf-* token definition (${line.trim()})`,
      )
    }
  }
  return violations
}

/**
 * Enforces Flex-aware vertical height propagation on `.dkf-scroll-area` so nested modals,
 * drawers, and alert dialogs never regress back to `display: block` + `height: 100%` (which
 * collapses to `auto` inside `max-height`-only flex parents and locks scrolling on short viewports).
 */
export function findScrollAreaFlexChainViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const scrollFile = cssFiles.find(f => f.relPath.endsWith('arsenal-nav-overlays-display.css'))
  if (!scrollFile) {
    return ['arsenal-nav-overlays-display.css not found while checking .dkf-scroll-area flex chain']
  }
  const cleaned = stripCssComments(scrollFile.content)
  const blockMatch = cleaned.match(/(?:^|\})\s*\.dkf-scroll-area\s*\{([^{}]+)\}/)
  if (!blockMatch) {
    return [`${scrollFile.relPath}: missing .dkf-scroll-area rule block`]
  }
  const body = blockMatch[1] ?? ''
  if (!/display\s*:\s*flex\b/i.test(body)) {
    violations.push(`${scrollFile.relPath}: .dkf-scroll-area must declare display: flex`)
  }
  if (!/flex-direction\s*:\s*column\b/i.test(body)) {
    violations.push(`${scrollFile.relPath}: .dkf-scroll-area must declare flex-direction: column`)
  }
  if (!/min-height\s*:\s*0\b/i.test(body)) {
    violations.push(`${scrollFile.relPath}: .dkf-scroll-area must declare min-height: 0`)
  }
  return violations
}

/**
 * Prevents optical clipping regressions across scroll viewports, 8px control halos,
 * ColorPicker corner thumbs, Lightbox filmstrip thumbs, and selectable cards:
 * 1. `.dkf-checkbox-row` & `.dkf-radio-row` MUST NOT declare `overflow: clip | hidden`
 *    (their 8px hover/focus circular halos expand outside padding, while `.dkf-ripple-layer` clips ripples independently).
 * 2. `.dkf-color-picker__plane` MUST NOT declare `overflow: clip | hidden` (protects the 20px thumb at 0%/100% corners).
 * 3. `.dkf-scroll-area--bleed-md` & its viewport MUST keep optical negative-margin bleed + padding,
 *    and `.dkf-lightbox__filmstrip` MUST keep >= 4px top padding for active thumb lift + 2px ring.
 * 4. Selected card states (`PaletteCard`, `ThemeSchemeCard`, `CheckCard`, `RadioCard`) MUST paint rings via `inset`,
 *    never bare outer `0 0 0 <n>px` rings that slice at `x=0` inside compact scroll containers.
 */
export function findOverflowClippingBleedViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  const inputsCss = cssFiles.find(f => f.relPath.endsWith('arsenal-inputs-selection.css'))
  const navCss = cssFiles.find(f => f.relPath.endsWith('arsenal-nav-overlays-display.css'))
  const coreCss = cssFiles.find(f => f.relPath.endsWith('base-tokens-and-core.css'))

  if (!inputsCss || !navCss || !coreCss) {
    return ['missing core design-system CSS stylesheets while checking overflow clipping bleed invariants']
  }

  for (const file of [coreCss, inputsCss, navCss]) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const body = match[2] ?? ''

      if (/(?:^|,|\s)\.(?:dkf-checkbox-row|dkf-radio-row)(?:\s|,|$)/.test(selector)) {
        if (/(?:^|;)\s*overflow(?:-[xy])?\s*:\s*(?:clip|hidden)\b/i.test(body)) {
          violations.push(
            `${file.relPath} [${selector}]: checkbox/radio rows must not clip overflow (slices 8px hover/focus halo)`,
          )
        }
      }

      if (/(?:^|,|\s)\.dkf-color-picker__plane(?:\s|,|$)/.test(selector)) {
        if (/(?:^|;)\s*overflow(?:-[xy])?\s*:\s*(?:clip|hidden)\b/i.test(body)) {
          violations.push(
            `${file.relPath} [${selector}]: .dkf-color-picker__plane must keep overflow: visible so corner thumbs are never sliced`,
          )
        }
      }

      if (
        /\.dkf-(?:palette|scheme)-card\[aria-checked=['"]true['"]\]|\.dkf-(?:check|radio)-card\[data-checked=['"]true['"]\]/.test(
          selector,
        )
      ) {
        const shadowMatch = body.match(/(?:^|;)\s*box-shadow\s*:\s*([^;]+)/i)
        if (shadowMatch) {
          const shadowVal = shadowMatch[1] ?? ''
          const hasOuterRing = shadowVal
            .split(',')
            .some(layer => !/\binset\b/i.test(layer) && /\b0\s+0\s+0\s+\d+(?:\.\d+)?px\b/i.test(layer))
          if (hasOuterRing) {
            violations.push(
              `${file.relPath} [${selector}]: selected card ring must use inset box-shadow so flush scroll edges never clip it`,
            )
          }
        }
      }
    }
  }

  const navCleaned = stripCssComments(navCss.content)
  const bleedRoot = navCleaned.match(/(?:^|\})\s*\.dkf-scroll-area--bleed-md\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (!/margin-inline\s*:\s*-\d+/i.test(bleedRoot)) {
    violations.push(`${navCss.relPath}: .dkf-scroll-area--bleed-md must declare negative margin-inline optical bleed`)
  }
  const bleedVp =
    navCleaned.match(/(?:^|\})\s*\.dkf-scroll-area--bleed-md\s*>\s*\.dkf-scroll-area__viewport\s*\{([^{}]+)\}/)?.[1] ??
    ''
  if (!/padding-inline\s*:\s*\d+px\s+\d+px/i.test(bleedVp)) {
    violations.push(
      `${navCss.relPath}: .dkf-scroll-area--bleed-md > .dkf-scroll-area__viewport must restore optical padding-inline`,
    )
  }

  const filmstripBody = navCleaned.match(/(?:^|\})\s*\.dkf-lightbox__filmstrip\s*\{([^{}]+)\}/)?.[1] ?? ''
  const padMatch = filmstripBody.match(/(?:^|;)\s*padding(?:-top|-block)?\s*:\s*(\d+(?:\.\d+)?)px/i)
  const topPad = padMatch ? Number(padMatch[1]) : 0
  if (topPad < 4) {
    violations.push(
      `${navCss.relPath}: .dkf-lightbox__filmstrip must keep >= 4px top padding for active thumb lift and ring (found ${topPad}px)`,
    )
  }

  return violations
}

/**
 * Enforces composite card ripple surface delegation, unified-envelope card integrity,
 * media overlay layering, recessed Segmented ripple visibility, and uniform grid row heights:
 * 1. Stage-plus-external-caption controls (`PaletteCard`, `ThemeSchemeCard`, `CheckCard`) and
 *    circular disc controls with outer badges (`Avatar`) MUST declare `data-dkf-ripple-surface`
 *    so ripples mount inside the visual stage/disc and never leak into bare captions or clip badges.
 * 2. Unified-envelope `ThumbCard` lifts, casts shadow, and presses as one `<article>` surface across
 *    cover + body: it MUST NOT trap `data-dkf-ripple-surface` on `.dkf-thumb-card__cover`, and MUST
 *    pass `data-dkf-ripple-passthrough` on both `href` link and `onClick` button primary triggers.
 * 3. Opaque media ripple hosts (`ThemeSchemeCard`, `CheckCard`, `ThumbCard`, `Lightbox`, `Avatar`) MUST
 *    explicitly declare `layer: 'overlay'` so artwork never swallows ripples.
 * 4. `.dkf-segmented--recessed` MUST dissolve `.dkf-segmented__item` (`isolation: auto`) and elevate
 *    `on-accent` `.dkf-ripple-layer` to `z-index: 2` so `.dkf-segmented__thumb` (`z-index: 2`) never buries it.
 * 5. `.dkf-palette-card` MUST declare `height: 100%`, and `.dkf-radio-group--cards > *` / `.dkf-radio-card`
 *    MUST propagate full row height so multi-line sibling cards never leave ragged bottoms or dead tails.
 */
export function findCompositeRippleSurfaceViolations(
  primitiveTsxFiles: readonly FileSnapshot[],
  cssFiles: readonly FileSnapshot[],
): string[] {
  const violations: string[] = []

  for (const file of primitiveTsxFiles) {
    const cleaned = file.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    const hasRipple = /\brippleProps\s*\(/.test(cleaned)
    const hasDelegatedStage =
      /className\s*=\s*["'][^"']*(?:dkf-(?:palette|scheme|check)-card__stage|dkf-avatar(?:\s|["']))/.test(
        cleaned,
      )
    if (hasRipple && hasDelegatedStage && !/data-dkf-ripple-surface/.test(cleaned)) {
      violations.push(
        `${file.relPath}: stage/disc primitive with rippleProps must declare data-dkf-ripple-surface on its visual __stage/.dkf-avatar`,
      )
    }

    if (file.relPath.endsWith('ThumbCard.tsx')) {
      if (/data-dkf-ripple-surface/.test(cleaned)) {
        violations.push(
          `${file.relPath}: unified-envelope ThumbCard must mount ripples on the full <article>, never trapping data-dkf-ripple-surface on __cover`,
        )
      }
      const passthroughHits = cleaned.match(/data-dkf-ripple-passthrough/g) ?? []
      if (passthroughHits.length < 2) {
        violations.push(
          `${file.relPath}: ThumbCard must pass data-dkf-ripple-passthrough on both href link and onClick button .dkf-thumb-card__primary triggers`,
        )
      }
    }

    const isOpaqueMediaPrimitive = /(?:ThemeSchemeCard|ThumbCard|Lightbox|Checkbox|Avatar)\.tsx$/.test(
      file.relPath,
    )
    if (isOpaqueMediaPrimitive && hasRipple && !/layer\s*:\s*['"]overlay['"]/.test(cleaned)) {
      violations.push(
        `${file.relPath}: opaque media ripple host must use layer: 'overlay' so artwork never swallows ripples`,
      )
    }
  }

  const coreCss = cssFiles.find(f => f.relPath.endsWith('base-tokens-and-core.css'))
  const inputsCss = cssFiles.find(f => f.relPath.endsWith('arsenal-inputs-selection.css'))
  if (!coreCss || !inputsCss) {
    return [...violations, 'missing base-tokens-and-core.css or arsenal-inputs-selection.css for composite card checks']
  }

  const coreCleaned = stripCssComments(coreCss.content)
  const paletteCardBlock = coreCleaned.match(/(?:^|\})\s*\.dkf-palette-card\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (!/height\s*:\s*100%/i.test(paletteCardBlock)) {
    violations.push(`${coreCss.relPath}: .dkf-palette-card must declare height: 100% to eliminate grid stretch dead-zones`)
  }
  const recessedSegItem =
    coreCleaned.match(/(?:^|\})\s*\.dkf-segmented--recessed\s+\.dkf-segmented__item\s*\{([^{}]+)\}/)?.[1] ?? ''
  const hasUnburiedRecessedRipple =
    /isolation\s*:\s*auto\b/i.test(recessedSegItem) &&
    /\.dkf-segmented--recessed\s+\.dkf-segmented__item\s*>\s*\.dkf-ripple-layer\[data-dkf-ripple-tone='on-accent'\]\s*\{[^}]*z-index\s*:\s*2\b/.test(
      coreCleaned,
    )
  if (!hasUnburiedRecessedRipple) {
    violations.push(
      `${coreCss.relPath}: .dkf-segmented--recessed must keep isolation: auto on .dkf-segmented__item and z-index: 2 on on-accent .dkf-ripple-layer so .dkf-segmented__thumb never buries active ripples`,
    )
  }

  const inputsCleaned = stripCssComments(inputsCss.content)
  const radioGridChild = inputsCleaned.match(/(?:^|\})\s*\.dkf-radio-group--cards\s*>\s*\*\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (!/display\s*:\s*flex\b/i.test(radioGridChild)) {
    violations.push(`${inputsCss.relPath}: .dkf-radio-group--cards > * must declare display: flex for uniform row height`)
  }
  const radioCardBlock = inputsCleaned.match(/(?:^|\})\s*\.dkf-radio-card\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (!/height\s*:\s*100%/i.test(radioCardBlock)) {
    violations.push(`${inputsCss.relPath}: .dkf-radio-card must declare height: 100% so sibling cards align flush`)
  }

  return violations
}

export function findDebugJargonViolations(userFacingFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of userFacingFiles) {
    const stripped = file.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    const hit = stripped.match(DEBUG_JARGON_REGEX)
    if (hit) {
      violations.push(`${file.relPath}: leaked engineering debug jargon "${hit[0]}" in user-facing UI/locales`)
    }
  }
  return violations
}

const LEDGER_HISTORICAL_DIFF_REGEX = /(?:以前|旧版|历史变更|本次对话|本次修改|之前实现|原先是)/

/**
 * Guards the living present-tense Interaction Details & Coupled Invariants Ledger:
 * 1. Forbids historical changelog / diff narrative phrases so the ledger stays strictly present-tense.
 * 2. Ensures every registered `--dkf-*` token exists in design-system / app-shell sources (zero stale tokens).
 * 3. Ensures every registered `testId` in the `靶位（testId）` table column exists in workspace source files
 *    (zero dangling demo/test anchors).
 */
export function findInvariantLedgerViolations(
  ledgerContent: string,
  sourceCorpus: string,
): string[] {
  const violations: string[] = []

  const histMatch = ledgerContent.match(LEDGER_HISTORICAL_DIFF_REGEX)
  if (histMatch) {
    violations.push(
      `interaction-details-and-invariants.md: forbids historical diff prose ("${histMatch[0]}"); maintain pure present-tense living state only`,
    )
  }

  const tokenMatches = new Set([...ledgerContent.matchAll(/`(--dkf-[a-z0-9-]+)`/g)].map(m => m[1] ?? ''))
  for (const token of tokenMatches) {
    if (!token) continue
    if (!sourceCorpus.includes(token)) {
      violations.push(`interaction-details-and-invariants.md: dangling token reference ${token} not found in source`)
    }
  }

  const lines = ledgerContent.split(/\r?\n/)
  let testIdColIdx = -1
  for (const line of lines) {
    if (!line.trim().startsWith('|')) {
      testIdColIdx = -1
      continue
    }
    const cells = line
      .split('|')
      .slice(1, -1)
      .map(c => c.trim())
    if (cells.some(c => c.includes('靶位（testId）'))) {
      testIdColIdx = cells.findIndex(c => c.includes('靶位（testId）'))
      continue
    }
    if (testIdColIdx >= 0 && cells[0] && !/^[-:]+$/.test(cells[0])) {
      const cell = cells[testIdColIdx] ?? ''
      for (const m of cell.matchAll(/`([a-z0-9-]+)`/g)) {
        const testId = m[1]
        if (!testId) continue
        if (!sourceCorpus.includes(testId)) {
          violations.push(
            `interaction-details-and-invariants.md: dangling testId anchor "${testId}" not found in workspace source`,
          )
        }
      }
    }
  }

  return violations
}

const EXITING_OVERLAY_SELECTORS = [
  '.dkf-overlay-backdrop',
  '.dkf-alert-backdrop',
  '.dkf-dialog-popup',
  '.dkf-alert-modal',
  '.dkf-popover-popup',
  '.dkf-select-popup',
  '.dkf-menu-popup',
  '.dkf-drawer-popup',
  '.dkf-hover-card',
  '.dkf-lightbox-popup',
  '.dkf-toast-card',
  '.dkf-boot-veil',
]

/**
 * Ensures every animated overlay surface and backdrop explicitly releases pointer events
 * (`pointer-events: none`) on `[data-ending-style]` so exiting layers never swallow clicks.
 */
export function findEndingOverlayPointerEventsViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const released = new Set<string>()
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const body = match[2] ?? ''
      if (!/(?:^|;)\s*pointer-events\s*:\s*none\b/i.test(body)) continue
      for (const part of selector.split(',').map(s => s.trim())) {
        if (!part.includes('data-ending-style')) continue
        for (const base of EXITING_OVERLAY_SELECTORS) {
          if (part.includes(base)) {
            released.add(base)
          }
        }
      }
    }
  }

  return EXITING_OVERLAY_SELECTORS.filter(sel => !released.has(sel)).map(
    sel => `${sel}[data-ending-style]: missing pointer-events: none (exiting overlay must never swallow clicks)`,
  )
}

const FAST_EXIT_OVERLAY_SELECTORS = [
  '.dkf-dialog-popup',
  '.dkf-alert-modal',
  '.dkf-popover-popup',
  '.dkf-select-popup',
  '.dkf-menu-popup',
  '.dkf-drawer-popup',
  '.dkf-hover-card',
  '.dkf-toast-card',
  '.dkf-boot-veil',
]

/**
 * Ensures every animated overlay, drawer, menu, hover card, and toast declares asymmetric
 * fast-exit timing (`--dkf-ease-in-fast`) on `[data-ending-style]`.
 */
export function findEndingFastExitCurveViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const covered = new Set<string>()
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const body = match[2] ?? ''
      if (!/--dkf-ease-in-fast\b/.test(body)) continue
      for (const part of selector.split(',').map(s => s.trim())) {
        if (!part.includes('data-ending-style')) continue
        for (const base of FAST_EXIT_OVERLAY_SELECTORS) {
          if (part.includes(base)) {
            covered.add(base)
          }
        }
      }
    }
  }

  return FAST_EXIT_OVERLAY_SELECTORS.filter(sel => !covered.has(sel)).map(
    sel => `${sel}[data-ending-style]: missing --dkf-ease-in-fast fast exit curve`,
  )
}

/**
 * Bans blanket `* { animation-duration: 0.01ms !important }` / `animation-iteration-count: 1 !important`
 * wildcard freezes inside reduced-motion CSS so functional loading spinners and progress indicators stay alive.
 */
export function findReducedMotionWildcardFreezeViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const ruleBlockRegex = /([^{}@]+)\{([^{}]+)\}/g

  for (const file of cssFiles) {
    const cleaned = stripCssComments(file.content)
    for (const match of cleaned.matchAll(ruleBlockRegex)) {
      const selector = (match[1] ?? '').trim()
      const body = match[2] ?? ''
      if (!/(?:^|,|\s)\*(?:\s|,|$|:)/.test(selector)) continue
      if (
        /animation-duration\s*:\s*0(?:\.0+)?\d*m?s\s*!important/i.test(body) ||
        /animation-iteration-count\s*:\s*1\s*!important/i.test(body)
      ) {
        violations.push(
          `${file.relPath} [${selector}]: forbids wildcard 0.01ms/1-iteration !important freeze; preserve functional spinners & indeterminate progress under reduced-motion`,
        )
      }
    }
  }

  return violations
}

/**
 * Prevents WAI-ARIA nested interactive violations: card/row primitives containing nested action slots
 * (`topRightAction`, `footerAction`, `<SoftIconButton`, `<button`) must never declare outer `role="button"`.
 */
export function findNestedInteractiveRoleButtonViolations(primitiveTsxFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  for (const file of primitiveTsxFiles) {
    const cleaned = file.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    if (!/\brole\s*=\s*['"]button['"]/.test(cleaned)) continue
    const hasNestedActions =
      /\b(?:topRightAction|footerAction)\b/.test(cleaned) ||
      /<(?:SoftIconButton|Button|button)\b/.test(cleaned)
    if (hasNestedActions) {
      violations.push(
        `${file.relPath}: outer role="button" combined with nested interactive controls violates WAI-ARIA; use stretched primary action (::after) inside semantic <article>/<li>`,
      )
    }
  }
  return violations
}

const REQUIRED_LOCALE_FONT_SELECTORS = [
  ':lang(zh-Hans)',
  ':lang(zh-Hant)',
  ':lang(ja)',
  ':lang(ko)',
  ':lang(en)',
] as const

/**
 * Enforces five-locale CJK & Latin `:lang(...)` font-stack routing in `base-tokens-and-core.css`.
 */
export function findLocaleFontRoutingViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const coreCss = cssFiles.find(f => f.relPath.endsWith('base-tokens-and-core.css'))
  if (!coreCss) {
    return ['base-tokens-and-core.css not found while checking five-locale :lang() font routing']
  }
  const cleaned = stripCssComments(coreCss.content)
  const violations: string[] = []
  for (const sel of REQUIRED_LOCALE_FONT_SELECTORS) {
    const idx = cleaned.indexOf(sel)
    if (idx < 0) {
      violations.push(`${coreCss.relPath}: missing ${sel} regional font-stack rule`)
      continue
    }
    const blockEnd = cleaned.indexOf('}', idx)
    const slice = blockEnd > idx ? cleaned.slice(idx, blockEnd) : ''
    if (!/--dkf-font-sans\s*:/.test(slice)) {
      violations.push(`${coreCss.relPath}: ${sel} block must define --dkf-font-sans`)
    }
  }
  return violations
}

/**
 * Enforces zero hardcoded `cubic-bezier(...)` strings inside `motion/view-transition.ts`
 * so theme circle transitions consume named `:root` `--dkf-ease-*` curves.
 */
export function findViewTransitionCubicBezierViolations(tsFiles: readonly FileSnapshot[]): string[] {
  const vt = tsFiles.find(f => f.relPath.endsWith('motion/view-transition.ts'))
  if (!vt) return ['motion/view-transition.ts not found']
  const stripped = vt.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
  if (/cubic-bezier\s*\(/i.test(stripped)) {
    return [`${vt.relPath}: raw cubic-bezier(...) literal forbidden; resolve named :root --dkf-ease-* tokens`]
  }
  return []
}

/**
 * Enforces that `CoverAtmosphereScope` only sets container-local `--dkf-local-*` tokens
 * and never mutates `--dkf-bg` or `document.documentElement`.
 */
export function findScopedAtmosphereGlobalLeakViolations(tsxFiles: readonly FileSnapshot[]): string[] {
  const scope = tsxFiles.find(f => f.relPath.endsWith('CoverAtmosphereScope.tsx'))
  if (!scope) return ['CoverAtmosphereScope.tsx not found']
  const stripped = scope.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
  const violations: string[] = []
  if (/--dkf-bg\b/.test(stripped)) {
    violations.push(`${scope.relPath}: CoverAtmosphereScope must never mutate global --dkf-bg canvas`)
  }
  if (/document\.documentElement/.test(stripped)) {
    violations.push(`${scope.relPath}: CoverAtmosphereScope must never write styles to document.documentElement`)
  }
  return violations
}

const EXIT_LIFECYCLE_OVERLAY_FILES = [
  'packages/design-system/src/primitives/overlays/ModalShell.tsx',
  'packages/design-system/src/primitives/overlays/AlertModal.tsx',
  'packages/design-system/src/primitives/overlays/AlertDialog.tsx',
  'packages/design-system/src/primitives/overlays/Dialog.tsx',
  'packages/design-system/src/primitives/overlays/Drawer.tsx',
  'packages/design-system/src/primitives/display/Lightbox.tsx',
]

/**
 * Enforces Exit Payload Retention & `onOpenChangeComplete` lifecycle invariants:
 * 1. Core modal/overlay primitives MUST wire `onOpenChangeComplete`.
 * 2. `ModalShell.tsx` MUST retain `dismissible` during `!open` via `useRetainedOverlayValue` so
 *    closing L2/L3 alerts never swap `<BaseAlertDialog.Root>` <-> `<BaseDialog.Root>` mid-exit.
 * 3. `SettingsCenterModal.tsx` MUST defer `setQuery('')` to `onOpenChangeComplete`, never wiping
 *    search results synchronously inside an `if (!appearanceOpen)` `useEffect`.
 * 4. `Lightbox.tsx` MUST NOT reset backdrop opacity synchronously in `pull-dismiss` close.
 */
export function findExitLifecycleViolations(tsxFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const byPath = new Map(tsxFiles.map(f => [f.relPath, f]))

  for (const rel of EXIT_LIFECYCLE_OVERLAY_FILES) {
    const file = byPath.get(rel)
    if (!file) {
      violations.push(`${rel}: missing overlay primitive while checking onOpenChangeComplete wiring`)
      continue
    }
    const stripped = file.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    if (!/\bonOpenChangeComplete\b/.test(stripped)) {
      violations.push(`${rel}: must expose and forward onOpenChangeComplete for clean post-exit resets`)
    }
  }

  const modalShell = byPath.get('packages/design-system/src/primitives/overlays/ModalShell.tsx')
  if (modalShell) {
    const stripped = modalShell.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    if (!/\buseRetainedOverlayValue\s*\(\s*open\b/.test(stripped)) {
      violations.push(
        `${modalShell.relPath}: BlockingAlertShell must retain dismissible/severity while closing via useRetainedOverlayValue(open, ...)`,
      )
    }
  }

  const settingsModal = byPath.get('packages/app-shell/src/settings/SettingsCenterModal.tsx')
  if (settingsModal) {
    const stripped = settingsModal.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    if (!/\bonOpenChangeComplete\b/.test(stripped)) {
      violations.push(
        `${settingsModal.relPath}: must reset search query inside Dialog onOpenChangeComplete`,
      )
    }
    const openEffectBlocks = [
      ...stripped.matchAll(
        /useEffect\s*\(\s*\(\)\s*=>\s*\{([\s\S]*?)\}\s*,\s*\[[^\]]*appearanceOpen[^\]]*\]\s*\)/g,
      ),
    ]
    for (const block of openEffectBlocks) {
      if (/\bsetQuery\s*\(\s*['"]['"]\s*\)/.test(block[1] ?? '')) {
        violations.push(
          `${settingsModal.relPath}: forbids calling setQuery('') synchronously inside !appearanceOpen useEffect (causes mid-exit split-pane flash)`,
        )
      }
    }
  }

  const lightbox = byPath.get('packages/design-system/src/primitives/display/Lightbox.tsx')
  if (lightbox) {
    const stripped = lightbox.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
    if (!/\buseRetainedOverlayValue\s*\(\s*open\b/.test(stripped)) {
      violations.push(
        `${lightbox.relPath}: Lightbox must freeze items/activeIndex while closing via useRetainedOverlayValue(open, ...)`,
      )
    }
    const dismissBlocks = [
      ...stripped.matchAll(/if\s*\(\s*shouldDismiss\s*\)\s*\{((?:[^{}]|\{[^{}]*\})*)\}/g),
    ]
    for (const block of dismissBlocks) {
      if (/\brestoreBackdropOpacity\s*\(\s*false\s*\)/.test(block[1] ?? '')) {
        violations.push(
          `${lightbox.relPath}: forbids calling restoreBackdropOpacity(false) synchronously on pull-dismiss close (causes opaque black flash mid-exit)`,
        )
      }
    }
  }

  return violations
}

function collectFiles(dir: string, exts: RegExp, out: FileSnapshot[] = []): FileSnapshot[] {
  if (!fs.existsSync(dir)) return out
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (['node_modules', '.output', '.nitro', '.tanstack', 'dist', 'generated'].includes(entry.name)) continue
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) {
      collectFiles(full, exts, out)
    } else if (exts.test(entry.name) && !/\.test\.(ts|tsx)$/.test(entry.name) && entry.name !== 'routeTree.gen.ts') {
      out.push({
        relPath: path.relative(frontendRoot, full).replaceAll('\\', '/'),
        content: fs.readFileSync(full, 'utf8'),
      })
    }
  }
  return out
}

/**
 * Enforces optical materiality & tactile craft invariants:
 * 1. Genuine two-tone AlertModal/AlertDialog tray contrast (`--dkf-acrylic-bg-2` light alpha <= 0.76
 *    vs `--dkf-tray-sheet-bg` light alpha >= 0.92, delta >= 0.16) + `.dkf-alert-modal__scroll`
 *    consuming `--dkf-tray-sheet-bg` and `--dkf-tray-sheet-shadow`.
 * 2. AlertModal staged reading-gaze choreography (`dkf-alert-body-in`, `dkf-alert-footer-in`,
 *    `70ms` title & `140ms` desc/footer stagger on `--dkf-ease-out-max`).
 * 3. Dialog title-bar drag offset composed on standalone CSS `translate:` (`--dkf-dialog-drag-x/y`),
 *    never colliding with `[data-ending-style]` / deference `transform`.
 * 4. Active bottom-out shadow collapse (`box-shadow: none`) across solid primary, semantic, and Fab buttons.
 * 5. Translucent `::selection` (`color-mix`), breathing theme caret (`dkf-caret-breathe`), and
 *    `ThumbCard` `:has(.dkf-thumb-card__meta-interactive:hover` focus deference.
 */
export function findTwoToneTrayAndTactileCraftViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const coreCss = cssFiles.find(f => f.relPath.endsWith('base-tokens-and-core.css'))
  const inputsCss = cssFiles.find(f => f.relPath.endsWith('arsenal-inputs-selection.css'))
  if (!coreCss || !inputsCss) {
    return ['missing core CSS files while verifying two-tone tray and tactile craft invariants']
  }

  const core = stripCssComments(coreCss.content)
  const inputs = stripCssComments(inputsCss.content)

  const rootBlock = core.match(/:root\s*\{([\s\S]*?)\n\}/)?.[1] ?? ''
  const trayBaseAlpha = Number(rootBlock.match(/--dkf-acrylic-bg-2\s*:\s*rgb\([^/]+\/\s*([0-9.]+)\)/)?.[1] ?? '1')
  const sheetAlpha = Number(rootBlock.match(/--dkf-tray-sheet-bg\s*:\s*rgb\([^/]+\/\s*([0-9.]+)\)/)?.[1] ?? '0')
  if (trayBaseAlpha > 0.76 || sheetAlpha < 0.92 || sheetAlpha - trayBaseAlpha < 0.16) {
    violations.push(
      `${coreCss.relPath}: two-tone tray requires genuine translucency delta (acrylic-bg-2=${trayBaseAlpha}, tray-sheet-bg=${sheetAlpha})`,
    )
  }

  const alertScrollBlock = core.match(/\.dkf-alert-modal__scroll\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (
    !/var\(--dkf-tray-sheet-bg\)/.test(alertScrollBlock) ||
    !/var\(--dkf-tray-sheet-shadow\)/.test(alertScrollBlock)
  ) {
    violations.push(
      `${coreCss.relPath}: .dkf-alert-modal__scroll must consume --dkf-tray-sheet-bg and --dkf-tray-sheet-shadow`,
    )
  }

  const hasStagedChoreo =
    /@keyframes\s+dkf-alert-body-in\b/.test(core) &&
    /@keyframes\s+dkf-alert-footer-in\b/.test(core) &&
    /\.dkf-alert-modal__title\s*\{[^}]*var\(--dkf-ease-out-max\)\s*70ms/.test(core) &&
    /\.dkf-alert-modal__desc\s*\{[^}]*var\(--dkf-ease-out-max\)\s*140ms/.test(core) &&
    /\.dkf-alert-modal__footer-start\s*\{[^}]*var\(--dkf-ease-out-max\)\s*140ms/.test(core) &&
    /\.dkf-alert-modal__footer-end\s*\{[^}]*var\(--dkf-ease-out-max\)\s*140ms/.test(core)
  if (!hasStagedChoreo) {
    violations.push(
      `${coreCss.relPath}: AlertModal must define counter-expanding body/footer and 0ms/70ms/140ms --dkf-ease-out-max staged entrance`,
    )
  }

  const dialogBlock = core.match(/\.dkf-dialog-popup\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (
    !/translate\s*:[^;]*--dkf-dialog-drag-x[^;]*--dkf-dialog-drag-y/.test(dialogBlock) ||
    /transform\s*:[^;]*--dkf-dialog-drag-/.test(dialogBlock)
  ) {
    violations.push(
      `${coreCss.relPath}: .dkf-dialog-popup must compose drag offsets in standalone CSS translate:, never transform:`,
    )
  }

  const hasSolidShadowCollapse =
    /\.dkf-btn--filled:not\(:disabled\):not\(\[data-loading='true'\]\):is\(\[data-dkf-pressed='true'\],\s*:active\)\s*\{[^}]*box-shadow\s*:\s*none\b/.test(core) &&
    /\.dkf-btn--filled\.dkf-btn--sev-success:not\(:disabled\):not\(\[data-loading='true'\]\):is\(\[data-dkf-pressed='true'\],\s*:active\)\s*\{[^}]*box-shadow\s*:\s*none\b/.test(inputs) &&
    /\.dkf-btn--filled\.dkf-btn--sev-warning:not\(:disabled\):not\(\[data-loading='true'\]\):is\(\[data-dkf-pressed='true'\],\s*:active\)\s*\{[^}]*box-shadow\s*:\s*none\b/.test(inputs) &&
    /\.dkf-btn--filled\.dkf-btn--sev-danger:not\(:disabled\):not\(\[data-loading='true'\]\):is\(\[data-dkf-pressed='true'\],\s*:active\)\s*\{[^}]*box-shadow\s*:\s*none\b/.test(inputs) &&
    /\.dkf-fab:not\(:disabled\):is\(\[data-dkf-pressed='true'\],\s*:active\)\s*\{[^}]*box-shadow\s*:\s*none\b/.test(inputs)
  if (!hasSolidShadowCollapse) {
    violations.push(
      'solid primary, semantic (success/warning/danger), and Fab buttons must collapse box-shadow: none on active press (guarded against data-loading)',
    )
  }

  const selectionBlock = core.match(/(?:^|\})\s*::selection\s*\{([^{}]+)\}/)?.[1] ?? ''
  if (!/color-mix\(/.test(selectionBlock)) {
    violations.push(`${coreCss.relPath}: ::selection must use translucent color-mix() tint rather than opaque solid fill`)
  }
  if (!/@keyframes\s+dkf-caret-breathe\b/.test(core)) {
    violations.push(`${coreCss.relPath}: missing @keyframes dkf-caret-breathe breathing caret animation`)
  }
  if (!/\.dkf-thumb-card:hover:has\([\s\S]*?\.dkf-thumb-card__meta-interactive:hover/.test(core)) {
    violations.push(`${coreCss.relPath}: ThumbCard must implement :has(.dkf-thumb-card__meta-interactive:hover) focus deference`)
  }
  if (!/\.dkf-thumb-card:focus-within:has\([\s\S]*?\.dkf-thumb-card__meta-interactive:focus-within/.test(core)) {
    violations.push(`${coreCss.relPath}: ThumbCard must implement keyboard :focus-within:has(.dkf-thumb-card__meta-interactive:focus-within) focus deference`)
  }

  return violations
}

/**
 * Enforces `theme.css` late-cascade import order, un-swallowable `:focus-visible` outlines,
 * and dual-track reduced-motion symmetry (including MorphSwap outgoing hide & top-center Toast):
 * 1. `theme.css` MUST import `interactions-and-reduced-motion.css` LAST after all base/arsenal sheets.
 * 2. `interactions-and-reduced-motion.css` MUST style `:focus-visible` via `outline:` (never `outline: none`
 *    + `box-shadow` which gets overwritten by later semantic/selected `box-shadow` states).
 * 3. Both `:root[data-reduced-motion='true']` and `@media (prefers-reduced-motion: reduce)` MUST live in
 *    `interactions-and-reduced-motion.css` and cover `.dkf-morph-swap__layer--out` plus top-center Toast.
 */
export function findThemeCascadeAndFocusSafetyViolations(cssFiles: readonly FileSnapshot[]): string[] {
  const violations: string[] = []
  const themeCss = cssFiles.find(f => f.relPath.endsWith('styles/theme.css'))
  const lateCss = cssFiles.find(f => f.relPath.endsWith('interactions-and-reduced-motion.css'))
  if (!themeCss) {
    return ['missing packages/design-system/src/styles/theme.css']
  }
  const imports = [...stripCssComments(themeCss.content).matchAll(/@import\s+['"]([^'"]+)['"]/g)].map(m => m[1] ?? '')
  if (imports.at(-1) !== './interactions-and-reduced-motion.css') {
    violations.push(
      `${themeCss.relPath}: must import ./interactions-and-reduced-motion.css LAST so late focus rings and prefers-reduced-motion rules are never overridden`,
    )
  }
  if (!lateCss) {
    violations.push('missing packages/design-system/src/styles/interactions-and-reduced-motion.css')
    return violations
  }

  const lateClean = stripCssComments(lateCss.content)
  if (!/\.dkf-btn:focus-visible[\s\S]*?outline\s*:\s*2px\s+solid\s+var\(--dkf-accent-ring\)/.test(lateClean)) {
    violations.push(`${lateCss.relPath}: .dkf-btn:focus-visible must use non-swallowable outline: 2px solid var(--dkf-accent-ring)`)
  }
  if (!/:root\[data-reduced-motion='true'\]\s*\.dkf-morph-swap__layer--out\s*\{[^}]*opacity\s*:\s*0/.test(lateClean)) {
    violations.push(`${lateCss.relPath}: manual reduced-motion must hide .dkf-morph-swap__layer--out to prevent ghosting`)
  }
  if (!/@media\s*\(\s*prefers-reduced-motion\s*:\s*reduce\s*\)[\s\S]*?\.dkf-morph-swap__layer--out\s*\{[^}]*opacity\s*:\s*0/.test(lateClean)) {
    violations.push(`${lateCss.relPath}: @media (prefers-reduced-motion: reduce) must hide .dkf-morph-swap__layer--out to prevent ghosting`)
  }
  if (!/@media\s*\(\s*prefers-reduced-motion\s*:\s*reduce\s*\)[\s\S]*?\.dkf-rolling-num__digit/.test(lateClean)) {
    violations.push(`${lateCss.relPath}: @media (prefers-reduced-motion: reduce) must suppress .dkf-rolling-num__digit animations`)
  }

  const displayCss = cssFiles.find(f => f.relPath.endsWith('arsenal-nav-overlays-display.css'))
  if (displayCss) {
    const displayClean = stripCssComments(displayCss.content)
    const emptyBaseIdx = displayClean.indexOf('.dkf-empty-state {')
    const emptyCompactIdx = displayClean.indexOf('.dkf-empty-state--compact {')
    if (emptyBaseIdx !== -1 && emptyCompactIdx !== -1 && emptyCompactIdx < emptyBaseIdx) {
      violations.push(
        `${displayCss.relPath}: .dkf-empty-state--compact must be declared after .dkf-empty-state so compact padding/gap overrides win`,
      )
    }
  }

  return violations
}

/**
 * Enforces 1:1 parity between `packages/design-system/README.md` documented primitive families
 * (`src/primitives/<dir>/`) and actual directories present on disk.
 */
export function findDesignSystemReadmeParityViolations(
  readmeContent: string,
  primitiveDirs: readonly string[],
): string[] {
  const violations: string[] = []
  const documented = new Set<string>()
  for (const match of readmeContent.matchAll(/`src\/primitives\/([a-z0-9-]+)\/`/g)) {
    if (match[1]) documented.add(match[1])
  }
  const disk = new Set(primitiveDirs)
  for (const dir of disk) {
    if (!documented.has(dir)) {
      violations.push(`packages/design-system/README.md: missing primitive family directory src/primitives/${dir}/`)
    }
  }
  for (const dir of documented) {
    if (!disk.has(dir)) {
      violations.push(`packages/design-system/README.md: documents non-existent primitive directory src/primitives/${dir}/`)
    }
  }
  return violations
}

/**
 * Enforces first-frame zero-FOUC boot defense and GPU-composited shimmer invariants:
 * 1. `__root.tsx` injects both `getCriticalBootCss()` (`data-dkf-critical="true"`) and
 *    `getThemeBootInlineScript()` (`data-dkf-boot="true"`) inside `<head>`.
 * 2. `boot-script.ts` locks light `#ffffff`, dark `#141416`, `color-scheme`, and bare `<svg>`
 *    bounding in critical CSS, and precompiles full palette `<style data-dkf-palette="true">`
 *    without mutating `documentElement.style` (`d.style.setProperty('--dkf-...')`).
 * 3. `.dkf-skeleton::after` drives shimmer via GPU-composited `dkf-shimmer-sweep` (`translate3d`)
 *    and degrades to `dkf-reduced-pulse` under both `:root[data-reduced-motion='true']` and
 *    `@media (prefers-reduced-motion: reduce)`.
 */
export function findFirstFrameBootAndShimmerSafetyViolations(
  rootFile: FileSnapshot,
  bootScriptFile: FileSnapshot,
  cssFiles: readonly FileSnapshot[],
): string[] {
  const violations: string[] = []
  const rootSrc = rootFile.content.replace(/\/\*[\s\S]*?\*\//g, '').replace(/\/\/.*$/gm, '')
  const bootSrc = bootScriptFile.content.replace(/\/\*[\s\S]*?\*\//g, '')

  if (!/getCriticalBootCss\s*\(/.test(rootSrc) || !/data-dkf-critical\s*=\s*['"]true['"]/.test(rootSrc)) {
    violations.push(`${rootFile.relPath}: <head> must inject getCriticalBootCss() with data-dkf-critical="true"`)
  }
  if (!/getThemeBootInlineScript\s*\(/.test(rootSrc) || !/data-dkf-boot\s*=\s*['"]true['"]/.test(rootSrc)) {
    violations.push(`${rootFile.relPath}: <head> must inject getThemeBootInlineScript() with data-dkf-boot="true"`)
  }

  if (
    !/#ffffff/i.test(bootSrc) ||
    !/#141416/i.test(bootSrc) ||
    !/color-scheme/.test(bootSrc) ||
    !/:where\(\s*svg:not\(\[width\]\):not\(\[height\]\):not\(\[class\]\):not\(\[style\]\)\s*\)/.test(bootSrc)
  ) {
    violations.push(
      `${bootScriptFile.relPath}: getCriticalBootCss() must lock #ffffff/#141416 canvas, color-scheme, and scoped bare <svg> dimensions without clamping classed/styled fluid SVGs`,
    )
  }

  const coreSvgReset = cssFiles.find(f => f.relPath.endsWith('base-tokens-and-core.css'))
  if (!coreSvgReset || !/\bsvg\s*\{[^}]*max-width\s*:\s*none[^}]*max-height\s*:\s*none/s.test(stripCssComments(coreSvgReset.content))) {
    violations.push(
      'base-tokens-and-core.css: must reset `svg { max-width: none; max-height: none; }` after critical boot CSS loads',
    )
  }

  if (!/data-dkf-palette/.test(bootSrc)) {
    violations.push(`${bootScriptFile.relPath}: boot script must precompile <style data-dkf-palette="true"> before first paint`)
  }
  if (/d\.style\.setProperty\s*\(\s*['"]--dkf-/.test(bootSrc)) {
    violations.push(
      `${bootScriptFile.relPath}: boot script must not mutate documentElement inline style (--dkf-*); emit stylesheet rules via style[data-dkf-palette="true"]`,
    )
  }

  const displayCss = cssFiles.find(f => f.relPath.endsWith('arsenal-nav-overlays-display.css'))
  const reducedCss =
    cssFiles.find(f => f.relPath.endsWith('interactions-and-reduced-motion.css')) ??
    cssFiles.find(f => f.relPath.endsWith('base-tokens-and-core.css'))
  if (!displayCss || !reducedCss) {
    violations.push('missing display/reduced-motion CSS files while checking shimmer compositor & reduced-motion dual track')
    return violations
  }

  const displayClean = stripCssComments(displayCss.content)
  const reducedClean = stripCssComments(reducedCss.content)

  if (!/@keyframes\s+dkf-shimmer-sweep\s*\{[\s\S]*?translate3d\s*\(/.test(displayClean)) {
    violations.push(`${displayCss.relPath}: skeleton shimmer must animate via GPU-composited translate3d keyframes (dkf-shimmer-sweep)`)
  }
  if (!/\.dkf-skeleton::after\s*\{[^}]*dkf-shimmer-sweep/.test(displayClean)) {
    violations.push(`${displayCss.relPath}: .dkf-skeleton::after must consume dkf-shimmer-sweep`)
  }
  if (!/:root\[data-reduced-motion='true'\]\s*\.dkf-skeleton::after[\s\S]*?dkf-reduced-pulse/.test(reducedClean)) {
    violations.push(`${reducedCss.relPath}: manual :root[data-reduced-motion='true'] must degrade .dkf-skeleton::after to dkf-reduced-pulse`)
  }
  if (!/@media\s*\(\s*prefers-reduced-motion\s*:\s*reduce\s*\)[\s\S]*?\.dkf-skeleton::after[\s\S]*?dkf-reduced-pulse/.test(reducedClean)) {
    violations.push(`${reducedCss.relPath}: @media (prefers-reduced-motion: reduce) must degrade .dkf-skeleton::after to dkf-reduced-pulse`)
  }

  return violations
}

describe('architecture guard: optical purity, borderless blocks & GPU compositor safety', () => {
  const cssFiles = [
    ...collectFiles(path.join(frontendRoot, 'packages'), /\.css$/),
    ...collectFiles(path.join(frontendRoot, 'apps'), /\.css$/),
  ]

  it('verifies all CSS backdrop-filter surfaces lock static border-radius and pair WebKit prefixes', () => {
    expect(findCompositorCssViolations(cssFiles)).toEqual([])
  })

  it('forbids 999px sentinel or overshooting linear() springs on border-radius transitions', () => {
    expect(findCornerMorphViolations(cssFiles)).toEqual([])
  })

  it('enforces zero outer border strokes on core block surfaces, buttons, inputs, tabs, switches, and cards', () => {
    expect(findBlockBorderViolations(cssFiles)).toEqual([])
  })

  it('forbids anonymous cubic-bezier(...) literals outside :root --dkf-* token definitions', () => {
    expect(findAnonymousCubicBezierViolations(cssFiles)).toEqual([])
  })

  it('enforces Flex-aware min-height: 0 scroll propagation on .dkf-scroll-area', () => {
    expect(findScrollAreaFlexChainViolations(cssFiles)).toEqual([])
  })

  it('prevents optical edge clipping on ScrollArea bleed gutters, Checkbox/Radio 8px halos, ColorPicker plane, Lightbox filmstrip, and selected cards', () => {
    expect(findOverflowClippingBleedViolations(cssFiles)).toEqual([])
  })

  it('enforces composite ripple surface delegation, media overlay layering, and uniform grid card heights', () => {
    const primitiveTsxFiles = collectFiles(
      path.join(frontendRoot, 'packages', 'design-system', 'src', 'primitives'),
      /\.tsx$/,
    )
    expect(findCompositeRippleSurfaceViolations(primitiveTsxFiles, cssFiles)).toEqual([])
  })

  it('forbids raw hex/rgb/hsl color magic literals in app-shell, domains, and web host', () => {
    const consumerFiles = [
      ...collectFiles(path.join(frontendRoot, 'packages', 'app-shell'), /\.(ts|tsx|css)$/),
      ...collectFiles(path.join(frontendRoot, 'packages', 'domains'), /\.(ts|tsx|css)$/),
      ...collectFiles(path.join(frontendRoot, 'apps'), /\.(ts|tsx|css)$/),
    ]
    expect(findRawColorViolations(consumerFiles)).toEqual([])
  })

  it('forbids engineering debug jargon in community routes, features, and locale dictionaries', () => {
    const userFacingFiles = [
      ...collectFiles(path.join(frontendRoot, 'packages', 'i18n', 'src', 'locales'), /\.json$/),
      ...collectFiles(path.join(frontendRoot, 'apps', 'web', 'src', 'routes'), /\.(ts|tsx)$/),
      ...collectFiles(path.join(frontendRoot, 'apps', 'web', 'src', 'features'), /\.(ts|tsx)$/),
    ]
    expect(findDebugJargonViolations(userFacingFiles)).toEqual([])
  })

  it('verifies every exiting overlay surface releases pointer-events: none on [data-ending-style]', () => {
    expect(findEndingOverlayPointerEventsViolations(cssFiles)).toEqual([])
  })

  it('verifies every animated overlay, drawer, hover card, and toast uses --dkf-ease-in-fast on [data-ending-style]', () => {
    expect(findEndingFastExitCurveViolations(cssFiles)).toEqual([])
  })

  it('forbids wildcard 0.01ms/1-iteration !important reduced-motion freezes that kill functional spinners', () => {
    expect(findReducedMotionWildcardFreezeViolations(cssFiles)).toEqual([])
  })

  it('forbids outer role="button" combined with nested interactive controls in design-system primitives', () => {
    const primitiveTsxFiles = collectFiles(
      path.join(frontendRoot, 'packages', 'design-system', 'src', 'primitives'),
      /\.tsx$/,
    )
    expect(findNestedInteractiveRoleButtonViolations(primitiveTsxFiles)).toEqual([])
  })

  it('enforces five-locale CJK & Latin :lang() font routing in base-tokens-and-core.css', () => {
    expect(findLocaleFontRoutingViolations(cssFiles)).toEqual([])
  })

  it('forbids raw cubic-bezier(...) literals inside motion/view-transition.ts', () => {
    const motionTsFiles = collectFiles(
      path.join(frontendRoot, 'packages', 'design-system', 'src', 'motion'),
      /\.ts$/,
    )
    expect(findViewTransitionCubicBezierViolations(motionTsFiles)).toEqual([])
  })

  it('enforces CoverAtmosphereScope never mutates --dkf-bg or document.documentElement', () => {
    const dsTsxFiles = collectFiles(
      path.join(frontendRoot, 'packages', 'design-system', 'src'),
      /\.tsx$/,
    )
    expect(findScopedAtmosphereGlobalLeakViolations(dsTsxFiles)).toEqual([])
  })

  it('enforces exit payload retention and onOpenChangeComplete wiring across modal, drawer, settings, and lightbox overlays', () => {
    const tsxFiles = [
      ...collectFiles(path.join(frontendRoot, 'packages', 'design-system', 'src'), /\.tsx$/),
      ...collectFiles(path.join(frontendRoot, 'packages', 'app-shell', 'src'), /\.tsx$/),
    ]
    expect(findExitLifecycleViolations(tsxFiles)).toEqual([])
  })

  it('keeps the living Interaction Details & Coupled Invariants Ledger pure present-tense with zero dangling tokens or testIds', () => {
    const ledgerPath = path.join(frontendRoot, 'docs', 'architecture', 'interaction-details-and-invariants.md')
    expect(fs.existsSync(ledgerPath)).toBe(true)
    const ledgerContent = fs.readFileSync(ledgerPath, 'utf8')
    const allSourceFiles = [
      ...collectFiles(path.join(frontendRoot, 'packages'), /\.(ts|tsx|css)$/),
      ...collectFiles(path.join(frontendRoot, 'apps'), /\.(ts|tsx|css)$/),
    ]
    const corpus = allSourceFiles.map(f => f.content).join('\n')
    expect(findInvariantLedgerViolations(ledgerContent, corpus)).toEqual([])
  })

  it('enforces genuine two-tone modal tray contrast, AlertModal staged entrance, Dialog standalone translate drag, solid button shadow collapse, translucent selection, breathing caret, and ThumbCard focus deference', () => {
    expect(findTwoToneTrayAndTactileCraftViolations(cssFiles)).toEqual([])
  })

  it('enforces late-cascade theme.css ordering, non-swallowable :focus-visible outlines, and dual-track reduced-motion parity', () => {
    expect(findThemeCascadeAndFocusSafetyViolations(cssFiles)).toEqual([])
  })

  it('keeps packages/design-system/README.md primitive family directories 1:1 synced with src/primitives/ on disk', () => {
    const readmePath = path.join(frontendRoot, 'packages', 'design-system', 'README.md')
    const primitivesRoot = path.join(frontendRoot, 'packages', 'design-system', 'src', 'primitives')
    const readmeContent = fs.readFileSync(readmePath, 'utf8')
    const diskDirs = fs
      .readdirSync(primitivesRoot, { withFileTypes: true })
      .filter(entry => entry.isDirectory())
      .map(entry => entry.name)
    expect(findDesignSystemReadmeParityViolations(readmeContent, diskDirs)).toEqual([])
  })

  it('enforces first-frame zero-FOUC critical CSS, stylesheet palette precompilation, and GPU-composited dual-track skeleton shimmer', () => {
    const rootRel = 'apps/web/src/routes/__root.tsx'
    const bootRel = 'packages/design-system/src/tokens/boot-script.ts'
    const rootFile: FileSnapshot = {
      relPath: rootRel,
      content: fs.readFileSync(path.join(frontendRoot, rootRel), 'utf8'),
    }
    const bootFile: FileSnapshot = {
      relPath: bootRel,
      content: fs.readFileSync(path.join(frontendRoot, bootRel), 'utf8'),
    }
    expect(findFirstFrameBootAndShimmerSafetyViolations(rootFile, bootFile, cssFiles)).toEqual([])
  })

  it('isolates /dev hub and /dev/components playground into lazy chunks outside the home route import graph', () => {
    const homeRoute = fs.readFileSync(
      path.join(frontendRoot, 'apps', 'web', 'src', 'routes', 'index.tsx'),
      'utf8',
    )
    const devHubRoute = fs.readFileSync(
      path.join(frontendRoot, 'apps', 'web', 'src', 'routes', 'dev.index.tsx'),
      'utf8',
    )
    const devComponentsRoute = fs.readFileSync(
      path.join(frontendRoot, 'apps', 'web', 'src', 'routes', 'dev.components.tsx'),
      'utf8',
    )
    expect(homeRoute).not.toMatch(/dev-components|ComponentPlayground|dev-hub|DeveloperHub/)
    expect(devHubRoute).toMatch(/(?:lazy|createLazyPreloadable)\(\s*\(\)\s*=>\s*import\(/)
    expect(devComponentsRoute).toMatch(/(?:lazy|createLazyPreloadable)\(\s*\(\)\s*=>\s*import\(/)
  })

  it('negative control: blocks backdrop morph, 999px spring collapse, 1px block borders, raw colors, and debug jargon', () => {
    const badCss: FileSnapshot[] = [
      {
        relPath: 'packages/design-system/src/bad.css',
        content: `
          .bad-glass {
            -webkit-backdrop-filter: blur(20px);
            backdrop-filter: blur(20px);
            transition: border-radius 240ms ease, transform 240ms ease;
          }
          .missing-webkit {
            backdrop-filter: blur(24px) saturate(180%);
          }
          .bad-pill-morph {
            border-radius: 999px;
            transition: border-radius 260ms linear(0, 1.08, 1);
          }
          .dkf-field {
            border: 1px solid #ccc;
          }
          .rogue-curve {
            transition: transform 240ms cubic-bezier(0.22, 1, 0.36, 1);
          }
        `,
      },
      {
        relPath: 'packages/design-system/src/styles/base-tokens-and-core.css',
        content: `
          .dkf-color-picker__plane { overflow: clip; }
          .dkf-scheme-card[aria-checked='true'] .dkf-scheme-card__stage {
            box-shadow: var(--dkf-shadow-air), 0 0 0 2.5px var(--dkf-accent);
          }
        `,
      },
      {
        relPath: 'packages/design-system/src/styles/arsenal-inputs-selection.css',
        content: `
          .dkf-checkbox-row { overflow: clip; }
          .dkf-radio-card[data-checked='true'] { box-shadow: 0 0 0 2px var(--dkf-accent); }
        `,
      },
      {
        relPath: 'packages/design-system/src/styles/arsenal-nav-overlays-display.css',
        content: `
          .dkf-scroll-area { display: block; height: 100%; }
          .dkf-lightbox__filmstrip { padding: 2px 4px; }
        `,
      },
    ]
    expect(findCompositorCssViolations(badCss)).toHaveLength(2)
    expect(findCornerMorphViolations(badCss)).toHaveLength(2)
    expect(findBlockBorderViolations(badCss)).toHaveLength(1)
    expect(findAnonymousCubicBezierViolations(badCss)).toHaveLength(1)
    expect(findScrollAreaFlexChainViolations(badCss)).toHaveLength(3)
    expect(findOverflowClippingBleedViolations(badCss)).toHaveLength(7)

    const badCompositePrimitives: FileSnapshot[] = [
      {
        relPath: 'packages/design-system/src/primitives/display/ThemeSchemeCard.tsx',
        content: `
          export function ThemeSchemeCard() {
            return (
              <button {...rippleProps({ tone: 'tinted' })}>
                <div className="dkf-scheme-card__stage" />
              </button>
            )
          }
        `,
      },
      {
        relPath: 'packages/design-system/src/primitives/display/ThumbCard.tsx',
        content: `
          export function ThumbCard() {
            return <article {...rippleProps({ tone: 'tinted' })}><div className="dkf-thumb-card__cover" data-dkf-ripple-surface="" /></article>
          }
        `,
      },
    ]
    expect(findCompositeRippleSurfaceViolations(badCompositePrimitives, badCss)).toHaveLength(9)

    const badConsumer: FileSnapshot[] = [
      { relPath: 'packages/app-shell/src/bad.tsx', content: 'const style = { color: "#f06e8e" }' },
      { relPath: 'apps/web/src/bad.css', content: '.x { background: rgb(255 0 0 / 0.2); }' },
    ]
    expect(findRawColorViolations(badConsumer)).toHaveLength(2)

    const badUi: FileSnapshot[] = [
      { relPath: 'apps/web/src/routes/index.tsx', content: '<h1>WAAPI & OKLCH Tier 1 Lab</h1>' },
    ]
    expect(findDebugJargonViolations(badUi)).toHaveLength(1)

    const badLedger = `
      | 组 | 状态 | 源码 | 靶位（testId） |
      |---|---|---|---|
      | 测试 | 以前采用旧版方案，关联 \`--dkf-nonexistent-token\` | a.tsx | \`ghost-test-id\` |
    `
    expect(findInvariantLedgerViolations(badLedger, '--dkf-bg real-test-id')).toHaveLength(3)

    expect(
      findEndingOverlayPointerEventsViolations([
        {
          relPath: 'packages/design-system/src/styles/bad.css',
          content: `.dkf-overlay-backdrop[data-ending-style] { pointer-events: none; }`,
        },
      ]).length,
    ).toBe(EXITING_OVERLAY_SELECTORS.length - 1)

    const badExitFiles: FileSnapshot[] = [
      {
        relPath: 'packages/design-system/src/primitives/overlays/ModalShell.tsx',
        content: `export function BlockingAlertShell({ open, dismissible }) { return dismissible ? <A /> : <B /> }`,
      },
      {
        relPath: 'packages/design-system/src/primitives/overlays/AlertModal.tsx',
        content: `export function AlertModal() { return null }`,
      },
      {
        relPath: 'packages/design-system/src/primitives/overlays/AlertDialog.tsx',
        content: `export function AlertDialog() { return null }`,
      },
      {
        relPath: 'packages/design-system/src/primitives/overlays/Dialog.tsx',
        content: `export function Dialog() { return null }`,
      },
      {
        relPath: 'packages/design-system/src/primitives/overlays/Drawer.tsx',
        content: `export function Drawer() { return null }`,
      },
      {
        relPath: 'packages/design-system/src/primitives/display/Lightbox.tsx',
        content: `export function Lightbox() { if (shouldDismiss) { restoreBackdropOpacity(false); onOpenChange(false) } return null }`,
      },
      {
        relPath: 'packages/app-shell/src/settings/SettingsCenterModal.tsx',
        content: `export function SettingsCenterModal() { useEffect(() => { if (!appearanceOpen) { setQuery('') } }, [appearanceOpen]); return <Dialog /> }`,
      },
    ]
    expect(findExitLifecycleViolations(badExitFiles)).toHaveLength(11)

    expect(
      findEndingFastExitCurveViolations([
        {
          relPath: 'packages/design-system/src/styles/bad.css',
          content: `.dkf-drawer-popup[data-ending-style] { pointer-events: none; transition: opacity 150ms ease; }`,
        },
      ]),
    ).toHaveLength(FAST_EXIT_OVERLAY_SELECTORS.length)

    expect(
      findReducedMotionWildcardFreezeViolations([
        {
          relPath: 'packages/design-system/src/styles/bad.css',
          content: `:root[data-reduced-motion='true'] * { animation-duration: 0.01ms !important; animation-iteration-count: 1 !important; }`,
        },
      ]),
    ).toHaveLength(1)

    expect(
      findNestedInteractiveRoleButtonViolations([
        {
          relPath: 'packages/design-system/src/primitives/display/BadCard.tsx',
          content: `export function BadCard({ topRightAction }) { return <article role="button">{topRightAction}</article> }`,
        },
      ]),
    ).toHaveLength(1)

    expect(
      findLocaleFontRoutingViolations([
        {
          relPath: 'packages/design-system/src/styles/base-tokens-and-core.css',
          content: `:where(:lang(zh-Hans)) { --dkf-font-sans: sans-serif; }`,
        },
      ]),
    ).toHaveLength(4)

    expect(
      findViewTransitionCubicBezierViolations([
        {
          relPath: 'packages/design-system/src/motion/view-transition.ts',
          content: `const easing = 'cubic-bezier(0.22, 1, 0.36, 1)'`,
        },
      ]),
    ).toHaveLength(1)

    expect(
      findScopedAtmosphereGlobalLeakViolations([
        {
          relPath: 'packages/design-system/src/primitives/display/CoverAtmosphereScope.tsx',
          content: `export function CoverAtmosphereScope() { document.documentElement.style.setProperty('--dkf-bg', '#000'); return null }`,
        },
      ]),
    ).toHaveLength(2)

    expect(
      findTwoToneTrayAndTactileCraftViolations([
        {
          relPath: 'packages/design-system/src/styles/base-tokens-and-core.css',
          content: `
            :root {
              --dkf-acrylic-bg-2: rgb(255 255 255 / 0.86);
              --dkf-tray-sheet-bg: rgb(255 255 255 / 0.86);
            }
            ::selection { background-color: var(--dkf-accent); }
            .dkf-alert-modal__scroll { background-color: var(--dkf-bg); }
            .dkf-dialog-popup { transform: translate(var(--dkf-dialog-drag-x, 0px), 0); }
          `,
        },
        {
          relPath: 'packages/design-system/src/styles/arsenal-inputs-selection.css',
          content: `.dkf-fab:active { transform: scale(0.97); }`,
        },
      ]),
    ).toHaveLength(9)

    expect(
      findThemeCascadeAndFocusSafetyViolations([
        {
          relPath: 'packages/design-system/src/styles/theme.css',
          content: `@import "./interactions-and-reduced-motion.css"; @import "./arsenal-nav-overlays-display.css";`,
        },
        {
          relPath: 'packages/design-system/src/styles/interactions-and-reduced-motion.css',
          content: `.dkf-btn:focus-visible { outline: none; box-shadow: 0 0 0 2px var(--dkf-accent-ring); }`,
        },
        {
          relPath: 'packages/design-system/src/styles/arsenal-nav-overlays-display.css',
          content: `.dkf-empty-state--compact { padding: 20px; } .dkf-empty-state { padding: 32px; }`,
        },
      ]),
    ).toHaveLength(6)

    expect(
      findDesignSystemReadmeParityViolations(
        '- `src/primitives/actions/`\n- `src/primitives/ghost/`',
        ['actions', 'choreography'],
      ),
    ).toHaveLength(2)

    expect(
      findFirstFrameBootAndShimmerSafetyViolations(
        { relPath: 'apps/web/src/routes/__root.tsx', content: 'export function Root() { return <html /> }' },
        {
          relPath: 'packages/design-system/src/tokens/boot-script.ts',
          content: `export function getThemeBootInlineScript() { return "d.style.setProperty('--dkf-accent', '#fff')" }`,
        },
        [
          { relPath: 'packages/design-system/src/styles/arsenal-nav-overlays-display.css', content: '.dkf-skeleton { background-position: 0 0; }' },
          { relPath: 'packages/design-system/src/styles/base-tokens-and-core.css', content: ':root {}' },
        ],
      ),
    ).toHaveLength(10)
  })
})
