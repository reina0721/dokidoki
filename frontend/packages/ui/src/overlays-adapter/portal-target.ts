export function overlayPortalTarget(element: Element | null | undefined): HTMLElement | 'body' {
  for (let current = element; current;) {
    const nearest = current.closest<HTMLElement>('md-dialog[open], dialog[open], :is([role="dialog"], [role="alertdialog"])[data-state="open"]')
    const root = current.getRootNode()
    if (nearest) {
      const material = nearest.localName === 'md-dialog' ? nearest
        : nearest.localName === 'dialog' && root instanceof ShadowRoot && root.host.localName === 'md-dialog' ? root.host : null
      // Portaled controls need both modal membership and the light DOM theme.
      return material?.querySelector<HTMLElement>(':scope > [slot="content"]') ?? nearest
    }
    current = root instanceof ShadowRoot ? root.host : null
  }
  return 'body'
}
