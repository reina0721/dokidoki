<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminAssetPreview, AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkSelect,
  DkStageTransition,
  DkTabs,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, reactive, ref } from 'vue'
import type {
  OfficialVerificationData,
  VerificationApplication,
  VerificationApplicationStatus,
  VerificationTier,
} from '../../api/identityApi.ts'
import {
  useActiveVerificationsPagedQuery,
  useIdentityApi,
  useVerificationApplicationsPagedQuery,
} from '../../composables/useIdentityQueries.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useIdentityApi()

const canWrite = computed(() => can({ allOf: ['admin.verifications.write'] }))

const table = useUrlTableState({
  pageSize: 20,
  filters: {
    tab: 'applications',
    status: 'pending',
    tier: '',
  },
})

const viewTabs = computed<DkTabItem[]>(() => [
  { id: 'applications', label: t('identity.badges.tabApplications'), icon: 'clock' },
  { id: 'holders', label: t('identity.badges.tabHolders'), icon: 'award' },
])

const activeTab = computed({
  get: () => (table.state.filters.tab === 'holders' ? 'holders' : 'applications'),
  set: (v: string) => {
    table.state.filters.tab = v === 'holders' ? 'holders' : 'applications'
    table.state.page = 1
  },
})

const statusTabs = computed<DkTabItem[]>(() => [
  { id: 'pending', label: t('identity.badges.statusPending'), icon: 'clock' },
  { id: 'approved', label: t('identity.badges.statusApproved'), icon: 'check-circle' },
  { id: 'rejected', label: t('identity.badges.statusRejected'), icon: 'x' },
  { id: 'all', label: t('identity.badges.statusAll'), icon: 'layers' },
])

const statusFilter = computed<VerificationApplicationStatus | ''>(() => {
  const s = table.state.filters.status
  if (s === 'pending' || s === 'approved' || s === 'rejected') return s
  return ''
})

const tierFilter = computed<VerificationTier | ''>({
  get: () => {
    const v = table.state.filters.tier
    if (v === 'creator_yellow' || v === 'organization_blue' || v === 'domain_expert') return v
    return ''
  },
  set: (v) => {
    table.state.filters.tier = v
    table.state.page = 1
  },
})

const appsQ = useVerificationApplicationsPagedQuery({
  status: statusFilter,
  tier: tierFilter,
  q: () => table.state.q,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: () => activeTab.value === 'applications',
})

const holdersQ = useActiveVerificationsPagedQuery({
  tier: tierFilter,
  q: () => table.state.q,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: () => activeTab.value === 'holders',
})

const tierOptions = computed<DkSelectOption[]>(() => [
  { value: 'creator_yellow', label: t('identity.badges.tierCreatorYellow') },
  { value: 'organization_blue', label: t('identity.badges.tierOrgBlue') },
  { value: 'domain_expert', label: t('identity.badges.tierDomainExpert') },
])

const tierFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('identity.badges.allTiers') },
  ...tierOptions.value,
])

function tierLabel(tier: VerificationTier): string {
  switch (tier) {
    case 'creator_yellow':
      return t('identity.badges.tierCreatorYellow')
    case 'organization_blue':
      return t('identity.badges.tierOrgBlue')
    default:
      return t('identity.badges.tierDomainExpert')
  }
}

function tierTone(tier: VerificationTier): 'warning' | 'info' | 'primary' {
  switch (tier) {
    case 'creator_yellow':
      return 'warning'
    case 'organization_blue':
      return 'info'
    default:
      return 'primary'
  }
}

function statusTone(status: VerificationApplicationStatus): 'warning' | 'success' | 'danger' {
  if (status === 'approved') return 'success'
  if (status === 'rejected') return 'danger'
  return 'warning'
}

const appColumns = computed<DkTableColumn<VerificationApplication>[]>(() => [
  { key: 'uid', label: t('identity.users.colUid'), width: '96px' },
  { key: 'tier', label: t('identity.badges.colTier'), width: '165px' },
  { key: 'title', label: t('identity.badges.colTitle'), minWidth: '200px' },
  { key: 'status', label: t('identity.badges.colStatus'), width: '120px' },
  { key: 'createdAt', label: t('identity.users.colCreated'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '110px', align: 'right' },
])

const holderColumns = computed<DkTableColumn<OfficialVerificationData>[]>(() => [
  { key: 'uid', label: t('identity.users.colUid'), width: '96px' },
  { key: 'tier', label: t('identity.badges.colTier'), width: '165px' },
  { key: 'title', label: t('identity.badges.colTitle'), minWidth: '200px' },
  { key: 'grantedAt', label: t('identity.badges.colGrantedAt'), width: '165px' },
  { key: 'expiresAt', label: t('identity.badges.colExpiresAt'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '160px', align: 'right' },
])

// --- Application Review Drawer ---
const reviewDrawerOpen = ref(false)
const activeApp = ref<VerificationApplication | null>(null)
const reviewNote = ref('')
const approveExpiresLocal = ref('')
const decisionSubmitting = ref(false)

function openReviewDrawer(app: VerificationApplication) {
  activeApp.value = app
  reviewNote.value = app.reviewNote ?? ''
  approveExpiresLocal.value = ''
  reviewDrawerOpen.value = true
}

function parseOptionalDatetimeToRfc3339(localVal: string): string | undefined {
  const trimmed = localVal.trim()
  if (!trimmed) return undefined
  const parsed = new Date(trimmed)
  if (Number.isNaN(parsed.getTime())) return undefined
  return parsed.toISOString()
}

async function approveActiveApplication() {
  const app = activeApp.value
  if (!app) return
  decisionSubmitting.value = true
  try {
    const res = await api.approveVerificationApplication(app.applicationId, {
      reviewNote: reviewNote.value.trim() || undefined,
      expiresAt: parseOptionalDatetimeToRfc3339(approveExpiresLocal.value),
    })
    activeApp.value = res.application
    toast.success(t('identity.badges.approveSuccess', { uid: app.uid }))
    reviewDrawerOpen.value = false
    void appsQ.refetch()
    void holdersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.badges.approveFailed'))
  } finally {
    decisionSubmitting.value = false
  }
}

async function rejectActiveApplication() {
  const app = activeApp.value
  if (!app) return
  decisionSubmitting.value = true
  try {
    const res = await api.rejectVerificationApplication(app.applicationId, {
      reviewNote: reviewNote.value.trim() || undefined,
    })
    activeApp.value = res
    toast.success(t('identity.badges.rejectSuccess', { uid: app.uid }))
    reviewDrawerOpen.value = false
    void appsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.badges.rejectFailed'))
  } finally {
    decisionSubmitting.value = false
  }
}

// --- Direct Grant / Update Verification Dialog (AdminUserPicker) ---
const grantOpen = ref(false)
const grantSubmitting = ref(false)
const grantForm = reactive({
  uid: null as number | null,
  tier: 'creator_yellow' as VerificationTier,
  title: '',
  category: '',
  expiresLocal: '',
})

async function submitDirectGrant() {
  const uid = grantForm.uid
  if (!uid || uid <= 0) {
    toast.warning(t('identity.common.invalidUid'))
    return
  }
  if (!grantForm.title.trim()) return

  grantSubmitting.value = true
  try {
    await api.grantUserVerification(uid, {
      tier: grantForm.tier,
      title: grantForm.title.trim(),
      category: grantForm.category.trim() || undefined,
      expiresAt: parseOptionalDatetimeToRfc3339(grantForm.expiresLocal),
    })
    toast.success(t('identity.badges.grantSuccess', { uid }))
    grantOpen.value = false
    grantForm.uid = null
    grantForm.title = ''
    grantForm.category = ''
    grantForm.expiresLocal = ''
    void holdersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.badges.grantFailed'))
  } finally {
    grantSubmitting.value = false
  }
}

// --- Revoke Verification (inline from Holders table OR via picker dialog) ---
const revokeOpen = ref(false)
const revokeTargetUid = ref<number | null>(null)
const revokeLockedUid = ref(false)
const revokeSubmitting = ref(false)

function openDirectRevokeDialog() {
  revokeTargetUid.value = null
  revokeLockedUid.value = false
  revokeOpen.value = true
}

function promptRevokeHolder(holder: OfficialVerificationData) {
  revokeTargetUid.value = holder.uid
  revokeLockedUid.value = true
  revokeOpen.value = true
}

async function confirmDirectRevoke() {
  const uid = revokeTargetUid.value
  if (!uid || uid <= 0) {
    toast.warning(t('identity.common.invalidUid'))
    return
  }
  revokeSubmitting.value = true
  try {
    await api.revokeUserVerification(uid)
    toast.success(t('identity.badges.revokeSuccess', { uid }))
    revokeOpen.value = false
    revokeTargetUid.value = null
    void holdersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.badges.revokeFailed'))
  } finally {
    revokeSubmitting.value = false
  }
}
</script>

<template>
  <DkWorkPage class="dk-badges-page" :title="t('identity.badges.title')" :description="t('identity.badges.subtitle')">
    <template #actions>
      <div v-if="canWrite" class="dk-page-actions">
        <DkButton variant="tonal" size="sm" icon="user-x" @click="openDirectRevokeDialog">
          {{ t('identity.badges.revokeDirect') }}
        </DkButton>
        <DkButton variant="filled" size="sm" icon="award" @click="grantOpen = true">
          {{ t('identity.badges.grantDirect') }}
        </DkButton>
      </div>
    </template>

    <DkTabs v-model="activeTab" :items="viewTabs" :label="t('identity.badges.title')" />

    <DkStageTransition :stage-key="activeTab" :order="viewTabs.map(t => t.id)">
      <!-- TAB 1: Verification Applications Queue -->
      <template v-if="activeTab === 'applications'">
        <div class="dk-sub-tabs">
          <DkTabs
            :model-value="table.state.filters.status || 'all'"
            :items="statusTabs"
            :label="t('identity.badges.colStatus')"
            @update:model-value="s => { table.state.filters.status = s; table.state.page = 1 }"
          />
        </div>

        <DkDataTable
          :rows="appsQ.data.value?.items ?? []"
          :columns="appColumns"
          row-key="applicationId"
          :loading="appsQ.isFetching.value"
          :stale="appsQ.isPlaceholderData.value"
          :failed="appsQ.isError.value"
          @retry="appsQ.refetch()"
          :active-key="activeApp?.applicationId ?? null"
          :page-meta="appsQ.data.value ? { page: appsQ.data.value.page, pageSize: appsQ.data.value.pageSize, total: appsQ.data.value.total, hasMore: appsQ.data.value.hasMore } : null"
          :page="table.state.page"
          :page-size="table.state.pageSize"
          :empty-title="t('identity.badges.emptyTitle')"
          :empty-description="t('identity.badges.emptyDesc')"
          :row-action-label="t('identity.badges.reviewAction')"
          @row-click="openReviewDrawer"
          @update:page="p => { table.state.page = p }"
          @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="table.state.q"
              :search-placeholder="t('identity.badges.searchPlaceholder')"
              :show-reset="Boolean(table.state.q || tierFilter)"
              :loading="appsQ.isFetching.value"
              :reset-label="t('identity.common.reset')"
              :refresh-label="t('identity.common.refresh')"
              @reset="() => { table.state.q = ''; tierFilter = '' }"
              @refresh="appsQ.refetch()"
            >
              <DkSelect v-model="tierFilter" :options="tierFilterOptions" class="dk-tier-select" />
            </DkFilterBar>
          </template>
          <template #cell-uid="{ row }">
            <span class="dk-tabular dk-uid-link">#{{ row.uid }}</span>
          </template>

          <template #cell-tier="{ row }">
            <DkBadge :tone="tierTone(row.tier)" icon="award" size="sm">
              {{ tierLabel(row.tier) }}
            </DkBadge>
          </template>

          <template #cell-title="{ row }">
            <div class="dk-title-cell">
              <strong>{{ row.title }}</strong>
              <span v-if="row.category" class="dk-muted-copy">{{ row.category }}</span>
            </div>
          </template>

          <template #cell-status="{ row }">
            <DkBadge :tone="statusTone(row.status)" size="sm">
              {{ te(null, row.status) }}
            </DkBadge>
          </template>

          <template #cell-createdAt="{ row }">
            <span class="dk-muted-copy">{{ formatDateTime(row.createdAt) }}</span>
          </template>

          <template #cell-actions="{ row }">
            <DkButton variant="text" size="sm" icon="eye" @click.stop="openReviewDrawer(row)">
              {{ t('identity.badges.reviewAction') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Active Verified Holders -->
      <template v-else>
        <DkDataTable
          :rows="holdersQ.data.value?.items ?? []"
          :columns="holderColumns"
          row-key="accountId"
          :loading="holdersQ.isFetching.value"
          :stale="holdersQ.isPlaceholderData.value"
          :failed="holdersQ.isError.value"
          @retry="holdersQ.refetch()"
          :page-meta="holdersQ.data.value ? { page: holdersQ.data.value.page, pageSize: holdersQ.data.value.pageSize, total: holdersQ.data.value.total, hasMore: holdersQ.data.value.hasMore } : null"
          :page="table.state.page"
          :page-size="table.state.pageSize"
          :empty-title="t('identity.badges.holdersEmpty')"
          :empty-description="t('identity.badges.holdersEmptyDesc')"
          @update:page="p => { table.state.page = p }"
          @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="table.state.q"
              :search-placeholder="t('identity.badges.searchPlaceholder')"
              :show-reset="Boolean(table.state.q || tierFilter)"
              :loading="holdersQ.isFetching.value"
              :reset-label="t('identity.common.reset')"
              :refresh-label="t('identity.common.refresh')"
              @reset="() => { table.state.q = ''; tierFilter = '' }"
              @refresh="holdersQ.refetch()"
            >
              <DkSelect v-model="tierFilter" :options="tierFilterOptions" class="dk-tier-select" />
            </DkFilterBar>
          </template>

          <template #cell-uid="{ row }">
            <DkButton
              variant="text"
              size="sm"
              @click.stop="navigateToEntity({ kind: 'account', uid: row.uid, accountId: row.accountId })"
            >
              #{{ row.uid }}
            </DkButton>
          </template>

          <template #cell-tier="{ row }">
            <DkBadge :tone="tierTone(row.tier)" icon="award" size="sm">
              {{ tierLabel(row.tier) }}
            </DkBadge>
          </template>

          <template #cell-title="{ row }">
            <div class="dk-title-cell">
              <strong>{{ row.title }}</strong>
              <span v-if="row.category" class="dk-muted-copy">{{ row.category }}</span>
            </div>
          </template>

          <template #cell-grantedAt="{ row }">
            <span class="dk-muted-copy">{{ formatDateTime(row.grantedAt) }}</span>
          </template>

          <template #cell-expiresAt="{ row }">
            <DkText v-if="row.expiresAt" variant="caption" tone="muted" tabular>
              {{ formatDateTime(row.expiresAt) }}
            </DkText>
            <DkBadge v-else tone="success" size="sm">{{ t('identity.badges.permanentLabel') }}</DkBadge>
          </template>

          <template #cell-actions="{ row }">
            <div class="dk-page-actions">
              <DkButton
                variant="text"
                size="sm"
                icon="external-link"
                @click.stop="navigateToEntity({ kind: 'account', uid: row.uid, accountId: row.accountId })"
              >
                {{ t('identity.users.inspect') }}
              </DkButton>
              <DkButton
                v-if="canWrite"
                variant="text"
                size="sm"
                icon="trash"
                @click.stop="promptRevokeHolder(row)"
              >
                {{ t('identity.badges.revokeConfirm') }}
              </DkButton>
            </div>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- Application Review Drawer (with real AdminAssetPreview) -->
    <DkDrawer
      v-model:open="reviewDrawerOpen"
      :title="activeApp ? `${activeApp.title} (UID ${activeApp.uid})` : t('identity.badges.reviewDrawerTitle')"
      :subtitle="activeApp?.applicationId"
      width="lg"
    >
      <template #header-actions>
        <DkButton
          v-if="activeApp"
          variant="text"
          size="sm"
          icon="external-link"
          @click="navigateToEntity({ kind: 'account', uid: activeApp.uid, accountId: activeApp.accountId })"
        >
          {{ t('identity.rbac.openUserDrawer') }}
        </DkButton>
      </template>

      <div v-if="activeApp" class="dk-review-stack">
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-tonal-stack">
            <DkTonalRow>
              <span>{{ t('identity.badges.colTier') }}</span>
              <DkBadge :tone="tierTone(activeApp.tier)" icon="award" size="sm">
                {{ tierLabel(activeApp.tier) }}
              </DkBadge>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('identity.badges.colStatus') }}</span>
              <DkBadge :tone="statusTone(activeApp.status)" size="sm">
                {{ te(null, activeApp.status) }}
              </DkBadge>
            </DkTonalRow>
            <DkTonalRow v-if="activeApp.category">
              <span>{{ t('identity.rbac.colCategory') }}</span>
              <span>{{ activeApp.category }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('identity.users.colCreated') }}</span>
              <span>{{ formatDateTime(activeApp.createdAt) }}</span>
            </DkTonalRow>
            <DkTonalRow v-if="activeApp.reviewedAt">
              <span>{{ t('identity.badges.reviewedAt') }}</span>
              <span>{{ formatDateTime(activeApp.reviewedAt) }}</span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard padding="md">
          <h3 class="dk-sub-title">{{ t('identity.badges.evidenceTitle') }}</h3>
          <p class="dk-evidence-note">{{ activeApp.evidenceNote }}</p>
          <div v-if="activeApp.evidenceAssetKeys.length > 0" class="dk-asset-keys">
            <span class="dk-muted-copy">{{ t('identity.badges.evidenceAssets') }}</span>
            <AdminAssetPreview :assets="activeApp.evidenceAssetKeys" />
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="activeApp.status === 'pending' && canWrite" padding="md">
          <h3 class="dk-sub-title">{{ t('identity.badges.decisionTitle') }}</h3>
          <div class="dk-dialog-form">
            <DkField
              v-model="reviewNote"
              type="textarea"
              :rows="3"
              :label="t('identity.badges.reviewNote')"
              :placeholder="t('identity.badges.reviewNotePlaceholder')"
              :maxlength="1000"
            />
            <DkField
              v-model="approveExpiresLocal"
              type="datetime-local"
              :label="t('identity.badges.expiresAtOptional')"
              :supporting-text="t('identity.badges.expiresAtHint')"
            />
          </div>
          <div class="dk-decision-actions">
            <DkButton
              variant="danger"
              icon="x"
              :loading="decisionSubmitting"
              @click="rejectActiveApplication"
            >
              {{ t('identity.badges.rejectAction') }}
            </DkButton>
            <DkButton
              variant="filled"
              icon="check"
              :loading="decisionSubmitting"
              @click="approveActiveApplication"
            >
              {{ t('identity.badges.approveAction') }}
            </DkButton>
          </div>
        </DkElevatedCard>
      </div>
    </DkDrawer>

    <!-- Direct Grant Dialog (AdminUserPicker) -->
    <DkDialog v-model:open="grantOpen" :title="t('identity.badges.grantDirect')" size="md">
      <div class="dk-dialog-form">
        <AdminUserPicker v-model="grantForm.uid" :label="t('identity.rbac.pickUserLabel')" />
        <DkSelect v-model="grantForm.tier" :label="t('identity.badges.colTier')" :options="tierOptions" />
        <DkField v-model="grantForm.title" :label="t('identity.badges.colTitle')" :required="true" :maxlength="100" />
        <DkField v-model="grantForm.category" :label="t('identity.rbac.colCategory')" :maxlength="64" />
        <DkField
          v-model="grantForm.expiresLocal"
          type="datetime-local"
          :label="t('identity.badges.expiresAtOptional')"
          :supporting-text="t('identity.badges.expiresAtHint')"
        />
      </div>
      <template #footer>
        <DkButton variant="text" @click="grantOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :disabled="!grantForm.uid || !grantForm.title.trim()"
          :loading="grantSubmitting"
          @click="submitDirectGrant"
        >
          {{ t('identity.badges.grantConfirm') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Direct Revoke Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="revokeOpen"
      :title="t('identity.badges.revokeDirect')"
      :impact-summary="revokeLockedUid && revokeTargetUid ? t('identity.badges.revokeHolderImpact', { uid: revokeTargetUid }) : t('identity.badges.revokeImpact')"
      :require-reason="false"
      :confirm-label="t('identity.badges.revokeConfirm')"
      :cancel-label="t('identity.common.cancel')"
      :loading="revokeSubmitting"
      @confirm="confirmDirectRevoke"
    >
      <AdminUserPicker
        v-if="!revokeLockedUid"
        v-model="revokeTargetUid"
        :label="t('identity.rbac.pickUserLabel')"
      />
    </DkConfirmDangerDialog>
  </DkWorkPage>
</template>

<style scoped>
.dk-sub-tabs {
  margin-bottom: 12px;
}

.dk-tier-select {
  min-width: 165px;
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-uid-link {
  font-weight: 600;
  color: var(--md-sys-color-primary);
}

.dk-title-cell {
  display: flex;
  flex-direction: column;
  line-height: 1.25;
}

.dk-muted-copy {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-review-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-tonal-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-sub-title {
  margin: 0 0 10px;
  font-size: var(--dk-text-subhead);
  font-weight: var(--dk-weight-semibold);
}

.dk-evidence-note {
  margin: 0;
  font-size: var(--dk-text-base);
  line-height: var(--dk-leading-relaxed);
  white-space: pre-wrap;
}

.dk-asset-keys {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-dialog-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-decision-actions {
  margin-top: 14px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
