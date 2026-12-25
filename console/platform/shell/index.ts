export { default as DkExtensionSlot } from './components/DkExtensionSlot.vue'
export {
  bootConsoleKernel,
  bootDomainRegistry,
  getDiagnostics,
  getKernelDiagnostics,
  reportSlotFault,
  resetDomainRegistryForTest,
  resolveEntityPath,
  resolveSlotContributions,
  useConsoleKernel,
  type DomainRegistryRuntime,
  type ExtensionDiagnosticEntry,
  type RegisteredSlotContribution,
  type RegistryDiagnosticsSnapshot,
} from './registry.ts'
export { useEntityNavigator } from './composables/useEntityNavigator.ts'
export { isWorkspaceShortcut, useShellShortcuts } from './composables/useShortcuts.ts'
export { useShellUiStore } from './stores/shellUi.ts'
export { usePermittedTabs } from './composables/usePermittedTabs.ts'
export { reconcileOrphanedOverlayLocks, useOverlaySafetyGuard } from './composables/useOverlaySafetyGuard.ts'
