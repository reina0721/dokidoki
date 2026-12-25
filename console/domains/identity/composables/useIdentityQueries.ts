import { useHighSec } from '~/platform/auth'
import { useApiClient, usePagedQuery } from '~/platform/data'
import { useQuery } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import {
  HighSecCancelledError,
  createIdentityApi,
  type AccountAccessStatusData,
  type ActiveSessionData,
  type AdminEntranceQuizData,
  type AdminInvitationListItem,
  type AdminInvitationStatusFilter,
  type AdminTwoFactorStatusData,
  type AdminUserComplianceData,
  type AdminUserDataExportsData,
  type AdminUserProfile,
  type AdminUserStatusFilter,
  type DecorationActiveFilter,
  type DecorationCatalogItem,
  type DecorationSlot,
  type OfficialVerificationData,
  type PasskeyListData,
  type PatTokenListData,
  type PublicEntranceQuizData,
  type RbacPermission,
  type RbacRole,
  type RbacRoleHolder,
  type RbacUserRolesData,
  type RegistrationPolicyData,
  type UserDecorationsData,
  type VerificationApplication,
  type VerificationApplicationStatus,
  type VerificationTier,
} from '../api/identityApi.ts'

export { HighSecCancelledError }

export function useIdentityApi() {
  const highSec = useHighSec()
  return createIdentityApi(useApiClient(), highSec.ensureElevated)
}

export function useAdminUsersPagedQuery(options: {
  blocked: MaybeRefOrGetter<boolean>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  sortBy: MaybeRefOrGetter<'uid' | 'updatedAt'>
  sortOrder: MaybeRefOrGetter<'asc' | 'desc'>
  pendingOnly: MaybeRefOrGetter<boolean>
  status?: MaybeRefOrGetter<AdminUserStatusFilter | undefined>
  uid: MaybeRefOrGetter<number | undefined>
  q?: MaybeRefOrGetter<string | undefined>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<AdminUserProfile>({
    queryKey: computed(() => [
      'identity',
      'users',
      toValue(options.blocked) ? 'blocked' : 'all',
      toValue(options.page),
      toValue(options.pageSize),
      toValue(options.sortBy),
      toValue(options.sortOrder),
      toValue(options.pendingOnly),
      toValue(options.status) ?? '',
      toValue(options.uid) ?? '',
      toValue(options.q)?.trim() ?? '',
    ]),
    path: () => (toValue(options.blocked) ? '/api/v1/admin/users/blocked' : '/api/v1/admin/users'),
    query: () => ({
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
      sortBy: toValue(options.sortBy),
      sortOrder: toValue(options.sortOrder),
      pendingOnly: toValue(options.pendingOnly) ? 'true' : undefined,
      status: toValue(options.blocked) ? undefined : toValue(options.status) || undefined,
      uid: toValue(options.uid),
      q: toValue(options.q)?.trim() || undefined,
    }),
    enabled: options.enabled,
  })
}

export function useAdminUserByUidQuery(uid: MaybeRefOrGetter<number | null>) {
  const api = useIdentityApi()
  return useQuery<AdminUserProfile | null>({
    queryKey: computed(() => ['identity', 'user-by-uid', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: async ({ signal }) => {
      const val = toValue(uid)
      if (!val) return null
      const page = await api.listAdminUsers({ uid: val, page: 1, pageSize: 1 }, signal)
      return page.items[0] ?? null
    },
  })
}

export function useUserAccessStatusQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<AccountAccessStatusData>({
    queryKey: computed(() => ['identity', 'user-access-status', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.getUserAccessStatus(toValue(uid)!, signal),
  })
}

export function useUserSessionsQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<ActiveSessionData[]>({
    queryKey: computed(() => ['identity', 'user-sessions', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.listUserSessions(toValue(uid)!, signal),
  })
}

export function useUser2FAQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<AdminTwoFactorStatusData>({
    queryKey: computed(() => ['identity', 'user-2fa', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.getUser2FA(toValue(uid)!, signal),
  })
}

export function useUserPasskeysQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<PasskeyListData>({
    queryKey: computed(() => ['identity', 'user-passkeys', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.listUserPasskeys(toValue(uid)!, signal),
  })
}

export function useUserTokensQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<PatTokenListData>({
    queryKey: computed(() => ['identity', 'user-tokens', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.listUserTokens(toValue(uid)!, signal),
  })
}

export function useUserComplianceQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<AdminUserComplianceData>({
    queryKey: computed(() => ['identity', 'user-compliance', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.getUserCompliance(toValue(uid)!, signal),
  })
}

export function useUserDataExportsQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<AdminUserDataExportsData>({
    queryKey: computed(() => ['identity', 'user-data-exports', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.listUserDataExports(toValue(uid)!, { page: 1, pageSize: 20 }, signal),
  })
}

export function useAdminUserDecorationsQuery(
  uid: MaybeRefOrGetter<number | null>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const api = useIdentityApi()
  return useQuery<UserDecorationsData>({
    queryKey: computed(() => ['identity', 'user-decorations', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.getAdminUserDecorations(toValue(uid)!, signal),
  })
}

export function useUserRolesQuery(uid: MaybeRefOrGetter<number | null>, enabled: MaybeRefOrGetter<boolean> = true) {
  const api = useIdentityApi()
  return useQuery<RbacUserRolesData>({
    queryKey: computed(() => ['identity', 'user-roles', toValue(uid) ?? 0]),
    enabled: () => {
      const val = toValue(uid)
      return Boolean(toValue(enabled)) && typeof val === 'number' && Number.isInteger(val) && val > 0
    },
    queryFn: ({ signal }) => api.getUserRoles(toValue(uid)!, signal),
  })
}

export function useRbacRoleUsersPagedQuery(options: {
  roleId: MaybeRefOrGetter<string | null>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<RbacRoleHolder>({
    queryKey: computed(() => [
      'identity',
      'rbac',
      'role-users',
      toValue(options.roleId) ?? '',
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: () => `/api/v1/admin/rbac/roles/${encodeURIComponent(toValue(options.roleId) ?? '')}/users`,
    query: () => ({
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: () => Boolean(toValue(options.roleId)) && (options.enabled === undefined || Boolean(toValue(options.enabled))),
  })
}

export function useRbacPermissionsPagedQuery(options: {
  query: MaybeRefOrGetter<string>
  category: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<RbacPermission>({
    queryKey: computed(() => [
      'identity',
      'rbac',
      'permissions',
      toValue(options.query),
      toValue(options.category),
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/rbac/permissions',
    query: () => ({
      query: toValue(options.query) || undefined,
      category: toValue(options.category) || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}

export function useRbacRolesPagedQuery(options: {
  query: MaybeRefOrGetter<string>
  category: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<RbacRole>({
    queryKey: computed(() => [
      'identity',
      'rbac',
      'roles',
      toValue(options.query),
      toValue(options.category),
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/rbac/roles',
    query: () => ({
      query: toValue(options.query) || undefined,
      category: toValue(options.category) || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}

const RBAC_MATRIX_PAGE_SIZE = 100
const RBAC_MATRIX_MAX_PAGES = 20

export function useAllRbacRolesQuery(enabled: MaybeRefOrGetter<boolean>) {
  const api = useIdentityApi()
  return useQuery<{ items: RbacRole[]; total: number }>({
    queryKey: ['identity', 'rbac', 'roles', 'all'],
    enabled: () => Boolean(toValue(enabled)),
    queryFn: async ({ signal }) => {
      const items: RbacRole[] = []
      let total = 0
      for (let page = 1; page <= RBAC_MATRIX_MAX_PAGES; page++) {
        const res = await api.listRbacRoles({ page, pageSize: RBAC_MATRIX_PAGE_SIZE }, signal)
        items.push(...res.items)
        total = res.total ?? items.length
        if (!res.hasMore || res.items.length === 0) break
      }
      return { items, total }
    },
  })
}

export function useAllRbacPermissionsQuery(enabled: MaybeRefOrGetter<boolean>) {
  const api = useIdentityApi()
  return useQuery<{ items: RbacPermission[]; total: number }>({
    queryKey: ['identity', 'rbac', 'permissions', 'all'],
    enabled: () => Boolean(toValue(enabled)),
    queryFn: async ({ signal }) => {
      const items: RbacPermission[] = []
      let total = 0
      for (let page = 1; page <= RBAC_MATRIX_MAX_PAGES; page++) {
        const res = await api.listRbacPermissions({ page, pageSize: RBAC_MATRIX_PAGE_SIZE }, signal)
        items.push(...res.items)
        total = res.total ?? items.length
        if (!res.hasMore || res.items.length === 0) break
      }
      return { items, total }
    },
  })
}

export function useRegistrationPolicyQuery() {
  const api = useIdentityApi()
  return useQuery<RegistrationPolicyData>({
    queryKey: ['identity', 'admission', 'registration-policy'],
    queryFn: ({ signal }) => api.getRegistrationPolicy(signal),
  })
}

export function usePublicEntranceQuizQuery() {
  const api = useIdentityApi()
  return useQuery<PublicEntranceQuizData>({
    queryKey: ['identity', 'admission', 'entrance-quiz'],
    queryFn: ({ signal }) => api.getPublicEntranceQuiz(signal),
  })
}

export function useAdminEntranceQuizQuery() {
  const api = useIdentityApi()
  return useQuery<AdminEntranceQuizData>({
    queryKey: ['identity', 'admission', 'admin-entrance-quiz'],
    queryFn: ({ signal }) => api.getAdminEntranceQuiz(signal),
  })
}

export function useVerificationApplicationsPagedQuery(options: {
  status: MaybeRefOrGetter<VerificationApplicationStatus | ''>
  tier?: MaybeRefOrGetter<VerificationTier | ''>
  q?: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<VerificationApplication>({
    queryKey: computed(() => [
      'identity',
      'badges',
      'applications',
      toValue(options.status),
      toValue(options.tier) ?? '',
      toValue(options.q)?.trim() ?? '',
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/official-verifications/applications',
    query: () => ({
      status: toValue(options.status) || undefined,
      tier: toValue(options.tier) || undefined,
      q: toValue(options.q)?.trim() || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}

export function useActiveVerificationsPagedQuery(options: {
  tier?: MaybeRefOrGetter<VerificationTier | ''>
  q?: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<OfficialVerificationData>({
    queryKey: computed(() => [
      'identity',
      'badges',
      'holders',
      toValue(options.tier) ?? '',
      toValue(options.q)?.trim() ?? '',
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/official-verifications',
    query: () => ({
      tier: toValue(options.tier) || undefined,
      q: toValue(options.q)?.trim() || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}

export function useAdminDecorationCatalogQuery(
  slot: MaybeRefOrGetter<DecorationSlot | ''>,
  active: MaybeRefOrGetter<DecorationActiveFilter> = 'all',
) {
  const api = useIdentityApi()
  return useQuery<DecorationCatalogItem[]>({
    queryKey: computed(() => ['identity', 'decorations', 'admin-catalog', toValue(slot), toValue(active)]),
    queryFn: ({ signal }) => api.listAdminDecorationCatalog({ slot: toValue(slot), active: toValue(active) }, signal),
  })
}

export function useDecorationCatalogQuery(slot: MaybeRefOrGetter<DecorationSlot | ''>) {
  const api = useIdentityApi()
  return useQuery<DecorationCatalogItem[]>({
    queryKey: computed(() => ['identity', 'decorations', 'catalog', toValue(slot)]),
    queryFn: ({ signal }) => api.listDecorationCatalog(toValue(slot), signal),
  })
}

export function useAdminInvitationsPagedQuery(options: {
  status: MaybeRefOrGetter<AdminInvitationStatusFilter>
  creatorUid?: MaybeRefOrGetter<number | undefined>
  assigneeUid?: MaybeRefOrGetter<number | undefined>
  q?: MaybeRefOrGetter<string>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
  enabled?: MaybeRefOrGetter<boolean>
}) {
  return usePagedQuery<AdminInvitationListItem>({
    queryKey: computed(() => [
      'identity',
      'invitations',
      'directory',
      toValue(options.status),
      toValue(options.creatorUid) ?? '',
      toValue(options.assigneeUid) ?? '',
      toValue(options.q)?.trim() ?? '',
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/invitations',
    query: () => ({
      status: toValue(options.status) !== 'all' ? toValue(options.status) : undefined,
      creatorUid: toValue(options.creatorUid),
      assigneeUid: toValue(options.assigneeUid),
      q: toValue(options.q)?.trim() || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
    enabled: options.enabled,
  })
}
