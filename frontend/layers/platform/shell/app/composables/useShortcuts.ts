import { onBeforeUnmount, onMounted } from 'vue'
import { useShellUiStore } from '../stores/shellUi.ts'

export function useShellShortcuts() {
  const shellUi = useShellUiStore()

  const onKeydown = (ev: KeyboardEvent) => {
    if (ev.defaultPrevented || ev.isComposing || ev.repeat) return
    if (ev.key === '/' && !ev.metaKey && !ev.ctrlKey && !ev.altKey && !shellUi.mobileSidebarOpen) {
      const editing = ev.composedPath().some(node => node instanceof HTMLElement && (
        node.isContentEditable || node.matches('input, textarea, select, [role="combobox"], [role="menu"]')
      ))
      if (editing || document.querySelector('md-dialog[open], [role="dialog"][data-state="open"], [role="menu"][data-state="open"]')) return
      const field = Array.from(document.querySelectorAll<HTMLElement>('main [data-dk-search]:not([disabled], [readonly])'))
        .find(el => el.checkVisibility())
      if (field) {
        ev.preventDefault()
        field.focus()
      }
    } else if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === 'k') {
      ev.preventDefault()
      shellUi.setPaletteOpen(!shellUi.paletteOpen)
    } else if ((ev.metaKey || ev.ctrlKey) && ev.shiftKey && ev.key.toLowerCase() === 'd') {
      ev.preventDefault()
      shellUi.setDiagnosticsOpen(!shellUi.diagnosticsOpen)
    }
  }

  onMounted(() => {
    window.addEventListener('keydown', onKeydown)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown)
  })
}
