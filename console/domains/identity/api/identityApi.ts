import type { AccountGovernancePolicy, DokiDokiClient, NormalizedPage, components } from '~/sdk'

type ApiSchemas = components['schemas']

export class HighSecCancelledError extends Error {
  constructor() {
    super('High-security elevation cancelled by operator')
    this.name = 'HighSecCancelledError'
  }
}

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
export type AdminUserProfile = ApiSchemas['ProfilesProfileData']

export type AdminListUsersQuery = {
  page?: number
  pageSize?: number
  sortBy?: 'uid' | 'updatedAt'
  sortOrder?: 'asc' | 'desc'
  pendingOnly?: boolean
  uid?: number
  q?: string
}

export type AdminPatchProfileRequest = ApiSchemas['ProfilesUpdateProfileRequest']
export type AdminApproveProfileResponse = ApiSchemas['ProfilesAdminApproveData']
export type AdminClearProfileResponse = ApiSchemas['ProfilesAdminClearData']

// ---------------------------------------------------------------------------
// 2. Accounts (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type AccountRestrictionData = ApiSchemas['AccountsRestrictionData']
export type RestrictionState = AccountRestrictionData['restrictionState']
export type SetRestrictionRequest = ApiSchemas['AccountsSetRestrictionRequest']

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
// 3. RBAC (OpenAPI schema derivations — all 6 mutations RequireBearerOnly)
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
export type RbacUserRolesData = ApiSchemas['RbacUserRolesData']
export type RbacUserRolesUpdateData = ApiSchemas['RbacUserRolesUpdateData']

// ---------------------------------------------------------------------------
// 4. Badges / Official Verifications (OpenAPI schema derivations)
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
// 5. Decorations (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type DecorationCatalogItem = ApiSchemas['DecorationsCatalogItemData']
export type DecorationSlot = DecorationCatalogItem['slot']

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

// ---------------------------------------------------------------------------
// 6. Invitations (OpenAPI schema derivations)
// ---------------------------------------------------------------------------

export type AdminInvitationAssignee = ApiSchemas['InvitationsAdminAssigneeData']
export type InvitationAvailabilityData = ApiSchemas['InvitationsAvailabilityData']

// ---------------------------------------------------------------------------
// Canonical 32 Admin Endpoint Manifest (contract-verified)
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
  // RBAC (9 — all 6 write routes RequireBearerOnly High-Sec)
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

export const IDENTITY_HIGHSEC_ENDPOINTS = [
  'POST /api/v1/admin/rbac/permissions',
  'DELETE /api/v1/admin/rbac/permissions/{permissionId}',
  'POST /api/v1/admin/rbac/roles',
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

    clearAdminUserProfile(uid: number): Promise<AdminClearProfileResponse> {
      return client.requestData<AdminClearProfileResponse>(`/api/v1/admin/users/${uid}/profile/clear`, {
        method: 'POST',
      })
    },

    // --- Accounts (7 + 2 public reads) ---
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

    // --- RBAC (9 — 6 mutations RequireBearerOnly High-Sec) ---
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

    async deleteRbacRole(roleId: string): Promise<void> {
      await requireHighSec()
      await client.request<void>(`/api/v1/admin/rbac/roles/${encodeURIComponent(roleId)}`, {
        method: 'DELETE',
        highSec: true,
      })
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
