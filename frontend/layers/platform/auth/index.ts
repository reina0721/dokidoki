export { default as HighSecSessionBanner } from './app/components/HighSecSessionBanner.vue'
export { default as HighSecElevateModal } from './app/components/HighSecElevateModal.vue'
export { default as ReauthModal } from './app/components/ReauthModal.vue'
export {
  applySetupTopology,
  bootstrapAuthSession,
  clearAuthState,
  fetchSetupStatus,
  fetchSetupTopology,
  initAuthBroadcastListener,
  initConsolePreferences,
  initPreferenceSyncListener,
  initSystemAppearance,
  initializeFirstAdmin,
  loginWithPassword,
  logoutSession,
  notifyWorkbenchPreferencesChanged,
  onAuthReauthenticated,
  onAuthSessionCleared,
  probeSetupEndpoint,
  reauthenticateInPlace,
  resetConsolePreferences,
  triggerInPlaceReauth,
  updateLocalVisualSettings,
  useAuth,
  type BootstrapAuthOptions,
  type SetupEndpointInput,
  type SetupProbeResult,
  type SetupStoreSummary,
  type SetupTopologyResponse,
} from './app/composables/useAuth.ts'
export {
  cancelHighSecPrompt,
  getActiveHighSecNonce,
  lockHighSec,
  promptHighSecElevation,
  refreshHighSecStatus,
  submitHighSecElevation,
  useHighSec,
} from './app/composables/useHighSec.ts'
export { usePermission } from './app/composables/usePermission.ts'
