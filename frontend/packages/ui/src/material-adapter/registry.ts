/**
 * Granular on-demand @material/web@2.5.0+ Custom Element registration.
 * Never imports @material/web/all.js; every component loads only its own element definition.
 */

const registered = new Map<string, Promise<void>>()

function registerOnce(key: string, loader: () => Promise<unknown>): Promise<void> {
  if (typeof window === 'undefined' || typeof customElements === 'undefined') {
    return Promise.resolve()
  }
  const existing = registered.get(key)
  if (existing) return existing
  const p = loader().then(() => undefined).catch((error: unknown) => {
    registered.delete(key)
    throw error
  })
  registered.set(key, p)
  return p
}

export function ensureMdElevation(): Promise<void> {
  return registerOnce('elevation', () => import('@material/web/elevation/elevation.js'))
}

export function ensureMdRipple(): Promise<void> {
  return registerOnce('ripple', () => import('@material/web/ripple/ripple.js'))
}

export function ensureMdFocusRing(): Promise<void> {
  return registerOnce('focus-ring', () => import('@material/web/focus/md-focus-ring.js'))
}

export function ensureMdButton(variant: 'filled' | 'tonal' | 'elevated' | 'outlined' | 'text'): Promise<void> {
  switch (variant) {
    case 'filled':
      return registerOnce('filled-button', () => import('@material/web/button/filled-button.js'))
    case 'tonal':
      return registerOnce('filled-tonal-button', () => import('@material/web/button/filled-tonal-button.js'))
    case 'elevated':
      return registerOnce('elevated-button', () => import('@material/web/button/elevated-button.js'))
    case 'outlined':
      return registerOnce('outlined-button', () => import('@material/web/button/outlined-button.js'))
    case 'text':
      return registerOnce('text-button', () => import('@material/web/button/text-button.js'))
  }
}

export function ensureMdIconButton(variant: 'standard' | 'tonal' = 'standard'): Promise<void> {
  if (variant === 'tonal') {
    return registerOnce('filled-tonal-icon-button', () => import('@material/web/iconbutton/filled-tonal-icon-button.js'))
  }
  return registerOnce('icon-button', () => import('@material/web/iconbutton/icon-button.js'))
}

export function ensureMdTextField(variant: 'filled' | 'outlined' = 'filled'): Promise<void> {
  return variant === 'outlined'
    ? registerOnce('outlined-text-field', () => import('@material/web/textfield/outlined-text-field.js'))
    : registerOnce('filled-text-field', () => import('@material/web/textfield/filled-text-field.js'))
}

export function ensureMdSwitch(): Promise<void> {
  return registerOnce('switch', () => import('@material/web/switch/switch.js'))
}

export function ensureMdSelect(): Promise<void> {
  return registerOnce('filled-select', () => Promise.all([
    import('@material/web/select/select-option.js'),
    import('@material/web/select/filled-select.js'),
  ]))
}

export function ensureMdTabs(): Promise<void> {
  return registerOnce('tabs', () => Promise.all([
    import('@material/web/tabs/secondary-tab.js'),
    import('@material/web/tabs/tabs.js'),
  ]))
}

export function ensureMdDialog(): Promise<void> {
  return registerOnce('dialog', () => import('@material/web/dialog/dialog.js'))
}

export function ensureMdRadio(): Promise<void> {
  return registerOnce('radio', () => import('@material/web/radio/radio.js'))
}

export function ensureMdCheckbox(): Promise<void> {
  return registerOnce('checkbox', () => import('@material/web/checkbox/checkbox.js'))
}

export function ensureMdProgress(): Promise<void> {
  return registerOnce('linear-progress', () => import('@material/web/progress/linear-progress.js'))
}

export function ensureMdChip(): Promise<void> {
  return registerOnce('filter-chip', () => Promise.all([
    import('@material/web/chips/filter-chip.js'),
    import('@material/web/chips/chip-set.js'),
  ]))
}
