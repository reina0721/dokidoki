<script setup lang="ts">
import { useAuth, usePermission } from '~/platform/auth'
import { AdminAssetUploader, reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { DkExtensionSlot, useConsoleKernel } from '~/platform/shell'
import {
  DkAvatar,
  DkBadge,
  DkBanner,
  DkButton,
  DkCheckbox,
  DkConfirmDangerDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkQueryError,
  DkField,
  DkIcon,
  DkRefreshVeil,
  DkSelect,
  DkSkeleton,
  DkSkeletonForm,
  DkSkeletonKeyValue,
  DkStageTransition,
  DkStateTransition,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
} from '~/ui'
import { computed, reactive, ref, watch } from 'vue'
import {
  HighSecCancelledError,
  type AccountMemorialData,
  type AccountRestrictionData,
  type AdminPatchProfileRequest,
  type AdminUserProfile,
  type MemorialCommentPolicy,
} from '../api/identityApi.ts'
import {
  useAdminUserByUidQuery,
  useIdentityApi,
  useRbacRolesPagedQuery,
  useUserAccessStatusQuery,
  useUserRolesQuery,
} from '../composables/useIdentityQueries.ts'
import UserComplianceTab from './UserComplianceTab.vue'
import UserSecurityTab from './UserSecurityTab.vue'

const props = defineProps<{
  open: boolean
  uid: number | null
  initialUser?: AdminUserProfile | null
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
  mutated: []
}>()

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const auth = useAuth()
const toast = useToast()
const api = useIdentityApi()

const activeTab = ref('profile')

const userQuery = useAdminUserByUidQuery(() => (props.open ? props.uid : null))
const canReadUsers = computed(() => can({ allOf: ['admin.users.read'] }))
const accessStatusQuery = useUserAccessStatusQuery(
  () => (props.open ? props.uid : null),
  () => props.open && canReadUsers.value,
)
const patchedUser = ref<AdminUserProfile | null>(null)
const latestRestriction = ref<AccountRestrictionData | null>(null)
const latestMemorial = ref<AccountMemorialData | null>(null)

const selectedUser = computed<AdminUserProfile | null>(() => {
  if (patchedUser.value && patchedUser.value.uid === props.uid) {
    return patchedUser.value
  }
  if (userQuery.data.value && userQuery.data.value.uid === props.uid) {
    return userQuery.data.value
  }
  if (props.initialUser && props.initialUser.uid === props.uid) {
    return props.initialUser
  }
  return null
})

const canEditProfile = computed(() => can({ allOf: ['admin.users.write'] }))
const canModerateAccount = computed(() => can({ allOf: ['admin.accounts.moderate'] }))
const canReadUserRoles = computed(() => can({ allOf: ['admin.rbac.users.read'] }))
const canWriteUserRoles = computed(() => can({ allOf: ['admin.rbac.users.write'] }))
const kernel = useConsoleKernel()

// Effective live restriction (merges immediate mutation response -> live access status endpoint -> list projection)
const effectiveRestrictionState = computed<'active' | 'muted' | 'banned'>(() => {
  if (latestRestriction.value) return latestRestriction.value.restrictionState
  if (accessStatusQuery.data.value) return accessStatusQuery.data.value.restrictionState
  const proj = selectedUser.value?.restriction?.state
  if (proj === 'muted' || proj === 'banned') return proj
  return 'active'
})

const effectiveRestrictionUntil = computed(() => {
  if (latestRestriction.value) return latestRestriction.value.mutedUntil || latestRestriction.value.bannedUntil || ''
  if (accessStatusQuery.data.value) return accessStatusQuery.data.value.mutedUntil || accessStatusQuery.data.value.bannedUntil || ''
  return selectedUser.value?.restriction?.mutedUntil || selectedUser.value?.restriction?.bannedUntil || ''
})

const effectiveRestrictionReason = computed(() => {
  if (latestRestriction.value) return latestRestriction.value.restrictionReason ?? ''
  if (accessStatusQuery.data.value) return accessStatusQuery.data.value.restrictionReason ?? ''
  return selectedUser.value?.restriction?.reason ?? ''
})

const effectiveLifecycleState = computed(() => {
  if (latestMemorial.value) return latestMemorial.value.lifecycleState
  if (accessStatusQuery.data.value) return accessStatusQuery.data.value.lifecycleState
  return selectedUser.value?.lifecycle?.state ?? 'active'
})

const effectiveMemorialPolicy = computed(() => {
  if (latestMemorial.value?.memorialCommentPolicy) return latestMemorial.value.memorialCommentPolicy
  if (accessStatusQuery.data.value?.memorialCommentPolicy) return accessStatusQuery.data.value.memorialCommentPolicy
  return selectedUser.value?.lifecycle?.memorialCommentPolicy ?? ''
})

// --- Profile Edit State ---
const profileForm = reactive({
  username: '',
  nickname: '',
  signature: '',
  gender: '',
  birthday: '',
  avatar: '',
  bannerImage: '',
})
const profileSaving = ref(false)
const profileApproving = ref(false)
const rejectDialogOpen = ref(false)
const rejectSubmitting = ref(false)
const clearDialogOpen = ref(false)
const clearSubmitting = ref(false)

function hydrateProfileForm(u: AdminUserProfile | null) {
  profileForm.username = u?.username ?? ''
  profileForm.nickname = u?.nickname ?? ''
  profileForm.signature = u?.signature ?? ''
  profileForm.gender = u?.gender ?? ''
  profileForm.birthday = u?.birthday ?? ''
  profileForm.avatar = u?.avatar ?? ''
  profileForm.bannerImage = u?.bannerImage ?? ''
}

watch(
  () => [props.open, props.uid] as const,
  ([opened]) => {
    if (opened) {
      activeTab.value = 'profile'
      patchedUser.value = null
      latestRestriction.value = null
      latestMemorial.value = null
      hydrateProfileForm(selectedUser.value)
    }
  },
  { immediate: true },
)

watch(
  selectedUser,
  (u) => {
    if (u) {
      hydrateProfileForm(u)
    }
  },
)

async function saveProfile() {
  const user = selectedUser.value
  if (!user) return

  const payload: AdminPatchProfileRequest = {}
  const nextUsername = profileForm.username.trim()
  if (nextUsername && nextUsername !== user.username) {
    payload.username = nextUsername
  }
  const nextNickname = profileForm.nickname.trim()
  if (nextNickname !== (user.nickname ?? '')) {
    payload.nickname = nextNickname || null
  }
  const nextSignature = profileForm.signature.trim()
  if (nextSignature !== (user.signature ?? '')) {
    payload.signature = nextSignature || null
  }
  const nextGender = profileForm.gender.trim()
  if (nextGender !== (user.gender ?? '')) {
    payload.gender = nextGender || null
  }
  const nextBirthday = profileForm.birthday.trim()
  if (nextBirthday !== (user.birthday ?? '')) {
    payload.birthday = nextBirthday || null
  }
  const nextAvatar = profileForm.avatar.trim()
  if (nextAvatar !== (user.avatar ?? '')) {
    payload.avatar = nextAvatar || null
  }
  const nextBanner = profileForm.bannerImage.trim()
  if (nextBanner !== (user.bannerImage ?? '')) {
    payload.bannerImage = nextBanner || null
  }

  if (Object.keys(payload).length === 0) {
    toast.info(t('identity.drawer.noProfileChanges'))
    return
  }

  profileSaving.value = true
  try {
    const updated = await api.patchAdminUserProfile(user.uid, payload)
    patchedUser.value = updated
    toast.success(t('identity.drawer.profileSaved'))
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.drawer.profileSaveFailed'))
  } finally {
    profileSaving.value = false
  }
}

async function approveProfile() {
  const user = selectedUser.value
  if (!user) return
  profileApproving.value = true
  try {
    await api.approveAdminUserProfile(user.uid)
    patchedUser.value = { ...user, pendingReview: false }
    toast.success(t('identity.drawer.profileApproved'))
    void userQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.drawer.profileApproveFailed'))
  } finally {
    profileApproving.value = false
  }
}

async function confirmRejectProfile(payload: { reason: string }) {
  const user = selectedUser.value
  if (!user) return
  rejectSubmitting.value = true
  try {
    await api.rejectAdminUserProfile(user.uid, { reason: payload.reason })
    patchedUser.value = { ...user, pendingReview: false }
    rejectDialogOpen.value = false
    toast.success(t('identity.drawer.profileRejected'))
    void userQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.drawer.profileRejectFailed'))
  } finally {
    rejectSubmitting.value = false
  }
}

async function confirmClearProfile(payload: { reason: string }) {
  const user = selectedUser.value
  if (!user) return
  clearSubmitting.value = true
  try {
    await api.clearAdminUserProfile(user.uid, { reason: payload.reason })
    patchedUser.value = {
      ...user,
      nickname: '',
      signature: '',
      avatar: '',
      bannerImage: '',
      pendingReview: false,
    }
    toast.success(t('identity.drawer.profileCleared'))
    clearDialogOpen.value = false
    void userQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.drawer.profileClearFailed'))
  } finally {
    clearSubmitting.value = false
  }
}

// --- Restriction State ---
const restrictionForm = reactive({
  state: 'muted' as 'muted' | 'banned',
  durationPreset: '86400',
  untilLocal: '',
  reason: '',
})
const restrictionSubmitting = ref(false)
const permanentBanConfirmOpen = ref(false)
const liftRestrictionOpen = ref(false)
const liftRestrictionSubmitting = ref(false)

const restrictionStateOptions = computed<DkSelectOption[]>(() => [
  { value: 'muted', label: t('identity.restriction.stateMuted') },
  { value: 'banned', label: t('identity.restriction.stateBanned') },
])

const restrictionDurationOptions = computed<DkSelectOption[]>(() => [
  { value: '3600', label: t('identity.restriction.dur1h') },
  { value: '86400', label: t('identity.restriction.dur24h') },
  { value: '604800', label: t('identity.restriction.dur7d') },
  { value: '2592000', label: t('identity.restriction.dur30d') },
  { value: 'permanent', label: t('identity.restriction.durPermanent') },
  { value: 'custom', label: t('identity.restriction.durCustom') },
])

function requestSubmitRestriction() {
  if (restrictionForm.state === 'banned' && restrictionForm.durationPreset === 'permanent') {
    permanentBanConfirmOpen.value = true
    return
  }
  void submitRestriction()
}

async function submitRestriction() {
  const user = selectedUser.value
  if (!user) return
  restrictionSubmitting.value = true
  try {
    let until: string | undefined
    let durationSeconds: number | undefined

    if (restrictionForm.durationPreset === 'custom') {
      if (restrictionForm.untilLocal) {
        const parsed = new Date(restrictionForm.untilLocal)
        if (!Number.isNaN(parsed.getTime())) {
          until = parsed.toISOString()
        }
      }
    } else if (restrictionForm.durationPreset !== 'permanent') {
      const secs = Number.parseInt(restrictionForm.durationPreset, 10)
      if (Number.isFinite(secs) && secs > 0) {
        durationSeconds = secs
      }
    }

    const res = await api.setUserRestriction(user.uid, {
      state: restrictionForm.state,
      until,
      durationSeconds,
      reason: restrictionForm.reason.trim() || undefined,
    })
    latestRestriction.value = res
    restrictionForm.reason = ''
    permanentBanConfirmOpen.value = false
    toast.success(t('identity.restriction.applied'))
    void accessStatusQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.restriction.applyFailed'))
  } finally {
    restrictionSubmitting.value = false
  }
}

async function confirmLiftRestriction() {
  const user = selectedUser.value
  if (!user) return
  liftRestrictionSubmitting.value = true
  try {
    const res = await api.clearUserRestriction(user.uid)
    latestRestriction.value = res
    liftRestrictionOpen.value = false
    toast.success(t('identity.restriction.cleared'))
    void accessStatusQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.restriction.clearFailed'))
  } finally {
    liftRestrictionSubmitting.value = false
  }
}

// --- Cancel Cooling-Off Deactivation ---
const cancelDeactOpen = ref(false)
const cancelDeactSubmitting = ref(false)

async function confirmCancelDeactivation() {
  const user = selectedUser.value
  if (!user) return
  cancelDeactSubmitting.value = true
  try {
    await api.cancelUserDeactivation(user.uid)
    cancelDeactOpen.value = false
    toast.success(t('identity.deactivation.cancelled'))
    void accessStatusQuery.refetch()
    void userQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.deactivation.cancelFailed'))
  } finally {
    cancelDeactSubmitting.value = false
  }
}

// --- Memorialization State ---
const memorialDialogOpen = ref(false)
const memorialCommentPolicy = ref<MemorialCommentPolicy>('closed')
const memorialSubmitting = ref(false)
const unmemorialDialogOpen = ref(false)
const unmemorialSubmitting = ref(false)

const memorialPolicyOptions = computed<DkSelectOption[]>(() => [
  { value: 'closed', label: t('identity.memorial.policyClosed') },
  { value: 'followers_only', label: t('identity.memorial.policyFollowersOnly') },
  { value: 'open', label: t('identity.memorial.policyOpen') },
])

async function confirmMemorialize(payload: { reason: string }) {
  const user = selectedUser.value
  if (!user) return
  memorialSubmitting.value = true
  try {
    const res = await api.memorializeUser(user.uid, {
      reason: payload.reason,
      commentPolicy: memorialCommentPolicy.value,
    })
    latestMemorial.value = res
    patchedUser.value = {
      ...user,
      lifecycle: {
        state: res.lifecycleState,
        memorializedAt: res.memorializedAt,
        memorialCommentPolicy: res.memorialCommentPolicy,
      },
    }
    memorialDialogOpen.value = false
    toast.success(t('identity.memorial.memorialized'))
    void accessStatusQuery.refetch()
    void userQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.memorial.memorializeFailed'))
  } finally {
    memorialSubmitting.value = false
  }
}

async function confirmUnmemorialize() {
  const user = selectedUser.value
  if (!user) return
  unmemorialSubmitting.value = true
  try {
    const res = await api.unmemorializeUser(user.uid)
    latestMemorial.value = res
    patchedUser.value = {
      ...user,
      lifecycle: {
        state: res.lifecycleState,
      },
    }
    unmemorialDialogOpen.value = false
    toast.success(t('identity.memorial.restored'))
    void accessStatusQuery.refetch()
    void userQuery.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.memorial.restoreFailed'))
  } finally {
    unmemorialSubmitting.value = false
  }
}

// --- User Roles Tab & Policy Guardrails ---
const userRolesQuery = useUserRolesQuery(
  () => props.uid,
  () => props.open && canReadUserRoles.value && can({ allOf: ['admin.rbac.roles.read'] }),
)
const allRolesQuery = useRbacRolesPagedQuery({
  query: '',
  category: '',
  page: 1,
  pageSize: 100,
  enabled: () => props.open && activeTab.value === 'roles' && canReadUserRoles.value && can({ allOf: ['admin.rbac.roles.read'] }),
})

const draftRoles = ref<string[]>([])
const rolesSaving = ref(false)
const selfDemoteDialogOpen = ref(false)

watch(
  () => userRolesQuery.data.value,
  (data) => {
    if (data) {
      draftRoles.value = [...data.roleNames]
    }
  },
  { immediate: true },
)

const isEditingSelf = computed(() => {
  const selfUid = auth.profile.value?.uid
  return Boolean(selfUid && selectedUser.value && selfUid === selectedUser.value.uid)
})

const governancePolicy = computed(() => auth.governancePolicy.value)
const operatorIsSuperAdmin = computed(() => (auth.profile.value?.roles ?? []).includes('super_admin'))
const targetRoles = computed<readonly string[]>(() => {
  const fromRbac = userRolesQuery.data.value?.roleNames
  if (fromRbac && userRolesQuery.data.value?.uid === selectedUser.value?.uid) {
    return fromRbac
  }
  return selectedUser.value?.roles ?? []
})

const extensionSlotContext = computed(() => ({
  accountId: selectedUser.value?.accountId ?? '',
  uid: selectedUser.value?.uid ?? 0,
  username: selectedUser.value?.username ?? '',
  roles: targetRoles.value,
}))

const hasExtensionContributions = computed(() => {
  if (!selectedUser.value) return false
  if (!kernel.runtime.initialized) return true
  return (
    kernel.resolveSlotContributions('identity.user-detail.tabs@1', extensionSlotContext.value, (contrib) =>
      can(kernel.slotPermissions.get(contrib.id)),
    ).length > 0
  )
})

const drawerTabs = computed<DkTabItem[]>(() => [
  { id: 'profile', label: t('identity.drawer.tabProfile'), icon: 'user' },
  { id: 'account', label: t('identity.drawer.tabAccount'), icon: 'shield-alert' },
  ...(canReadUsers.value
    ? [
        { id: 'security', label: t('identity.drawer.tabSecurity'), icon: 'key-round' },
        { id: 'compliance', label: t('identity.drawer.tabCompliance'), icon: 'id-card' },
      ]
    : []),
  ...(canReadUserRoles.value
    ? [{ id: 'roles', label: t('identity.drawer.tabRoles'), icon: 'shield' }]
    : []),
  ...(hasExtensionContributions.value
    ? [{ id: 'extensions', label: t('identity.drawer.tabExtensions'), icon: 'layers' }]
    : []),
])
const targetIsSuperAdmin = computed(() => targetRoles.value.includes('super_admin'))
const targetHasAdminRole = computed(() => targetRoles.value.some(role => role !== 'user'))

const hierarchyNonPunitiveBlocked = computed(() =>
  governancePolicy.value.enforcePrivilegeHierarchy && !operatorIsSuperAdmin.value && targetIsSuperAdmin.value,
)

const punitiveGuardState = computed<{
  reason: string
  needsRoleUnassign: boolean
} | null>(() => {
  const pol = governancePolicy.value
  if (pol.preventSelfLockout && isEditingSelf.value) {
    return { reason: t('identity.guardrail.selfActionForbidden'), needsRoleUnassign: false }
  }
  if (
    pol.enforcePrivilegeHierarchy
    && !operatorIsSuperAdmin.value
    && (targetIsSuperAdmin.value || (targetHasAdminRole.value && pol.adminTargetActionPolicy === 'allow_super_admin_direct'))
  ) {
    return { reason: t('identity.guardrail.privilegeHierarchyDenied'), needsRoleUnassign: false }
  }
  if (targetHasAdminRole.value && pol.adminTargetActionPolicy === 'require_role_unassign') {
    return { reason: t('identity.guardrail.adminRoleUnassignRequired'), needsRoleUnassign: true }
  }
  return null
})

function isDrawerRoleCheckboxDisabled(roleName: string): boolean {
  if (!canWriteUserRoles.value) return true
  const pol = governancePolicy.value
  const assigned = userRolesQuery.data.value?.roleNames ?? []
  if (pol.preventSelfLockout && isEditingSelf.value && roleName !== 'user' && assigned.includes(roleName)) {
    return true
  }
  if (pol.enforcePrivilegeHierarchy && !operatorIsSuperAdmin.value && (roleName === 'super_admin' || targetIsSuperAdmin.value)) {
    return true
  }
  return false
}

const wouldSelfDemote = computed(() => {
  if (!isEditingSelf.value) return false
  const original = userRolesQuery.data.value?.roleNames ?? []
  const nextSet = new Set(draftRoles.value)
  return original.some(role => !nextSet.has(role))
})

function toggleDraftRole(roleName: string, checked: boolean) {
  const next = new Set(draftRoles.value)
  if (checked) next.add(roleName)
  else next.delete(roleName)
  draftRoles.value = Array.from(next)
}

async function executeSaveUserRoles() {
  const user = selectedUser.value
  if (!user) return
  rolesSaving.value = true
  try {
    const res = await api.setUserRoles(user.uid, draftRoles.value)
    draftRoles.value = [...res.roles]
    selfDemoteDialogOpen.value = false
    toast.success(t('identity.rbac.userRolesSaved'))
    void userRolesQuery.refetch()
    emit('mutated')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.userRolesSaveFailed'))
  } finally {
    rolesSaving.value = false
  }
}

function requestSaveUserRoles() {
  if (wouldSelfDemote.value) {
    selfDemoteDialogOpen.value = true
    return
  }
  void executeSaveUserRoles()
}

async function copyAccountId() {
  const id = selectedUser.value?.accountId
  if (!id || typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(id)
    toast.info(t('identity.common.copied'))
  } catch {
    // Ignore clipboard restrictions
  }
}
</script>

<template>
  <DkDrawer
    :open="open"
    :title="selectedUser ? `${selectedUser.nickname || selectedUser.username} (UID ${selectedUser.uid})` : t('identity.drawer.titleFallback')"
    :subtitle="selectedUser?.accountId ? `${t('identity.users.accountId')}: ${selectedUser.accountId}` : undefined"
    width="xl"
    @update:open="v => emit('update:open', v)"
  >
    <template #header-actions>
      <DkButton
        v-if="selectedUser?.accountId"
        variant="text"
        size="sm"
        icon="copy"
        @click="copyAccountId"
      >
        {{ t('identity.drawer.copyAccountId') }}
      </DkButton>
    </template>

    <DkStateTransition>
      <div v-if="userQuery.isLoading.value && !selectedUser" key="loading" class="dk-drawer-loading">
        <DkSkeletonKeyValue :items="6" :columns="2" />
        <DkSkeletonForm :fields="2" :show-actions="false" />
      </div>

      <DkQueryError v-else-if="userQuery.isError.value && !selectedUser" key="error" @retry="userQuery.refetch()" />
      <DkEmptyState
        v-else-if="!selectedUser"
        key="empty"
        icon="user-x"
        :title="t('identity.drawer.userNotFound')"
        :description="t('identity.drawer.userNotFoundDesc')"
      />

      <div v-else key="ready">
        <DkRefreshVeil :active="userQuery.isFetching.value && Boolean(userQuery.data.value)">
          <div class="dk-user-drawer">
            <!-- Summary strip -->
            <DkElevatedCard padding="md" tone="low" class="dk-user-summary-card">
              <div class="dk-user-summary">
                <div class="dk-user-summary__lead">
                  <DkAvatar
                    :name="selectedUser.nickname || selectedUser.username"
                    :src="selectedUser.avatar"
                    size="md"
                  />
                  <div class="dk-user-summary__meta">
                    <div class="dk-user-summary__name-row">
                      <span class="dk-user-summary__username">@{{ selectedUser.username }}</span>
                      <DkBadge v-if="effectiveRestrictionState === 'banned'" tone="danger" icon="shield-alert" size="sm">
                        {{ t('identity.users.bannedBadge') }}
                      </DkBadge>
                      <DkBadge v-else-if="effectiveRestrictionState === 'muted'" tone="warning" icon="volume-x" size="sm">
                        {{ t('identity.users.mutedBadge') }}
                      </DkBadge>
                      <DkBadge v-if="effectiveLifecycleState === 'deactivating'" tone="warning" icon="clock" size="sm">
                        {{ t('identity.users.deactivatingBadge') }}
                      </DkBadge>
                      <DkBadge v-if="selectedUser.pendingReview" tone="warning" icon="clock" size="sm">
                        {{ t('identity.users.pendingReview') }}
                      </DkBadge>
                      <DkBadge
                        v-if="effectiveLifecycleState === 'memorialized'"
                        tone="info"
                        icon="heart"
                        size="sm"
                      >
                        {{ t('identity.memorial.badgeMemorialized') }}
                      </DkBadge>
                      <DkBadge
                        v-if="selectedUser.badge?.title"
                        tone="primary"
                        icon="award"
                        size="sm"
                      >
                        {{ selectedUser.badge.title }}
                      </DkBadge>
                    </div>
                    <p class="dk-user-summary__sub">
                      UID {{ selectedUser.uid }}
                      <template v-if="selectedUser.email || accessStatusQuery.data.value?.email"> · {{ selectedUser.email || accessStatusQuery.data.value?.email }}</template>
                      <template v-if="selectedUser.ipRegion?.display"> · {{ selectedUser.ipRegion.display }}</template>
                    </p>
                  </div>
                </div>
                <div class="dk-user-summary__dates">
                  <span v-if="selectedUser.createdAt">
                    {{ t('identity.users.colCreated') }}: {{ formatDateTime(selectedUser.createdAt) }}
                  </span>
                  <span v-if="selectedUser.updatedAt">
                    {{ t('identity.users.colUpdated') }}: {{ formatDateTime(selectedUser.updatedAt) }}
                  </span>
                </div>
              </div>
            </DkElevatedCard>

            <DkTabs v-model="activeTab" :items="drawerTabs" :label="t('identity.drawer.titleFallback')" />

            <DkStageTransition :stage-key="activeTab" :order="drawerTabs.map(tab => tab.id)">
              <!-- TAB 1: Profile & Moderation -->
              <div v-if="activeTab === 'profile'" class="dk-drawer-section">
                <DkBanner
                  v-if="canEditProfile && (punitiveGuardState || hierarchyNonPunitiveBlocked)"
                  tone="info"
                  :title="t('identity.guardrail.bannerTitle')"
                >
                  {{ hierarchyNonPunitiveBlocked ? t('identity.guardrail.privilegeHierarchyDenied') : punitiveGuardState?.reason }}
                  <template v-if="punitiveGuardState?.needsRoleUnassign && canReadUserRoles" #actions>
                    <DkButton variant="tonal" size="sm" icon="shield" @click="activeTab = 'roles'">
                      {{ t('identity.guardrail.goToRolesTab') }}
                    </DkButton>
                  </template>
                </DkBanner>

                <DkElevatedCard padding="md">
                  <div class="dk-section-head">
                    <h3 class="dk-section-title">{{ t('identity.drawer.profileFieldsTitle') }}</h3>
                    <div class="dk-section-actions">
                      <DkButton
                        v-if="canEditProfile && selectedUser.pendingReview"
                        variant="tonal"
                        size="sm"
                        icon="check-circle"
                        :loading="profileApproving"
                        :disabled="hierarchyNonPunitiveBlocked"
                        @click="approveProfile"
                      >
                        {{ t('identity.drawer.approveProfile') }}
                      </DkButton>
                      <DkButton
                        v-if="canEditProfile && selectedUser.pendingReview"
                        variant="tonal"
                        size="sm"
                        icon="x"
                        :disabled="hierarchyNonPunitiveBlocked"
                        @click="rejectDialogOpen = true"
                      >
                        {{ t('identity.drawer.rejectProfile') }}
                      </DkButton>
                      <DkButton
                        v-if="canEditProfile"
                        variant="danger"
                        size="sm"
                        icon="trash"
                        :disabled="Boolean(punitiveGuardState)"
                        @click="clearDialogOpen = true"
                      >
                        {{ t('identity.drawer.clearProfile') }}
                      </DkButton>
                    </div>
                  </div>

                  <div class="dk-form-grid">
                    <DkField
                      v-model="profileForm.username"
                      :label="t('identity.users.fieldUsername')"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                      :maxlength="20"
                    />
                    <DkField
                      v-model="profileForm.nickname"
                      :label="t('identity.users.fieldNickname')"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                      :maxlength="40"
                    />
                    <DkField
                      v-model="profileForm.gender"
                      :label="t('identity.users.fieldGender')"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                      :maxlength="32"
                    />
                    <DkField
                      v-model="profileForm.birthday"
                      :label="t('identity.users.fieldBirthday')"
                      type="date"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                    />
                  </div>

                  <div class="dk-form-grid dk-form-stack">
                    <AdminAssetUploader
                      v-model="profileForm.avatar"
                      purpose="avatar"
                      :label="t('identity.users.fieldAvatar')"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                    />
                    <AdminAssetUploader
                      v-model="profileForm.bannerImage"
                      purpose="profile-banner"
                      :label="t('identity.users.fieldBanner')"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                    />
                  </div>

                  <div class="dk-form-stack">
                    <DkField
                      v-model="profileForm.signature"
                      type="textarea"
                      :rows="3"
                      :label="t('identity.users.fieldSignature')"
                      :disabled="!canEditProfile || hierarchyNonPunitiveBlocked"
                      :maxlength="300"
                    />
                  </div>

                  <div v-if="canEditProfile" class="dk-form-footer">
                    <DkButton
                      variant="filled"
                      size="sm"
                      icon="check"
                      :loading="profileSaving"
                      :disabled="hierarchyNonPunitiveBlocked"
                      @click="saveProfile"
                    >
                      {{ t('identity.drawer.saveProfile') }}
                    </DkButton>
                  </div>
                </DkElevatedCard>
              </div>

              <!-- TAB 2: Account Controls (Restriction, Deactivation & Memorialization) -->
              <div v-if="activeTab === 'account'" class="dk-drawer-section">
                <DkBanner
                  v-if="canModerateAccount && punitiveGuardState"
                  tone="warning"
                  :title="t('identity.guardrail.bannerTitle')"
                >
                  {{ punitiveGuardState.reason }}
                  <template v-if="punitiveGuardState.needsRoleUnassign && canReadUserRoles" #actions>
                    <DkButton variant="tonal" size="sm" icon="shield" @click="activeTab = 'roles'">
                      {{ t('identity.guardrail.goToRolesTab') }}
                    </DkButton>
                  </template>
                </DkBanner>

                <DkElevatedCard padding="md">
                  <div class="dk-section-head">
                    <div class="dk-section-head__title-group">
                      <DkIcon name="shield-alert" :size="17" />
                      <h3 class="dk-section-title">{{ t('identity.restriction.title') }}</h3>
                    </div>
                    <DkBadge
                      :tone="effectiveRestrictionState === 'active' ? 'success' : effectiveRestrictionState === 'muted' ? 'warning' : 'danger'"
                      size="sm"
                    >
                      {{ te(null, effectiveRestrictionState) }}
                    </DkBadge>
                  </div>

                  <div v-if="effectiveRestrictionState !== 'active'" class="dk-info-rows">
                    <DkTonalRow>
                      <span>{{ t('identity.restriction.activeState') }}</span>
                      <DkBadge :tone="effectiveRestrictionState === 'muted' ? 'warning' : 'danger'" size="sm">
                        {{ te(null, effectiveRestrictionState) }}
                      </DkBadge>
                    </DkTonalRow>
                    <DkTonalRow v-if="effectiveRestrictionUntil">
                      <span>{{ t('identity.restriction.expiresAt') }}</span>
                      <span>{{ formatDateTime(effectiveRestrictionUntil) }}</span>
                    </DkTonalRow>
                    <DkTonalRow v-if="effectiveRestrictionReason">
                      <span>{{ t('identity.restriction.reason') }}</span>
                      <span>{{ effectiveRestrictionReason }}</span>
                    </DkTonalRow>
                  </div>

                  <div class="dk-form-grid">
                    <DkSelect
                      v-model="restrictionForm.state"
                      :label="t('identity.restriction.actionType')"
                      :options="restrictionStateOptions"
                      :disabled="!canModerateAccount"
                    />
                    <DkSelect
                      v-model="restrictionForm.durationPreset"
                      :label="t('identity.restriction.duration')"
                      :options="restrictionDurationOptions"
                      :disabled="!canModerateAccount"
                    />
                  </div>

                  <div v-if="restrictionForm.durationPreset === 'custom'" class="dk-form-stack">
                    <DkField
                      v-model="restrictionForm.untilLocal"
                      type="datetime-local"
                      :label="t('identity.restriction.customUntil')"
                      :disabled="!canModerateAccount"
                    />
                  </div>

                  <div class="dk-form-stack">
                    <DkField
                      v-model="restrictionForm.reason"
                      type="textarea"
                      :rows="2"
                      :label="t('identity.restriction.reason')"
                      :placeholder="t('identity.restriction.reasonPlaceholder')"
                      :disabled="!canModerateAccount"
                      :maxlength="300"
                    />
                  </div>

                  <div v-if="canModerateAccount" class="dk-form-footer">
                    <DkButton
                      v-if="effectiveRestrictionState !== 'active'"
                      variant="tonal"
                      size="sm"
                      icon="unlock"
                      :disabled="hierarchyNonPunitiveBlocked"
                      @click="liftRestrictionOpen = true"
                    >
                      {{ t('identity.restriction.liftAction') }}
                    </DkButton>
                    <DkButton
                      variant="danger"
                      size="sm"
                      icon="lock"
                      :loading="restrictionSubmitting"
                      :disabled="Boolean(punitiveGuardState)"
                      @click="requestSubmitRestriction"
                    >
                      {{ t('identity.restriction.applyAction') }}
                    </DkButton>
                  </div>
                </DkElevatedCard>

                <!-- Cooling-Off Deactivation Card (when account is deactivating) -->
                <DkElevatedCard v-if="effectiveLifecycleState === 'deactivating'" padding="md">
                  <div class="dk-section-head">
                    <div class="dk-section-head__title-group">
                      <DkIcon name="clock" :size="17" />
                      <h3 class="dk-section-title">{{ t('identity.deactivation.title') }}</h3>
                    </div>
                    <DkBadge tone="warning" size="sm">{{ t('identity.users.deactivatingBadge') }}</DkBadge>
                  </div>
                  <p class="dk-muted-copy">{{ t('identity.deactivation.desc') }}</p>
                  <div class="dk-info-rows">
                    <DkTonalRow v-if="accessStatusQuery.data.value?.deactivationRequestedAt || selectedUser.lifecycle?.deactivationRequestedAt">
                      <span>{{ t('identity.deactivation.requestedAt') }}</span>
                      <span>{{ formatDateTime(accessStatusQuery.data.value?.deactivationRequestedAt || selectedUser.lifecycle?.deactivationRequestedAt) }}</span>
                    </DkTonalRow>
                    <DkTonalRow v-if="accessStatusQuery.data.value?.scheduledDeletionAt || selectedUser.lifecycle?.scheduledDeletionAt">
                      <span>{{ t('identity.deactivation.scheduledAt') }}</span>
                      <span>{{ formatDateTime(accessStatusQuery.data.value?.scheduledDeletionAt || selectedUser.lifecycle?.scheduledDeletionAt) }}</span>
                    </DkTonalRow>
                  </div>
                  <div v-if="canModerateAccount" class="dk-form-footer">
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="rotate-ccw"
                      :disabled="hierarchyNonPunitiveBlocked"
                      @click="cancelDeactOpen = true"
                    >
                      {{ t('identity.deactivation.cancelAction') }}
                    </DkButton>
                  </div>
                </DkElevatedCard>

                <DkElevatedCard padding="md">
                  <div class="dk-section-head">
                    <div class="dk-section-head__title-group">
                      <DkIcon name="heart" :size="17" />
                      <h3 class="dk-section-title">{{ t('identity.memorial.title') }}</h3>
                    </div>
                    <DkBadge
                      :tone="effectiveLifecycleState === 'memorialized' ? 'info' : 'success'"
                      size="sm"
                    >
                      {{ effectiveLifecycleState === 'memorialized' ? t('identity.memorial.badgeMemorialized') : t('identity.memorial.badgeActive') }}
                    </DkBadge>
                  </div>

                  <p class="dk-muted-copy">{{ t('identity.memorial.description') }}</p>

                  <div v-if="effectiveLifecycleState === 'memorialized'" class="dk-info-rows">
                    <DkTonalRow v-if="selectedUser.lifecycle?.memorializedAt || latestMemorial?.memorializedAt || accessStatusQuery.data.value?.memorializedAt">
                      <span>{{ t('identity.memorial.memorializedAt') }}</span>
                      <span>{{ formatDateTime(latestMemorial?.memorializedAt || accessStatusQuery.data.value?.memorializedAt || selectedUser.lifecycle?.memorializedAt) }}</span>
                    </DkTonalRow>
                    <DkTonalRow v-if="effectiveMemorialPolicy">
                      <span>{{ t('identity.memorial.commentPolicy') }}</span>
                      <DkBadge tone="neutral" size="sm">{{ te(null, effectiveMemorialPolicy) }}</DkBadge>
                    </DkTonalRow>
                  </div>

                  <div v-if="canModerateAccount" class="dk-form-footer">
                    <DkButton
                      v-if="effectiveLifecycleState === 'memorialized'"
                      variant="tonal"
                      size="sm"
                      icon="rotate-ccw"
                      :disabled="hierarchyNonPunitiveBlocked"
                      @click="unmemorialDialogOpen = true"
                    >
                      {{ t('identity.memorial.restoreAction') }}
                    </DkButton>
                    <DkButton
                      v-else
                      variant="danger"
                      size="sm"
                      icon="heart"
                      :disabled="Boolean(punitiveGuardState)"
                      @click="memorialDialogOpen = true"
                    >
                      {{ t('identity.memorial.memorializeAction') }}
                    </DkButton>
                  </div>
                </DkElevatedCard>
              </div>

              <!-- TAB 3: Sessions & Security -->
              <div v-if="activeTab === 'security'" class="dk-drawer-section">
                <UserSecurityTab
                  :uid="selectedUser.uid"
                  :active="open && activeTab === 'security'"
                  :punitive-blocked="Boolean(punitiveGuardState)"
                  @mutated="emit('mutated')"
                />
              </div>

              <!-- TAB 4: Compliance & Inventory -->
              <div v-if="activeTab === 'compliance'" class="dk-drawer-section">
                <UserComplianceTab
                  :uid="selectedUser.uid"
                  :active="open && activeTab === 'compliance'"
                  :punitive-blocked="Boolean(punitiveGuardState)"
                  :active-badge="selectedUser.badge"
                  @mutated="emit('mutated')"
                />
              </div>

              <!-- TAB 5: User RBAC Roles -->
              <div v-if="activeTab === 'roles'" class="dk-drawer-section">
                <DkBanner
                  v-if="canWriteUserRoles && ((isEditingSelf && governancePolicy.preventSelfLockout) || hierarchyNonPunitiveBlocked)"
                  tone="info"
                  :title="t('identity.guardrail.bannerTitle')"
                >
                  {{ hierarchyNonPunitiveBlocked ? t('identity.guardrail.privilegeHierarchyDenied') : t('identity.guardrail.selfRoleLockNotice') }}
                </DkBanner>

                <DkElevatedCard padding="md">
                  <div class="dk-section-head">
                    <div class="dk-section-head__title-group">
                      <DkIcon name="shield" :size="17" />
                      <h3 class="dk-section-title">{{ t('identity.rbac.userRolesTitle') }}</h3>
                    </div>
                    <DkBadge v-if="isEditingSelf" tone="warning" icon="alert-triangle" size="sm">
                      {{ t('identity.rbac.selfAccountTag') }}
                    </DkBadge>
                  </div>

                  <div v-if="!canReadUserRoles" class="dk-muted-copy">
                    {{ t('identity.common.noPermission') }}
                  </div>
                  <DkSkeleton v-else-if="userRolesQuery.isLoading.value || allRolesQuery.isLoading.value" variant="queue" :lines="3" />
                  <div v-else class="dk-role-checklist">
                    <DkTonalRow
                      v-for="role in (allRolesQuery.data.value?.items ?? [])"
                      :key="role.roleId"
                    >
                      <div class="dk-role-row__info">
                        <DkCheckbox
                          :model-value="draftRoles.includes(role.name)"
                          :label="role.name"
                          :disabled="isDrawerRoleCheckboxDisabled(role.name)"
                          @update:model-value="checked => toggleDraftRole(role.name, checked)"
                        />
                        <span v-if="role.description" class="dk-role-row__desc">{{ role.description }}</span>
                      </div>
                      <DkBadge tone="neutral" size="sm">
                        {{ t('identity.rbac.permCount', { count: role.permissions.length }) }}
                      </DkBadge>
                    </DkTonalRow>

                    <DkEmptyState
                      v-if="(allRolesQuery.data.value?.items ?? []).length === 0"
                      icon="shield"
                      :title="t('identity.rbac.emptyRoles')"
                    />
                  </div>

                  <div v-if="canWriteUserRoles && canReadUserRoles" class="dk-form-footer">
                    <DkButton
                      variant="filled"
                      size="sm"
                      icon="check"
                      :loading="rolesSaving"
                      :disabled="hierarchyNonPunitiveBlocked"
                      @click="requestSaveUserRoles"
                    >
                      {{ t('identity.rbac.saveUserRoles') }}
                    </DkButton>
                  </div>
                </DkElevatedCard>
              </div>

              <!-- TAB 6: Lazy Cross-Domain Extensions & Governance -->
              <div v-if="activeTab === 'extensions'" class="dk-drawer-section">
                <DkExtensionSlot
                  point-id="identity.user-detail.tabs@1"
                  :context="extensionSlotContext"
                  layout="tabs"
                />
              </div>
            </DkStageTransition>
          </div>
        </DkRefreshVeil>
      </div>
    </DkStateTransition>

    <!-- Reject Pending Profile Edits Dialog -->
    <DkConfirmDangerDialog
      v-model:open="rejectDialogOpen"
      :title="t('identity.drawer.rejectConfirmTitle')"
      :impact-summary="t('identity.drawer.rejectConfirmImpact', { uid: selectedUser?.uid ?? 0 })"
      :require-reason="false"
      :reason-label="t('identity.common.auditReason')"
      :confirm-label="t('identity.drawer.rejectProfile')"
      :cancel-label="t('identity.common.cancel')"
      :loading="rejectSubmitting"
      @confirm="confirmRejectProfile"
    />

    <!-- Clear Profile Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="clearDialogOpen"
      :title="t('identity.drawer.clearConfirmTitle')"
      :impact-summary="t('identity.drawer.clearConfirmImpact', { uid: selectedUser?.uid ?? 0 })"
      confirm-keyword="CLEAR"
      :require-reason="true"
      :reason-label="t('identity.common.auditReason')"
      :reason-placeholder="t('identity.drawer.clearReasonPlaceholder')"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.drawer.clearProfile')"
      :cancel-label="t('identity.common.cancel')"
      :loading="clearSubmitting"
      @confirm="confirmClearProfile"
    />

    <!-- Permanent Ban Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="permanentBanConfirmOpen"
      :title="t('identity.restriction.permanentBanConfirmTitle')"
      :impact-summary="t('identity.restriction.permanentBanConfirmImpact', { uid: selectedUser?.uid ?? 0 })"
      confirm-keyword="BAN"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.restriction.applyAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="restrictionSubmitting"
      @confirm="submitRestriction"
    />

    <!-- Lift Restriction Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="liftRestrictionOpen"
      :title="t('identity.restriction.liftConfirmTitle')"
      :impact-summary="t('identity.restriction.liftConfirmImpact', { uid: selectedUser?.uid ?? 0 })"
      :require-reason="false"
      :confirm-label="t('identity.restriction.liftAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="liftRestrictionSubmitting"
      @confirm="confirmLiftRestriction"
    />

    <!-- Cancel Deactivation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="cancelDeactOpen"
      :title="t('identity.deactivation.cancelConfirmTitle')"
      :impact-summary="t('identity.deactivation.cancelConfirmImpact', { uid: selectedUser?.uid ?? 0 })"
      :require-reason="false"
      :confirm-label="t('identity.deactivation.cancelAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="cancelDeactSubmitting"
      @confirm="confirmCancelDeactivation"
    />

    <!-- Memorialize Danger Dialog with commentPolicy selector -->
    <DkConfirmDangerDialog
      v-model:open="memorialDialogOpen"
      :title="t('identity.memorial.confirmTitle')"
      :impact-summary="t('identity.memorial.confirmImpact', { uid: selectedUser?.uid ?? 0 })"
      confirm-keyword="MEMORIALIZE"
      :require-reason="governancePolicy.requireMemorialReason"
      :max-reason-runes="300"
      :reason-label="t('identity.common.auditReason')"
      :reason-placeholder="t('identity.memorial.reasonPlaceholder')"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.memorial.memorializeAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="memorialSubmitting"
      @confirm="confirmMemorialize"
    >
      <DkSelect
        v-model="memorialCommentPolicy"
        :label="t('identity.memorial.commentPolicy')"
        :options="memorialPolicyOptions"
      />
    </DkConfirmDangerDialog>

    <!-- Unmemorialize Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="unmemorialDialogOpen"
      :title="t('identity.memorial.restoreConfirmTitle')"
      :impact-summary="t('identity.memorial.restoreConfirmImpact', { uid: selectedUser?.uid ?? 0 })"
      :require-reason="false"
      :confirm-label="t('identity.memorial.restoreAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="unmemorialSubmitting"
      @confirm="confirmUnmemorialize"
    />

    <!-- Self-demotion Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="selfDemoteDialogOpen"
      :title="t('identity.rbac.selfDemoteTitle')"
      :impact-summary="t('identity.rbac.selfDemoteWarning')"
      confirm-keyword="DEMOTE"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.rbac.selfDemoteConfirm')"
      :cancel-label="t('identity.common.cancel')"
      :loading="rolesSaving"
      @confirm="executeSaveUserRoles"
    />
  </DkDrawer>
</template>

<style scoped>
.dk-user-drawer {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-drawer-loading {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-user-summary-card {
  overflow: hidden;
}

.dk-user-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-user-summary__lead {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.dk-user-summary__meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.dk-user-summary__name-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-user-summary__username {
  font-size: var(--dk-text-md);
  font-weight: var(--dk-weight-semibold);
}

.dk-user-summary__sub {
  margin: 0;
  font-size: var(--dk-text-sm);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-user-summary__dates {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-drawer-section {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.dk-section-head__title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-section-title {
  margin: 0;
  font-size: var(--dk-text-subhead);
  font-weight: var(--dk-weight-semibold);
}

.dk-section-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.dk-form-stack {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-footer {
  margin-top: 14px;
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.dk-info-rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-bottom: 14px;
}

.dk-muted-copy {
  margin: 0 0 12px;
  font-size: var(--dk-text-sm);
  line-height: var(--dk-leading-normal);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-role-checklist {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-role-row__info {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dk-role-row__desc {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
  padding-left: 28px;
}

@media (max-width: 720px) {
  .dk-form-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
