import type { DokiDokiClient } from '@dokidoki/api-sdk'
import type { AccountGovernancePolicy, NormalizedPage } from '@dokidoki/contracts'

// ---------------------------------------------------------------------------
// 1. Profiles (5 admin endpoints)
// ---------------------------------------------------------------------------

export type ProfileBannerCrop = {
  focusX: number
  focusY: number
  zoom: number
}

export type ProfileIpRegion = {
  countryCode?: string
  regionName?: string
  display?: string
  updatedAt?: string
}

export type ProfileOnlineStatus = {
  code: 'online' | 'away' | 'busy' | 'invisible' | 'custom' | string
  label?: string
  emoji?: string
}

export type ProfileMood = {
  text: string
  emoji?: string
  expiresAt?: string
}

export type ProfileBadgeSummary = {
  tier?: string
  title?: string
  category?: string
}

export type ProfileDecorationsSummary = {
  avatarFrame?: string
  spaceBg?: string
  commentBubble?: string
  nicknameColor?: string
  fanBadge?: string
}

export type ProfileLifecycle = {
  state: string
  memorializedAt?: string
  memorialCommentPolicy?: 'open' | 'followers_only' | 'closed' | string
}

export type AdminUserProfile = {
  accountId: string
  uid: number
  email?: string
  roles?: string[]
  username: string
  nickname?: string
  avatar?: string
  bannerImage?: string
  bannerCrop?: ProfileBannerCrop
  signature?: string
  gender?: string
  birthday?: string
  pendingReview?: boolean
  isFollowing?: boolean
  isSelf?: boolean
  ipRegion?: ProfileIpRegion
  onlineStatus?: ProfileOnlineStatus
  mood?: ProfileMood
  badge?: ProfileBadgeSummary
  decorations?: ProfileDecorationsSummary
  lifecycle?: ProfileLifecycle
  timelineRange?: 'all' | '6m' | '3d'
  createdAt?: string
  updatedAt?: string
}

export type AdminListUsersQuery = {
  page?: number
  pageSize?: number
  sortBy?: 'uid' | 'updatedAt'
  sortOrder?: 'asc' | 'desc'
  pendingOnly?: boolean
  uid?: number
}

export type AdminPatchProfileRequest = {
  username?: string
  nickname?: string | null
  avatar?: string | null
  bannerImage?: string | null
  bannerCrop?: ProfileBannerCrop | null
  signature?: string | null
  gender?: string | null
  birthday?: string | null
}

export type AdminApproveProfileResponse = {
  uid: number
  approved: boolean
}

export type AdminClearProfileResponse = {
  uid: number
  cleared: boolean
}

// ---------------------------------------------------------------------------
// 2. Accounts (6 admin endpoints + 2 public read helpers)
// ---------------------------------------------------------------------------

export type RestrictionState = 'active' | 'muted' | 'banned'

export type SetRestrictionRequest = {
  state: 'muted' | 'banned'
  until?: string
  durationSeconds?: number
  reason?: string
}

export type AccountRestrictionData = {
  accountId: string
  uid: number
  restrictionState: RestrictionState
  mutedUntil?: string
  bannedUntil?: string
  restrictionReason?: string
  restrictedAt?: string
}

export type MemorialCommentPolicy = 'open' | 'followers_only' | 'closed'

export type MemorializeRequest = {
  reason?: string
  commentPolicy?: MemorialCommentPolicy
}

export type AccountMemorialData = {
  accountId: string
  uid: number
  lifecycleState: 'active' | 'memorialized'
  memorializedAt?: string
  memorialReason?: string
  memorialCommentPolicy?: MemorialCommentPolicy
}

export type RegistrationPolicyMode = 'open' | 'invite_only' | 'quiz_pass'

export type RegistrationPolicyData = {
  mode: RegistrationPolicyMode
  updatedAt?: string
}

export type PublicQuizQuestion = {
  questionId: string
  prompt: string
  options: string[]
}

export type EntranceQuizQuestionInput = {
  questionId: string
  prompt: string
  options: string[]
  correctIndex: number
  active: boolean
}

export type PublicEntranceQuizData = {
  questions: PublicQuizQuestion[]
}

export type AdminEntranceQuizData = {
  questions: EntranceQuizQuestionInput[]
}

// ---------------------------------------------------------------------------
// 3. RBAC (9 admin endpoints)
// ---------------------------------------------------------------------------

export type RbacListQuery = {
  query?: string
  category?: string
  page?: number
  pageSize?: number
}

export type RbacPermission = {
  permissionId: string
  code: string
  category?: string
  color?: string
  description?: string
  assigned: boolean
  createdAt: string
  updatedAt: string
}

export type CreateRbacPermissionRequest = {
  code: string
  category?: string
  color?: string
  description?: string
}

export type RbacRole = {
  roleId: string
  name: string
  category?: string
  color?: string
  description?: string
  permissions: string[]
  createdAt: string
  updatedAt: string
}

export type CreateRbacRoleRequest = {
  name: string
  category?: string
  color?: string
  description?: string
}

export type RbacUserRolesData = {
  accountId: string
  uid: number
  email: string
  roleNames: string[]
  roles: RbacRole[]
}

export type RbacUserRolesUpdateData = {
  uid: number
  roles: string[]
}

// ---------------------------------------------------------------------------
// 4. Badges / Official Verifications (5 admin endpoints)
// ---------------------------------------------------------------------------

export type VerificationTier = 'creator_yellow' | 'organization_blue' | 'domain_expert'
export type VerificationApplicationStatus = 'pending' | 'approved' | 'rejected'

export type VerificationApplication = {
  applicationId: string
  accountId: string
  uid: number
  tier: VerificationTier
  title: string
  category?: string
  evidenceNote: string
  evidenceAssetKeys: string[]
  status: VerificationApplicationStatus
  reviewNote?: string
  reviewerAccountId?: string
  createdAt: string
  reviewedAt?: string
}

export type OfficialVerificationData = {
  accountId: string
  uid: number
  tier: VerificationTier
  title: string
  category?: string
  grantedBy?: string
  grantedAt: string
  expiresAt?: string
}

export type ApproveVerificationApplicationRequest = {
  reviewNote?: string
  expiresAt?: string | number | null
}

export type RejectVerificationApplicationRequest = {
  reviewNote?: string
}

export type ApproveVerificationResult = {
  application: VerificationApplication
  verification: OfficialVerificationData
}

export type GrantVerificationRequest = {
  tier: VerificationTier
  title: string
  category?: string
  expiresAt?: string | number | null
}

// ---------------------------------------------------------------------------
// 5. Decorations (4 admin endpoints + 1 public read helper)
// ---------------------------------------------------------------------------

export type DecorationSlot =
  | 'avatar_frame'
  | 'space_bg'
  | 'comment_bubble'
  | 'nickname_color'
  | 'fan_badge'
  | 'sticker'

export const DECORATION_SLOTS: readonly DecorationSlot[] = [
  'avatar_frame',
  'space_bg',
  'comment_bubble',
  'nickname_color',
  'fan_badge',
  'sticker',
] as const

export type DecorationCatalogItem = {
  itemId: string
  slot: DecorationSlot
  name: string
  description?: string
  assetKey?: string
  colorHex?: string
  freeForAll: boolean
  active: boolean
  createdAt: string
  updatedAt: string
}

export type UpsertDecorationCatalogRequest = {
  itemId?: string
  slot: DecorationSlot
  name: string
  description?: string
  assetKey?: string
  colorHex?: string
  freeForAll?: boolean
  active?: boolean
}

export type GrantDecorationRequest = {
  itemId: string
  expiresAt?: string | number | null
  source?: string
}

export type UserDecorationItem = {
  itemId: string
  slot: DecorationSlot
  name?: string
  description?: string
  assetKey?: string
  colorHex?: string
  grantedAt: string
  expiresAt?: string
  expired: boolean
  source?: string
}

// ---------------------------------------------------------------------------
// 6. Invitations (2 admin endpoints + 1 public availability helper)
// ---------------------------------------------------------------------------

export type AdminInvitationAssignee = {
  code: string
  assigneeAccountId: string
  assigneeUid: number
  usedAt?: string
}

export type InvitationAvailabilityData = {
  code: string
  available: boolean
}

// ---------------------------------------------------------------------------
// Canonical 31 Admin Endpoint Manifest (contract-verified)
// ---------------------------------------------------------------------------

export const IDENTITY_ADMIN_ENDPOINTS = [
  // Profiles (5)
  'GET /api/v1/admin/users',
  'GET /api/v1/admin/users/blocked',
  'PATCH /api/v1/admin/users/{uid}/profile',
  'POST /api/v1/admin/users/{uid}/profile/approve',
  'POST /api/v1/admin/users/{uid}/profile/clear',
  // Accounts (7)
  'PUT /api/v1/admin/users/{uid}/restriction',
  'DELETE /api/v1/admin/users/{uid}/restriction',
  'POST /api/v1/admin/users/{uid}/memorialize',
  'DELETE /api/v1/admin/users/{uid}/memorialize',
  'PUT /api/v1/admin/auth/registration-policy',
  'PUT /api/v1/admin/auth/entrance-quiz',
  'GET /api/v1/admin/auth/governance-policy',
  // RBAC (9)
  'GET /api/v1/admin/rbac/permissions',
  'POST /api/v1/admin/rbac/permissions',
  'DELETE /api/v1/admin/rbac/permissions/{permissionId}',
  'GET /api/v1/admin/rbac/roles',
  'POST /api/v1/admin/rbac/roles',
  'DELETE /api/v1/admin/rbac/roles/{roleId}',
  'PUT /api/v1/admin/rbac/roles/{roleId}/permissions',
  'GET /api/v1/admin/users/{uid}/roles',
  'PUT /api/v1/admin/users/{uid}/roles',
  // Badges / Official Verifications (5)
  'GET /api/v1/admin/official-verifications/applications',
  'POST /api/v1/admin/official-verifications/applications/{applicationId}/approve',
  'POST /api/v1/admin/official-verifications/applications/{applicationId}/reject',
  'PUT /api/v1/admin/users/{uid}/official-verification',
  'DELETE /api/v1/admin/users/{uid}/official-verification',
  // Decorations (4)
  'POST /api/v1/admin/decorations/catalog',
  'DELETE /api/v1/admin/decorations/catalog/{itemId}',
  'POST /api/v1/admin/users/{uid}/decorations',
  'DELETE /api/v1/admin/users/{uid}/decorations/{itemId}',
  // Invitations (2)
  'GET /api/v1/admin/invitations/{code}',
  'DELETE /api/v1/admin/invitations/{code}',
] as const

export function normalizeInvitationCode(raw: string): string {
  return raw.trim().toUpperCase()
}

export function createIdentityApi(client: DokiDokiClient) {
  return {
    // --- Profiles (5) ---
    listAdminUsers(query: AdminListUsersQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<AdminUserProfile>> {
      return client.requestList<AdminUserProfile>('/api/v1/admin/users', {
        query: {
          page: query.page,
          pageSize: query.pageSize,
          sortBy: query.sortBy,
          sortOrder: query.sortOrder,
          pendingOnly: query.pendingOnly ? 'true' : undefined,
          uid: query.uid,
        },
        signal,
      })
    },

    listBlockedUsers(query: AdminListUsersQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<AdminUserProfile>> {
      return client.requestList<AdminUserProfile>('/api/v1/admin/users/blocked', {
        query: {
          page: query.page,
          pageSize: query.pageSize,
          sortBy: query.sortBy,
          sortOrder: query.sortOrder,
          pendingOnly: query.pendingOnly ? 'true' : undefined,
          uid: query.uid,
        },
        signal,
      })
    },

    patchAdminUserProfile(uid: number, body: AdminPatchProfileRequest): Promise<AdminUserProfile> {
      return client.requestData<AdminUserProfile>(`/api/v1/admin/users/${uid}/profile`, {
        method: 'PATCH',
        body,
      })
    },

    approveAdminUserProfile(uid: number): Promise<AdminApproveProfileResponse> {
      return client.requestData<AdminApproveProfileResponse>(`/api/v1/admin/users/${uid}/profile/approve`, {
        method: 'POST',
      })
    },

    clearAdminUserProfile(uid: number): Promise<AdminClearProfileResponse> {
      return client.requestData<AdminClearProfileResponse>(`/api/v1/admin/users/${uid}/profile/clear`, {
        method: 'POST',
      })
    },

    // --- Accounts (6 + 2 public reads) ---
    setUserRestriction(uid: number, body: SetRestrictionRequest): Promise<AccountRestrictionData> {
      return client.requestData<AccountRestrictionData>(`/api/v1/admin/users/${uid}/restriction`, {
        method: 'PUT',
        body,
      })
    },

    clearUserRestriction(uid: number): Promise<AccountRestrictionData> {
      return client.requestData<AccountRestrictionData>(`/api/v1/admin/users/${uid}/restriction`, {
        method: 'DELETE',
      })
    },

    memorializeUser(uid: number, body: MemorializeRequest): Promise<AccountMemorialData> {
      return client.requestData<AccountMemorialData>(`/api/v1/admin/users/${uid}/memorialize`, {
        method: 'POST',
        body,
      })
    },

    unmemorializeUser(uid: number): Promise<AccountMemorialData> {
      return client.requestData<AccountMemorialData>(`/api/v1/admin/users/${uid}/memorialize`, {
        method: 'DELETE',
      })
    },

    getRegistrationPolicy(signal?: AbortSignal): Promise<RegistrationPolicyData> {
      return client.requestData<RegistrationPolicyData>('/api/v1/auth/registration-policy', {
        signal,
      })
    },

    updateRegistrationPolicy(mode: RegistrationPolicyMode): Promise<RegistrationPolicyData> {
      return client.requestData<RegistrationPolicyData>('/api/v1/admin/auth/registration-policy', {
        method: 'PUT',
        body: { mode },
      })
    },

    getPublicEntranceQuiz(signal?: AbortSignal): Promise<PublicEntranceQuizData> {
      return client.requestData<PublicEntranceQuizData>('/api/v1/auth/entrance-quiz', {
        signal,
      })
    },

    updateEntranceQuiz(questions: EntranceQuizQuestionInput[]): Promise<AdminEntranceQuizData> {
      return client.requestData<AdminEntranceQuizData>('/api/v1/admin/auth/entrance-quiz', {
        method: 'PUT',
        body: { questions },
      })
    },

    getGovernancePolicy(signal?: AbortSignal): Promise<AccountGovernancePolicy> {
      return client.requestData<AccountGovernancePolicy>('/api/v1/admin/auth/governance-policy', {
        signal,
      })
    },

    // --- RBAC (9) ---
    listRbacPermissions(query: RbacListQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<RbacPermission>> {
      return client.requestList<RbacPermission>('/api/v1/admin/rbac/permissions', {
        query: {
          query: query.query || undefined,
          category: query.category || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    createRbacPermission(body: CreateRbacPermissionRequest): Promise<RbacPermission> {
      return client.requestData<RbacPermission>('/api/v1/admin/rbac/permissions', {
        method: 'POST',
        body,
      })
    },

    async deleteRbacPermission(permissionId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/rbac/permissions/${encodeURIComponent(permissionId)}`, {
        method: 'DELETE',
      })
    },

    listRbacRoles(query: RbacListQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<RbacRole>> {
      return client.requestList<RbacRole>('/api/v1/admin/rbac/roles', {
        query: {
          query: query.query || undefined,
          category: query.category || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    createRbacRole(body: CreateRbacRoleRequest): Promise<RbacRole> {
      return client.requestData<RbacRole>('/api/v1/admin/rbac/roles', {
        method: 'POST',
        body,
      })
    },

    async deleteRbacRole(roleId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}`, {
        method: 'DELETE',
      })
    },

    setRbacRolePermissions(roleId: string, permissions: string[]): Promise<RbacRole> {
      return client.requestData<RbacRole>(`/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}/permissions`, {
        method: 'PUT',
        body: { permissions },
      })
    },

    getUserRoles(uid: number, signal?: AbortSignal): Promise<RbacUserRolesData> {
      return client.requestData<RbacUserRolesData>(`/api/v1/admin/users/${uid}/roles`, {
        signal,
      })
    },

    setUserRoles(uid: number, roles: string[]): Promise<RbacUserRolesUpdateData> {
      return client.requestData<RbacUserRolesUpdateData>(`/api/v1/admin/users/${uid}/roles`, {
        method: 'PUT',
        body: { roles },
      })
    },

    // --- Badges / Official Verifications (5) ---
    listVerificationApplications(
      query: { status?: VerificationApplicationStatus | ''; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VerificationApplication>> {
      return client.requestList<VerificationApplication>('/api/v1/admin/official-verifications/applications', {
        query: {
          status: query.status || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    approveVerificationApplication(
      applicationId: string,
      body?: ApproveVerificationApplicationRequest,
    ): Promise<ApproveVerificationResult> {
      return client.requestData<ApproveVerificationResult>(
        `/api/v1/admin/official-verifications/applications/${encodeURIComponent(applicationId)}/approve`,
        {
          method: 'POST',
          body: body && Object.keys(body).length > 0 ? body : undefined,
        },
      )
    },

    rejectVerificationApplication(
      applicationId: string,
      body?: RejectVerificationApplicationRequest,
    ): Promise<VerificationApplication> {
      return client.requestData<VerificationApplication>(
        `/api/v1/admin/official-verifications/applications/${encodeURIComponent(applicationId)}/reject`,
        {
          method: 'POST',
          body: body && Object.keys(body).length > 0 ? body : undefined,
        },
      )
    },

    grantUserVerification(uid: number, body: GrantVerificationRequest): Promise<OfficialVerificationData> {
      return client.requestData<OfficialVerificationData>(`/api/v1/admin/users/${uid}/official-verification`, {
        method: 'PUT',
        body,
      })
    },

    async revokeUserVerification(uid: number): Promise<void> {
      await client.request<void>(`/api/v1/admin/users/${uid}/official-verification`, {
        method: 'DELETE',
      })
    },

    // --- Decorations (4 + 1 public read) ---
    listDecorationCatalog(slot?: DecorationSlot | '', signal?: AbortSignal): Promise<DecorationCatalogItem[]> {
      return client.requestData<DecorationCatalogItem[]>('/api/v1/decorations/catalog', {
        query: {
          slot: slot || undefined,
        },
        signal,
      })
    },

    upsertDecorationCatalogItem(body: UpsertDecorationCatalogRequest): Promise<DecorationCatalogItem> {
      return client.requestData<DecorationCatalogItem>('/api/v1/admin/decorations/catalog', {
        method: 'POST',
        body,
      })
    },

    async deleteDecorationCatalogItem(itemId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/decorations/catalog/${encodeURIComponent(itemId)}`, {
        method: 'DELETE',
      })
    },

    grantUserDecoration(uid: number, body: GrantDecorationRequest): Promise<UserDecorationItem> {
      return client.requestData<UserDecorationItem>(`/api/v1/admin/users/${uid}/decorations`, {
        method: 'POST',
        body,
      })
    },

    async revokeUserDecoration(uid: number, itemId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/users/${uid}/decorations/${encodeURIComponent(itemId)}`,
        {
          method: 'DELETE',
        },
      )
    },

    // --- Invitations (2 + 1 public availability check) ---
    inspectAdminInvitation(code: string, signal?: AbortSignal): Promise<AdminInvitationAssignee> {
      const normalized = normalizeInvitationCode(code)
      return client.requestData<AdminInvitationAssignee>(
        `/api/v1/admin/invitations/${encodeURIComponent(normalized)}`,
        { signal },
      )
    },

    async disableAdminInvitation(code: string): Promise<void> {
      const normalized = normalizeInvitationCode(code)
      await client.request<void>(`/api/v1/admin/invitations/${encodeURIComponent(normalized)}`, {
        method: 'DELETE',
      })
    },

    checkInvitationAvailability(code: string, signal?: AbortSignal): Promise<InvitationAvailabilityData> {
      const normalized = normalizeInvitationCode(code)
      return client.requestData<InvitationAvailabilityData>(
        `/api/v1/invitations/${encodeURIComponent(normalized)}/availability`,
        { signal },
      )
    },
  }
}

export type IdentityApi = ReturnType<typeof createIdentityApi>
