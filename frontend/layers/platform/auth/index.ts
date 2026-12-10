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
  initSystemAppearance,
  initializeFirstAdmin,
  loginWithPassword,
  logoutSession,
  probeSetupEndpoint,
  triggerInPlaceReauth,
  updateLocalVisualSettings,
  useAuth,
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
