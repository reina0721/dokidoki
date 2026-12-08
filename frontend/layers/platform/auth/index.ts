export { default as HighSecElevateModal } from './app/components/HighSecElevateModal.vue'
export { default as ReauthModal } from './app/components/ReauthModal.vue'
export {
  bootstrapAuthSession,
  clearAuthState,
  initAuthBroadcastListener,
  loginWithPassword,
  logoutSession,
  triggerInPlaceReauth,
  updateLocalVisualSettings,
  useAuth,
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
