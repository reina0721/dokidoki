<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkElevatedCard,
  DkField,
  DkLinearProgress,
  DkQueryError,
  DkSelect,
  DkSkeleton,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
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

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.vanity.manage'] }))

const kindOptions: readonly DkSelectOption[] = [
  { value: 'uid', label: 'uid' },
  { value: 'video_id', label: 'video_id' },
]

const tierOptions: readonly DkSelectOption[] = [
  { value: 'legendary', label: 'legendary' },
  { value: 'epic', label: 'epic' },
  { value: 'rare', label: 'rare' },
  { value: 'memorial', label: 'memorial' },
  { value: 'standard', label: 'standard' },
]

const patternOptions: readonly DkSelectOption[] = [
  { value: 'range', label: 'range' },
  { value: 'repeating', label: 'repeating' },
  { value: 'sequential', label: 'sequential' },
  { value: 'palindrome', label: 'palindrome' },
  { value: 'suffix', label: 'suffix' },
  { value: 'memorial', label: 'memorial' },
]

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
const vaultKind = ref<VanityKind | ''>('')
const vaultStatus = ref<VanityVaultStatus | ''>('')
const vaultTier = ref<VanityTier | ''>('')
const vaultPage = ref(1)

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

const vaultStatusOptions: readonly DkSelectOption[] = [
  { value: 'reserved', label: 'reserved' },
  { value: 'available', label: 'available' },
]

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
  <div class="dk-tab-pane">
    <!-- Skip Rules Card -->
    <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="skipRulesQ.isFetching.value || undefined">
      <DkLinearProgress v-if="skipRulesQ.isFetching.value && !skipRulesQ.isLoading.value" attached="top" />
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.vanity.skipTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.vanity.skipDesc') }}</p>
        </div>
        <div class="dk-inline-actions">
          <DkSelect v-model="skipKind" :options="kindOptions" />
          <template v-if="canManage">
            <DkButton variant="tonal" size="sm" icon="plus" @click="addSkipRow">
              {{ t('community.vanity.addRule') }}
            </DkButton>
            <DkButton variant="filled" size="sm" icon="check" :loading="savingSkip" @click="saveSkipRules">
              {{ t('community.common.save') }}
            </DkButton>
          </template>
        </div>
      </div>

      <DkSkeleton v-if="skipRulesQ.isLoading.value" variant="queue" :lines="2" />
      <DkQueryError v-else-if="skipRulesQ.isError.value" @retry="skipRulesQ.refetch()" />
      <div v-else-if="skipRows.length === 0" class="dk-muted-copy">{{ t('community.vanity.emptySkipRules') }}</div>
      <div v-else class="dk-tonal-list">
        <DkTonalRow v-for="(rule, idx) in skipRows" :key="idx">
          <div class="dk-rule-grid">
            <DkSelect v-model="rule.patternType" :label="t('community.vanity.patternType')" :options="patternOptions" />
            <DkField v-if="rule.patternType === 'range'" v-model="rule.start" type="number" :label="t('community.vanity.startNum')" />
            <DkField v-if="rule.patternType === 'range'" v-model="rule.end" type="number" :label="t('community.vanity.endNum')" />
            <DkField v-if="rule.patternType === 'suffix'" v-model="rule.suffix" :label="t('community.vanity.suffix')" />
            <DkField v-if="rule.patternType === 'memorial'" v-model="rule.numbersCsv" :label="t('community.vanity.numbersCsv')" />
            <DkField v-model="rule.note" :label="t('community.vanity.colNote')" />
            <DkSwitch v-model="rule.enabled" :label="t('community.common.enabled')" />
          </div>
          <DkIconButton v-if="canManage" icon="trash" :label="t('community.common.delete')" @click="removeSkipRow(idx)" />
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <!-- Vault Card -->
    <DkElevatedCard padding="md">
      <div class="dk-section-header">
        <div>
          <h3 class="dk-card-heading">{{ t('community.vanity.vaultTitle') }}</h3>
          <p class="dk-muted-copy">{{ t('community.vanity.vaultDesc') }}</p>
        </div>
        <div class="dk-inline-actions">
          <DkButton variant="tonal" size="sm" icon="refresh" :loading="vaultQ.isFetching.value" @click="vaultQ.refetch()">
            {{ t('community.common.refresh') }}
          </DkButton>
          <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="createVaultOpen = true">
            {{ t('community.vanity.addVaultBtn') }}
          </DkButton>
        </div>
      </div>

      <DkDataTable
        :rows="[...(vaultQ.data.value?.items ?? [])]"
        :columns="vaultColumns"
        row-key="entryId"
        :failed="vaultQ.isError.value"
        @retry="vaultQ.refetch()"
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
        @update:page="p => { vaultPage = p }"
      >
        <template #cell-number="{ row }">
          <strong class="dk-tabular">#{{ row.number }}</strong>
        </template>
        <template #cell-tier="{ row }">
          <DkBadge tone="primary" size="sm">{{ row.tier }}</DkBadge>
        </template>
        <template #cell-status="{ row }">
          <DkBadge :tone="row.status === 'available' ? 'success' : row.status === 'claimed' ? 'info' : 'warning'" size="sm">
            {{ row.status }}
          </DkBadge>
        </template>
        <template #cell-createdAt="{ row }">
          <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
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
    </DkElevatedCard>

    <!-- Issue Voucher Card -->
    <DkElevatedCard v-if="canManage" padding="md">
      <h3 class="dk-card-heading">{{ t('community.vanity.voucherTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.vanity.voucherDesc') }}</p>
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkField v-model="voucherForm.voucherCode" :label="t('community.vanity.voucherCodeOptional')" />
          <DkField v-model="voucherForm.targetUid" type="number" :label="t('community.vanity.targetVanityUid')" />
          <DkField v-model="voucherForm.ownerUid" type="number" :label="t('community.vanity.ownerUidOptional')" />
        </div>
        <div class="dk-form-row">
          <DkSelect v-model="voucherForm.tier" :label="t('community.vanity.colTier')" :options="tierOptions" />
          <DkField v-model="voucherForm.expiresInDays" type="number" :label="t('community.vanity.expiresDays')" />
          <DkField v-model="voucherForm.note" :label="t('community.vanity.colNote')" />
        </div>
        <div class="dk-actions-end">
          <DkButton variant="filled" size="sm" icon="ticket" :loading="issuingVoucher" @click="submitVoucher">
            {{ t('community.vanity.issueVoucherBtn') }}
          </DkButton>
        </div>
      </div>

      <DkTonalRow v-if="issuedVoucher" class="dk-mt-sm">
        <code>{{ issuedVoucher.voucherCode }}</code>
        <DkBadge tone="success" size="sm">{{ issuedVoucher.status }}</DkBadge>
      </DkTonalRow>
    </DkElevatedCard>

    <DkDialog v-model:open="createVaultOpen" :title="t('community.vanity.addVaultBtn')" size="md">
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkSelect v-model="vaultForm.kind" :label="t('community.vanity.colKind')" :options="kindOptions" />
          <DkField v-model="vaultForm.number" type="number" :label="t('community.vanity.colNumber')" :required="true" />
        </div>
        <div class="dk-form-row">
          <DkSelect v-model="vaultForm.tier" :label="t('community.vanity.colTier')" :options="tierOptions" />
          <DkSelect v-model="vaultForm.status" :label="t('community.common.status')" :options="vaultStatusOptions" />
        </div>
        <DkField v-model="vaultForm.note" :label="t('community.vanity.colNote')" />
      </div>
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
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-section-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-progress-card {
  position: relative;
  overflow: hidden;
}

.dk-card-heading {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 8px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-inline-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-tonal-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-rule-grid {
  display: grid;
  flex: 1 1 auto;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 8px;
  align-items: center;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 10px;
}

.dk-actions-end {
  display: flex;
  justify-content: flex-end;
}

.dk-mt-sm {
  margin-top: 12px;
}
</style>
