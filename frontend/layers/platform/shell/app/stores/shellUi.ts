import { notifyWorkbenchPreferencesChanged } from '@dokidoki/platform-auth'
import { readWorkbenchPreferences, updateWorkbenchPreferences } from '@dokidoki/ui'
import { defineStore } from 'pinia'

/**
 * Shell UI chrome state: desktop sidebar collapse persists locally per device;
 * mobile drawer, command palette, and diagnostics modal stay ephemeral.
 */
export const useShellUiStore = defineStore('dokidoki-shell-ui', {
  state: () => ({
    sidebarCollapsed: readWorkbenchPreferences().sidebarCollapsed,
    mobileSidebarOpen: false,
    paletteOpen: false,
    diagnosticsOpen: false,
  }),
  actions: {
    toggleSidebar(narrow = false) {
      if (narrow) {
        this.mobileSidebarOpen = !this.mobileSidebarOpen
      } else {
        this.sidebarCollapsed = !this.sidebarCollapsed
        updateWorkbenchPreferences({ sidebarCollapsed: this.sidebarCollapsed })
        notifyWorkbenchPreferencesChanged()
      }
    },
    syncFromStorage() {
      this.sidebarCollapsed = readWorkbenchPreferences().sidebarCollapsed
    },
    setPaletteOpen(open: boolean) {
      this.paletteOpen = open
    },
    setDiagnosticsOpen(open: boolean) {
      this.diagnosticsOpen = open
    },
  },
})
