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
 * Enforces composite card ripple surface delegation, media overlay layering, and uniform grid row heights:
 * 1. Any design-system primitive combining `rippleProps(...)` with a `*-card__stage` inner visual stage
 *    MUST declare `data-dkf-ripple-surface` so ripples mount inside the stage and never leak into
 *    external captions or stretched grid dead-zones.
 * 2. Opaque media ripple hosts (`ThemeSchemeCard`, `CheckCard`, `ThumbCard`, `Lightbox`) MUST explicitly
 *    declare `layer: 'overlay'` so `z-index: 2` artwork never swallows `z-index: 1` ripples.
 * 3. `.dkf-palette-card` MUST declare `height: 100%`, and `.dkf-radio-group--cards > *` / `.dkf-radio-card`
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
    const hasCardStage = /className\s*=\s*["'][^"']*dkf-(?:palette|scheme|check)-card__stage/.test(cleaned)
    if (hasRipple && hasCardStage && !/data-dkf-ripple-surface/.test(cleaned)) {
      violations.push(
        `${file.relPath}: composite stage card with rippleProps must declare data-dkf-ripple-surface on its visual __stage`,
      )
    }

    const isOpaqueMediaPrimitive = /(?:ThemeSchemeCard|ThumbCard|Lightbox|Checkbox)\.tsx$/.test(file.relPath)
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
    expect(devHubRoute).toMatch(/lazy\(\s*\(\)\s*=>\s*import\(/)
    expect(devComponentsRoute).toMatch(/lazy\(\s*\(\)\s*=>\s*import\(/)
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
            return <article {...rippleProps({ tone: 'tinted' })}><div className="dkf-thumb-card__cover" /></article>
          }
        `,
      },
    ]
    expect(findCompositeRippleSurfaceViolations(badCompositePrimitives, badCss)).toHaveLength(6)

    const badConsumer: FileSnapshot[] = [
      { relPath: 'packages/app-shell/src/bad.tsx', content: 'const style = { color: "#f06e8e" }' },
      { relPath: 'apps/web/src/bad.css', content: '.x { background: rgb(255 0 0 / 0.2); }' },
    ]
    expect(findRawColorViolations(badConsumer)).toHaveLength(2)

    const badUi: FileSnapshot[] = [
      { relPath: 'apps/web/src/routes/index.tsx', content: '<h1>WAAPI & OKLCH Tier 1 Lab</h1>' },
    ]
    expect(findDebugJargonViolations(badUi)).toHaveLength(1)
  })
})
