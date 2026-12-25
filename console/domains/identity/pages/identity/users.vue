<script setup lang="ts">
import { useAuth, usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAvatar,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkCheckbox,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkSelect,
  DkStack,
  DkSwitch,
  DkTabs,
  DkText,
  DkWorkPage,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  HighSecCancelledError,
  type AdminUserProfile,
  type AdminUserStatusFilter,
} from '../../api/identityApi.ts'
import UserDetailDrawer from '../../components/UserDetailDrawer.vue'
import {
  useAdminUsersPagedQuery,
  useAllRbacRolesQuery,
  useIdentityApi,
} from '../../composables/useIdentityQueries.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const auth = useAuth()
const toast = useToast()
const api = useIdentityApi()
const route = useRoute()

const canCreateUser = computed(() => can({ allOf: ['admin.accounts.moderate'] }))
const canReadRoles = computed(() => can({ allOf: ['admin.rbac.roles.read'] }))
const operatorIsSuperAdmin = computed(() => (auth.profile.value?.roles ?? []).includes('super_admin'))

const table = useUrlTableState({
  pageSize: 20,
  sort: 'uid',
  dir: 'asc',
  filters: {
    view: 'all',
    status: '',
    pendingOnly: '',
    uid: '',
  },
})

const viewTabs = computed<DkTabItem[]>(() => [
  { id: 'all', label: t('identity.users.tabAll'), icon: 'users' },
  { id: 'blocked', label: t('identity.users.tabBlocked'), icon: 'user-x' },
])

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('identity.users.statusFilterAll') },
  { value: 'normal', label: t('identity.users.statusFilterNormal') },
  { value: 'muted', label: t('identity.users.statusFilterMuted') },
  { value: 'banned', label: t('identity.users.statusFilterBanned') },
  { value: 'deactivating', label: t('identity.users.statusFilterDeactivating') },
  { value: 'memorialized', label: t('identity.users.statusFilterMemorialized') },
  { value: 'pending_review', label: t('identity.users.statusFilterPendingReview') },
])

const isBlockedView = computed(() => table.state.filters.view === 'blocked')
const statusFilter = computed<AdminUserStatusFilter>({
  get: () => (table.state.filters.status as AdminUserStatusFilter) || '',
  set: (v) => {
    table.state.page = 1
    table.state.filters.status = v
  },
})
const pendingOnlyBool = computed({
  get: () => table.state.filters.pendingOnly === 'true',
  set: (v: boolean) => {
    table.state.page = 1
    table.state.filters.pendingOnly = v ? 'true' : ''
  },
})

const parsedSearchUid = computed<number | undefined>(() => {
  const raw = table.state.q.trim()
  const m = /^(?:uid:)?(\d+)$/i.exec(raw)
  if (!m?.[1]) return undefined
  const n = Number.parseInt(m[1], 10)
  return Number.isSafeInteger(n) && n > 0 ? n : undefined
})

const sortBy = computed<'uid' | 'updatedAt'>(() =>
  table.state.sort === 'updatedAt' ? 'updatedAt' : 'uid',
)

const searchQueryText = computed<string | undefined>(() => {
  if (parsedSearchUid.value !== undefined) return undefined
  const trimmed = table.state.q.trim()
  return trimmed || undefined
})

const usersQuery = useAdminUsersPagedQuery({
  blocked: isBlockedView,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  sortBy,
  sortOrder: () => table.state.dir,
  pendingOnly: () => pendingOnlyBool.value,
  status: statusFilter,
  uid: parsedSearchUid,
  q: searchQueryText,
})

const displayedRows = computed<readonly AdminUserProfile[]>(
  () => usersQuery.data.value?.items ?? [],
)

const pageMeta = computed(() => {
  const data = usersQuery.data.value
  if (!data) return null
  return {
    page: data.page,
    pageSize: data.pageSize,
    total: data.total,
    hasMore: data.hasMore,
    nextCursor: data.nextCursor,
  }
})

const isTableFetching = computed(() => usersQuery.isFetching.value)
const isTableStale = computed(() => usersQuery.isPlaceholderData.value)
const isTableError = computed(() => usersQuery.isError.value)

function refreshUsers() {
  void usersQuery.refetch()
}

const hasTableFilters = computed(
  () =>
    Boolean(table.state.q.trim()) ||
    Boolean(table.state.filters.status) ||
    table.state.filters.pendingOnly === 'true' ||
    table.state.filters.view !== 'all',
)

function resetTableFilters() {
  const openUid = table.state.filters.uid
  table.reset()
  table.state.filters.uid = openUid
}

function onViewTabChange(nextView: string) {
  table.state.page = 1
  table.state.filters.view = nextView === 'blocked' ? 'blocked' : 'all'
}

function onSortChange(payload: { key: string; dir: 'asc' | 'desc' }) {
  table.state.sort = payload.key === 'updatedAt' ? 'updatedAt' : 'uid'
  table.state.dir = payload.dir
  table.state.page = 1
}

function rowIsNormal(row: AdminUserProfile): boolean {
  const rState = row.restriction?.state
  const lState = row.lifecycle?.state
  if (rState === 'muted' || rState === 'banned') return false
  if (lState === 'memorialized' || lState === 'deactivating') return false
  if (row.pendingReview) return false
  if (isBlockedView.value) return false
  return true
}

const columns = computed<DkTableColumn<AdminUserProfile>[]>(() => [
  { key: 'uid', label: t('identity.users.colUid'), width: '96px', sortable: true, skeleton: 'mono' },
  { key: 'username', label: t('identity.users.colUser'), minWidth: '210px', skeleton: 'avatar-meta' },
  { key: 'roles', label: t('identity.users.colRoles'), minWidth: '150px', skeleton: 'badges' },
  { key: 'status', label: t('identity.users.colStatus'), width: '185px', skeleton: 'badge' },
  { key: 'updatedAt', label: t('identity.users.colUpdated'), width: '170px', sortable: true, skeleton: 'text' },
  { key: 'actions', label: t('identity.common.actions'), width: '110px', align: 'right', skeleton: 'actions' },
])

// --- Create User Modal (High-Sec) ---
const createOpen = ref(false)
const createSubmitting = ref(false)
const createForm = reactive({
  email: '',
  username: '',
  nickname: '',
  password: '',
  roles: ['user'] as string[],
})

const allRolesQ = useAllRbacRolesQuery(() => createOpen.value && canReadRoles.value)

function generateInitialPassword(length = 16): string {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*'
  const buf = new Uint32Array(length)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(buf)
  } else {
    for (let i = 0; i < length; i++) buf[i] = Math.floor(Math.random() * 0xffffffff)
  }
  let out = ''
  for (let i = 0; i < length; i++) {
    out += chars[buf[i]! % chars.length]
  }
  return out
}

function openCreateDialog() {
  createForm.email = ''
  createForm.username = ''
  createForm.nickname = ''
  createForm.password = generateInitialPassword(16)
  createForm.roles = ['user']
  createOpen.value = true
}

function toggleCreateRole(roleName: string, checked: boolean) {
  const next = new Set(createForm.roles)
  if (checked) next.add(roleName)
  else next.delete(roleName)
  createForm.roles = Array.from(next)
}

const createFormValid = computed(
  () =>
    createForm.email.trim().includes('@') &&
    createForm.username.trim().length >= 1 &&
    createForm.password.length >= 8,
)

async function submitCreateUser() {
  if (!createFormValid.value) return
  createSubmitting.value = true
  try {
    const created = await api.createAdminUser({
      email: createForm.email.trim(),
      username: createForm.username.trim(),
      nickname: createForm.nickname.trim() || undefined,
      password: createForm.password,
      roles: createForm.roles.length > 0 ? createForm.roles : ['user'],
    })
    toast.success(t('identity.users.createSuccess', { username: created.username, uid: created.uid }))
    createOpen.value = false
    refreshUsers()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.users.createFailed'))
  } finally {
    createSubmitting.value = false
  }
}

// --- Drawer & route.query.uid deep-linking ---
const drawerOpen = ref(false)
const selectedUid = ref<number | null>(null)
const selectedUserSnapshot = ref<AdminUserProfile | null>(null)

function parseQueryUid(raw: unknown): number | null {
  const text = Array.isArray(raw) ? String(raw[0] ?? '') : raw !== undefined && raw !== null ? String(raw) : ''
  if (!/^\d+$/.test(text.trim())) return null
  const num = Number.parseInt(text.trim(), 10)
  return Number.isSafeInteger(num) && num > 0 ? num : null
}

watch(
  () => route.query.uid,
  (rawUid) => {
    const parsed = parseQueryUid(rawUid)
    if (parsed !== null) {
      selectedUid.value = parsed
      selectedUserSnapshot.value = displayedRows.value.find(u => u.uid === parsed) ?? null
      table.state.filters.uid = String(parsed)
      drawerOpen.value = true
    }
  },
  { immediate: true },
)

function openUserDrawer(row: AdminUserProfile) {
  selectedUid.value = row.uid
  selectedUserSnapshot.value = row
  table.state.filters.uid = String(row.uid)
  drawerOpen.value = true
}

function onDrawerOpenChange(nextOpen: boolean) {
  drawerOpen.value = nextOpen
  if (!nextOpen) {
    selectedUid.value = null
    selectedUserSnapshot.value = null
    table.state.filters.uid = ''
  }
}

function handleMutated() {
  refreshUsers()
}
</script>

<template>
  <DkWorkPage class="dk-identity-page" :title="t('identity.users.title')" :description="t('identity.users.subtitle')">
    <template #actions>
      <DkStack direction="row" gap="sm" align="center" wrap>
        <DkTabs
          :model-value="table.state.filters.view"
          :items="viewTabs"
          :label="t('identity.users.title')"
          @update:model-value="onViewTabChange"
        />
        <DkButton
          v-if="canCreateUser"
          variant="filled"
          size="sm"
          icon="user-plus"
          @click="openCreateDialog"
        >
          {{ t('identity.users.createAction') }}
        </DkButton>
      </DkStack>
    </template>

    <DkDataTable
      :rows="displayedRows"
      :columns="columns"
      row-key="uid"
      :loading="isTableFetching"
      :stale="isTableStale"
      :failed="isTableError"
      @retry="refreshUsers()"
      :active-key="selectedUid !== null ? String(selectedUid) : null"
      :sort-key="sortBy"
      :sort-dir="table.state.dir"
      :page-meta="pageMeta"
      :page="table.state.page"
      :page-size="table.state.pageSize"
      :empty-title="isBlockedView ? t('identity.users.emptyBlocked') : t('identity.users.emptyAll')"
      :empty-description="t('identity.users.emptyDesc')"
      :row-action-label="t('identity.users.inspect')"
      @row-click="openUserDrawer"
      @sort-change="onSortChange"
      @update:page="p => { table.state.page = p }"
      @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="table.state.q"
          :search-placeholder="t('identity.users.searchPlaceholder')"
          :show-reset="hasTableFilters"
          :loading="isTableFetching"
          :reset-label="t('identity.common.reset')"
          :refresh-label="t('identity.common.refresh')"
          @reset="resetTableFilters"
          @refresh="refreshUsers()"
        >
          <DkSelect
            v-if="!isBlockedView"
            v-model="statusFilter"
            :options="statusOptions"
            class="dk-status-select"
          />
          <DkSwitch
            v-model="pendingOnlyBool"
            :label="t('identity.users.pendingOnlyFilter')"
          />
        </DkFilterBar>
      </template>
      <template #cell-uid="{ row }">
        <span class="dk-tabular dk-uid-cell">#{{ row.uid }}</span>
      </template>

      <template #cell-username="{ row }">
        <DkCellMeta
          :primary="row.nickname || row.username"
          :secondary="row.email ? `@${row.username} · ${row.email}` : `@${row.username}`"
        >
          <template #leading>
            <DkAvatar :name="row.nickname || row.username" :src="row.avatar" size="xs" />
          </template>
        </DkCellMeta>
      </template>

      <template #cell-roles="{ row }">
        <div class="dk-chip-group">
          <DkBadge
            v-for="role in (row.roles ?? []).slice(0, 2)"
            :key="role"
            tone="primary"
            size="sm"
          >
            {{ te(null, role) }}
          </DkBadge>
          <DkBadge
            v-if="(row.roles?.length ?? 0) > 2"
            tone="neutral"
            size="sm"
          >
            +{{ (row.roles?.length ?? 0) - 2 }}
          </DkBadge>
          <DkText v-if="!row.roles || row.roles.length === 0" variant="caption" tone="muted">—</DkText>
        </div>
      </template>

      <template #cell-status="{ row }">
        <div class="dk-chip-group">
          <DkBadge v-if="row.restriction?.state === 'banned'" tone="danger" icon="shield-alert" size="sm">
            {{ t('identity.users.bannedBadge') }}
          </DkBadge>
          <DkBadge v-else-if="row.restriction?.state === 'muted'" tone="warning" icon="volume-x" size="sm">
            {{ t('identity.users.mutedBadge') }}
          </DkBadge>
          <DkBadge v-else-if="isBlockedView" tone="danger" icon="shield-alert" size="sm">
            {{ t('identity.users.restrictedBadge') }}
          </DkBadge>
          <DkBadge v-if="row.lifecycle?.state === 'deactivating'" tone="warning" icon="clock" size="sm">
            {{ t('identity.users.deactivatingBadge') }}
          </DkBadge>
          <DkBadge v-if="row.lifecycle?.state === 'memorialized'" tone="info" icon="heart" size="sm">
            {{ t('identity.memorial.badgeMemorialized') }}
          </DkBadge>
          <DkBadge v-if="row.pendingReview" tone="warning" icon="clock" size="sm">
            {{ t('identity.users.pendingReview') }}
          </DkBadge>
          <DkBadge v-if="rowIsNormal(row)" tone="success" size="sm">
            {{ t('identity.users.normalBadge') }}
          </DkBadge>
        </div>
      </template>

      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt || row.createdAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkButton
          variant="text"
          size="sm"
          icon="eye"
          @click.stop="openUserDrawer(row)"
        >
          {{ t('identity.users.inspect') }}
        </DkButton>
      </template>
    </DkDataTable>

    <!-- Create User Dialog -->
    <DkDialog
      v-model:open="createOpen"
      :title="t('identity.users.createTitle')"
      :description="t('identity.users.createDesc')"
      size="md"
    >
      <DkStack gap="sm">
        <DkField
          v-model="createForm.email"
          type="email"
          :label="t('identity.users.fieldEmail')"
          placeholder="staff@dokidoki.local"
          :required="true"
        />
        <DkField
          v-model="createForm.username"
          :label="t('identity.users.fieldUsername')"
          placeholder="ops_rin"
          :required="true"
          :maxlength="20"
        />
        <DkField
          v-model="createForm.nickname"
          :label="t('identity.users.fieldNickname')"
          :maxlength="40"
        />
        <div class="dk-pwd-field-row">
          <DkField
            v-model="createForm.password"
            :label="t('identity.users.fieldPassword')"
            :supporting-text="t('identity.users.fieldPasswordHint')"
            :required="true"
          />
          <DkButton
            variant="tonal"
            size="sm"
            icon="sparkles"
            @click="createForm.password = generateInitialPassword(16)"
          >
            {{ t('identity.users.generatePassword') }}
          </DkButton>
        </div>

        <DkStack v-if="(allRolesQ.data.value?.items.length ?? 0) > 0" gap="xs">
          <DkText variant="caption" tone="muted">{{ t('identity.users.fieldInitialRoles') }}</DkText>
          <div class="dk-role-checks">
            <DkCheckbox
              v-for="role in allRolesQ.data.value?.items ?? []"
              :key="role.roleId"
              :model-value="createForm.roles.includes(role.name)"
              :label="role.name"
              :disabled="role.name === 'super_admin' && !operatorIsSuperAdmin"
              @update:model-value="v => toggleCreateRole(role.name, v)"
            />
          </div>
        </DkStack>
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="createOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="user-plus"
          :disabled="!createFormValid"
          :loading="createSubmitting"
          @click="submitCreateUser"
        >
          {{ t('identity.users.createConfirm') }}
        </DkButton>
      </template>
    </DkDialog>

    <UserDetailDrawer
      :open="drawerOpen"
      :uid="selectedUid"
      :initial-user="selectedUserSnapshot"
      @update:open="onDrawerOpenChange"
      @mutated="handleMutated"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-uid-cell {
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-primary);
}

.dk-status-select {
  min-width: 150px;
}

.dk-chip-group {
  min-inline-size: 0;
  max-inline-size: 100%;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.dk-chip-group :deep(.dk-badge) {
  max-inline-size: 100%;
  white-space: normal;
  overflow-wrap: anywhere;
}

.dk-pwd-field-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.dk-pwd-field-row > :first-child {
  flex: 1 1 auto;
}

.dk-pwd-field-row > :last-child {
  margin-top: 22px;
}

.dk-role-checks {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding: 8px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}
</style>
