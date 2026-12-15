export function overlayPortalTarget(element: Element | null | undefined): HTMLElement | 'body' {
  for (let current = element; current;) {
    const nearest = current.closest<HTMLElement>('dialog[open], :is([role="dialog"], [role="alertdialog"])[data-state="open"]')
    if (nearest) return nearest
    const root = current.getRootNode()
    current = root instanceof ShadowRoot ? root.host : null
  }
  return 'body'
}
