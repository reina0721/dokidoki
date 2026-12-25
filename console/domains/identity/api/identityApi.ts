import {
  HighSecCancelledError,
  type AccountGovernancePolicy,
  type DokiDokiClient,
  type NormalizedPage,
  type components,
} from '~/sdk'

type ApiSchemas = components['schemas']

export { HighSecCancelledError }

// ---------------------------------------------------------------------------
// 1. Profiles (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type ProfileBannerCrop = ApiSchemas['ProfilesBannerCropData']
export type ProfileIpRegion = ApiSchemas['ProfilesIPRegionData']
export type ProfileOnlineStatus = ApiSchemas['ProfilesOnlineStatusData']
export type ProfileMood = ApiSchemas['ProfilesMoodData']
export type ProfileBadgeSummary = ApiSchemas['ProfilesBadgeData']
export type ProfileDecorationsSummary = ApiSchemas['ProfilesDecorationsData']
export type ProfileLifecycle = ApiSchemas['ProfilesLifecycleData']
export type ProfileRestriction = ApiSchemas['ProfilesRestrictionData']
export type AdminUserProfile = ApiSchemas['ProfilesProfileData']

export type AdminUserStatusFilter =
  | ''
  | 'normal'
  | 'muted'
  | 'banned'
  | 'deactivating'
  | 'memorialized'
  | 'pending_review'

export type AdminListUsersQuery = {
  page?: number
  pageSize?: number
  sortBy?: 'uid' | 'updatedAt'
  sortOrder?: 'asc' | 'desc'
  pendingOnly?: boolean
  status?: AdminUserStatusFilter
  uid?: number
  q?: string
}

export type AdminPatchProfileRequest = ApiSchemas['ProfilesUpdateProfileRequest']
export type AdminProfileModerationRequest = ApiSchemas['ProfilesAdminProfileModerationRequest']
export type AdminApproveProfileResponse = ApiSchemas['ProfilesAdminApproveData']
export type AdminRejectProfileResponse = ApiSchemas['ProfilesAdminRejectData']
export type AdminClearProfileResponse = ApiSchemas['ProfilesAdminClearData']

// ---------------------------------------------------------------------------
// 2. Accounts, Sessions & Lifecycle (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type AdminCreateUserRequest = ApiSchemas['AccountsAdminCreateUserRequest']
export type AdminCreatedUserData = ApiSchemas['AccountsAdminCreatedUserData']
export type AccountAccessStatusData = ApiSchemas['AccountsAccessStatusData']
export type AccountRestrictionData = ApiSchemas['AccountsRestrictionData']
export type RestrictionState = AccountRestrictionData['restrictionState']
export type SetRestrictionRequest = ApiSchemas['AccountsSetRestrictionRequest']
export type AdminResetPasswordRequest = ApiSchemas['AccountsAdminResetPasswordRequest']
export type AdminPasswordResetData = ApiSchemas['AccountsAdminPasswordResetData']
export type ActiveSessionData = ApiSchemas['AccountsActiveSessionData']
export type AdminCancelDeactivationData = ApiSchemas['AccountsAdminCancelDeactivationData']

export type AccountMemorialData = ApiSchemas['AccountsMemorialData']
export type MemorializeRequest = ApiSchemas['AccountsMemorializeRequest']
export type MemorialCommentPolicy = NonNullable<MemorializeRequest['commentPolicy']>

export type RegistrationPolicyData = ApiSchemas['AccountsRegistrationPolicyData']
export type RegistrationPolicyMode = RegistrationPolicyData['mode']

export type PublicQuizQuestion = ApiSchemas['AccountsPublicQuizQuestionData']
export type EntranceQuizQuestionInput = ApiSchemas['AccountsEntranceQuizQuestionInput']
export type PublicEntranceQuizData = ApiSchemas['AccountsPublicEntranceQuizData']
export type AdminEntranceQuizData = ApiSchemas['AccountsAdminEntranceQuizData']

// ---------------------------------------------------------------------------
// 3. Credentials, Compliance & Data Exports (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type AdminTwoFactorStatusData = ApiSchemas['VerificationAdminTwoFactorStatusData']
export type PasskeyItemData = ApiSchemas['PasskeyItemData']
export type PasskeyListData = ApiSchemas['PasskeyListData']
export type PatTokenItemData = ApiSchemas['PatsTokenItemData']
export type PatTokenListData = ApiSchemas['PatsTokenListData']
export type AdminUserComplianceData = ApiSchemas['ComplianceAdminUserData']
export type ComplianceYouthModeData = ApiSchemas['ComplianceYouthModeData']
export type AdminUserDataExportsData = ApiSchemas['DataExportAdminListData']
export type DataExportListItemData = ApiSchemas['DataExportListItemData']
export type AdminResetExportCooldownData = ApiSchemas['DataExportAdminResetCooldownData']

// ---------------------------------------------------------------------------
// 4. RBAC (OpenAPI schema derivations — all 7 mutations RequireBearerOnly)
// ---------------------------------------------------------------------------

export type RbacListQuery = {
  query?: string
  category?: string
  page?: number
  pageSize?: number
}

export type RbacPermission = ApiSchemas['RbacPermissionData']
export type CreateRbacPermissionRequest = ApiSchemas['RbacCreatePermissionRequest']
export type RbacRole = ApiSchemas['RbacRoleData']
export type CreateRbacRoleRequest = ApiSchemas['RbacCreateRoleRequest']
export type UpdateRbacRoleRequest = ApiSchemas['RbacUpdateRoleRequest']
export type RbacRoleHolder = ApiSchemas['RbacRoleHolderData']
export type RbacUserRolesData = ApiSchemas['RbacUserRolesData']
export type RbacUserRolesUpdateData = ApiSchemas['RbacUserRolesUpdateData']

// ---------------------------------------------------------------------------
// 5. Badges / Official Verifications (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type VerificationApplication = ApiSchemas['BadgesApplicationData']
export type VerificationTier = VerificationApplication['tier']
export type VerificationApplicationStatus = VerificationApplication['status']
export type OfficialVerificationData = ApiSchemas['BadgesVerificationData']
export type ApproveVerificationApplicationRequest = ApiSchemas['BadgesApproveApplicationRequest']
export type RejectVerificationApplicationRequest = ApiSchemas['BadgesRejectApplicationRequest']
export type ApproveVerificationResult = ApiSchemas['BadgesApprovalResultData']
export type GrantVerificationRequest = ApiSchemas['BadgesGrantVerificationRequest']

// ---------------------------------------------------------------------------
// 6. Decorations (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type DecorationCatalogItem = ApiSchemas['DecorationsCatalogItemData']
export type DecorationSlot = DecorationCatalogItem['slot']
export type DecorationActiveFilter = 'all' | 'true' | 'false'

export const DECORATION_SLOTS: readonly DecorationSlot[] = [
  'avatar_frame',
  'space_bg',
  'comment_bubble',
  'nickname_color',
  'fan_badge',
  'sticker',
] as const

export type UpsertDecorationCatalogRequest = ApiSchemas['DecorationsUpsertCatalogRequest']
export type GrantDecorationRequest = ApiSchemas['DecorationsGrantRequest']
export type UserDecorationItem = ApiSchemas['DecorationsUserItemData']
export type UserDecorationsData = ApiSchemas['DecorationsMineData']

// ---------------------------------------------------------------------------
// 7. Invitations (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type AdminInvitationAssignee = ApiSchemas['InvitationsAdminAssigneeData']
export type AdminInvitationListItem = ApiSchemas['InvitationsAdminListItemData']
export type AdminInvitationStatusFilter = 'all' | 'available' | 'used' | 'disabled'
export type IssuedInvitationData = ApiSchemas['InvitationsIssuedData']
export type InvitationAvailabilityData = ApiSchemas['InvitationsAvailabilityData']

// ---------------------------------------------------------------------------
// Canonical 59 Admin Endpoint Manifest (contract-verified)
// ---------------------------------------------------------------------------

export const IDENTITY_ADMIN_ENDPOINTS = [
  // Profiles (6)
  'GET /api/v1/admin/users',
  'GET /api/v1/admin/users/blocked',
  'PATCH /api/v1/admin/users/{uid}/profile',
  'POST /api/v1/admin/users/{uid}/profile/approve',
  'POST /api/v1/admin/users/{uid}/profile/reject',
  'POST /api/v1/admin/users/{uid}/profile/clear',
  // Accounts & Sessions (15)
  'POST /api/v1/admin/users',
  'GET /api/v1/admin/users/{uid}/restriction',
  'PUT /api/v1/admin/users/{uid}/restriction',
  'DELETE /api/v1/admin/users/{uid}/restriction',
  'POST /api/v1/admin/users/{uid}/password-reset',
  'GET /api/v1/admin/users/{uid}/sessions',
  'DELETE /api/v1/admin/users/{uid}/sessions/{sessionId}',
  'DELETE /api/v1/admin/users/{uid}/sessions',
  'DELETE /api/v1/admin/users/{uid}/deactivation',
  'POST /api/v1/admin/users/{uid}/memorialize',
  'DELETE /api/v1/admin/users/{uid}/memorialize',
  'PUT /api/v1/admin/auth/registration-policy',
  'GET /api/v1/admin/auth/entrance-quiz',
  'PUT /api/v1/admin/auth/entrance-quiz',
  'GET /api/v1/admin/auth/governance-policy',
  // Credentials, Compliance & Exports (11)
  'GET /api/v1/admin/users/{uid}/2fa',
  'DELETE /api/v1/admin/users/{uid}/2fa',
  'GET /api/v1/admin/users/{uid}/passkeys',
  'DELETE /api/v1/admin/users/{uid}/passkeys/{credentialId}',
  'GET /api/v1/admin/users/{uid}/tokens',
  'DELETE /api/v1/admin/users/{uid}/tokens/{tokenId}',
  'GET /api/v1/admin/users/{uid}/compliance',
  'DELETE /api/v1/admin/users/{uid}/compliance/realname',
  'POST /api/v1/admin/users/{uid}/compliance/youth-mode/reset-pin',
  'GET /api/v1/admin/users/{uid}/data-exports',
  'POST /api/v1/admin/users/{uid}/data-exports/reset-cooldown',
  // RBAC (11 — all 7 write routes RequireBearerOnly High-Sec)
  'GET /api/v1/admin/rbac/permissions',
  'POST /api/v1/admin/rbac/permissions',
  'DELETE /api/v1/admin/rbac/permissions/{permissionId}',
  'GET /api/v1/admin/rbac/roles',
  'POST /api/v1/admin/rbac/roles',
  'PATCH /api/v1/admin/rbac/roles/{roleId}',
  'DELETE /api/v1/admin/rbac/roles/{roleId}',
  'GET /api/v1/admin/rbac/roles/{roleId}/users',
  'PUT /api/v1/admin/rbac/roles/{roleId}/permissions',
  'GET /api/v1/admin/users/{uid}/roles',
  'PUT /api/v1/admin/users/{uid}/roles',
  // Badges / Official Verifications (6)
  'GET /api/v1/admin/official-verifications',
  'GET /api/v1/admin/official-verifications/applications',
  'POST /api/v1/admin/official-verifications/applications/{applicationId}/approve',
  'POST /api/v1/admin/official-verifications/applications/{applicationId}/reject',
  'PUT /api/v1/admin/users/{uid}/official-verification',
  'DELETE /api/v1/admin/users/{uid}/official-verification',
  // Decorations (6)
  'GET /api/v1/admin/decorations/catalog',
  'POST /api/v1/admin/decorations/catalog',
  'DELETE /api/v1/admin/decorations/catalog/{itemId}',
  'GET /api/v1/admin/users/{uid}/decorations',
  'POST /api/v1/admin/users/{uid}/decorations',
  'DELETE /api/v1/admin/users/{uid}/decorations/{itemId}',
  // Invitations (4)
  'GET /api/v1/admin/invitations',
  'POST /api/v1/admin/invitations/batch',
  'GET /api/v1/admin/invitations/{code}',
  'DELETE /api/v1/admin/invitations/{code}',
] as const

export const IDENTITY_HIGHSEC_ENDPOINTS = [
  'POST /api/v1/admin/users',
  'POST /api/v1/admin/users/{uid}/password-reset',
  'DELETE /api/v1/admin/users/{uid}/2fa',
  'DELETE /api/v1/admin/users/{uid}/passkeys/{credentialId}',
  'DELETE /api/v1/admin/users/{uid}/compliance/realname',
  'POST /api/v1/admin/rbac/permissions',
  'DELETE /api/v1/admin/rbac/permissions/{permissionId}',
  'POST /api/v1/admin/rbac/roles',
  'PATCH /api/v1/admin/rbac/roles/{roleId}',
  'DELETE /api/v1/admin/rbac/roles/{roleId}',
  'PUT /api/v1/admin/rbac/roles/{roleId}/permissions',
  'PUT /api/v1/admin/users/{uid}/roles',
] as const

export function normalizeInvitationCode(raw: string): string {
  return raw.trim().toUpperCase()
}

export function createIdentityApi(
  client: DokiDokiClient,
  ensureHighSec: () => Promise<boolean> = async () => true,
) {
  async function requireHighSec(): Promise<void> {
    const ok = await ensureHighSec()
    if (!ok) {
      throw new HighSecCancelledError()
    }
  }

  return {
    // --- Profiles (6) ---
    listAdminUsers(query: AdminListUsersQuery = {}, signal?: AbortSignal): Promise<NormalizedPage<AdminUserProfile>> {
      return client.requestList<AdminUserProfile>('/api/v1/admin/users', {
        query: {
          page: query.page,
          pageSize: query.pageSize,
          sortBy: query.sortBy,
          sortOrder: query.sortOrder,
          pendingOnly: query.pendingOnly ? 'true' : undefined,
          status: query.status || undefined,
          uid: query.uid,
          q: query.q?.trim() || undefined,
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
          q: query.q?.trim() || undefined,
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

    rejectAdminUserProfile(uid: number, body?: AdminProfileModerationRequest): Promise<AdminRejectProfileResponse> {
      return client.requestData<AdminRejectProfileResponse>(`/api/v1/admin/users/${uid}/profile/reject`, {
        method: 'POST',
        body: body?.reason?.trim() ? { reason: body.reason.trim() } : undefined,
      })
    },

    clearAdminUserProfile(uid: number, body?: AdminProfileModerationRequest): Promise<AdminClearProfileResponse> {
      return client.requestData<AdminClearProfileResponse>(`/api/v1/admin/users/${uid}/profile/clear`, {
        method: 'POST',
        body: body?.reason?.trim() ? { reason: body.reason.trim() } : undefined,
      })
    },

    // --- Accounts & Sessions (15 + 2 public reads) ---
    async createAdminUser(body: AdminCreateUserRequest): Promise<AdminCreatedUserData> {
      await requireHighSec()
      return client.requestData<AdminCreatedUserData>('/api/v1/admin/users', {
        method: 'POST',
        body,
        highSec: true,
      })
    },

    getUserAccessStatus(uid: number, signal?: AbortSignal): Promise<AccountAccessStatusData> {
      return client.requestData<AccountAccessStatusData>(`/api/v1/admin/users/${uid}/restriction`, {
        signal,
      })
    },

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

    async resetUserPassword(uid: number, body: AdminResetPasswordRequest): Promise<AdminPasswordResetData> {
      await requireHighSec()
      return client.requestData<AdminPasswordResetData>(`/api/v1/admin/users/${uid}/password-reset`, {
        method: 'POST',
        body,
        highSec: true,
      })
    },

    listUserSessions(uid: number, signal?: AbortSignal): Promise<ActiveSessionData[]> {
      return client.requestData<ActiveSessionData[]>(`/api/v1/admin/users/${uid}/sessions`, {
        signal,
      })
    },

    async revokeUserSession(uid: number, sessionId: string): Promise<void> {
      await client.request<void>(`/api/v1/admin/users/${uid}/sessions/${encodeURIComponent(sessionId)}`, {
        method: 'DELETE',
      })
    },

    async revokeAllUserSessions(uid: number): Promise<void> {
      await client.request<void>(`/api/v1/admin/users/${uid}/sessions`, {
        method: 'DELETE',
      })
    },

    cancelUserDeactivation(uid: number): Promise<AdminCancelDeactivationData> {
      return client.requestData<AdminCancelDeactivationData>(`/api/v1/admin/users/${uid}/deactivation`, {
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

    getAdminEntranceQuiz(signal?: AbortSignal): Promise<AdminEntranceQuizData> {
      return client.requestData<AdminEntranceQuizData>('/api/v1/admin/auth/entrance-quiz', {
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

    // --- Credentials, Compliance & Data Exports (11) ---
    getUser2FA(uid: number, signal?: AbortSignal): Promise<AdminTwoFactorStatusData> {
      return client.requestData<AdminTwoFactorStatusData>(`/api/v1/admin/users/${uid}/2fa`, {
        signal,
      })
    },

    async unbindUser2FA(uid: number): Promise<void> {
      await requireHighSec()
      await client.request<void>(`/api/v1/admin/users/${uid}/2fa`, {
        method: 'DELETE',
        highSec: true,
      })
    },

    listUserPasskeys(uid: number, signal?: AbortSignal): Promise<PasskeyListData> {
      return client.requestData<PasskeyListData>(`/api/v1/admin/users/${uid}/passkeys`, {
        signal,
      })
    },

    async deleteUserPasskey(uid: number, credentialId: string): Promise<void> {
      await requireHighSec()
      await client.request<void>(
        `/api/v1/admin/users/${uid}/passkeys/${encodeURIComponent(credentialId)}`,
        {
          method: 'DELETE',
          highSec: true,
        },
      )
    },

    listUserTokens(uid: number, signal?: AbortSignal): Promise<PatTokenListData> {
      return client.requestData<PatTokenListData>(`/api/v1/admin/users/${uid}/tokens`, {
        signal,
      })
    },

    async revokeUserToken(uid: number, tokenId: string): Promise<void> {
      await client.request<void>(
        `/api/v1/admin/users/${uid}/tokens/${encodeURIComponent(tokenId)}`,
        {
          method: 'DELETE',
        },
      )
    },

    getUserCompliance(uid: number, signal?: AbortSignal): Promise<AdminUserComplianceData> {
      return client.requestData<AdminUserComplianceData>(`/api/v1/admin/users/${uid}/compliance`, {
        signal,
      })
    },

    async unbindUserRealname(uid: number): Promise<void> {
      await requireHighSec()
      await client.request<void>(`/api/v1/admin/users/${uid}/compliance/realname`, {
        method: 'DELETE',
        highSec: true,
      })
    },

    resetUserYouthModePin(uid: number): Promise<ComplianceYouthModeData> {
      return client.requestData<ComplianceYouthModeData>(
        `/api/v1/admin/users/${uid}/compliance/youth-mode/reset-pin`,
        {
          method: 'POST',
        },
      )
    },

    listUserDataExports(
      uid: number,
      query: { page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<AdminUserDataExportsData> {
      return client.requestData<AdminUserDataExportsData>(`/api/v1/admin/users/${uid}/data-exports`, {
        query: {
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    resetUserDataExportCooldown(uid: number): Promise<AdminResetExportCooldownData> {
      return client.requestData<AdminResetExportCooldownData>(
        `/api/v1/admin/users/${uid}/data-exports/reset-cooldown`,
        {
          method: 'POST',
        },
      )
    },

    // --- RBAC (11 — 7 mutations RequireBearerOnly High-Sec) ---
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

    async createRbacPermission(body: CreateRbacPermissionRequest): Promise<RbacPermission> {
      await requireHighSec()
      return client.requestData<RbacPermission>('/api/v1/admin/rbac/permissions', {
        method: 'POST',
        body,
        highSec: true,
      })
    },

    async deleteRbacPermission(permissionId: string): Promise<void> {
      await requireHighSec()
      await client.request<void>(`/api/v1/admin/rbac/permissions/${encodeURIComponent(permissionId)}`, {
        method: 'DELETE',
        highSec: true,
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

    async createRbacRole(body: CreateRbacRoleRequest): Promise<RbacRole> {
      await requireHighSec()
      return client.requestData<RbacRole>('/api/v1/admin/rbac/roles', {
        method: 'POST',
        body,
        highSec: true,
      })
    },

    async updateRbacRole(roleId: string, body: UpdateRbacRoleRequest): Promise<RbacRole> {
      await requireHighSec()
      return client.requestData<RbacRole>(`/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}`, {
        method: 'PATCH',
        body,
        highSec: true,
      })
    },

    async deleteRbacRole(roleId: string): Promise<void> {
      await requireHighSec()
      await client.request<void>(`/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}`, {
        method: 'DELETE',
        highSec: true,
      })
    },

    listRbacRoleUsers(
      roleId: string,
      query: { page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<RbacRoleHolder>> {
      return client.requestList<RbacRoleHolder>(
        `/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}/users`,
        {
          query: {
            page: query.page,
            pageSize: query.pageSize,
          },
          signal,
        },
      )
    },

    async setRbacRolePermissions(roleId: string, permissions: string[]): Promise<RbacRole> {
      await requireHighSec()
      return client.requestData<RbacRole>(`/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}/permissions`, {
        method: 'PUT',
        body: { permissions },
        highSec: true,
      })
    },

    getUserRoles(uid: number, signal?: AbortSignal): Promise<RbacUserRolesData> {
      return client.requestData<RbacUserRolesData>(`/api/v1/admin/users/${uid}/roles`, {
        signal,
      })
    },

    async setUserRoles(uid: number, roles: string[]): Promise<RbacUserRolesUpdateData> {
      await requireHighSec()
      return client.requestData<RbacUserRolesUpdateData>(`/api/v1/admin/users/${uid}/roles`, {
        method: 'PUT',
        body: { roles },
        highSec: true,
      })
    },

    // --- Badges / Official Verifications (6) ---
    listActiveVerifications(
      query: { tier?: VerificationTier | ''; uid?: number; q?: string; page?: number; pageSize?: number } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<OfficialVerificationData>> {
      return client.requestList<OfficialVerificationData>('/api/v1/admin/official-verifications', {
        query: {
          tier: query.tier || undefined,
          uid: query.uid,
          q: query.q?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    listVerificationApplications(
      query: {
        status?: VerificationApplicationStatus | ''
        tier?: VerificationTier | ''
        uid?: number
        q?: string
        page?: number
        pageSize?: number
      } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<VerificationApplication>> {
      return client.requestList<VerificationApplication>('/api/v1/admin/official-verifications/applications', {
        query: {
          status: query.status || undefined,
          tier: query.tier || undefined,
          uid: query.uid,
          q: query.q?.trim() || undefined,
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

    // --- Decorations (6 + 1 public read) ---
    listDecorationCatalog(slot?: DecorationSlot | '', signal?: AbortSignal): Promise<DecorationCatalogItem[]> {
      return client.requestData<DecorationCatalogItem[]>('/api/v1/decorations/catalog', {
        query: {
          slot: slot || undefined,
        },
        signal,
      })
    },

    listAdminDecorationCatalog(
      query: { slot?: DecorationSlot | ''; active?: DecorationActiveFilter } = {},
      signal?: AbortSignal,
    ): Promise<DecorationCatalogItem[]> {
      return client.requestData<DecorationCatalogItem[]>('/api/v1/admin/decorations/catalog', {
        query: {
          slot: query.slot || undefined,
          active: query.active || 'all',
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

    getAdminUserDecorations(uid: number, signal?: AbortSignal): Promise<UserDecorationsData> {
      return client.requestData<UserDecorationsData>(`/api/v1/admin/users/${uid}/decorations`, {
        signal,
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

    // --- Invitations (4 + 1 public availability check) ---
    listAdminInvitations(
      query: {
        status?: AdminInvitationStatusFilter
        creatorUid?: number
        assigneeUid?: number
        q?: string
        page?: number
        pageSize?: number
      } = {},
      signal?: AbortSignal,
    ): Promise<NormalizedPage<AdminInvitationListItem>> {
      return client.requestList<AdminInvitationListItem>('/api/v1/admin/invitations', {
        query: {
          status: query.status && query.status !== 'all' ? query.status : undefined,
          creatorUid: query.creatorUid,
          assigneeUid: query.assigneeUid,
          q: query.q?.trim() || undefined,
          page: query.page,
          pageSize: query.pageSize,
        },
        signal,
      })
    },

    batchCreateInvitations(count: number): Promise<IssuedInvitationData[]> {
      return client.requestData<IssuedInvitationData[]>('/api/v1/admin/invitations/batch', {
        method: 'POST',
        body: { count },
      })
    },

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
