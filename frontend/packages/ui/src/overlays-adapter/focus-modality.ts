export type InputModality = 'keyboard' | 'pointer'

interface DocModalityState {
  modality: InputModality
  pendingOverlayRestore: boolean
  pendingClearTimer?: ReturnType<typeof setTimeout>
}

const docStates = new WeakMap<Document, DocModalityState>()

const POINTER_RESTORED_ATTR = 'data-dk-pointer-restored'
const FOCUS_RESTORED_ATTR = 'data-dk-focus-restored'

function isKeyboardModalityEvent(event: KeyboardEvent): boolean {
  if (event.metaKey || event.altKey || event.ctrlKey) {
    return event.key === 'Tab' || event.key === 'Escape' || event.key === 'F8'
  }
  return true
}

function clearPendingRestore(state: DocModalityState): void {
  state.pendingOverlayRestore = false
  if (state.pendingClearTimer !== undefined) {
    clearTimeout(state.pendingClearTimer)
    state.pendingClearTimer = undefined
  }
}

function ensureDocState(doc: Document): DocModalityState {
  const existing = docStates.get(doc)
  if (existing) return existing

  const state: DocModalityState = {
    modality: 'keyboard',
    pendingOverlayRestore: false,
  }
  docStates.set(doc, state)

  const setPointer = () => {
    state.modality = 'pointer'
  }

  doc.addEventListener('pointerdown', setPointer, { capture: true, passive: true })
  doc.addEventListener('mousedown', setPointer, { capture: true, passive: true })
  doc.addEventListener('touchstart', setPointer, { capture: true, passive: true })

  doc.addEventListener(
    'keydown',
    (event: KeyboardEvent) => {
      if (!isKeyboardModalityEvent(event)) return
      state.modality = 'keyboard'
      const active = doc.activeElement
      if (active instanceof HTMLElement && active.hasAttribute(POINTER_RESTORED_ATTR)) {
        active.removeAttribute(POINTER_RESTORED_ATTR)
      }
    },
    { capture: true },
  )

  doc.addEventListener(
    'focusin',
    (event: FocusEvent) => {
      const target = event.target
      if (!(target instanceof HTMLElement)) return
      if (state.pendingOverlayRestore || target.hasAttribute(FOCUS_RESTORED_ATTR)) {
        clearPendingRestore(state)
        stampRestoredElement(target, state.modality === 'pointer')
      }
    },
    { capture: true },
  )

  return state
}

function stampRestoredElement(target: HTMLElement, suppressFocusRing: boolean): void {
  target.setAttribute(FOCUS_RESTORED_ATTR, '')
  if (suppressFocusRing) {
    target.setAttribute(POINTER_RESTORED_ATTR, '')
  }

  const clearPointerAttr = () => {
    target.removeAttribute(POINTER_RESTORED_ATTR)
    target.removeEventListener('blur', clearPointerAttr)
  }
  if (suppressFocusRing) {
    target.addEventListener('blur', clearPointerAttr, { once: true })
  }

  const clearRestoredFlag = () => {
    target.removeAttribute(FOCUS_RESTORED_ATTR)
  }
  if (typeof requestAnimationFrame === 'function') {
    requestAnimationFrame(() => setTimeout(clearRestoredFlag, 0))
  } else {
    setTimeout(clearRestoredFlag, 0)
  }
}

export function installFocusModalityTracker(
  doc: Document | undefined = typeof document !== 'undefined' ? document : undefined,
): void {
  if (doc) ensureDocState(doc)
}

export function getInputModality(
  doc: Document | undefined = typeof document !== 'undefined' ? document : undefined,
): InputModality {
  if (!doc) return 'keyboard'
  return ensureDocState(doc).modality
}

export function markOverlayFocusRestorationWindow(
  doc: Document | undefined = typeof document !== 'undefined' ? document : undefined,
): void {
  if (!doc) return
  const state = ensureDocState(doc)
  clearPendingRestore(state)
  state.pendingOverlayRestore = true
  // Reka FocusScope restores focus inside `setTimeout(..., 0)`. Clear on the following macrotask
  // so no stale suppression leaks if an unmounted overlay had no focusable opener.
  state.pendingClearTimer = setTimeout(() => {
    state.pendingClearTimer = setTimeout(() => {
      clearPendingRestore(state)
    }, 0)
  }, 0)
}

export function isFocusRestorationActive(el: Element | null | undefined): boolean {
  if (!el) return false
  return el.hasAttribute(FOCUS_RESTORED_ATTR) || el.hasAttribute(POINTER_RESTORED_ATTR)
}

export function restoreOverlayFocus(
  target: HTMLElement | null | undefined,
  options?: { modality?: InputModality },
): void {
  if (!target || !target.isConnected) return
  const doc = target.ownerDocument
  const state = ensureDocState(doc)
  const modality = options?.modality ?? state.modality
  clearPendingRestore(state)
  stampRestoredElement(target, modality === 'pointer')
  target.focus({ preventScroll: true })
  clearPendingRestore(state)
}
