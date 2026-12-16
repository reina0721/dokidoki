<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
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

const tierOptions = computed<DkSelectOption[]>(() => [
  { value: 'legendary', label: t('community.vanity.tier_legendary') },
  { value: 'epic', label: t('community.vanity.tier_epic') },
  { value: 'rare', label: t('community.vanity.tier_rare') },
  { value: 'memorial', label: t('community.vanity.tier_memorial') },
  { value: 'standard', label: t('community.vanity.tier_standard') },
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

// 2. Vault Entries (GET/POST/DELETE /api/v1/admin/vanity/vault)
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

// 3. Issue Voucher (POST /api/v1/admin/vanity/vouchers)
const voucherForm = reactive({
  voucherCode: '',
  targetUid: '',
  ownerUid: '',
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
    const ownerUid = Number.parseInt(voucherForm.ownerUid.trim(), 10)
    const expiresInDays = Number.parseInt(voucherForm.expiresInDays.trim(), 10)
    issuedVoucher.value = await api.issueVanityVoucher({
      voucherCode: voucherForm.voucherCode.trim() || undefined,
      targetUid: Number.isSafeInteger(targetUid) && targetUid > 0 ? targetUid : undefined,
      ownerUid: Number.isSafeInteger(ownerUid) && ownerUid > 0 ? ownerUid : undefined,
      allowedTiers: [voucherForm.tier],
      expiresInDays: Number.isSafeInteger(expiresInDays) && expiresInDays > 0 ? expiresInDays : undefined,
      note: voucherForm.note.trim() || undefined,
    })
    toast.success(t('community.vanity.voucherIssued'))
    voucherForm.voucherCode = ''
    voucherForm.targetUid = ''
    voucherForm.ownerUid = ''
    voucherForm.note = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.vanity.voucherFailed'))
  } finally {
    issuingVoucher.value = false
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

    <!-- Vault Card -->
    <DkSection
      :title="t('community.vanity.vaultTitle')"
      :description="t('community.vanity.vaultDesc')"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="vaultQ.isFetching.value" @click="vaultQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="createVaultOpen = true">
          {{ t('community.vanity.addVaultBtn') }}
        </DkButton>
      </template>

      <DkDataTable
        :rows="vaultQ.data.value?.items ?? []"
        :columns="vaultColumns"
        row-key="entryId"
        :failed="vaultQ.isError.value"
        :loading="vaultQ.isFetching.value"
        :stale="vaultQ.isPlaceholderData.value"
        :page="vaultPage"
        :max-height="300"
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
        <template #cell-number="{ row }">
          <DkText variant="body-strong" tabular>#{{ row.number }}</DkText>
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

    <!-- Issue Voucher Card -->
    <DkSection
      v-if="canManage"
      :title="t('community.vanity.voucherTitle')"
      :description="t('community.vanity.voucherDesc')"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="voucherForm.voucherCode" :label="t('community.vanity.voucherCodeOptional')" />
          <DkField v-model="voucherForm.targetUid" type="number" :label="t('community.vanity.targetVanityUid')" />
          <DkField v-model="voucherForm.ownerUid" type="number" :label="t('community.vanity.ownerUidOptional')" />
        </DkGrid>
        <DkGrid min-item-width="160px" gap="md">
          <DkSelect v-model="voucherForm.tier" :label="t('community.vanity.colTier')" :options="tierOptions" />
          <DkField v-model="voucherForm.expiresInDays" type="number" :label="t('community.vanity.expiresDays')" />
          <DkField v-model="voucherForm.note" :label="t('community.vanity.colNote')" />
        </DkGrid>
        <DkStack direction="row" justify="end">
          <DkButton variant="filled" size="sm" icon="ticket" :loading="issuingVoucher" @click="submitVoucher">
            {{ t('community.vanity.issueVoucherBtn') }}
          </DkButton>
        </DkStack>
      </DkStack>

      <DkTonalRow v-if="issuedVoucher">
        <DkText as="code" variant="mono">{{ issuedVoucher.voucherCode }}</DkText>
        <DkBadge tone="success" size="sm">{{ te(null, issuedVoucher.status) }}</DkBadge>
      </DkTonalRow>
    </DkSection>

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
  </DkStack>
</template>

<style scoped>
.dk-flex-fill {
  flex: 1 1 auto;
}
</style>
