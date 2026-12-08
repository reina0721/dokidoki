import { defineStore } from 'pinia'

/**
 * Ephemeral shell UI chrome state only (sidebar collapse, palette, diagnostics drawer).
 */
export const useShellUiStore = defineStore('dokidoki-shell-ui', {
  state: () => ({
    sidebarCollapsed: false,
    mobileSidebarOpen: false,
    paletteOpen: false,
    diagnosticsOpen: false,
  }),
  actions: {
    toggleSidebar() {
      this.sidebarCollapsed = !this.sidebarCollapsed
    },
    setPaletteOpen(open: boolean) {
      this.paletteOpen = open
    },
    setDiagnosticsOpen(open: boolean) {
      this.diagnosticsOpen = open
    },
  },
})
