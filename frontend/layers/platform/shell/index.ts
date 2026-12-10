export { default as DiagnosticsModal } from './app/components/DiagnosticsModal.vue'
export { default as DkExtensionSlot } from './app/components/DkExtensionSlot.vue'
export {
  bootConsoleKernel,
  getKernelDiagnostics,
  resolveEntityPath,
  useConsoleKernel,
  type ConsoleKernelRuntime,
} from './app/composables/useConsoleKernel.ts'
export { useEntityNavigator } from './app/composables/useEntityNavigator.ts'
export { isWorkspaceShortcut, useShellShortcuts } from './app/composables/useShortcuts.ts'
export { useShellUiStore } from './app/stores/shellUi.ts'
export { usePermittedTabs } from './app/composables/usePermittedTabs.ts'
