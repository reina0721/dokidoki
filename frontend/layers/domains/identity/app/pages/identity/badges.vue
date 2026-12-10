<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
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
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, reactive, ref } from 'vue'
import type {
  VerificationApplication,
  VerificationApplicationStatus,
  VerificationTier,
} from '../../api/identityApi.ts'
import {
  useIdentityApi,
  useVerificationApplicationsPagedQuery,
} from '../../composables/useIdentityQueries.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useIdentityApi()

const canWrite = computed(() => can({ allOf: ['admin.verifications.write'] }))

const table = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'pending',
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

const appsQ = useVerificationApplicationsPagedQuery({
  status: statusFilter,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
})

const filteredRows = computed<VerificationApplication[]>(() => {
  const items = [...(appsQ.data.value?.items ?? [])]
  const q = table.state.q.trim().toLowerCase()
  if (!q) return items
  return items.filter(
    a =>
      String(a.uid).includes(q) ||
      a.title.toLowerCase().includes(q) ||
      (a.category?.toLowerCase().includes(q) ?? false) ||
      a.applicationId.toLowerCase().includes(q),
  )
})

const pageMeta = computed(() => {
  const data = appsQ.data.value
  if (!data) return null
  return {
    page: data.page,
    pageSize: data.pageSize,
    total: data.total,
    hasMore: data.hasMore,
  }
})

const tierOptions = computed<DkSelectOption[]>(() => [
  { value: 'creator_yellow', label: t('identity.badges.tierCreatorYellow') },
  { value: 'organization_blue', label: t('identity.badges.tierOrgBlue') },
  { value: 'domain_expert', label: t('identity.badges.tierDomainExpert') },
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

const columns = computed<DkTableColumn<VerificationApplication>[]>(() => [
  { key: 'uid', label: t('identity.users.colUid'), width: '96px' },
  { key: 'tier', label: t('identity.badges.colTier'), width: '165px' },
  { key: 'title', label: t('identity.badges.colTitle'), minWidth: '200px' },
  { key: 'status', label: t('identity.badges.colStatus'), width: '120px' },
  { key: 'createdAt', label: t('identity.users.colCreated'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '110px', align: 'right' },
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

// --- Direct Grant / Update Verification Dialog ---
const grantOpen = ref(false)
const grantSubmitting = ref(false)
const grantForm = reactive({
  uid: '',
  tier: 'creator_yellow' as VerificationTier,
  title: '',
  category: '',
  expiresLocal: '',
})

async function submitDirectGrant() {
  const uid = Number.parseInt(grantForm.uid.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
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
    grantForm.uid = ''
    grantForm.title = ''
    grantForm.category = ''
    grantForm.expiresLocal = ''
  } catch (err) {
    reportApiErrorToast(err, t('identity.badges.grantFailed'))
  } finally {
    grantSubmitting.value = false
  }
}

// --- Direct Revoke Verification Dialog ---
const revokeOpen = ref(false)
const revokeUid = ref('')
const revokeSubmitting = ref(false)

async function confirmDirectRevoke() {
  const uid = Number.parseInt(revokeUid.value.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('identity.common.invalidUid'))
    return
  }
  revokeSubmitting.value = true
  try {
    await api.revokeUserVerification(uid)
    toast.success(t('identity.badges.revokeSuccess', { uid }))
    revokeOpen.value = false
    revokeUid.value = ''
  } catch (err) {
    reportApiErrorToast(err, t('identity.badges.revokeFailed'))
  } finally {
    revokeSubmitting.value = false
  }
}
</script>

<template>
  <div class="dk-badges-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('identity.badges.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('identity.badges.subtitle') }}</p>
      </div>
      <div v-if="canWrite" class="dk-page-actions">
        <DkButton variant="tonal" size="sm" icon="user-x" @click="revokeOpen = true">
          {{ t('identity.badges.revokeDirect') }}
        </DkButton>
        <DkButton variant="filled" size="sm" icon="award" @click="grantOpen = true">
          {{ t('identity.badges.grantDirect') }}
        </DkButton>
      </div>
    </header>

    <DkTabs
      :model-value="table.state.filters.status || 'all'"
      :items="statusTabs"
      @update:model-value="s => { table.state.filters.status = s; table.state.page = 1 }"
    />

    <DkFilterBar
      v-model:search="table.state.q"
      :search-placeholder="t('identity.badges.searchPlaceholder')"
      :show-reset="Boolean(table.state.q)"
      :loading="appsQ.isFetching.value"
      :reset-label="t('identity.common.reset')"
      :refresh-label="t('identity.common.refresh')"
      @reset="table.state.q = ''"
      @refresh="appsQ.refetch()"
    />

    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="applicationId"
      :loading="appsQ.isLoading.value"
      :active-key="activeApp?.applicationId ?? null"
      :page-meta="pageMeta"
      :page="table.state.page"
      :page-size="table.state.pageSize"
      :empty-title="t('identity.badges.emptyTitle')"
      :empty-description="t('identity.badges.emptyDesc')"
      :row-action-label="t('identity.badges.reviewAction')"
      @row-click="openReviewDrawer"
      @update:page="p => { table.state.page = p }"
      @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
    >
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
          {{ row.status }}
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

    <!-- Application Review Drawer -->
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
                {{ activeApp.status }}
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
            <DkTonalRow v-for="asset in activeApp.evidenceAssetKeys" :key="asset">
              <code class="dk-asset-code">{{ asset }}</code>
            </DkTonalRow>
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

    <!-- Direct Grant Dialog -->
    <DkDialog v-model:open="grantOpen" :title="t('identity.badges.grantDirect')" size="md">
      <div class="dk-dialog-form">
        <DkField v-model="grantForm.uid" type="number" :label="t('identity.users.colUid')" :required="true" />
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
          :disabled="!grantForm.uid.trim() || !grantForm.title.trim()"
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
      :impact-summary="t('identity.badges.revokeImpact')"
      :require-reason="false"
      :confirm-label="t('identity.badges.revokeConfirm')"
      :cancel-label="t('identity.common.cancel')"
      :loading="revokeSubmitting"
      @confirm="confirmDirectRevoke"
    >
      <DkField
        v-model="revokeUid"
        type="number"
        :label="t('identity.users.colUid')"
        :placeholder="t('identity.rbac.lookupUidPlaceholder')"
        :required="true"
      />
    </DkConfirmDangerDialog>
  </div>
</template>

<style scoped>
.dk-badges-page {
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
  font-size: 12px;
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
  font-size: 14px;
  font-weight: 600;
}

.dk-evidence-note {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.6;
  white-space: pre-wrap;
}

.dk-asset-keys {
  margin-top: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dk-asset-code {
  font-size: 12px;
  word-break: break-all;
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
