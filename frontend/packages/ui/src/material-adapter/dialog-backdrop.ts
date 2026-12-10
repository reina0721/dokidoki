// Material 2.5 renders its scrim outside the browser's modal top layer.
// The open event runs after shadow rendering and immediately before showModal().
export function prepareDialogBackdrop(event: Event) {
  const host = event.currentTarget as HTMLElement
  const root = host.shadowRoot
  if (!root || root.querySelector('style[data-dk-dialog-backdrop]')) return
  const style = host.ownerDocument.createElement('style')
  style.setAttribute('data-dk-dialog-backdrop', '')
  style.textContent = `
    :host(.dk-dialog[open]) .scrim { display: none; }
    dialog::backdrop {
      background: color-mix(in srgb, var(--md-sys-color-scrim, black) 36%, transparent);
      opacity: 1;
      transition: opacity 150ms ease-out;
    }
    @starting-style { dialog[open]::backdrop { opacity: 0; } }
    :host([data-closing]) dialog::backdrop { opacity: 0; }
    :host([quick]) dialog::backdrop { transition: none; }
    .scroller { overscroll-behavior: contain; }
    @media (prefers-reduced-motion: reduce) {
      dialog::backdrop { transition: none; }
    }
  `
  root.append(style)
}
