<script setup lang="ts">
import { useAuth, usePermission } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkWorkPage,
  DkBadge,
  DkBanner,
  DkButton,
  DkIconButton,
  DkCheckbox,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkQueryError,
  DkField,
  DkFilterBar,
  DkRefreshVeil,
  DkSimpleTable,
  DkSkeletonKeyValue,
  DkSkeletonTable,
  DkStageTransition,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, reactive, ref, watch } from 'vue'
import { HighSecCancelledError, type RbacPermission, type RbacRole, type RbacRoleHolder } from '../../api/identityApi.ts'
import {
  useAllRbacPermissionsQuery,
  useAllRbacRolesQuery,
  useIdentityApi,
  useRbacPermissionsPagedQuery,
  useRbacRolesPagedQuery,
  useRbacRoleUsersPagedQuery,
  useUserRolesQuery,
} from '../../composables/useIdentityQueries.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const auth = useAuth()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useIdentityApi()

const table = useUrlTableState({
  pageSize: 20,
  filters: {
    tab: 'matrix',
    category: '',
  },
})

const canReadPerms = computed(() => can({ allOf: ['admin.rbac.permissions.read'] }))
const canWritePerms = computed(() => can({ allOf: ['admin.rbac.permissions.write'] }))
const canReadRoles = computed(() => can({ allOf: ['admin.rbac.roles.read'] }))
const canWriteRoles = computed(() => can({ allOf: ['admin.rbac.roles.write'] }))
const canReadUserRoles = computed(() => can({ allOf: ['admin.rbac.users.read'] }))
const canWriteUserRoles = computed(() => can({ allOf: ['admin.rbac.users.write'] }))

const tabs = computed<DkTabItem[]>(() => [
  { id: 'matrix', label: t('identity.rbac.tabMatrix'), icon: 'sliders' },
  { id: 'roles', label: t('identity.rbac.tabRoles'), icon: 'shield' },
  { id: 'permissions', label: t('identity.rbac.tabPermissions'), icon: 'key' },
  { id: 'assignments', label: t('identity.rbac.tabAssignments'), icon: 'user-cog' },
].filter(tab => ({
  matrix: canReadRoles.value && canReadPerms.value,
  roles: canReadRoles.value,
  permissions: canReadPerms.value,
  assignments: canReadUserRoles.value,
})[tab.id as 'matrix' | 'roles' | 'permissions' | 'assignments']))

const activeTab = computed({
  get: () => tabs.value.find(tab => tab.id === table.state.filters.tab)?.id ?? tabs.value[0]?.id ?? '',
  set: (v: string) => {
    table.state.filters.tab = v
    table.state.page = 1
  },
})

// --- Matrix & Full List Queries ---
const matrixSearch = ref('')
const matrixCategory = ref('')

const allRolesQ = useAllRbacRolesQuery(
  () => canReadRoles.value && (activeTab.value === 'matrix' || activeTab.value === 'assignments'),
)

const allPermsQ = useAllRbacPermissionsQuery(
  () => canReadPerms.value && activeTab.value === 'matrix',
)

const rolesTableQ = useRbacRolesPagedQuery({
  query: () => table.state.q,
  category: () => table.state.filters.category,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: () => canReadRoles.value && activeTab.value === 'roles',
})

const permsTableQ = useRbacPermissionsPagedQuery({
  query: () => table.state.q,
  category: () => table.state.filters.category,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: () => canReadPerms.value && activeTab.value === 'permissions',
})

// --- Role-Permission Matrix State ---
const matrixDraft = reactive<Record<string, string[]>>({})
const savingRoleId = ref<string | null>(null)
const savingAllMatrix = ref(false)

watch(
  () => allRolesQ.data.value?.items,
  (roles) => {
    if (!roles) return
    const validIds = new Set<string>()
    for (const r of roles) {
      validIds.add(r.roleId)
      matrixDraft[r.roleId] = r.permissions.toSorted()
    }
    for (const key of Object.keys(matrixDraft)) {
      if (!validIds.has(key)) {
        delete matrixDraft[key]
      }
    }
  },
  { immediate: true },
)

const matrixRoles = computed(() => allRolesQ.data.value?.items ?? [])
const matrixPermissions = computed(() => {
  const all = allPermsQ.data.value?.items ?? []
  const q = matrixSearch.value.trim().toLowerCase()
  const cat = matrixCategory.value.trim().toLowerCase()
  return all.filter((p) => {
    if (cat && (p.category ?? '').toLowerCase() !== cat) return false
    if (!q) return true
    return (
      p.code.toLowerCase().includes(q) ||
      (p.description?.toLowerCase().includes(q) ?? false) ||
      (p.category?.toLowerCase().includes(q) ?? false)
    )
  })
})

function isRoleDirty(role: RbacRole): boolean {
  const current = role.permissions.toSorted()
  const draft = (matrixDraft[role.roleId] ?? []).toSorted()
  if (current.length !== draft.length) return true
  return current.some((code, idx) => code !== draft[idx])
}

const dirtyRoles = computed(() => matrixRoles.value.filter(isRoleDirty))

function roleHasPerm(roleId: string, code: string): boolean {
  return (matrixDraft[roleId] ?? []).includes(code)
}

function toggleMatrixCell(roleId: string, code: string, checked: boolean) {
  const set = new Set(matrixDraft[roleId] ?? [])
  if (checked) set.add(code)
  else set.delete(code)
  matrixDraft[roleId] = Array.from(set).toSorted()
}

function resetRoleDraft(role: RbacRole) {
  matrixDraft[role.roleId] = role.permissions.toSorted()
}

async function saveSingleRoleMatrix(role: RbacRole) {
  savingRoleId.value = role.roleId
  try {
    const saved = await api.setRbacRolePermissions(role.roleId, matrixDraft[role.roleId] ?? [])
    matrixDraft[role.roleId] = saved.permissions.toSorted()
    toast.success(t('identity.rbac.rolePermsSaved', { name: role.name }))
    void allRolesQ.refetch()
    void allPermsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.rolePermsSaveFailed'))
  } finally {
    savingRoleId.value = null
  }
}

async function saveAllDirtyMatrix() {
  if (dirtyRoles.value.length === 0) return
  savingAllMatrix.value = true
  try {
    for (const role of dirtyRoles.value) {
      await api.setRbacRolePermissions(role.roleId, matrixDraft[role.roleId] ?? [])
    }
    toast.success(t('identity.rbac.matrixSavedAll', { count: dirtyRoles.value.length }))
    await Promise.all([allRolesQ.refetch(), allPermsQ.refetch()])
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.rolePermsSaveFailed'))
  } finally {
    savingAllMatrix.value = false
  }
}

// --- Create / Edit / Delete Role ---
const createRoleOpen = ref(false)
const createRoleForm = reactive({
  name: '',
  category: '',
  color: '',
  description: '',
})
const createRoleSubmitting = ref(false)

const editRoleOpen = ref(false)
const editRoleTarget = ref<RbacRole | null>(null)
const editRoleForm = reactive({
  category: '',
  color: '',
  description: '',
})
const editRoleSubmitting = ref(false)

const deleteRoleTarget = ref<RbacRole | null>(null)
const deleteRoleOpen = ref(false)
const deleteRoleSubmitting = ref(false)

// --- Role Holders Drawer ---
const holdersDrawerOpen = ref(false)
const holdersRole = ref<RbacRole | null>(null)
const holdersPage = ref(1)
const holdersPageSize = ref(20)

const roleHoldersQ = useRbacRoleUsersPagedQuery({
  roleId: () => holdersRole.value?.roleId ?? null,
  page: holdersPage,
  pageSize: holdersPageSize,
  enabled: () => holdersDrawerOpen.value && canReadUserRoles.value,
})

const holderColumns = computed<DkTableColumn<RbacRoleHolder>[]>(() => [
  { key: 'uid', label: t('identity.users.colUid'), width: '96px' },
  { key: 'email', label: t('identity.users.fieldEmail'), minWidth: '180px' },
  { key: 'roles', label: t('identity.users.colRoles'), minWidth: '150px' },
  { key: 'actions', label: t('identity.common.actions'), width: '120px', align: 'right' },
])

function openHoldersDrawer(role: RbacRole) {
  holdersRole.value = role
  holdersPage.value = 1
  holdersDrawerOpen.value = true
}

function openEditRoleDialog(role: RbacRole) {
  editRoleTarget.value = role
  editRoleForm.category = role.category ?? ''
  editRoleForm.color = role.color ?? ''
  editRoleForm.description = role.description ?? ''
  editRoleOpen.value = true
}

async function submitEditRole() {
  const target = editRoleTarget.value
  if (!target) return
  editRoleSubmitting.value = true
  try {
    await api.updateRbacRole(target.roleId, {
      category: editRoleForm.category.trim(),
      color: editRoleForm.color.trim(),
      description: editRoleForm.description.trim(),
    })
    toast.success(t('identity.rbac.roleUpdated'))
    editRoleOpen.value = false
    editRoleTarget.value = null
    void rolesTableQ.refetch()
    void allRolesQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.roleUpdateFailed'))
  } finally {
    editRoleSubmitting.value = false
  }
}

async function submitCreateRole() {
  const name = createRoleForm.name.trim()
  if (!name) return
  createRoleSubmitting.value = true
  try {
    await api.createRbacRole({
      name,
      category: createRoleForm.category.trim() || undefined,
      color: createRoleForm.color.trim() || undefined,
      description: createRoleForm.description.trim() || undefined,
    })
    toast.success(t('identity.rbac.roleCreated'))
    createRoleOpen.value = false
    createRoleForm.name = ''
    createRoleForm.category = ''
    createRoleForm.color = ''
    createRoleForm.description = ''
    void rolesTableQ.refetch()
    void allRolesQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.roleCreateFailed'))
  } finally {
    createRoleSubmitting.value = false
  }
}

function promptDeleteRole(role: RbacRole) {
  deleteRoleTarget.value = role
  deleteRoleOpen.value = true
}

async function confirmDeleteRole() {
  const target = deleteRoleTarget.value
  if (!target) return
  deleteRoleSubmitting.value = true
  try {
    await api.deleteRbacRole(target.roleId)
    toast.success(t('identity.rbac.roleDeleted'))
    deleteRoleOpen.value = false
    deleteRoleTarget.value = null
    void rolesTableQ.refetch()
    void allRolesQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.roleDeleteFailed'))
  } finally {
    deleteRoleSubmitting.value = false
  }
}

// --- Create / Delete Permission ---
const createPermOpen = ref(false)
const createPermForm = reactive({
  code: '',
  category: '',
  color: '',
  description: '',
})
const createPermSubmitting = ref(false)
const deletePermTarget = ref<RbacPermission | null>(null)
const deletePermOpen = ref(false)
const deletePermSubmitting = ref(false)

const permCodeValid = computed(() => /^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$/.test(createPermForm.code.trim()))

async function submitCreatePermission() {
  const code = createPermForm.code.trim()
  if (!permCodeValid.value) return
  createPermSubmitting.value = true
  try {
    await api.createRbacPermission({
      code,
      category: createPermForm.category.trim() || undefined,
      color: createPermForm.color.trim() || undefined,
      description: createPermForm.description.trim() || undefined,
    })
    toast.success(t('identity.rbac.permCreated'))
    createPermOpen.value = false
    createPermForm.code = ''
    createPermForm.category = ''
    createPermForm.color = ''
    createPermForm.description = ''
    void permsTableQ.refetch()
    void allPermsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.permCreateFailed'))
  } finally {
    createPermSubmitting.value = false
  }
}

function promptDeletePermission(perm: RbacPermission) {
  deletePermTarget.value = perm
  deletePermOpen.value = true
}

async function confirmDeletePermission() {
  const target = deletePermTarget.value
  if (!target) return
  deletePermSubmitting.value = true
  try {
    await api.deleteRbacPermission(target.permissionId)
    toast.success(t('identity.rbac.permDeleted'))
    deletePermOpen.value = false
    deletePermTarget.value = null
    void permsTableQ.refetch()
    void allPermsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.permDeleteFailed'))
  } finally {
    deletePermSubmitting.value = false
  }
}

// --- User Role Assignment Tab (powered by AdminUserPicker) ---
const activeLookupUid = ref<number | null>(null)
const userRolesDraft = ref<string[]>([])
const userRolesSaving = ref(false)
const selfDemoteOpen = ref(false)

const lookedUpUserRolesQ = useUserRolesQuery(
  activeLookupUid,
  () => activeTab.value === 'assignments' && canReadUserRoles.value,
)

watch(
  () => lookedUpUserRolesQ.data.value,
  (data) => {
    if (data) {
      userRolesDraft.value = [...data.roleNames]
    }
  },
)

function toggleUserRoleDraft(roleName: string, checked: boolean) {
  const next = new Set(userRolesDraft.value)
  if (checked) next.add(roleName)
  else next.delete(roleName)
  userRolesDraft.value = Array.from(next)
}

const SYSTEM_ROLE_NAMES = new Set(['super_admin', 'admin', 'user'])

const governancePolicy = computed(() => auth.governancePolicy.value)
const operatorIsSuperAdmin = computed(() => (auth.profile.value?.roles ?? []).includes('super_admin'))

function isSystemRoleName(roleName: string): boolean {
  return SYSTEM_ROLE_NAMES.has(roleName.trim().toLowerCase())
}

function isProtectedSystemRole(roleName: string): boolean {
  return governancePolicy.value.protectSystemRoles && isSystemRoleName(roleName)
}

const isSelfAssignment = computed(() => {
  const selfUid = auth.profile.value?.uid
  return Boolean(selfUid && activeLookupUid.value && selfUid === activeLookupUid.value)
})

const lookedUpTargetIsSuperAdmin = computed(() =>
  (lookedUpUserRolesQ.data.value?.roleNames ?? []).includes('super_admin'),
)

const assignmentHierarchyBlocked = computed(() =>
  governancePolicy.value.enforcePrivilegeHierarchy && !operatorIsSuperAdmin.value && lookedUpTargetIsSuperAdmin.value,
)

function isAssignmentRoleCheckboxDisabled(roleName: string): boolean {
  if (!canWriteUserRoles.value) return true
  const pol = governancePolicy.value
  const assigned = lookedUpUserRolesQ.data.value?.roleNames ?? []
  if (pol.preventSelfLockout && isSelfAssignment.value && roleName !== 'user' && assigned.includes(roleName)) {
    return true
  }
  if (pol.enforcePrivilegeHierarchy && !operatorIsSuperAdmin.value && (roleName === 'super_admin' || lookedUpTargetIsSuperAdmin.value)) {
    return true
  }
  return false
}

const wouldSelfDemote = computed(() => {
  if (!isSelfAssignment.value) return false
  const prev = lookedUpUserRolesQ.data.value?.roleNames ?? []
  const nextSet = new Set(userRolesDraft.value)
  return prev.some(r => !nextSet.has(r))
})

async function commitUserRoles() {
  if (!activeLookupUid.value) return
  userRolesSaving.value = true
  try {
    const res = await api.setUserRoles(activeLookupUid.value, userRolesDraft.value)
    userRolesDraft.value = [...res.roles]
    selfDemoteOpen.value = false
    toast.success(t('identity.rbac.userRolesSaved'))
    void lookedUpUserRolesQ.refetch()
    void rolesTableQ.refetch()
    void allRolesQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.rbac.userRolesSaveFailed'))
  } finally {
    userRolesSaving.value = false
  }
}

function requestCommitUserRoles() {
  if (wouldSelfDemote.value) {
    selfDemoteOpen.value = true
    return
  }
  void commitUserRoles()
}

const roleColumns = computed<DkTableColumn<RbacRole>[]>(() => [
  { key: 'name', label: t('identity.rbac.colRoleName'), minWidth: '170px' },
  { key: 'category', label: t('identity.rbac.colCategory'), width: '120px' },
  { key: 'holders', label: t('identity.rbac.colHolders'), width: '120px' },
  { key: 'permissions', label: t('identity.rbac.colPermissions'), width: '120px' },
  { key: 'description', label: t('identity.rbac.colDescription'), minWidth: '200px' },
  { key: 'updatedAt', label: t('identity.users.colUpdated'), width: '160px' },
  { key: 'actions', label: t('identity.common.actions'), width: '190px', align: 'right' },
])

const permColumns = computed<DkTableColumn<RbacPermission>[]>(() => [
  { key: 'code', label: t('identity.rbac.colPermCode'), minWidth: '220px' },
  { key: 'category', label: t('identity.rbac.colCategory'), width: '130px' },
  { key: 'assigned', label: t('identity.rbac.colAssigned'), width: '120px' },
  { key: 'description', label: t('identity.rbac.colDescription'), minWidth: '220px' },
  { key: 'updatedAt', label: t('identity.users.colUpdated'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '100px', align: 'right' },
])
</script>

<template>
  <DkWorkPage class="dk-rbac-page" :title="t('identity.rbac.title')" :description="t('identity.rbac.subtitle')">
    <template #actions>
      <DkButton
        v-if="canWriteRoles"
        variant="tonal"
        size="sm"
        icon="plus"
        @click="createRoleOpen = true"
      >
        {{ t('identity.rbac.newRole') }}
      </DkButton>
      <DkButton
        v-if="canWritePerms"
        variant="filled"
        size="sm"
        icon="plus"
        @click="createPermOpen = true"
      >
        {{ t('identity.rbac.newPermission') }}
      </DkButton>
    </template>

    <DkTabs v-model="activeTab" :items="tabs" :label="t('identity.rbac.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(tab => tab.id)">
      <!-- TAB 1: Role-Permission Matrix -->
      <template v-if="activeTab === 'matrix'">
        <DkFilterBar
          v-model:search="matrixSearch"
          :search-placeholder="t('identity.rbac.matrixSearchPlaceholder')"
          :show-reset="Boolean(matrixSearch || matrixCategory)"
          :loading="allRolesQ.isFetching.value || allPermsQ.isFetching.value"
          :reset-label="t('identity.common.reset')"
          :refresh-label="t('identity.common.refresh')"
          @reset="() => { matrixSearch = ''; matrixCategory = '' }"
          @refresh="() => { void allRolesQ.refetch(); void allPermsQ.refetch() }"
        >
          <DkField
            v-model="matrixCategory"
            :placeholder="t('identity.rbac.categoryFilterPlaceholder')"
            class="dk-inline-filter"
          />
          <template #actions>
            <DkButton
              v-if="canWriteRoles && dirtyRoles.length > 0"
              variant="filled"
              size="sm"
              icon="check"
              :loading="savingAllMatrix"
              @click="saveAllDirtyMatrix"
            >
              {{ t('identity.rbac.saveAllMatrix', { count: dirtyRoles.length }) }}
            </DkButton>
          </template>
        </DkFilterBar>

        <DkQueryError v-if="allRolesQ.isError.value || allPermsQ.isError.value" @retry="() => { void allRolesQ.refetch(); void allPermsQ.refetch() }" />
        <DkSkeletonTable
          v-else-if="(allRolesQ.isPending.value || allPermsQ.isPending.value) && (matrixRoles.length === 0 || matrixPermissions.length === 0)"
          :columns="5"
          :rows="6"
          card
        />
        <DkElevatedCard v-else padding="none" style="overflow: hidden">
          <DkRefreshVeil :active="(allRolesQ.isFetching.value || allPermsQ.isFetching.value) && matrixRoles.length > 0">
            <DkEmptyState
              v-if="matrixRoles.length === 0 || matrixPermissions.length === 0"
              icon="sliders"
              :title="t('identity.rbac.matrixEmpty')"
              :description="t('identity.rbac.matrixEmptyDesc')"
            />
            <DkSimpleTable
              v-else
              sticky-first-column
              :striped="false"
              max-height="620px"
              :label="t('identity.rbac.colPermCode')"
            >
              <thead>
                <tr>
                  <th class="dk-matrix-perm-col">
                    {{ t('identity.rbac.colPermCode') }}
                  </th>
                  <th v-for="role in matrixRoles" :key="role.roleId" class="dk-matrix-head-role">
                    <div class="dk-matrix-role-head">
                      <div class="dk-matrix-role-title">
                        <span
                          v-if="role.color"
                          class="dk-color-dot"
                          :style="{ backgroundColor: role.color }"
                        />
                        <span>{{ role.name }}</span>
                      </div>
                      <div class="dk-matrix-role-meta">
                        <DkBadge :tone="isRoleDirty(role) ? 'warning' : 'neutral'" size="sm">
                          {{ (matrixDraft[role.roleId] ?? []).length }}
                        </DkBadge>
                        <DkButton
                          v-if="canWriteRoles && isRoleDirty(role)"
                          variant="filled"
                          size="sm"
                          :loading="savingRoleId === role.roleId"
                          @click="saveSingleRoleMatrix(role)"
                        >
                          {{ t('identity.common.save') }}
                        </DkButton>
                        <DkIconButton
                          v-if="canWriteRoles && isRoleDirty(role)"
                          icon="rotate-ccw"
                          :label="t('identity.common.reset')"
                          @click="resetRoleDraft(role)"
                        />
                      </div>
                    </div>
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="perm in matrixPermissions"
                  :key="perm.permissionId"
                >
                  <td class="dk-matrix-perm-col">
                    <div class="dk-matrix-perm-code">{{ perm.code }}</div>
                    <div v-if="perm.category || perm.description" class="dk-matrix-perm-meta">
                      <DkBadge v-if="perm.category" tone="neutral" size="sm">{{ te(null, perm.category) }}</DkBadge>
                      <span v-if="perm.description">{{ perm.description }}</span>
                    </div>
                  </td>
                  <td v-for="role in matrixRoles" :key="role.roleId" class="dk-matrix-check-cell">
                    <DkCheckbox
                      :aria-label="role.name + ' · ' + perm.code"
                      :model-value="roleHasPerm(role.roleId, perm.code)"
                      :disabled="!canWriteRoles"
                      @update:model-value="checked => toggleMatrixCell(role.roleId, perm.code, checked)"
                    />
                  </td>
                </tr>
              </tbody>
            </DkSimpleTable>
          </DkRefreshVeil>
        </DkElevatedCard>
      </template>

      <!-- TAB 2: Roles Table -->
      <template v-else-if="activeTab === 'roles'">
        <DkDataTable
          :rows="rolesTableQ.data.value?.items ?? []"
          :columns="roleColumns"
          row-key="roleId"
          :loading="rolesTableQ.isFetching.value"
          :stale="rolesTableQ.isPlaceholderData.value"
          :failed="rolesTableQ.isError.value"
          @retry="rolesTableQ.refetch()"
          :page-meta="rolesTableQ.data.value ? { page: rolesTableQ.data.value.page, pageSize: rolesTableQ.data.value.pageSize, total: rolesTableQ.data.value.total, hasMore: rolesTableQ.data.value.hasMore } : null"
          :page="table.state.page"
          :page-size="table.state.pageSize"
          :empty-title="t('identity.rbac.emptyRoles')"
          @update:page="p => { table.state.page = p }"
          @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="table.state.q"
              :search-placeholder="t('identity.rbac.rolesSearchPlaceholder')"
              :show-reset="Boolean(table.state.q || table.state.filters.category)"
              :loading="rolesTableQ.isFetching.value"
              :reset-label="t('identity.common.reset')"
              :refresh-label="t('identity.common.refresh')"
              @reset="() => { table.state.q = ''; table.state.filters.category = ''; table.state.page = 1 }"
              @refresh="rolesTableQ.refetch()"
            >
              <DkField
                v-model="table.state.filters.category"
                :placeholder="t('identity.rbac.categoryFilterPlaceholder')"
                class="dk-inline-filter"
              />
            </DkFilterBar>
          </template>
          <template #cell-name="{ row }">
            <div class="dk-name-dot">
              <span v-if="row.color" class="dk-color-dot" :style="{ backgroundColor: row.color }" />
              <strong>{{ row.name }}</strong>
              <DkBadge v-if="isSystemRoleName(row.name)" tone="info" size="sm">
                {{ t('identity.rbac.systemRoleBadge') }}
              </DkBadge>
            </div>
          </template>
          <template #cell-holders="{ row }">
            <DkButton
              v-if="canReadUserRoles"
              variant="text"
              size="sm"
              icon="users"
              @click.stop="openHoldersDrawer(row)"
            >
              {{ t('identity.rbac.holderCount', { count: row.holderCount ?? 0 }) }}
            </DkButton>
            <DkBadge v-else tone="neutral" size="sm">
              {{ t('identity.rbac.holderCount', { count: row.holderCount ?? 0 }) }}
            </DkBadge>
          </template>
          <template #cell-permissions="{ row }">
            <DkBadge tone="primary" size="sm">
              {{ t('identity.rbac.permCount', { count: row.permissions.length }) }}
            </DkBadge>
          </template>
          <template #cell-updatedAt="{ row }">
            <span class="dk-muted-copy">{{ formatDateTime(row.updatedAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <div class="dk-row-actions">
              <DkButton
                v-if="canReadUserRoles"
                variant="text"
                size="sm"
                icon="users"
                @click.stop="openHoldersDrawer(row)"
              >
                {{ t('identity.rbac.viewHolders') }}
              </DkButton>
              <DkIconButton
                v-if="canWriteRoles"
                icon="edit"
                :label="t('identity.common.edit')"
                @click.stop="openEditRoleDialog(row)"
              />
              <DkIconButton
                v-if="canWriteRoles"
                icon="trash"
                :label="t('identity.common.delete')"
                :disabled="isProtectedSystemRole(row.name)"
                @click.stop="promptDeleteRole(row)"
              />
            </div>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 3: Permissions Table -->
      <template v-else-if="activeTab === 'permissions'">
        <DkDataTable
          :rows="permsTableQ.data.value?.items ?? []"
          :columns="permColumns"
          row-key="permissionId"
          :loading="permsTableQ.isFetching.value"
          :stale="permsTableQ.isPlaceholderData.value"
          :failed="permsTableQ.isError.value"
          @retry="permsTableQ.refetch()"
          :page-meta="permsTableQ.data.value ? { page: permsTableQ.data.value.page, pageSize: permsTableQ.data.value.pageSize, total: permsTableQ.data.value.total, hasMore: permsTableQ.data.value.hasMore } : null"
          :page="table.state.page"
          :page-size="table.state.pageSize"
          :empty-title="t('identity.rbac.emptyPerms')"
          @update:page="p => { table.state.page = p }"
          @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="table.state.q"
              :search-placeholder="t('identity.rbac.permsSearchPlaceholder')"
              :show-reset="Boolean(table.state.q || table.state.filters.category)"
              :loading="permsTableQ.isFetching.value"
              :reset-label="t('identity.common.reset')"
              :refresh-label="t('identity.common.refresh')"
              @reset="() => { table.state.q = ''; table.state.filters.category = ''; table.state.page = 1 }"
              @refresh="permsTableQ.refetch()"
            >
              <DkField
                v-model="table.state.filters.category"
                :placeholder="t('identity.rbac.categoryFilterPlaceholder')"
                class="dk-inline-filter"
              />
            </DkFilterBar>
          </template>
          <template #cell-code="{ row }">
            <div class="dk-name-dot">
              <span v-if="row.color" class="dk-color-dot" :style="{ backgroundColor: row.color }" />
              <code class="dk-code-pill">{{ row.code }}</code>
            </div>
          </template>
          <template #cell-assigned="{ row }">
            <DkBadge :tone="row.assigned ? 'info' : 'neutral'" size="sm">
              {{ row.assigned ? t('identity.rbac.assignedYes') : t('identity.rbac.assignedNo') }}
            </DkBadge>
          </template>
          <template #cell-updatedAt="{ row }">
            <span class="dk-muted-copy">{{ formatDateTime(row.updatedAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton
              v-if="canWritePerms"
              variant="text"
              size="sm"
              icon="trash"
              :disabled="row.assigned"
              @click.stop="promptDeletePermission(row)"
            >
              {{ t('identity.common.delete') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 4: User Role Assignment (AdminUserPicker) -->
      <template v-else-if="activeTab === 'assignments'">
        <DkElevatedCard padding="lg">
          <div class="dk-picker-wrap">
            <AdminUserPicker
              v-model="activeLookupUid"
              :label="t('identity.rbac.pickUserLabel')"
            />
          </div>

          <DkEmptyState
            v-if="!activeLookupUid"
            icon="user-cog"
            :title="t('identity.rbac.lookupPromptTitle')"
            :description="t('identity.rbac.lookupPromptDesc')"
          />

          <DkSkeletonKeyValue v-else-if="lookedUpUserRolesQ.isPending.value && !lookedUpUserRolesQ.data.value" :items="4" :columns="2" />
          <div v-else-if="lookedUpUserRolesQ.data.value" class="dk-assignment-body">
            <DkTonalRow>
              <div class="dk-assignment-user">
                <strong>UID {{ lookedUpUserRolesQ.data.value.uid }}</strong>
                <span class="dk-muted-copy">{{ lookedUpUserRolesQ.data.value.email }} · {{ lookedUpUserRolesQ.data.value.accountId }}</span>
              </div>
              <div class="dk-page-actions">
                <DkBadge v-if="isSelfAssignment" tone="warning" icon="alert-triangle" size="sm">
                  {{ t('identity.rbac.selfAccountTag') }}
                </DkBadge>
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="external-link"
                  @click="navigateToEntity({ kind: 'account', uid: lookedUpUserRolesQ.data.value.uid, accountId: lookedUpUserRolesQ.data.value.accountId })"
                >
                  {{ t('identity.rbac.openUserDrawer') }}
                </DkButton>
              </div>
            </DkTonalRow>

            <DkBanner
              v-if="canWriteUserRoles && ((isSelfAssignment && governancePolicy.preventSelfLockout) || assignmentHierarchyBlocked)"
              tone="info"
              :title="t('identity.guardrail.bannerTitle')"
            >
              {{ assignmentHierarchyBlocked ? t('identity.guardrail.privilegeHierarchyDenied') : t('identity.guardrail.selfRoleLockNotice') }}
            </DkBanner>

            <div class="dk-role-checklist">
              <DkTonalRow v-for="role in matrixRoles" :key="role.roleId">
                <div class="dk-role-option">
                  <DkCheckbox
                    :model-value="userRolesDraft.includes(role.name)"
                    :label="role.name"
                    :disabled="isAssignmentRoleCheckboxDisabled(role.name)"
                    @update:model-value="checked => toggleUserRoleDraft(role.name, checked)"
                  />
                  <span v-if="role.description" class="dk-muted-copy">{{ role.description }}</span>
                </div>
                <DkBadge tone="neutral" size="sm">
                  {{ t('identity.rbac.permCount', { count: role.permissions.length }) }}
                </DkBadge>
              </DkTonalRow>
            </div>

            <div v-if="canWriteUserRoles" class="dk-form-footer">
              <DkButton
                variant="filled"
                icon="check"
                :loading="userRolesSaving"
                :disabled="assignmentHierarchyBlocked"
                @click="requestCommitUserRoles"
              >
                {{ t('identity.rbac.saveUserRoles') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>
      </template>
    </DkStageTransition>

    <!-- Role Holders Drawer -->
    <DkDrawer
      v-model:open="holdersDrawerOpen"
      :title="holdersRole ? t('identity.rbac.holdersDrawerTitle', { name: holdersRole.name }) : t('identity.rbac.colHolders')"
      :subtitle="holdersRole?.description"
      width="lg"
    >
      <DkDataTable
        :rows="roleHoldersQ.data.value?.items ?? []"
        :columns="holderColumns"
        row-key="accountId"
        :loading="roleHoldersQ.isFetching.value"
        :failed="roleHoldersQ.isError.value"
        @retry="roleHoldersQ.refetch()"
        :page-meta="roleHoldersQ.data.value ? { page: roleHoldersQ.data.value.page, pageSize: roleHoldersQ.data.value.pageSize, total: roleHoldersQ.data.value.total, hasMore: roleHoldersQ.data.value.hasMore } : null"
        :page="holdersPage"
        :page-size="holdersPageSize"
        :empty-title="t('identity.rbac.holdersEmpty')"
        @update:page="p => { holdersPage = p }"
        @update:page-size="ps => { holdersPageSize = ps; holdersPage = 1 }"
      >
        <template #cell-uid="{ row }">
          <strong class="dk-tabular">#{{ row.uid }}</strong>
        </template>
        <template #cell-roles="{ row }">
          <div class="dk-row-actions">
            <DkBadge v-for="r in row.roles" :key="r" tone="primary" size="sm">{{ te(null, r) }}</DkBadge>
          </div>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            variant="text"
            size="sm"
            icon="external-link"
            @click.stop="navigateToEntity({ kind: 'account', uid: row.uid, accountId: row.accountId })"
          >
            {{ t('identity.users.inspect') }}
          </DkButton>
        </template>
      </DkDataTable>
    </DkDrawer>

    <!-- Create Role Dialog -->
    <DkDialog v-model:open="createRoleOpen" :title="t('identity.rbac.newRole')" size="md">
      <div class="dk-dialog-form">
        <DkField v-model="createRoleForm.name" :label="t('identity.rbac.colRoleName')" :required="true" />
        <DkField v-model="createRoleForm.category" :label="t('identity.rbac.colCategory')" />
        <DkField v-model="createRoleForm.color" :label="t('identity.rbac.fieldColor')" placeholder="#FF6699" />
        <DkField v-model="createRoleForm.description" type="textarea" :rows="3" :label="t('identity.rbac.colDescription')" />
      </div>
      <template #footer>
        <DkButton variant="text" @click="createRoleOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :disabled="!createRoleForm.name.trim()"
          :loading="createRoleSubmitting"
          @click="submitCreateRole"
        >
          {{ t('identity.common.create') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Edit Role Metadata Dialog -->
    <DkDialog v-model:open="editRoleOpen" :title="t('identity.rbac.editRoleTitle')" :description="editRoleTarget?.name" size="md">
      <div class="dk-dialog-form">
        <DkField v-model="editRoleForm.category" :label="t('identity.rbac.colCategory')" />
        <DkField v-model="editRoleForm.color" :label="t('identity.rbac.fieldColor')" placeholder="#6366F1" />
        <DkField v-model="editRoleForm.description" type="textarea" :rows="3" :label="t('identity.rbac.colDescription')" />
      </div>
      <template #footer>
        <DkButton variant="text" @click="editRoleOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :loading="editRoleSubmitting"
          @click="submitEditRole"
        >
          {{ t('identity.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Create Permission Dialog -->
    <DkDialog v-model:open="createPermOpen" :title="t('identity.rbac.newPermission')" size="md">
      <div class="dk-dialog-form">
        <DkField
          v-model="createPermForm.code"
          :label="t('identity.rbac.colPermCode')"
          placeholder="admin.users.read"
          :required="true"
          :supporting-text="t('identity.rbac.permCodeHint')"
          :error="createPermForm.code && !permCodeValid ? t('identity.rbac.permCodeInvalid') : undefined"
        />
        <DkField v-model="createPermForm.category" :label="t('identity.rbac.colCategory')" />
        <DkField v-model="createPermForm.color" :label="t('identity.rbac.fieldColor')" placeholder="#6366F1" />
        <DkField v-model="createPermForm.description" type="textarea" :rows="3" :label="t('identity.rbac.colDescription')" />
      </div>
      <template #footer>
        <DkButton variant="text" @click="createPermOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :disabled="!permCodeValid"
          :loading="createPermSubmitting"
          @click="submitCreatePermission"
        >
          {{ t('identity.common.create') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Delete Role Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteRoleOpen"
      :title="t('identity.rbac.deleteRoleTitle')"
      :impact-summary="t('identity.rbac.deleteRoleImpact', { name: deleteRoleTarget?.name ?? '' })"
      :require-reason="false"
      :confirm-label="t('identity.common.delete')"
      :cancel-label="t('identity.common.cancel')"
      :loading="deleteRoleSubmitting"
      @confirm="confirmDeleteRole"
    />

    <!-- Delete Permission Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deletePermOpen"
      :title="t('identity.rbac.deletePermTitle')"
      :impact-summary="t('identity.rbac.deletePermImpact', { code: deletePermTarget?.code ?? '' })"
      :require-reason="false"
      :confirm-label="t('identity.common.delete')"
      :cancel-label="t('identity.common.cancel')"
      :loading="deletePermSubmitting"
      @confirm="confirmDeletePermission"
    />

    <!-- Self-demotion Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="selfDemoteOpen"
      :title="t('identity.rbac.selfDemoteTitle')"
      :impact-summary="t('identity.rbac.selfDemoteWarning')"
      confirm-keyword="DEMOTE"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.rbac.selfDemoteConfirm')"
      :cancel-label="t('identity.common.cancel')"
      :loading="userRolesSaving"
      @confirm="commitUserRoles"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-inline-filter {
  max-width: 210px;
}

.dk-matrix-perm-col {
  min-width: 260px;
}

.dk-matrix-head-role {
  vertical-align: top;
}

.dk-matrix-role-head {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 130px;
}

.dk-matrix-role-title {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: var(--dk-weight-semibold);
}

.dk-matrix-role-meta {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dk-matrix-perm-code {
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-sm);
  font-weight: var(--dk-weight-semibold);
}

.dk-matrix-perm-meta {
  margin-top: 3px;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-matrix-check-cell {
  text-align: center;
}

.dk-name-dot {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.dk-color-dot {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  flex-shrink: 0;
}

.dk-code-pill {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--dk-surface-subtle);
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
}

.dk-muted-copy {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-picker-wrap {
  max-width: 460px;
  margin-bottom: 18px;
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.dk-assignment-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-assignment-user {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dk-role-checklist {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-role-option {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dk-form-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.dk-dialog-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
