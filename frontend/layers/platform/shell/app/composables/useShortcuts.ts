import { onBeforeUnmount, onMounted } from 'vue'
import { useShellUiStore } from '../stores/shellUi.ts'

export function useShellShortcuts() {
  const shellUi = useShellUiStore()

  const onKeydown = (ev: KeyboardEvent) => {
    if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === 'k') {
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
