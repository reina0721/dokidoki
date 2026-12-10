<script setup lang="ts">
import { useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkFilterBar,
  DkSwitch,
  DkTabs,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { AdminUserProfile } from '../../api/identityApi.ts'
import UserDetailDrawer from '../../components/UserDetailDrawer.vue'
import { useAdminUsersPagedQuery } from '../../composables/useIdentityQueries.ts'

const { t, formatDateTime } = useConsoleI18n()
const route = useRoute()

const table = useUrlTableState({
  pageSize: 20,
  sort: 'uid',
  dir: 'asc',
  filters: {
    view: 'all',
    pendingOnly: '',
    uid: '',
  },
})

const viewTabs = computed<DkTabItem[]>(() => [
  { id: 'all', label: t('identity.users.tabAll'), icon: 'users' },
  { id: 'blocked', label: t('identity.users.tabBlocked'), icon: 'user-x' },
])

const isBlockedView = computed(() => table.state.filters.view === 'blocked')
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

const usersQuery = useAdminUsersPagedQuery({
  blocked: isBlockedView,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  sortBy,
  sortOrder: () => table.state.dir,
  pendingOnly: () => pendingOnlyBool.value,
  uid: parsedSearchUid,
})

const displayedRows = computed<AdminUserProfile[]>(() => {
  const items = [...(usersQuery.data.value?.items ?? [])]
  const q = table.state.q.trim().toLowerCase()
  if (!q || parsedSearchUid.value !== undefined) {
    return items
  }
  return items.filter(
    u =>
      u.username.toLowerCase().includes(q) ||
      (u.nickname?.toLowerCase().includes(q) ?? false) ||
      (u.email?.toLowerCase().includes(q) ?? false) ||
      u.accountId.toLowerCase().includes(q),
  )
})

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

const hasTableFilters = computed(
  () =>
    Boolean(table.state.q.trim()) ||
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

const columns = computed<DkTableColumn<AdminUserProfile>[]>(() => [
  { key: 'uid', label: t('identity.users.colUid'), width: '96px', sortable: true },
  { key: 'username', label: t('identity.users.colUser'), minWidth: '210px' },
  { key: 'roles', label: t('identity.users.colRoles'), minWidth: '150px' },
  { key: 'status', label: t('identity.users.colStatus'), width: '165px' },
  { key: 'updatedAt', label: t('identity.users.colUpdated'), width: '170px', sortable: true },
  { key: 'actions', label: t('identity.common.actions'), width: '110px', align: 'right' },
])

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
  void usersQuery.refetch()
}
</script>

<template>
  <div class="dk-identity-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('identity.users.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('identity.users.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkTabs
          :model-value="table.state.filters.view"
          :items="viewTabs"
          @update:model-value="onViewTabChange"
        />
      </div>
    </header>

    <DkFilterBar
      v-model:search="table.state.q"
      :search-placeholder="t('identity.users.searchPlaceholder')"
      :show-reset="hasTableFilters"
      :loading="usersQuery.isFetching.value"
      :reset-label="t('identity.common.reset')"
      :refresh-label="t('identity.common.refresh')"
      @reset="resetTableFilters"
      @refresh="usersQuery.refetch()"
    >
      <DkSwitch
        v-model="pendingOnlyBool"
        :label="t('identity.users.pendingOnlyFilter')"
      />
    </DkFilterBar>

    <DkDataTable
      :rows="displayedRows"
      :columns="columns"
      row-key="uid"
      :loading="usersQuery.isLoading.value"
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
      <template #cell-uid="{ row }">
        <span class="dk-tabular dk-uid-cell">#{{ row.uid }}</span>
      </template>

      <template #cell-username="{ row }">
        <div class="dk-user-cell">
          <span class="dk-user-cell__primary">{{ row.nickname || row.username }}</span>
          <span class="dk-user-cell__secondary">@{{ row.username }}</span>
        </div>
      </template>

      <template #cell-roles="{ row }">
        <div class="dk-chip-group">
          <DkBadge
            v-for="role in (row.roles ?? []).slice(0, 2)"
            :key="role"
            tone="primary"
            size="sm"
          >
            {{ role }}
          </DkBadge>
          <DkBadge
            v-if="(row.roles?.length ?? 0) > 2"
            tone="neutral"
            size="sm"
          >
            +{{ (row.roles?.length ?? 0) - 2 }}
          </DkBadge>
          <span v-if="!row.roles || row.roles.length === 0" class="dk-muted-dash">—</span>
        </div>
      </template>

      <template #cell-status="{ row }">
        <div class="dk-chip-group">
          <DkBadge v-if="row.pendingReview" tone="warning" icon="clock" size="sm">
            {{ t('identity.users.pendingReview') }}
          </DkBadge>
          <DkBadge v-if="row.lifecycle?.state === 'memorialized'" tone="info" icon="heart" size="sm">
            {{ t('identity.memorial.badgeMemorialized') }}
          </DkBadge>
          <DkBadge v-if="isBlockedView" tone="danger" icon="shield-alert" size="sm">
            {{ t('identity.users.restrictedBadge') }}
          </DkBadge>
          <DkBadge
            v-if="!row.pendingReview && row.lifecycle?.state !== 'memorialized' && !isBlockedView"
            tone="success"
            size="sm"
          >
            {{ t('identity.users.normalBadge') }}
          </DkBadge>
        </div>
      </template>

      <template #cell-updatedAt="{ row }">
        <span class="dk-muted-date">{{ formatDateTime(row.updatedAt || row.createdAt) }}</span>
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

    <UserDetailDrawer
      :open="drawerOpen"
      :uid="selectedUid"
      :initial-user="selectedUserSnapshot"
      @update:open="onDrawerOpenChange"
      @mutated="handleMutated"
    />
  </div>
</template>

<style scoped>
.dk-identity-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-uid-cell {
  font-weight: 600;
  color: var(--md-sys-color-primary);
}

.dk-user-cell {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.25;
}

.dk-user-cell__primary {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-user-cell__secondary {
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-chip-group {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
}

.dk-muted-dash,
.dk-muted-date {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
