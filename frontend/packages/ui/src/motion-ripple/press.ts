type PressEvent = PointerEvent | KeyboardEvent

export function isNestedAction(event: Event, host: HTMLElement): boolean {
  const root = host.getRootNode()
  for (const part of event.composedPath()) {
    if (part === host) break
    if (!(part instanceof Element) || part.getRootNode() !== root) continue
    if (part.localName.startsWith('md-') || part.matches(
      'a[href], button, input, select, textarea, label, [tabindex], [contenteditable="true"], [role="button"], [role="link"], .dk-ripple-host',
    )) return true
  }
  return false
}

export function trackPress(host: HTMLElement, options: {
  disabled?: () => boolean | undefined
  start?: (event: PressEvent) => void
  end?: () => void
} = {}) {
  let active: string | number | undefined
  const stop = new AbortController()
  const listener = { signal: stop.signal }

  function start(event: PressEvent, source: string | number) {
    if (active !== undefined || options.disabled?.() ||
        host.matches(':disabled, [disabled], [aria-disabled="true"]') || isNestedAction(event, host)) return
    active = source
    host.setAttribute('data-dk-pressed', '')
    options.start?.(event)
  }
  function end() {
    if (active === undefined) return
    active = undefined
    host.removeAttribute('data-dk-pressed')
    options.end?.()
  }
  host.addEventListener('pointerdown', event => {
    if (event.button === 0) start(event, event.pointerId)
  }, listener)
  for (const type of ['pointerup', 'pointerleave', 'pointercancel', 'lostpointercapture'] as const) {
    host.addEventListener(type, event => {
      if (active === event.pointerId) end()
    }, listener)
  }
  host.addEventListener('keydown', event => {
    if (event.target !== host || event.repeat) return
    if (event.key === 'Enter' || (event.key === ' ' && !host.matches('a[href], [role="link"]'))) {
      start(event, event.key)
    }
  }, listener)
  host.addEventListener('keyup', event => {
    if (event.target === host && active === event.key) end()
  }, listener)
  host.addEventListener('blur', end, listener)
  return () => {
    stop.abort()
    end()
  }
}
