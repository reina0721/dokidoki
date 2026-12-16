import { useHighSec } from '~/platform/auth'
import { useApiClient, usePagedQuery } from '~/platform/data'
import { useQuery } from '@tanstack/vue-query'
import { computed, toValue, type MaybeRefOrGetter } from 'vue'
import {
  HighSecCancelledError,
  createIdentityApi,
  type AdminUserProfile,
  type DecorationCatalogItem,
  type DecorationSlot,
  type PublicEntranceQuizData,
  type RbacPermission,
  type RbacRole,
  type RbacUserRolesData,
  type RegistrationPolicyData,
  type VerificationApplication,
  type VerificationApplicationStatus,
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

export function useVerificationApplicationsPagedQuery(options: {
  status: MaybeRefOrGetter<VerificationApplicationStatus | ''>
  page: MaybeRefOrGetter<number>
  pageSize: MaybeRefOrGetter<number>
}) {
  return usePagedQuery<VerificationApplication>({
    queryKey: computed(() => [
      'identity',
      'badges',
      'applications',
      toValue(options.status),
      toValue(options.page),
      toValue(options.pageSize),
    ]),
    path: '/api/v1/admin/official-verifications/applications',
    query: () => ({
      status: toValue(options.status) || undefined,
      page: toValue(options.page),
      pageSize: toValue(options.pageSize),
    }),
  })
}

export function useDecorationCatalogQuery(slot: MaybeRefOrGetter<DecorationSlot | ''>) {
  const api = useIdentityApi()
  return useQuery<DecorationCatalogItem[]>({
    queryKey: computed(() => ['identity', 'decorations', 'catalog', toValue(slot)]),
    queryFn: ({ signal }) => api.listDecorationCatalog(toValue(slot), signal),
  })
}
