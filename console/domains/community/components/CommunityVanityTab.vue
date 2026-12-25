<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef, watch } from 'vue'
import type {
  VanityHandleProfile,
  VanityKind,
  VanitySkipPatternType,
  VanitySkipRule,
  VanityTier,
  VanityVaultEntry,
  VanityVaultStatus,
  VanityVoucher,
} from '../api/communityApi.ts'
import { parseCsvPositiveInts, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.vanity.manage'] }))

const kindOptions = computed<DkSelectOption[]>(() => [
  { value: 'uid', label: t('community.vanity.kind_uid') },
  { value: 'video_id', label: t('community.vanity.kind_video_id') },
])

const kindFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  ...kindOptions.value,
])

const tierOptions = computed<DkSelectOption[]>(() => [
  { value: 'legendary', label: t('community.vanity.tier_legendary') },
  { value: 'epic', label: t('community.vanity.tier_epic') },
  { value: 'rare', label: t('community.vanity.tier_rare') },
  { value: 'memorial', label: t('community.vanity.tier_memorial') },
  { value: 'standard', label: t('community.vanity.tier_standard') },
])

const tierFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  ...tierOptions.value,
])

const vaultStatusFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  { value: 'reserved', label: t('community.vanity.status_reserved') },
  { value: 'available', label: t('community.vanity.status_available') },
  { value: 'claimed', label: t('community.vanity.status_claimed') },
])

const patternOptions = computed<DkSelectOption[]>(() => [
  { value: 'range', label: t('community.vanity.pattern_range') },
  { value: 'repeating', label: t('community.vanity.pattern_repeating') },
  { value: 'sequential', label: t('community.vanity.pattern_sequential') },
  { value: 'palindrome', label: t('community.vanity.pattern_palindrome') },
  { value: 'suffix', label: t('community.vanity.pattern_suffix') },
  { value: 'memorial', label: t('community.vanity.pattern_memorial') },
])

// 1. Skip Rules (GET/PUT /api/v1/admin/vanity/skip-rules)
const skipKind = ref<VanityKind>('uid')
const skipRulesQ = useQuery({
  queryKey: ['community', 'vanity', 'skip-rules', skipKind],
  queryFn: ({ signal }) => api.listVanitySkipRules(skipKind.value, signal),
})

interface EditableSkipRule {
  patternType: VanitySkipPatternType
  start: string
  end: string
  suffix: string
  minDigits: string
  numbersCsv: string
  enabled: boolean
  note: string
}

const skipRows = ref<EditableSkipRule[]>([])
const savingSkip = ref(false)

watch(
  () => skipRulesQ.data.value,
  (list) => {
    if (!list) return
    skipRows.value = list.map(r => ({
      patternType: r.patternType,
      start: r.start !== undefined ? String(r.start) : '',
      end: r.end !== undefined ? String(r.end) : '',
      suffix: r.suffix ?? '',
      minDigits: r.minDigits !== undefined ? String(r.minDigits) : '',
      numbersCsv: (r.numbers ?? []).join(', '),
      enabled: r.enabled,
      note: r.note ?? '',
    }))
  },
  { immediate: true },
)

function addSkipRow() {
  skipRows.value.push({
    patternType: 'range',
    start: '1',
    end: '999',
    suffix: '',
    minDigits: '',
    numbersCsv: '',
    enabled: true,
    note: '',
  })
}

function removeSkipRow(idx: number) {
  skipRows.value.splice(idx, 1)
}

async function saveSkipRules() {
  savingSkip.value = true
  try {
    const rules: VanitySkipRule[] = skipRows.value.map(r => {
      const start = Number.parseInt(r.start.trim(), 10)
      const end = Number.parseInt(r.end.trim(), 10)
      const minDigits = Number.parseInt(r.minDigits.trim(), 10)
      const numbers = parseCsvPositiveInts(r.numbersCsv)
      return {
        kind: skipKind.value,
        patternType: r.patternType,
        start: Number.isSafeInteger(start) ? start : undefined,
        end: Number.isSafeInteger(end) ? end : undefined,
        suffix: r.suffix.trim() || undefined,
        minDigits: Number.isSafeInteger(minDigits) ? minDigits : undefined,
        numbers: numbers.length > 0 ? numbers : undefined,
        enabled: r.enabled,
        note: r.note.trim() || undefined,
      }
    })
    await api.replaceVanitySkipRules({ kind: skipKind.value, rules })
    toast.success(t('community.vanity.skipSaved'))
    await skipRulesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.skipSaveFailed'))
  } finally {
    savingSkip.value = false
  }
}

// 2. Vault Entries with Rendered Filters (GET/POST/DELETE /api/v1/admin/vanity/vault)
const { state: vaultTableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    kind: '' as VanityKind | '',
    status: '' as VanityVaultStatus | '',
    tier: '' as VanityTier | '',
  },
})
const vaultKind = toRef(vaultTableState.filters, 'kind')
const vaultStatus = toRef(vaultTableState.filters, 'status')
const vaultTier = toRef(vaultTableState.filters, 'tier')
const vaultPage = toRef(vaultTableState, 'page')

const vaultQ = useQuery({
  queryKey: ['community', 'vanity', 'vault', vaultKind, vaultStatus, vaultTier, vaultPage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listVanityVault(
      {
        kind: vaultKind.value,
        status: vaultStatus.value,
        tier: vaultTier.value,
        page: vaultPage.value,
        pageSize: 20,
      },
      signal,
    ),
})

const vaultColumns = computed<DkTableColumn<VanityVaultEntry>[]>(() => [
  { key: 'number', label: t('community.vanity.colNumber'), width: '130px' },
  { key: 'kind', label: t('community.vanity.colKind'), width: '100px' },
  { key: 'tier', label: t('community.vanity.colTier'), width: '110px' },
  { key: 'status', label: t('community.common.status'), width: '110px' },
  { key: 'note', label: t('community.vanity.colNote'), minWidth: '180px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '90px', align: 'right' },
])

const createVaultOpen = ref(false)
const vaultSaving = ref(false)
const vaultForm = reactive({
  kind: 'uid' as VanityKind,
  number: '',
  status: 'available' as VanityVaultStatus,
  tier: 'rare' as VanityTier,
  note: '',
})

const vaultStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'reserved', label: t('community.vanity.status_reserved') },
  { value: 'available', label: t('community.vanity.status_available') },
])

async function saveVaultEntry() {
  const num = Number.parseInt(vaultForm.number.trim(), 10)
  if (!Number.isSafeInteger(num) || num < 1) return
  vaultSaving.value = true
  try {
    await api.createVanityVaultEntry({
      kind: vaultForm.kind,
      number: num,
      status: vaultForm.status,
      tier: vaultForm.tier,
      note: vaultForm.note.trim() || undefined,
    })
    toast.success(t('community.vanity.vaultCreateSuccess'))
    createVaultOpen.value = false
    vaultForm.number = ''
    vaultForm.note = ''
    await vaultQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.vaultCreateFailed'))
  } finally {
    vaultSaving.value = false
  }
}

const deleteVaultOpen = ref(false)
const deleteVaultTarget = ref<VanityVaultEntry | null>(null)
const vaultDeleting = ref(false)

async function confirmDeleteVault() {
  if (!deleteVaultTarget.value) return
  vaultDeleting.value = true
  try {
    await api.deleteVanityVaultEntry(deleteVaultTarget.value.entryId)
    toast.success(t('community.vanity.vaultDeleteSuccess'))
    deleteVaultOpen.value = false
    deleteVaultTarget.value = null
    await vaultQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.vaultDeleteFailed'))
  } finally {
    vaultDeleting.value = false
  }
}

// 3. Vouchers Ledger & Issue / Revoke (GET/POST /api/v1/admin/vanity/vouchers, POST .../revoke)
const voucherStatusFilter = ref<'all' | 'active' | 'redeemed' | 'revoked'>('all')
const voucherSearch = ref('')
const voucherPage = ref(1)

const voucherStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'active', label: t('community.status.active') },
  { value: 'redeemed', label: t('community.vanity.voucherStatusRedeemed') },
  { value: 'revoked', label: t('community.vanity.voucherStatusRevoked') },
])

const vouchersQ = useQuery({
  queryKey: ['community', 'vanity', 'vouchers', voucherStatusFilter, voucherSearch, voucherPage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listVanityVouchers(
      {
        status: voucherStatusFilter.value,
        q: voucherSearch.value,
        page: voucherPage.value,
        pageSize: 20,
      },
      signal,
    ),
})

const voucherColumns = computed<DkTableColumn<VanityVoucher>[]>(() => [
  { key: 'voucherCode', label: t('community.vanity.colVoucherCode'), minWidth: '170px' },
  { key: 'target', label: t('community.vanity.colVoucherTarget'), width: '160px' },
  { key: 'status', label: t('community.common.status'), width: '110px' },
  { key: 'expiresAt', label: t('community.vanity.colExpiresAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '120px', align: 'right' },
])

const issueDialogOpen = ref(false)
const voucherForm = reactive({
  voucherCode: '',
  targetUid: '',
  ownerUid: null as number | null,
  tier: 'rare' as VanityTier,
  expiresInDays: '30',
  note: '',
})
const issuingVoucher = ref(false)
const issuedVoucher = ref<VanityVoucher | null>(null)

async function submitVoucher() {
  issuingVoucher.value = true
  try {
    const targetUid = Number.parseInt(voucherForm.targetUid.trim(), 10)
    const expiresInDays = Number.parseInt(voucherForm.expiresInDays.trim(), 10)
    issuedVoucher.value = await api.issueVanityVoucher({
      voucherCode: voucherForm.voucherCode.trim() || undefined,
      targetUid: Number.isSafeInteger(targetUid) && targetUid > 0 ? targetUid : undefined,
      ownerUid: voucherForm.ownerUid && voucherForm.ownerUid > 0 ? voucherForm.ownerUid : undefined,
      allowedTiers: [voucherForm.tier],
      expiresInDays: Number.isSafeInteger(expiresInDays) && expiresInDays > 0 ? expiresInDays : undefined,
      note: voucherForm.note.trim() || undefined,
    })
    toast.success(t('community.vanity.voucherIssued'))
    issueDialogOpen.value = false
    voucherForm.voucherCode = ''
    voucherForm.targetUid = ''
    voucherForm.ownerUid = null
    voucherForm.note = ''
    await vouchersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.voucherFailed'))
  } finally {
    issuingVoucher.value = false
  }
}

const revokeVoucherTarget = ref<VanityVoucher | null>(null)
const revokeVoucherOpen = ref(false)
const revokingVoucher = ref(false)

async function confirmRevokeVoucher() {
  if (!revokeVoucherTarget.value) return
  revokingVoucher.value = true
  try {
    await api.revokeVanityVoucher(revokeVoucherTarget.value.voucherCode)
    toast.success(t('community.vanity.voucherRevoked'))
    revokeVoucherOpen.value = false
    revokeVoucherTarget.value = null
    await vouchersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.voucherRevokeFailed'))
  } finally {
    revokingVoucher.value = false
  }
}

// 4. @handle Lookup & Force-Release (GET /api/v1/handles/{handle}, DELETE /api/v1/admin/vanity/handles/{handle})
const handleInput = ref('')
const lookingUpHandle = ref(false)
const resolvedHandle = ref<VanityHandleProfile | null>(null)
const releaseHandleOpen = ref(false)
const releasingHandle = ref(false)

async function lookupHandle() {
  const clean = handleInput.value.trim().replace(/^@+/, '')
  if (!clean) return
  lookingUpHandle.value = true
  try {
    resolvedHandle.value = await api.resolveVanityHandle(clean)
  } catch (err) {
    resolvedHandle.value = null
    reportApiErrorToast(err, t('community.vanity.handleLookupFailed'))
  } finally {
    lookingUpHandle.value = false
  }
}

async function confirmReleaseHandle() {
  const clean = (resolvedHandle.value?.handle || handleInput.value).trim().replace(/^@+/, '')
  if (!clean) return
  releasingHandle.value = true
  try {
    await api.releaseVanityHandle(clean)
    toast.success(t('community.vanity.handleReleased', { handle: clean }))
    releaseHandleOpen.value = false
    resolvedHandle.value = null
    handleInput.value = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.handleReleaseFailed'))
  } finally {
    releasingHandle.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Skip Rules Card -->
    <DkSection
      :title="t('community.vanity.skipTitle')"
      :description="t('community.vanity.skipDesc')"
      :busy="skipRulesQ.isFetching.value && skipRulesQ.data.value !== undefined"
    >
      <template #actions>
        <DkSelect v-model="skipKind" :options="kindOptions" />
        <template v-if="canManage">
          <DkButton variant="tonal" size="sm" icon="plus" @click="addSkipRow">
            {{ t('community.vanity.addRule') }}
          </DkButton>
          <DkButton variant="filled" size="sm" icon="check" :loading="savingSkip" @click="saveSkipRules">
            {{ t('community.common.save') }}
          </DkButton>
        </template>
      </template>

      <DkAsyncBoundary
        :loading="skipRulesQ.isFetching.value"
        :failed="skipRulesQ.isError.value"
        :resolved="skipRulesQ.data.value !== undefined"
        :has-data="skipRows.length > 0"
        :empty="skipRows.length === 0"
        :scope-key="skipKind"
        :show-progress="false"
        skeleton-variant="queue"
        :skeleton-lines="2"
        empty-icon="key-round"
        :empty-title="t('community.vanity.emptySkipRules')"
        @retry="skipRulesQ.refetch()"
      >
        <DkStack gap="sm">
          <DkTonalRow v-for="(rule, idx) in skipRows" :key="idx">
            <DkGrid min-item-width="140px" gap="sm" class="dk-flex-fill">
              <DkSelect v-model="rule.patternType" :label="t('community.vanity.patternType')" :options="patternOptions" />
              <DkField v-if="rule.patternType === 'range'" v-model="rule.start" type="number" :label="t('community.vanity.startNum')" />
              <DkField v-if="rule.patternType === 'range'" v-model="rule.end" type="number" :label="t('community.vanity.endNum')" />
              <DkField v-if="rule.patternType === 'suffix'" v-model="rule.suffix" :label="t('community.vanity.suffix')" />
              <DkField v-if="rule.patternType === 'memorial'" v-model="rule.numbersCsv" :label="t('community.vanity.numbersCsv')" />
              <DkField v-model="rule.note" :label="t('community.vanity.colNote')" />
              <DkSwitch v-model="rule.enabled" :label="t('community.common.enabled')" />
            </DkGrid>
            <DkIconButton v-if="canManage" icon="trash" :label="t('community.common.delete')" @click="removeSkipRow(idx)" />
          </DkTonalRow>
        </DkStack>
      </DkAsyncBoundary>
    </DkSection>

    <!-- Vault Card (Now With Full Filters) -->
    <DkSection
      :title="t('community.vanity.vaultTitle')"
      :description="t('community.vanity.vaultDesc')"
    >
      <DkDataTable
        :rows="vaultQ.data.value?.items ?? []"
        :columns="vaultColumns"
        row-key="entryId"
        :failed="vaultQ.isError.value"
        :loading="vaultQ.isFetching.value"
        :stale="vaultQ.isPlaceholderData.value"
        :page="vaultPage"
        :max-height="320"
        :page-meta="
          vaultQ.data.value
            ? {
              page: vaultQ.data.value.page,
              pageSize: vaultQ.data.value.pageSize,
              total: vaultQ.data.value.total,
              hasMore: vaultQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.vanity.emptyVault')"
        @retry="vaultQ.refetch()"
        @update:page="p => { vaultPage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            :show-search="false"
            :show-reset="Boolean(vaultKind || vaultStatus || vaultTier)"
            :loading="vaultQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { vaultKind = ''; vaultStatus = ''; vaultTier = ''; vaultPage = 1 }"
            @refresh="vaultQ.refetch()"
          >
            <DkSelect v-model="vaultKind" :label="t('community.vanity.colKind')" :options="kindFilterOptions" @update:model-value="vaultPage = 1" />
            <DkSelect v-model="vaultStatus" :label="t('community.common.status')" :options="vaultStatusFilterOptions" @update:model-value="vaultPage = 1" />
            <DkSelect v-model="vaultTier" :label="t('community.vanity.colTier')" :options="tierFilterOptions" @update:model-value="vaultPage = 1" />
            <template #actions>
              <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="createVaultOpen = true">
                {{ t('community.vanity.addVaultBtn') }}
              </DkButton>
            </template>
          </DkFilterBar>
        </template>

        <template #cell-number="{ row }">
          <DkText variant="body-strong" tabular>#{{ row.number }}</DkText>
        </template>
        <template #cell-kind="{ row }">
          <DkBadge tone="neutral" size="sm">{{ t(`community.vanity.kind_${row.kind}`) }}</DkBadge>
        </template>
        <template #cell-tier="{ row }">
          <DkBadge tone="primary" size="sm">{{ te(null, row.tier) }}</DkBadge>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'available' ? 'success' : row.status === 'claimed' ? 'info' : 'warning'" size="sm">
            {{ te(null, row.status) }}
          </DkBadge>
        </template>
        <template #cell-createdAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkIconButton
            v-if="canManage && row.status !== 'claimed'"
            icon="trash"
            :label="t('community.common.delete')"
            @click.stop="() => { deleteVaultTarget = row; deleteVaultOpen = true }"
          />
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Issued Vouchers Ledger + Issue / Revoke -->
    <DkSection
      :title="t('community.vanity.vouchersLedgerTitle')"
      :description="t('community.vanity.voucherDesc')"
    >
      <DkTonalRow v-if="issuedVoucher">
        <DkText as="code" variant="mono">{{ issuedVoucher.voucherCode }}</DkText>
        <DkBadge tone="success" size="sm">{{ te(null, issuedVoucher.status) }}</DkBadge>
      </DkTonalRow>

      <DkDataTable
        :rows="vouchersQ.data.value?.items ?? []"
        :columns="voucherColumns"
        row-key="voucherCode"
        :failed="vouchersQ.isError.value"
        :loading="vouchersQ.isFetching.value"
        :stale="vouchersQ.isPlaceholderData.value"
        :page="voucherPage"
        :max-height="320"
        :page-meta="
          vouchersQ.data.value
            ? {
              page: vouchersQ.data.value.page,
              pageSize: vouchersQ.data.value.pageSize,
              total: vouchersQ.data.value.total,
              hasMore: vouchersQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.vanity.emptyVouchers')"
        @retry="vouchersQ.refetch()"
        @update:page="p => { voucherPage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="voucherSearch"
            :search-placeholder="t('community.vanity.voucherSearchPlaceholder')"
            :show-reset="Boolean(voucherSearch || voucherStatusFilter !== 'all')"
            :loading="vouchersQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { voucherSearch = ''; voucherStatusFilter = 'all'; voucherPage = 1 }"
            @refresh="vouchersQ.refetch()"
          >
            <DkSelect
              v-model="voucherStatusFilter"
              :label="t('community.common.status')"
              :options="voucherStatusOptions"
              @update:model-value="voucherPage = 1"
            />
            <template #actions>
              <DkButton v-if="canManage" variant="filled" size="sm" icon="ticket" @click="issueDialogOpen = true">
                {{ t('community.vanity.issueVoucherBtn') }}
              </DkButton>
            </template>
          </DkFilterBar>
        </template>

        <template #cell-voucherCode="{ row }">
          <DkCellMeta :primary="row.voucherCode" :secondary="row.note || undefined" />
        </template>
        <template #cell-target="{ row }">
          <DkText variant="caption" tone="muted" tabular>
            {{ row.targetUid ? `UID #${row.targetUid}` : (row.allowedTiers ?? []).join(', ') || '—' }}
          </DkText>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'active' ? 'success' : row.status === 'redeemed' ? 'info' : 'danger'" size="sm">
            {{ te(null, row.status) }}
          </DkBadge>
        </template>
        <template #cell-expiresAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ row.expiresAt ? formatDateTime(row.expiresAt) : '—' }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            v-if="canManage && row.status === 'active'"
            variant="danger"
            size="sm"
            icon="ban"
            @click.stop="() => { revokeVoucherTarget = row; revokeVoucherOpen = true }"
          >
            {{ t('community.vanity.revokeBtn') }}
          </DkButton>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- Force-Release @handle Governance -->
    <DkSection
      v-if="canManage"
      :title="t('community.vanity.handleReleaseTitle')"
      :description="t('community.vanity.handleReleaseDesc')"
    >
      <DkStack gap="md">
        <DkStack direction="row" gap="sm" align="end" wrap>
          <DkField
            v-model="handleInput"
            :label="t('community.vanity.handleLabel')"
            placeholder="dokidoki_official"
            class="dk-flex-fill"
            @enter="lookupHandle"
          />
          <DkButton variant="tonal" size="sm" icon="search" :loading="lookingUpHandle" :disabled="!handleInput.trim()" @click="lookupHandle">
            {{ t('community.vanity.lookupHandleBtn') }}
          </DkButton>
          <DkButton variant="danger" size="sm" icon="trash" :disabled="!handleInput.trim()" @click="releaseHandleOpen = true">
            {{ t('community.vanity.releaseHandleBtn') }}
          </DkButton>
        </DkStack>

        <DkTonalRow v-if="resolvedHandle">
          <DkStack direction="row" gap="xs" align="center" wrap>
            <DkBadge tone="primary" size="sm">@{{ resolvedHandle.handle }}</DkBadge>
            <DkText variant="body-strong">{{ resolvedHandle.nickname || resolvedHandle.username || '—' }}</DkText>
            <DkBadge tone="neutral" size="sm">UID #{{ resolvedHandle.uid }}</DkBadge>
          </DkStack>
          <DkText as="code" variant="mono" tone="muted">{{ resolvedHandle.canonicalPath }}</DkText>
        </DkTonalRow>
      </DkStack>
    </DkSection>

    <!-- Add Vault Entry Dialog -->
    <DkDialog v-model:open="createVaultOpen" :title="t('community.vanity.addVaultBtn')" size="md">
      <DkStack gap="md">
        <DkGrid min-item-width="160px" gap="md">
          <DkSelect v-model="vaultForm.kind" :label="t('community.vanity.colKind')" :options="kindOptions" />
          <DkField v-model="vaultForm.number" type="number" :label="t('community.vanity.colNumber')" :required="true" />
        </DkGrid>
        <DkGrid min-item-width="160px" gap="md">
          <DkSelect v-model="vaultForm.tier" :label="t('community.vanity.colTier')" :options="tierOptions" />
          <DkSelect v-model="vaultForm.status" :label="t('community.common.status')" :options="vaultStatusOptions" />
        </DkGrid>
        <DkField v-model="vaultForm.note" :label="t('community.vanity.colNote')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="createVaultOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="vaultSaving" :disabled="!vaultForm.number.trim()" @click="saveVaultEntry">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Issue Voucher Dialog -->
    <DkDialog v-model:open="issueDialogOpen" :title="t('community.vanity.voucherTitle')" size="md">
      <DkStack gap="md">
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="voucherForm.voucherCode" :label="t('community.vanity.voucherCodeOptional')" />
          <DkField v-model="voucherForm.targetUid" type="number" :label="t('community.vanity.targetVanityUid')" />
        </DkGrid>
        <AdminUserPicker v-model="voucherForm.ownerUid" :label="t('community.vanity.ownerUidOptional')" />
        <DkGrid min-item-width="160px" gap="md">
          <DkSelect v-model="voucherForm.tier" :label="t('community.vanity.colTier')" :options="tierOptions" />
          <DkField v-model="voucherForm.expiresInDays" type="number" :label="t('community.vanity.expiresDays')" />
        </DkGrid>
        <DkField v-model="voucherForm.note" :label="t('community.vanity.colNote')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="issueDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="ticket" :loading="issuingVoucher" @click="submitVoucher">
          {{ t('community.vanity.issueVoucherBtn') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteVaultOpen"
      :title="t('community.vanity.deleteVaultTitle')"
      :impact-summary="deleteVaultTarget ? t('community.vanity.deleteVaultImpact', { num: deleteVaultTarget.number }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="vaultDeleting"
      @confirm="confirmDeleteVault"
    />

    <DkConfirmDangerDialog
      v-model:open="revokeVoucherOpen"
      :title="t('community.vanity.revokeVoucherTitle')"
      :impact-summary="revokeVoucherTarget ? t('community.vanity.revokeVoucherImpact', { code: revokeVoucherTarget.voucherCode }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.vanity.revokeBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="revokingVoucher"
      @confirm="confirmRevokeVoucher"
    />

    <DkConfirmDangerDialog
      v-model:open="releaseHandleOpen"
      :title="t('community.vanity.handleReleaseTitle')"
      :impact-summary="t('community.vanity.handleReleaseImpact', { handle: handleInput.trim().replace(/^@+/, '') })"
      :require-reason="false"
      :confirm-label="t('community.vanity.releaseHandleBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="releasingHandle"
      @confirm="confirmReleaseHandle"
    />
  </DkStack>
</template>

<style scoped>
.dk-flex-fill {
  flex: 1 1 auto;
}
</style>
