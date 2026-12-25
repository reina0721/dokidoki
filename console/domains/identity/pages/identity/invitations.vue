<script setup lang="ts">
import { isApiError } from '~/sdk'
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkAnimatedList,
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkIcon,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkTabs,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, ref } from 'vue'
import {
  normalizeInvitationCode,
  type AdminInvitationAssignee,
  type AdminInvitationListItem,
  type AdminInvitationStatusFilter,
  type IssuedInvitationData,
} from '../../api/identityApi.ts'
import {
  useAdminInvitationsPagedQuery,
  useIdentityApi,
} from '../../composables/useIdentityQueries.ts'

type LookupResult =
  | { kind: 'claimed'; data: AdminInvitationAssignee; available: boolean | null }
  | { kind: 'unclaimed'; code: string; available: boolean | null }
  | { kind: 'not_found'; code: string }

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useIdentityApi()

const canRead = computed(() => can({ allOf: ['admin.invitations.read'] }))
const canWrite = computed(() => can({ allOf: ['admin.invitations.write'] }))

const table = useUrlTableState({
  pageSize: 20,
  filters: {
    tab: 'directory',
    status: 'all',
  },
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'directory', label: t('identity.invitations.tabDirectory'), icon: 'ticket' },
  { id: 'lookup', label: t('identity.invitations.tabLookup'), icon: 'search' },
])

const activeTab = computed({
  get: () => (table.state.filters.tab === 'lookup' ? 'lookup' : 'directory'),
  set: (v: string) => {
    table.state.filters.tab = v === 'lookup' ? 'lookup' : 'directory'
  },
})

const statusFilter = computed<AdminInvitationStatusFilter>({
  get: () => {
    const s = table.state.filters.status
    if (s === 'available' || s === 'used' || s === 'disabled') return s
    return 'all'
  },
  set: (v) => {
    table.state.filters.status = v
    table.state.page = 1
  },
})

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('identity.invitations.statusAll') },
  { value: 'available', label: t('identity.invitations.statusAvailable') },
  { value: 'used', label: t('identity.invitations.statusUsed') },
  { value: 'disabled', label: t('identity.invitations.statusDisabled') },
])

const directoryQ = useAdminInvitationsPagedQuery({
  status: statusFilter,
  q: () => table.state.q,
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: () => canRead.value && activeTab.value === 'directory',
})

const directoryColumns = computed<DkTableColumn<AdminInvitationListItem>[]>(() => [
  { key: 'code', label: t('identity.invitations.colCode'), minWidth: '170px' },
  { key: 'status', label: t('identity.invitations.colStatus'), width: '120px' },
  { key: 'creatorUid', label: t('identity.invitations.colCreator'), width: '120px' },
  { key: 'assigneeUid', label: t('identity.invitations.colAssignee'), width: '140px' },
  { key: 'createdAt', label: t('identity.users.colCreated'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '130px', align: 'right' },
])

function statusTone(status: AdminInvitationListItem['status']): 'success' | 'primary' | 'neutral' {
  if (status === 'available') return 'success'
  if (status === 'used') return 'primary'
  return 'neutral'
}

function statusLabel(status: AdminInvitationListItem['status']): string {
  if (status === 'available') return t('identity.invitations.statusAvailable')
  if (status === 'used') return t('identity.invitations.statusUsed')
  return t('identity.invitations.statusDisabled')
}

// --- Batch Mint Dialog ---
const batchOpen = ref(false)
const batchCountInput = ref('10')
const batchSubmitting = ref(false)
const mintedBatch = ref<IssuedInvitationData[]>([])

function openBatchDialog() {
  batchCountInput.value = '10'
  mintedBatch.value = []
  batchOpen.value = true
}

const batchCountNum = computed(() => Number.parseInt(batchCountInput.value.trim(), 10))
const batchCountValid = computed(
  () => Number.isSafeInteger(batchCountNum.value) && batchCountNum.value >= 1 && batchCountNum.value <= 100,
)

async function submitBatchMint() {
  if (!batchCountValid.value) return
  batchSubmitting.value = true
  try {
    const issued = await api.batchCreateInvitations(batchCountNum.value)
    mintedBatch.value = issued
    toast.success(t('identity.invitations.batchMintSuccess', { count: issued.length }))
    void directoryQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.invitations.batchMintFailed'))
  } finally {
    batchSubmitting.value = false
  }
}

async function copyMintedCodes() {
  if (mintedBatch.value.length === 0 || typeof navigator === 'undefined' || !navigator.clipboard) return
  const text = mintedBatch.value.map(i => i.code).join('\n')
  try {
    await navigator.clipboard.writeText(text)
    toast.info(t('identity.common.copied'))
  } catch {
    // Ignore clipboard restrictions
  }
}

function downloadMintedCsv() {
  if (mintedBatch.value.length === 0 || typeof document === 'undefined') return
  const lines = ['code,createdAt', ...mintedBatch.value.map(i => `${i.code},${i.createdAt}`)]
  const blob = new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `dokidoki-invitations-${Date.now()}.csv`
  a.click()
  URL.revokeObjectURL(url)
}

async function copySingleCode(code: string) {
  if (typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(code)
    toast.info(t('identity.common.copied'))
  } catch {
    // Ignore clipboard restrictions
  }
}

// --- Single Code Lookup Tab ---
const codeInput = ref('')
const lookingUp = ref(false)
const hasLookedUp = ref(false)
const result = ref<LookupResult | null>(null)
const recentCodes = ref<string[]>([])

const revokeDialogOpen = ref(false)
const revokeTargetCode = ref('')
const revokeSubmitting = ref(false)

const codePattern = /^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$/
const normalizedInput = computed(() => normalizeInvitationCode(codeInput.value))
const inputValid = computed(() => codePattern.test(normalizedInput.value))

function recordRecent(code: string) {
  recentCodes.value = [code, ...recentCodes.value.filter(c => c !== code)].slice(0, 8)
}

let lookupRevision = 0
async function runLookup(rawCode?: string) {
  if (!canRead.value) return
  const code = normalizeInvitationCode(rawCode ?? codeInput.value)
  codeInput.value = code
  if (!codePattern.test(code)) {
    toast.warning(t('identity.invitations.invalidCodeHint'))
    return
  }

  const revision = ++lookupRevision
  lookingUp.value = true
  try {
    const availPromise = api
      .checkInvitationAvailability(code)
      .then(r => r.available)
      .catch(() => null)

    try {
      const [assignee, available] = await Promise.all([
        api.inspectAdminInvitation(code),
        availPromise,
      ])
      if (revision !== lookupRevision) return
      result.value = { kind: 'claimed', data: assignee, available }
      hasLookedUp.value = true
      recordRecent(code)
    } catch (err) {
      if (revision !== lookupRevision) return
      if (isApiError(err) && err.status === 409) {
        const available = await availPromise
        if (revision !== lookupRevision) return
        result.value = { kind: 'unclaimed', code, available }
        hasLookedUp.value = true
        recordRecent(code)
        return
      }
      if (isApiError(err) && err.status === 404) {
        result.value = { kind: 'not_found', code }
        hasLookedUp.value = true
        return
      }
      reportApiErrorToast(err, t('identity.invitations.lookupFailed'))
    }
  } finally {
    if (revision === lookupRevision) lookingUp.value = false
  }
}

function promptRevoke(code: string) {
  if (!canWrite.value) return
  const normalized = normalizeInvitationCode(code)
  if (!codePattern.test(normalized)) {
    toast.warning(t('identity.invitations.invalidCodeHint'))
    return
  }
  revokeTargetCode.value = normalized
  revokeDialogOpen.value = true
}

async function confirmRevoke() {
  const code = revokeTargetCode.value
  if (!canWrite.value || !code) return
  revokeSubmitting.value = true
  try {
    await api.disableAdminInvitation(code)
    toast.success(t('identity.invitations.revokeSuccess', { code }))
    revokeDialogOpen.value = false
    if (result.value) {
      if (result.value.kind === 'unclaimed' && result.value.code === code) {
        result.value = { kind: 'unclaimed', code, available: false }
      } else if (result.value.kind === 'claimed' && result.value.data.code === code) {
        result.value = { ...result.value, available: false }
      }
    }
    void directoryQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.invitations.revokeFailed'))
  } finally {
    revokeSubmitting.value = false
  }
}
</script>

<template>
  <DkWorkPage class="dk-invitations-page" :title="t('identity.invitations.title')" :description="t('identity.invitations.subtitle')">
    <template #actions>
      <DkButton
        v-if="canWrite"
        variant="filled"
        size="sm"
        icon="plus"
        @click="openBatchDialog"
      >
        {{ t('identity.invitations.batchMintAction') }}
      </DkButton>
    </template>

    <DkTabs v-model="activeTab" :items="tabs" :label="t('identity.invitations.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- TAB 1: Platform Invitation Directory -->
      <template v-if="activeTab === 'directory'">
        <DkDataTable
          :rows="directoryQ.data.value?.items ?? []"
          :columns="directoryColumns"
          row-key="invitationId"
          :loading="directoryQ.isFetching.value"
          :stale="directoryQ.isPlaceholderData.value"
          :failed="directoryQ.isError.value"
          @retry="directoryQ.refetch()"
          :page-meta="directoryQ.data.value ? { page: directoryQ.data.value.page, pageSize: directoryQ.data.value.pageSize, total: directoryQ.data.value.total, hasMore: directoryQ.data.value.hasMore } : null"
          :page="table.state.page"
          :page-size="table.state.pageSize"
          :empty-title="t('identity.invitations.directoryEmpty')"
          :empty-description="t('identity.invitations.directoryEmptyDesc')"
          @update:page="p => { table.state.page = p }"
          @update:page-size="ps => { table.state.pageSize = ps; table.state.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="table.state.q"
              :search-placeholder="t('identity.invitations.directorySearchPlaceholder')"
              :show-reset="Boolean(table.state.q || statusFilter !== 'all')"
              :loading="directoryQ.isFetching.value"
              :reset-label="t('identity.common.reset')"
              :refresh-label="t('identity.common.refresh')"
              @reset="() => { table.state.q = ''; statusFilter = 'all' }"
              @refresh="directoryQ.refetch()"
            >
              <DkSelect v-model="statusFilter" :options="statusOptions" class="dk-status-select" />
            </DkFilterBar>
          </template>

          <template #cell-code="{ row }">
            <DkStack direction="row" gap="xs" align="center">
              <DkText as="code" variant="mono">{{ row.code }}</DkText>
              <DkIconButton icon="copy" :label="t('identity.common.copy')" @click.stop="copySingleCode(row.code)" />
            </DkStack>
          </template>

          <template #cell-status="{ row }">
            <DkBadge :tone="statusTone(row.status)" size="sm">
              {{ statusLabel(row.status) }}
            </DkBadge>
          </template>

          <template #cell-creatorUid="{ row }">
            <DkButton
              variant="text"
              size="sm"
              @click.stop="navigateToEntity({ kind: 'account', uid: row.creatorUid })"
            >
              #{{ row.creatorUid }}
            </DkButton>
          </template>

          <template #cell-assigneeUid="{ row }">
            <DkButton
              v-if="row.assigneeUid"
              variant="text"
              size="sm"
              @click.stop="navigateToEntity({ kind: 'account', uid: row.assigneeUid, accountId: row.assigneeAccountId })"
            >
              #{{ row.assigneeUid }}
            </DkButton>
            <DkText v-else variant="caption" tone="muted">—</DkText>
          </template>

          <template #cell-createdAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
          </template>

          <template #cell-actions="{ row }">
            <DkButton
              v-if="canWrite && row.status === 'available'"
              variant="text"
              size="sm"
              icon="trash"
              @click.stop="promptRevoke(row.code)"
            >
              {{ t('identity.invitations.revokeAction') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Single Code Lookup & Verification -->
      <template v-else>
        <DkStack gap="md">
          <DkElevatedCard padding="lg">
            <DkStack gap="md">
              <div class="dk-lookup-bar">
                <DkField
                  v-model="codeInput"
                  :label="t('identity.invitations.codeLabel')"
                  placeholder="ABCD-EFGH-JKLM"
                  :supporting-text="t('identity.invitations.codeFormatHint')"
                  :error="codeInput.trim() && !inputValid ? t('identity.invitations.invalidCodeHint') : undefined"
                  @enter="runLookup()"
                />
                <div class="dk-lookup-actions">
                  <DkButton
                    v-if="canRead"
                    variant="filled"
                    icon="search"
                    :disabled="!inputValid"
                    :loading="lookingUp"
                    @click="runLookup()"
                  >
                    {{ t('identity.invitations.lookupAction') }}
                  </DkButton>
                  <DkButton
                    v-if="canWrite"
                    variant="danger"
                    icon="trash"
                    :disabled="!inputValid"
                    @click="promptRevoke(normalizedInput)"
                  >
                    {{ t('identity.invitations.revokeAction') }}
                  </DkButton>
                </div>
              </div>

              <DkStack v-if="recentCodes.length > 0" gap="sm">
                <DkText variant="caption" tone="muted">{{ t('identity.invitations.recentLookups') }}</DkText>
                <DkAnimatedList gap="sm">
                  <DkButton
                    v-for="code in recentCodes"
                    :key="code"
                    variant="tonal"
                    size="sm"
                    icon="ticket"
                    @click="runLookup(code)"
                  >
                    {{ code }}
                  </DkButton>
                </DkAnimatedList>
              </DkStack>
            </DkStack>
          </DkElevatedCard>

          <DkSection padding="lg">
            <DkAsyncBoundary
              :loading="lookingUp"
              :resolved="hasLookedUp"
              :has-data="Boolean(result)"
              :empty="!result"
              skeleton-variant="detail"
              :skeleton-lines="4"
              empty-icon="ticket"
              :empty-title="t('identity.invitations.emptyTitle')"
              :empty-description="t('identity.invitations.emptyDesc')"
            >
              <DkEmptyState
                v-if="result?.kind === 'not_found'"
                icon="alert-triangle"
                :title="t('identity.invitations.notFoundTitle')"
                :description="t('identity.invitations.notFoundDesc', { code: result.code })"
              />

              <DkStack v-else-if="result?.kind === 'unclaimed'" gap="sm">
                <DkStack direction="row" justify="between" align="center" wrap>
                  <DkStack direction="row" gap="sm" align="center">
                    <DkIcon name="ticket" :size="18" />
                    <code class="dk-result-code">{{ result.code }}</code>
                  </DkStack>
                  <DkBadge :tone="result.available ? 'success' : 'neutral'" size="md">
                    {{ result.available === null ? t('identity.invitations.stateUnknown') : result.available ? t('identity.invitations.stateAvailable') : t('identity.invitations.stateDisabled') }}
                  </DkBadge>
                </DkStack>

                <DkTonalRow>
                  <span>{{ t('identity.invitations.claimStatus') }}</span>
                  <DkBadge tone="info" size="sm">{{ t('identity.invitations.unclaimedBadge') }}</DkBadge>
                </DkTonalRow>

                <DkStack v-if="canWrite && result.available" direction="row" justify="end">
                  <DkButton variant="danger" icon="trash" @click="promptRevoke(result.code)">
                    {{ t('identity.invitations.revokeAction') }}
                  </DkButton>
                </DkStack>
              </DkStack>

              <DkStack v-else-if="result?.kind === 'claimed'" gap="sm">
                <DkStack direction="row" justify="between" align="center" wrap>
                  <DkStack direction="row" gap="sm" align="center">
                    <DkIcon name="ticket" :size="18" />
                    <code class="dk-result-code">{{ result.data.code }}</code>
                  </DkStack>
                  <DkBadge tone="primary" icon="user-check" size="md">
                    {{ t('identity.invitations.claimedBadge') }}
                  </DkBadge>
                </DkStack>

                <DkTonalRow>
                  <span>{{ t('identity.invitations.assigneeUid') }}</span>
                  <DkStack direction="row" gap="sm" align="center">
                    <strong class="dk-tabular">#{{ result.data.assigneeUid }}</strong>
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="external-link"
                      @click="navigateToEntity({ kind: 'account', uid: result.data.assigneeUid, accountId: result.data.assigneeAccountId })"
                    >
                      {{ t('identity.rbac.openUserDrawer') }}
                    </DkButton>
                  </DkStack>
                </DkTonalRow>

                <DkTonalRow>
                  <span>{{ t('identity.invitations.assigneeAccountId') }}</span>
                  <DkText as="code" variant="mono">{{ result.data.assigneeAccountId }}</DkText>
                </DkTonalRow>

                <DkTonalRow v-if="result.data.usedAt">
                  <span>{{ t('identity.invitations.usedAt') }}</span>
                  <DkText tabular>{{ formatDateTime(result.data.usedAt) }}</DkText>
                </DkTonalRow>

                <DkStack v-if="canWrite" direction="row" justify="end">
                  <DkButton variant="danger" icon="trash" @click="promptRevoke(result.data.code)">
                    {{ t('identity.invitations.revokeAction') }}
                  </DkButton>
                </DkStack>
              </DkStack>
            </DkAsyncBoundary>
          </DkSection>
        </DkStack>
      </template>
    </DkStageTransition>

    <!-- Batch Mint Dialog -->
    <DkDialog
      v-model:open="batchOpen"
      :title="t('identity.invitations.batchMintTitle')"
      :description="t('identity.invitations.batchMintDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="batchCountInput"
          type="number"
          :label="t('identity.invitations.batchCountLabel')"
          :required="true"
        />

        <DkElevatedCard v-if="mintedBatch.length > 0" padding="md" tone="low">
          <DkStack gap="sm">
            <DkStack direction="row" justify="between" align="center" wrap>
              <DkBadge tone="success" size="sm">{{ mintedBatch.length }}</DkBadge>
              <DkStack direction="row" gap="xs">
                <DkButton variant="tonal" size="sm" icon="copy" @click="copyMintedCodes">
                  {{ t('identity.invitations.copyAllCodes') }}
                </DkButton>
                <DkButton variant="tonal" size="sm" icon="download" @click="downloadMintedCsv">
                  {{ t('identity.invitations.exportCsv') }}
                </DkButton>
              </DkStack>
            </DkStack>
            <div class="dk-minted-list">
              <DkText v-for="item in mintedBatch" :key="item.invitationId" as="code" variant="mono">
                {{ item.code }}
              </DkText>
            </div>
          </DkStack>
        </DkElevatedCard>
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="batchOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="sparkles"
          :disabled="!batchCountValid"
          :loading="batchSubmitting"
          @click="submitBatchMint"
        >
          {{ t('identity.invitations.batchMintConfirm') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="revokeDialogOpen"
      :title="t('identity.invitations.revokeConfirmTitle')"
      :impact-summary="t('identity.invitations.revokeConfirmImpact', { code: revokeTargetCode })"
      :confirm-keyword="revokeTargetCode"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.invitations.revokeAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="revokeSubmitting"
      @confirm="confirmRevoke"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-status-select {
  min-width: 150px;
}

.dk-lookup-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--dk-space-3, 12px);
}

.dk-lookup-bar > :first-child {
  flex: 1 1 260px;
  max-width: 420px;
}

.dk-lookup-actions {
  display: flex;
  align-items: center;
  gap: var(--dk-space-2, 8px);
  padding-top: 21px;
}

.dk-result-code {
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-md);
  font-weight: var(--dk-weight-bold);
  letter-spacing: 0.04em;
}

.dk-minted-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 6px;
  max-height: 220px;
  overflow-y: auto;
}
</style>
