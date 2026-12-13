<script setup lang="ts">
import { useHighSec, usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkSelect,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { HighSecSessionBanner } from '@dokidoki/platform-auth'
import { HighSecCancelledError, useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  TELEMETRY_WORK_KINDS,
  formatMoneyCents,
  generateCreditIdempotencyKey,
  getPreviousMonthPeriodKey,
  isValidPeriodKey,
  type AdminCreditWalletResult,
  type IncentiveRun,
  type IngestTelemetryResult,
  type PaymentCallbackOutcome,
  type RefundDisputeOrder,
  type RefundDisputeResolveAction,
  type TelemetryIngestMode,
  type TelemetryItemRequest,
  type TelemetryWorkKind,
} from '../../types/commerce.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity: navigateEntity } = useEntityNavigator()
const highSec = useHighSec()
const toast = useToast()
const api = useCommerceApi()

const canWalletWrite = computed(() => can({ allOf: ['admin.commerce.wallet.write'] }))
const canIncentivesRead = computed(() =>
  can({ anyOf: ['admin.commerce.incentives.read', 'admin.commerce.incentives.write'] }),
)
const canIncentivesWrite = computed(() => can({ allOf: ['admin.commerce.incentives.write'] }))

const queryClient = useQueryClient()
const activeTab = ref<'refunds' | 'wallet' | 'incentives'>('refunds')

// ============================================================================
// 1. Refund Disputes (2 RequireBearerOnly Admin Endpoints)
// ============================================================================

const refundPage = ref(1)
const refundPageSize = ref(20)

const refundsQ = useQuery({
  queryKey: [
    'commerce',
    'settlement',
    'refund-disputes',
    () => highSec.elevated.value,
    refundPage,
    refundPageSize,
  ],
  enabled: () => highSec.elevated.value && canWalletWrite.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listRefundDisputes({ page: refundPage.value, pageSize: refundPageSize.value }, signal),
})

const refundRows = computed<RefundDisputeOrder[]>(() => [...(refundsQ.data.value?.items ?? [])])
const openRefundDisputeCount = computed(() => refundsQ.data.value?.total ?? refundRows.value.length)

const refundColumns = computed<DkTableColumn<RefundDisputeOrder>[]>(() => [
  { key: 'orderId', label: t('commerce.settlement.refunds.colOrderId'), width: '175px' },
  { key: 'category', label: t('commerce.settlement.refunds.colCategory'), width: '130px' },
  { key: 'amounts', label: t('commerce.settlement.refunds.colAmounts'), width: '170px', align: 'right' },
  { key: 'provider', label: t('commerce.settlement.refunds.colProvider'), width: '150px' },
  { key: 'disputeReason', label: t('commerce.settlement.refunds.colReason'), minWidth: '170px' },
  { key: 'updatedAt', label: t('commerce.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '215px', align: 'right' },
])

const selectedRefund = ref<RefundDisputeOrder | null>(null)
const refundDrawerOpen = ref(false)

function openRefundDrawer(row: RefundDisputeOrder) {
  selectedRefund.value = row
  refundDrawerOpen.value = true
}

const resolveRefundTarget = ref<RefundDisputeOrder | null>(null)
const resolveRefundAction = ref<RefundDisputeResolveAction>('complete_refund')
const resolveRefundDialogOpen = ref(false)
const resolvingRefund = ref(false)
const lastRefundResolution = ref<PaymentCallbackOutcome | null>(null)

function promptResolveRefund(order: RefundDisputeOrder, action: RefundDisputeResolveAction) {
  resolveRefundTarget.value = order
  resolveRefundAction.value = action
  resolveRefundDialogOpen.value = true
}

async function confirmResolveRefund(payload: { reason: string }) {
  if (!canWalletWrite.value) return
  const revision = grantRevision
  const target = resolveRefundTarget.value
  if (!target) return
  resolvingRefund.value = true
  try {
    const res = await api.resolveRefundDispute(target.orderId, {
      action: resolveRefundAction.value,
      reason: payload.reason,
    })
    if (revision !== grantRevision || !highSec.elevated.value) return
    lastRefundResolution.value = res
    toast.success(
      t('commerce.settlement.refunds.resolvedToast', {
        orderId: res.orderId,
        status: res.status,
      }),
    )
    resolveRefundDialogOpen.value = false
    refundDrawerOpen.value = false
    resolveRefundTarget.value = null
    await refundsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.refunds.resolveFailed'))
  } finally {
    resolvingRefund.value = false
  }
}

// ============================================================================
// 2. Manual Wallet Credit (1 High-Sec Admin Endpoint — Keyword "CREDIT")
// ============================================================================

const creditForm = reactive({
  uid: '',
  amountCents: '',
  currency: 'CNY',
  idempotencyKey: generateCreditIdempotencyKey(),
})
const creditDialogOpen = ref(false)
const crediting = ref(false)
const lastCreditReceipt = ref<AdminCreditWalletResult | null>(null)
const sessionCredits = ref<AdminCreditWalletResult[]>([])

const creditUidNum = computed(() => Number.parseInt(creditForm.uid.trim(), 10))
const creditAmountNum = computed(() => Number.parseInt(creditForm.amountCents.trim(), 10))

const creditPreviewAmount = computed(() =>
  Number.isSafeInteger(creditAmountNum.value) && creditAmountNum.value > 0
    ? formatMoneyCents(creditAmountNum.value, creditForm.currency || 'CNY')
    : '—',
)

const creditFormValid = computed(
  () =>
    Number.isSafeInteger(creditUidNum.value) &&
    creditUidNum.value > 0 &&
    Number.isSafeInteger(creditAmountNum.value) &&
    creditAmountNum.value > 0 &&
    creditForm.currency.trim().length === 3 &&
    creditForm.idempotencyKey.trim().length > 0,
)

function regenerateCreditKey() {
  creditForm.idempotencyKey = generateCreditIdempotencyKey()
}

function promptCreditWallet() {
  if (!creditFormValid.value) return
  creditDialogOpen.value = true
}

async function confirmCreditWallet(payload: { reason: string }) {
  if (!canWalletWrite.value) return
  const revision = grantRevision
  if (!creditFormValid.value) return
  crediting.value = true
  try {
    const res = await api.creditUserWallet(creditUidNum.value, {
      amountCents: creditAmountNum.value,
      currency: creditForm.currency.trim().toUpperCase(),
      reason: payload.reason,
      idempotencyKey: creditForm.idempotencyKey.trim(),
    })
    if (revision !== grantRevision || !highSec.elevated.value) return
    lastCreditReceipt.value = res
    sessionCredits.value = [res, ...sessionCredits.value.slice(0, 19)]
    toast.success(
      t('commerce.settlement.wallet.creditSuccess', {
        uid: res.uid,
        amount: formatMoneyCents(res.amountCents, res.currency),
      }),
    )
    creditDialogOpen.value = false
    creditForm.amountCents = ''
    creditForm.idempotencyKey = generateCreditIdempotencyKey()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.wallet.creditFailed'))
  } finally {
    crediting.value = false
  }
}

// ============================================================================
// 3. Creator Incentives — Telemetry & Settlement Runs (3 High-Sec Endpoints)
// ============================================================================

const runsPage = ref(1)
const runsPageSize = ref(20)

const runsQ = useQuery({
  queryKey: [
    'commerce',
    'settlement',
    'incentive-runs',
    () => highSec.elevated.value,
    runsPage,
    runsPageSize,
  ],
  enabled: () => highSec.elevated.value && canIncentivesRead.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listIncentiveRuns({ page: runsPage.value, pageSize: runsPageSize.value }, signal),
})

const incentiveRuns = computed<IncentiveRun[]>(() => [...(runsQ.data.value?.items ?? [])])
const totalRunsCount = computed(() => runsQ.data.value?.total ?? incentiveRuns.value.length)
const latestRun = computed<IncentiveRun | null>(() => incentiveRuns.value[0] ?? null)

const runsColumns = computed<DkTableColumn<IncentiveRun>[]>(() => [
  { key: 'runId', label: t('commerce.settlement.incentives.colRunId'), width: '165px' },
  { key: 'periodKey', label: t('commerce.settlement.incentives.colPeriod'), width: '105px' },
  { key: 'budget', label: t('commerce.settlement.incentives.colDistributed'), width: '185px', align: 'right' },
  { key: 'works', label: t('commerce.settlement.incentives.colWorks'), width: '140px', align: 'right' },
  { key: 'settledCreatorCount', label: t('commerce.settlement.incentives.colCreators'), width: '105px', align: 'right' },
  { key: 'status', label: t('commerce.common.status'), width: '115px' },
  { key: 'startedAt', label: t('commerce.settlement.incentives.colStartedAt'), width: '160px' },
])

const selectedRun = ref<IncentiveRun | null>(null)
const runDrawerOpen = ref(false)

function openRunDrawer(row: IncentiveRun) {
  selectedRun.value = row
  runDrawerOpen.value = true
}

// Trigger Settlement Run (DkConfirmDangerDialog)
const runPeriodKey = ref(getPreviousMonthPeriodKey())
const triggerRunDialogOpen = ref(false)
const triggeringRun = ref(false)
const lastTriggeredRun = ref<IncentiveRun | null>(null)

const runPeriodValid = computed(() => {
  const trimmed = runPeriodKey.value.trim()
  return trimmed === '' || isValidPeriodKey(trimmed)
})

function promptTriggerRun() {
  if (!runPeriodValid.value) {
    toast.warning(t('commerce.settlement.incentives.invalidPeriod'))
    return
  }
  triggerRunDialogOpen.value = true
}

async function confirmTriggerRun() {
  if (!canIncentivesWrite.value) return
  const revision = grantRevision
  triggeringRun.value = true
  try {
    const trimmed = runPeriodKey.value.trim()
    const res = await api.triggerIncentiveRun(trimmed ? { periodKey: trimmed } : {})
    if (revision !== grantRevision || !highSec.elevated.value) return
    lastTriggeredRun.value = res
    toast.success(
      t('commerce.settlement.incentives.runSuccess', {
        periodKey: res.periodKey,
        distributed: formatMoneyCents(res.distributedCents, res.currency),
      }),
    )
    triggerRunDialogOpen.value = false
    await runsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.incentives.runFailed'))
  } finally {
    triggeringRun.value = false
  }
}

// Ingest Telemetry Batch
interface TelemetryRowDraft {
  key: number
  workKind: TelemetryWorkKind
  workId: string
  creatorUid: string
  creatorAccountId: string
  effectiveCompletionSeconds: string
  weightedInteractions: string
}

let telemetryRowSeq = 1
function createEmptyTelemetryRow(): TelemetryRowDraft {
  return {
    key: telemetryRowSeq++,
    workKind: 'video',
    workId: '',
    creatorUid: '',
    creatorAccountId: '',
    effectiveCompletionSeconds: '0',
    weightedInteractions: '0',
  }
}

const telemetryPeriodKey = ref(getPreviousMonthPeriodKey())
const telemetryMode = ref<TelemetryIngestMode>('replace')
const telemetryJsonMode = ref(false)
const telemetryJsonText = ref('')
const telemetryJsonPlaceholder =
  '[{"workKind":"video","workId":"vid-1","creatorUid":1001,"effectiveCompletionSeconds":3600,"weightedInteractions":120}]'
const telemetryRows = ref<TelemetryRowDraft[]>([createEmptyTelemetryRow()])
const ingestingTelemetry = ref(false)
const lastTelemetryReceipt = ref<IngestTelemetryResult | null>(null)

const telemetryModeOptions = computed<DkSelectOption[]>(() => [
  { value: 'replace', label: t('commerce.settlement.incentives.modeReplace') },
  { value: 'increment', label: t('commerce.settlement.incentives.modeIncrement') },
])

const workKindOptions = computed<DkSelectOption[]>(() =>
  TELEMETRY_WORK_KINDS.map(kind => ({
    value: kind,
    label: t(`commerce.settlement.incentives.workKind_${kind}`),
  })),
)

function addTelemetryRow() {
  telemetryRows.value.push(createEmptyTelemetryRow())
}

function removeTelemetryRow(key: number) {
  if (telemetryRows.value.length <= 1) return
  telemetryRows.value = telemetryRows.value.filter(r => r.key !== key)
}

function buildTelemetryItemsPayload(): TelemetryItemRequest[] | null {
  if (telemetryJsonMode.value) {
    try {
      const parsed: unknown = JSON.parse(telemetryJsonText.value)
      if (!Array.isArray(parsed) || parsed.length === 0) {
        toast.warning(t('commerce.settlement.incentives.invalidJsonBatch'))
        return null
      }
      const items: TelemetryItemRequest[] = []
      for (const raw of parsed) {
        if (!raw || typeof raw !== 'object') {
          toast.warning(t('commerce.settlement.incentives.invalidJsonBatch'))
          return null
        }
        const rec = raw as Record<string, unknown>
        const workKind = String(rec.workKind ?? '').trim()
        const workId = String(rec.workId ?? '').trim()
        const effSec = Number(rec.effectiveCompletionSeconds)
        const interactions = Number(rec.weightedInteractions)
        if (!workKind || !workId || !Number.isFinite(effSec) || !Number.isFinite(interactions)) {
          toast.warning(t('commerce.settlement.incentives.invalidJsonBatch'))
          return null
        }
        const item: TelemetryItemRequest = {
          workKind,
          workId,
          effectiveCompletionSeconds: effSec,
          weightedInteractions: interactions,
        }
        if (typeof rec.creatorUid === 'number' && Number.isSafeInteger(rec.creatorUid) && rec.creatorUid > 0) {
          item.creatorUid = rec.creatorUid
        }
        if (typeof rec.creatorAccountId === 'string' && rec.creatorAccountId.trim()) {
          item.creatorAccountId = rec.creatorAccountId.trim()
        }
        if (typeof rec.windowStart === 'number' && Number.isFinite(rec.windowStart)) {
          item.windowStart = rec.windowStart
        }
        if (typeof rec.windowEnd === 'number' && Number.isFinite(rec.windowEnd)) {
          item.windowEnd = rec.windowEnd
        }
        items.push(item)
      }
      return items
    } catch {
      toast.warning(t('commerce.settlement.incentives.invalidJsonBatch'))
      return null
    }
  }

  const items: TelemetryItemRequest[] = []
  for (const row of telemetryRows.value) {
    const workId = row.workId.trim()
    const effSec = Number(row.effectiveCompletionSeconds)
    const interactions = Number(row.weightedInteractions)
    if (!workId || !Number.isFinite(effSec) || effSec < 0 || !Number.isFinite(interactions) || interactions < 0) {
      toast.warning(t('commerce.settlement.incentives.invalidRowBatch'))
      return null
    }
    const item: TelemetryItemRequest = {
      workKind: row.workKind,
      workId,
      effectiveCompletionSeconds: effSec,
      weightedInteractions: interactions,
    }
    const uid = Number.parseInt(row.creatorUid.trim(), 10)
    if (Number.isSafeInteger(uid) && uid > 0) {
      item.creatorUid = uid
    }
    if (row.creatorAccountId.trim()) {
      item.creatorAccountId = row.creatorAccountId.trim()
    }
    items.push(item)
  }
  return items.length > 0 ? items : null
}

async function submitTelemetryBatch() {
  if (!canIncentivesWrite.value) return
  const revision = grantRevision
  const periodKey = telemetryPeriodKey.value.trim()
  if (!isValidPeriodKey(periodKey)) {
    toast.warning(t('commerce.settlement.incentives.invalidPeriod'))
    return
  }
  const items = buildTelemetryItemsPayload()
  if (!items) return

  ingestingTelemetry.value = true
  try {
    const res = await api.ingestIncentiveTelemetry({
      periodKey,
      mode: telemetryMode.value,
      items,
    })
    if (revision !== grantRevision || !highSec.elevated.value) return
    lastTelemetryReceipt.value = res
    toast.success(
      t('commerce.settlement.incentives.telemetrySuccess', {
        periodKey: res.periodKey,
        upserted: res.upserted,
      }),
    )
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.incentives.telemetryFailed'))
  } finally {
    ingestingTelemetry.value = false
  }
}

let grantRevision = 0
watch(highSec.elevated, elevated => {
  if (elevated) return
  grantRevision++
  queryClient.removeQueries({ queryKey: ['commerce', 'settlement'] })
  refundDrawerOpen.value = false
  resolveRefundDialogOpen.value = false
  creditDialogOpen.value = false
  runDrawerOpen.value = false
  triggerRunDialogOpen.value = false
  selectedRefund.value = null
  resolveRefundTarget.value = null
  lastRefundResolution.value = null
  lastCreditReceipt.value = null
  sessionCredits.value = []
  selectedRun.value = null
  lastTriggeredRun.value = null
  lastTelemetryReceipt.value = null
}, { flush: 'sync' })

function onHighSecElevated() {
  if (canWalletWrite.value) void refundsQ.refetch()
  if (canIncentivesRead.value) void runsQ.refetch()
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    toast.success(t('commerce.common.copied'))
  } catch {
    toast.warning(t('commerce.common.copyFailed'))
  }
}

function jumpToUser(uid: number) {
  if (uid > 0) {
    void navigateEntity({ kind: 'account', uid })
  }
}

const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'refunds',
    label: t('commerce.settlement.tabRefunds'),
    icon: 'shield-alert',
    badge: highSec.elevated.value && refundsQ.isSuccess.value ? openRefundDisputeCount.value : undefined,
  },
  {
    id: 'wallet',
    label: t('commerce.settlement.tabWallet'),
    icon: 'wallet',
  },
  {
    id: 'incentives',
    label: t('commerce.settlement.tabIncentives'),
    icon: 'coins',
    badge: highSec.elevated.value && runsQ.isSuccess.value ? totalRunsCount.value : undefined,
  },
].filter(tab => tab.id === 'incentives' ? canIncentivesRead.value : canWalletWrite.value))
watch(tabs, list => {
  if (list.length && !list.some(tab => tab.id === activeTab.value)) activeTab.value = list[0]!.id as 'wallet' | 'refunds' | 'incentives'
}, { immediate: true })
</script>

<template>
  <DkWorkPage class="dk-commerce-page" :title="t('commerce.settlement.title')" :description="t('commerce.settlement.subtitle')">
    <template #actions>
      <DkBadge
        :tone="highSec.elevated.value ? 'warning' : 'neutral'"
        :icon="highSec.elevated.value ? 'shield-check' : 'lock'"
      >
        {{
          highSec.elevated.value
            ? t('commerce.highSec.elevatedShort')
            : t('commerce.highSec.lockedShort')
        }}
      </DkBadge>
    </template>

    <HighSecSessionBanner
      :description="t('commerce.settlement.highSecDesc')"
      @elevated="onHighSecElevated"
    />

    <DkTonalRow>
      <div class="dk-inline">
        <DkIcon name="info" :size="16" />
        <span>{{ t('commerce.settlement.externalGatewayScopeNotice') }}</span>
      </div>
    </DkTonalRow>

    <div class="dk-kpi-grid">
      <DkStatCard
        v-if="canWalletWrite"
        :label="t('commerce.settlement.kpiOpenDisputes')"
        :value="highSec.elevated.value && refundsQ.isSuccess.value ? formatNumber(openRefundDisputeCount) : '—'"
        :hint="
          highSec.elevated.value
            ? t('commerce.settlement.kpiDisputesHint')
            : t('commerce.highSec.unlockToInspect')
        "
        icon="shield-alert"
        :tone="highSec.elevated.value && openRefundDisputeCount > 0 ? 'danger' : 'default'"
        :loading="highSec.elevated.value && refundsQ.isPending.value && !refundsQ.data.value"
        :refreshing="highSec.elevated.value && refundsQ.isFetching.value && Boolean(refundsQ.data.value)"
      />
      <DkStatCard
        v-if="canIncentivesRead"
        :label="t('commerce.settlement.kpiIncentiveRuns')"
        :value="highSec.elevated.value && runsQ.isSuccess.value ? formatNumber(totalRunsCount) : '—'"
        icon="coins"
        tone="primary"
        :loading="highSec.elevated.value && runsQ.isPending.value && !runsQ.data.value"
        :refreshing="highSec.elevated.value && runsQ.isFetching.value && Boolean(runsQ.data.value)"
      />
      <DkStatCard
        v-if="canIncentivesRead"
        :label="t('commerce.settlement.kpiLatestDistributed')"
        :value="
          latestRun
            ? formatMoneyCents(latestRun.distributedCents, latestRun.currency)
            : '—'
        "
        :hint="latestRun ? latestRun.periodKey : undefined"
        icon="trending-up"
        tone="success"
        :loading="highSec.elevated.value && runsQ.isPending.value && !runsQ.data.value"
        :refreshing="highSec.elevated.value && runsQ.isFetching.value && Boolean(runsQ.data.value)"
      />
      <DkStatCard
        v-if="canWalletWrite"
        :label="t('commerce.settlement.kpiSessionCredits')"
        :value="formatNumber(sessionCredits.length)"
        :hint="t('commerce.settlement.kpiSessionCreditsHint')"
        icon="wallet"
        :loading="false"
        :refreshing="crediting"
      />
    </div>

    <DkTabs
      :model-value="activeTab"
      :items="tabs"
      @update:model-value="v => { activeTab = v as 'refunds' | 'wallet' | 'incentives' }"
    />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- TAB 1: Refund Disputes -->
      <template v-if="canWalletWrite && activeTab === 'refunds'">
        <DkElevatedCard v-if="lastRefundResolution" padding="md">
          <div class="dk-stack-sm">
            <div class="dk-section-row">
              <div class="dk-inline">
                <DkIcon name="check-circle" :size="17" />
                <strong>{{ t('commerce.settlement.refunds.receiptTitle') }}</strong>
                <DkBadge tone="success" size="sm">{{ lastRefundResolution.status }}</DkBadge>
              </div>
              <DkButton variant="text" size="sm" icon="x" @click="lastRefundResolution = null">
                {{ t('commerce.common.dismiss') }}
              </DkButton>
            </div>
            <DkTonalRow>
              <code class="dk-code-pill">{{ lastRefundResolution.orderId }}</code>
              <span class="dk-tabular">
                {{ formatMoneyCents(lastRefundResolution.grossCents, lastRefundResolution.currency) }}
                · {{ t('commerce.settlement.refunds.netLabel') }}
                {{ formatMoneyCents(lastRefundResolution.netCents, lastRefundResolution.currency) }}
              </span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="!highSec.elevated.value" padding="lg">
          <DkEmptyState
            icon="lock"
            :title="t('commerce.settlement.lockedEmptyTitle')"
            :description="t('commerce.settlement.refunds.lockedDesc')"
            :action-label="t('commerce.highSec.unlockButton')"
            @action="highSec.ensureElevated()"
          />
        </DkElevatedCard>

        <template v-else>
          <div class="dk-section-row">
            <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.tableHint') }}</span>
            <DkButton
              variant="tonal"
              size="sm"
              icon="refresh"
              :loading="refundsQ.isFetching.value"
              @click="refundsQ.refetch()"
            >
              {{ t('commerce.common.refresh') }}
            </DkButton>
          </div>

          <DkDataTable
            :rows="refundRows"
            :columns="refundColumns"
            row-key="orderId"
            :active-key="selectedRefund?.orderId ?? null"
            :loading="refundsQ.isFetching.value"
            :stale="refundsQ.isPlaceholderData.value"
            :failed="refundsQ.isError.value"
            @retry="refundsQ.refetch()"
            :page="refundPage"
            :page-size="refundPageSize"
            :page-meta="
              refundsQ.data.value
                ? {
                  page: refundsQ.data.value.page,
                  pageSize: refundsQ.data.value.pageSize,
                  total: refundsQ.data.value.total,
                  hasMore: refundsQ.data.value.hasMore,
                }
                : null
            "
            :empty-title="t('commerce.settlement.refunds.emptyTitle')"
            :empty-description="t('commerce.settlement.refunds.emptyDesc')"
            @update:page="p => { refundPage = p }"
            @update:page-size="s => { refundPageSize = s; refundPage = 1 }"
            :row-action-label="t('commerce.common.inspect')"
            @row-click="openRefundDrawer"
          >
            <template #cell-orderId="{ row }">
              <code class="dk-code-pill">{{ row.orderId }}</code>
            </template>

            <template #cell-category="{ row }">
              <DkBadge tone="warning" size="sm">{{ row.category }}</DkBadge>
            </template>

            <template #cell-amounts="{ row }">
              <div class="dk-cell-right dk-tabular">
                <strong>{{ formatMoneyCents(row.grossCents, row.currency) }}</strong>
                <span class="dk-muted-xs">
                  {{ t('commerce.settlement.refunds.netLabel') }}
                  {{ formatMoneyCents(row.netCents, row.currency) }}
                </span>
              </div>
            </template>

            <template #cell-provider="{ row }">
              <div class="dk-cell-col">
                <span>{{ row.refundProvider || '—' }}</span>
                <span v-if="row.refundEventId" class="dk-muted-xs">{{ row.refundEventId }}</span>
              </div>
            </template>

            <template #cell-disputeReason="{ row }">
              <span class="dk-muted-copy">{{ row.disputeReason || '—' }}</span>
            </template>

            <template #cell-updatedAt="{ row }">
              <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
            </template>

            <template #cell-actions="{ row }">
              <div v-if="canWalletWrite" class="dk-row-actions">
                <DkButton
                  variant="danger"
                  size="sm"
                  @click.stop="promptResolveRefund(row, 'complete_refund')"
                >
                  {{ t('commerce.settlement.refunds.completeRefund') }}
                </DkButton>
                <DkButton
                  variant="tonal"
                  size="sm"
                  @click.stop="promptResolveRefund(row, 'dismiss')"
                >
                  {{ t('commerce.settlement.refunds.dismissDispute') }}
                </DkButton>
              </div>
            </template>
          </DkDataTable>
        </template>
      </template>

      <!-- TAB 2: Manual Wallet Credit Adjustment (High-Sec + Keyword CREDIT + Audit Reason) -->
      <template v-else-if="canWalletWrite && activeTab === 'wallet'">
        <div class="dk-two-col">
          <DkElevatedCard padding="lg">
            <div class="dk-card-head">
              <DkIcon name="wallet" :size="18" />
              <div>
                <h2>{{ t('commerce.settlement.wallet.title') }}</h2>
                <p class="dk-card-sub">{{ t('commerce.settlement.wallet.subtitle') }}</p>
              </div>
            </div>

            <div class="dk-form-stack">
              <DkField
                v-model="creditForm.uid"
                type="number"
                :label="t('commerce.settlement.wallet.fieldUid')"
                placeholder="1001"
                :required="true"
              />
              <div class="dk-form-grid">
                <DkField
                  v-model="creditForm.amountCents"
                  type="number"
                  :label="t('commerce.settlement.wallet.fieldAmountCents')"
                  placeholder="1000"
                  :supporting-text="
                    t('commerce.common.formattedPreview', { value: creditPreviewAmount })
                  "
                  :required="true"
                />
                <DkField
                  v-model="creditForm.currency"
                  :label="t('commerce.common.currency')"
                  placeholder="CNY"
                  :maxlength="3"
                  :required="true"
                />
              </div>
              <div class="dk-idem-row">
                <DkField
                  v-model="creditForm.idempotencyKey"
                  :label="t('commerce.settlement.wallet.fieldIdempotencyKey')"
                  :supporting-text="t('commerce.settlement.wallet.idempotencyHint')"
                  :required="true"
                />
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="refresh"
                  @click="regenerateCreditKey"
                >
                  {{ t('commerce.settlement.wallet.newKey') }}
                </DkButton>
              </div>
            </div>

            <div class="dk-card-footer">
              <DkButton
                v-if="canWalletWrite"
                variant="danger"
                icon="shield-alert"
                :disabled="!creditFormValid"
                @click="promptCreditWallet"
              >
                {{ t('commerce.settlement.wallet.creditAction') }}
              </DkButton>
            </div>
          </DkElevatedCard>

          <DkElevatedCard padding="lg">
            <div class="dk-card-head">
              <DkIcon name="shield-check" :size="18" />
              <div>
                <h2>{{ t('commerce.settlement.wallet.receiptTitle') }}</h2>
                <p class="dk-card-sub">{{ t('commerce.settlement.wallet.receiptSubtitle') }}</p>
              </div>
            </div>

            <div v-if="lastCreditReceipt" class="dk-stack-sm">
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.settlement.wallet.fieldUid') }}</span>
                <DkButton
                  variant="text" size="sm" class="dk-tabular"
                  @click="jumpToUser(lastCreditReceipt.uid)"
                >
                  uid:{{ lastCreditReceipt.uid }}
                </DkButton>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.settlement.wallet.creditedAmount') }}</span>
                <div class="dk-chip-group">
                  <strong class="dk-tabular">
                    {{ formatMoneyCents(lastCreditReceipt.amountCents, lastCreditReceipt.currency) }}
                  </strong>
                  <DkBadge v-if="lastCreditReceipt.idempotent" tone="info" size="sm">
                    {{ t('commerce.common.idempotentReplay') }}
                  </DkBadge>
                </div>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.settlement.wallet.balanceAfter') }}</span>
                <strong class="dk-tabular">
                  {{ formatMoneyCents(lastCreditReceipt.balanceAfter, lastCreditReceipt.currency) }}
                </strong>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.common.txId') }}</span>
                <div class="dk-chip-group">
                  <code class="dk-code-pill">{{ lastCreditReceipt.txId }}</code>
                  <DkIconButton
                    icon="copy"
                    :label="t('commerce.settlement.copyTransactionId')"
                    @click="copyText(lastCreditReceipt.txId)"
                  />
                </div>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.colOrderId') }}</span>
                <code class="dk-code-pill">{{ lastCreditReceipt.orderId }}</code>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.common.createdAt') }}</span>
                <span class="dk-tabular">{{ formatDateTime(lastCreditReceipt.createdAt) }}</span>
              </DkTonalRow>
            </div>

            <p v-else class="dk-muted-block">
              {{ t('commerce.settlement.wallet.noReceiptYet') }}
            </p>
          </DkElevatedCard>
        </div>

        <DkElevatedCard v-if="sessionCredits.length > 0" padding="md">
          <div class="dk-stack-sm">
            <strong class="dk-section-heading">
              {{ t('commerce.settlement.wallet.sessionLogTitle') }}
            </strong>
            <DkTonalRow v-for="rec in sessionCredits" :key="rec.txId">
              <div class="dk-chip-group">
                <code class="dk-code-pill">{{ rec.txId }}</code>
                <span class="dk-tabular">uid:{{ rec.uid }}</span>
              </div>
              <strong class="dk-tabular">
                +{{ formatMoneyCents(rec.amountCents, rec.currency) }}
              </strong>
            </DkTonalRow>
          </div>
        </DkElevatedCard>
      </template>

      <!-- TAB 3: Creator Incentives (Telemetry + Settlement Runs) -->
      <template v-else>
        <div class="dk-two-col">
          <!-- Trigger Periodic Settlement Run -->
          <DkElevatedCard padding="lg">
            <div class="dk-card-head">
              <DkIcon name="play" :size="18" />
              <div>
                <h2>{{ t('commerce.settlement.incentives.triggerTitle') }}</h2>
                <p class="dk-card-sub">{{ t('commerce.settlement.incentives.triggerDesc') }}</p>
              </div>
            </div>

            <div class="dk-form-stack">
              <DkField
                v-model="runPeriodKey"
                :label="t('commerce.settlement.incentives.fieldPeriodKey')"
                placeholder="2026-11"
                :supporting-text="t('commerce.settlement.incentives.periodKeyOptionalHint')"
                :error="!runPeriodValid ? t('commerce.settlement.incentives.invalidPeriod') : undefined"
              />

              <DkTonalRow v-if="lastTriggeredRun">
                <div class="dk-cell-col">
                  <strong>{{ lastTriggeredRun.periodKey }} · {{ lastTriggeredRun.status }}</strong>
                  <span class="dk-muted-xs">
                    {{ lastTriggeredRun.runId }} ·
                    {{
                      t('commerce.settlement.incentives.creatorsSettled', {
                        count: lastTriggeredRun.settledCreatorCount,
                      })
                    }}
                  </span>
                </div>
                <strong class="dk-tabular">
                  {{ formatMoneyCents(lastTriggeredRun.distributedCents, lastTriggeredRun.currency) }}
                </strong>
              </DkTonalRow>
            </div>

            <div class="dk-card-footer">
              <DkButton
                v-if="canIncentivesWrite"
                variant="filled"
                icon="play"
                :disabled="!runPeriodValid"
                @click="promptTriggerRun"
              >
                {{ t('commerce.settlement.incentives.triggerAction') }}
              </DkButton>
            </div>
          </DkElevatedCard>

          <!-- Ingest Creator Telemetry Batch -->
          <DkElevatedCard padding="lg">
            <div class="dk-card-head">
              <DkIcon name="upload" :size="18" />
              <div>
                <h2>{{ t('commerce.settlement.incentives.telemetryTitle') }}</h2>
                <p class="dk-card-sub">{{ t('commerce.settlement.incentives.telemetryDesc') }}</p>
              </div>
            </div>

            <div class="dk-form-stack">
              <div class="dk-form-grid">
                <DkField
                  v-model="telemetryPeriodKey"
                  :label="t('commerce.settlement.incentives.fieldPeriodKey')"
                  placeholder="2026-11"
                  :required="true"
                />
                <DkSelect
                  v-model="telemetryMode"
                  :label="t('commerce.settlement.incentives.fieldMode')"
                  :options="telemetryModeOptions"
                />
              </div>

              <DkSwitch
                v-model="telemetryJsonMode"
                :label="t('commerce.settlement.incentives.jsonBatchMode')"
              />

              <DkField
                v-if="telemetryJsonMode"
                v-model="telemetryJsonText"
                type="textarea"
                :rows="5"
                :label="t('commerce.settlement.incentives.jsonBatchLabel')"
                :placeholder="telemetryJsonPlaceholder"
              />

              <div v-else class="dk-stack-sm">
                <div
                  v-for="row in telemetryRows"
                  :key="row.key"
                  class="dk-telemetry-row"
                >
                  <div class="dk-form-grid">
                    <DkSelect
                      v-model="row.workKind"
                      :label="t('commerce.settlement.incentives.fieldWorkKind')"
                      :options="workKindOptions"
                    />
                    <DkField
                      v-model="row.workId"
                      :label="t('commerce.settlement.incentives.fieldWorkId')"
                      placeholder="vid-001"
                      :required="true"
                    />
                  </div>
                  <div class="dk-form-grid">
                    <DkField
                      v-model="row.creatorUid"
                      type="number"
                      :label="t('commerce.settlement.incentives.fieldCreatorUid')"
                      placeholder="1001"
                    />
                    <DkField
                      v-model="row.creatorAccountId"
                      :label="t('commerce.settlement.incentives.fieldCreatorAccountId')"
                      placeholder="acct-uuid (optional)"
                    />
                  </div>
                  <div class="dk-form-grid">
                    <DkField
                      v-model="row.effectiveCompletionSeconds"
                      type="number"
                      :label="t('commerce.settlement.incentives.fieldCompletionSeconds')"
                      :required="true"
                    />
                    <DkField
                      v-model="row.weightedInteractions"
                      type="number"
                      :label="t('commerce.settlement.incentives.fieldWeightedInteractions')"
                      :required="true"
                    />
                  </div>
                  <div v-if="telemetryRows.length > 1" class="dk-row-end">
                    <DkButton
                      variant="text"
                      size="sm"
                      icon="trash"
                      @click="removeTelemetryRow(row.key)"
                    >
                      {{ t('commerce.common.remove') }}
                    </DkButton>
                  </div>
                </div>

                <div>
                  <DkButton variant="tonal" size="sm" icon="plus" @click="addTelemetryRow">
                    {{ t('commerce.settlement.incentives.addWorkRow') }}
                  </DkButton>
                </div>
              </div>

              <DkTonalRow v-if="lastTelemetryReceipt">
                <span>{{ lastTelemetryReceipt.periodKey }}</span>
                <DkBadge tone="success" size="sm">
                  {{
                    t('commerce.settlement.incentives.upsertedBadge', {
                      count: lastTelemetryReceipt.upserted,
                    })
                  }}
                </DkBadge>
              </DkTonalRow>
            </div>

            <div class="dk-card-footer">
              <DkButton
                v-if="canIncentivesWrite"
                variant="filled"
                icon="upload"
                :loading="ingestingTelemetry"
                @click="submitTelemetryBatch"
              >
                {{ t('commerce.settlement.incentives.ingestAction') }}
              </DkButton>
            </div>
          </DkElevatedCard>
        </div>

        <!-- Incentive Settlement Runs History -->
        <DkElevatedCard v-if="!highSec.elevated.value" padding="lg">
          <DkEmptyState
            icon="lock"
            :title="t('commerce.settlement.lockedEmptyTitle')"
            :description="t('commerce.settlement.incentives.lockedDesc')"
            :action-label="t('commerce.highSec.unlockButton')"
            @action="highSec.ensureElevated()"
          />
        </DkElevatedCard>

        <template v-else>
          <div class="dk-section-row">
            <strong class="dk-section-heading">
              {{ t('commerce.settlement.incentives.runsHistoryTitle') }}
            </strong>
            <DkButton
              variant="tonal"
              size="sm"
              icon="refresh"
              :loading="runsQ.isFetching.value"
              @click="runsQ.refetch()"
            >
              {{ t('commerce.common.refresh') }}
            </DkButton>
          </div>

          <DkDataTable
            :rows="incentiveRuns"
            :columns="runsColumns"
            row-key="runId"
            :active-key="selectedRun?.runId ?? null"
            :loading="runsQ.isFetching.value"
            :stale="runsQ.isPlaceholderData.value"
            :failed="runsQ.isError.value"
            @retry="runsQ.refetch()"
            :page="runsPage"
            :page-size="runsPageSize"
            :page-meta="
              runsQ.data.value
                ? {
                  page: runsQ.data.value.page,
                  pageSize: runsQ.data.value.pageSize,
                  total: runsQ.data.value.total,
                  hasMore: runsQ.data.value.hasMore,
                }
                : null
            "
            :empty-title="t('commerce.settlement.incentives.emptyRunsTitle')"
            :empty-description="t('commerce.settlement.incentives.emptyRunsDesc')"
            @update:page="p => { runsPage = p }"
            @update:page-size="s => { runsPageSize = s; runsPage = 1 }"
            :row-action-label="t('commerce.common.inspect')"
            @row-click="openRunDrawer"
          >
            <template #cell-runId="{ row }">
              <code class="dk-code-pill">{{ row.runId }}</code>
            </template>

            <template #cell-periodKey="{ row }">
              <DkBadge tone="primary" size="sm">{{ row.periodKey }}</DkBadge>
            </template>

            <template #cell-budget="{ row }">
              <div class="dk-cell-right dk-tabular">
                <strong>{{ formatMoneyCents(row.distributedCents, row.currency) }}</strong>
                <span class="dk-muted-xs">
                  / {{ formatMoneyCents(row.poolBudgetCents, row.currency) }}
                </span>
              </div>
            </template>

            <template #cell-works="{ row }">
              <span class="dk-tabular">
                {{ formatNumber(row.eligibleWorkCount) }} / -{{ formatNumber(row.excludedWorkCount) }}
              </span>
            </template>

            <template #cell-settledCreatorCount="{ row }">
              <strong class="dk-tabular">{{ formatNumber(row.settledCreatorCount) }}</strong>
            </template>

            <template #cell-status="{ row }">
              <DkBadge :tone="row.status === 'completed' ? 'success' : 'info'" size="sm">
                {{ row.status }}
              </DkBadge>
            </template>

            <template #cell-startedAt="{ row }">
              <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.startedAt) }}</span>
            </template>
          </DkDataTable>
        </template>
      </template>
    </DkStageTransition>

    <!-- Refund Dispute Detail Drawer -->
    <DkDrawer
      v-model:open="refundDrawerOpen"
      :title="t('commerce.settlement.refunds.drawerTitle')"
      :subtitle="selectedRefund?.orderId"
      width="md"
    >
      <div v-if="selectedRefund" class="dk-stack-sm">
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.colOrderId') }}</span>
          <code class="dk-code-pill">{{ selectedRefund.orderId }}</code>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRefund.txId">
          <span class="dk-muted-copy">{{ t('commerce.common.txId') }}</span>
          <code class="dk-code-pill">{{ selectedRefund.txId }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.colCategory') }}</span>
          <DkBadge tone="warning" size="sm">{{ selectedRefund.category }}</DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.buyerAccount') }}</span>
          <code class="dk-code-pill dk-break">{{ selectedRefund.buyerAccountId }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.recipientAccount') }}</span>
          <code class="dk-code-pill dk-break">{{ selectedRefund.recipientAccountId }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.grossFeeNet') }}</span>
          <span class="dk-tabular">
            {{ formatMoneyCents(selectedRefund.grossCents, selectedRefund.currency) }} ·
            {{ formatMoneyCents(selectedRefund.platformFeeCents, selectedRefund.currency) }} ·
            {{ formatMoneyCents(selectedRefund.netCents, selectedRefund.currency) }}
          </span>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRefund.refundProvider || selectedRefund.refundProviderTxId">
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.colProvider') }}</span>
          <code class="dk-code-pill">
            {{ selectedRefund.refundProvider || '—' }} / {{ selectedRefund.refundProviderTxId || '—' }}
          </code>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRefund.disputeReason">
          <span class="dk-muted-copy">{{ t('commerce.settlement.refunds.colReason') }}</span>
          <span class="dk-break">{{ selectedRefund.disputeReason }}</span>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.common.updatedAt') }}</span>
          <span class="dk-tabular">{{ formatDateTime(selectedRefund.updatedAt) }}</span>
        </DkTonalRow>
      </div>

      <template v-if="selectedRefund && canWalletWrite" #footer>
        <DkButton
          variant="tonal"
          @click="promptResolveRefund(selectedRefund, 'dismiss')"
        >
          {{ t('commerce.settlement.refunds.dismissDispute') }}
        </DkButton>
        <DkButton
          variant="danger"
          @click="promptResolveRefund(selectedRefund, 'complete_refund')"
        >
          {{ t('commerce.settlement.refunds.completeRefund') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Incentive Run Detail Drawer -->
    <DkDrawer
      v-model:open="runDrawerOpen"
      :title="t('commerce.settlement.incentives.runDrawerTitle')"
      :subtitle="selectedRun?.runId"
      width="md"
    >
      <div v-if="selectedRun" class="dk-stack-sm">
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.colPeriod') }}</span>
          <DkBadge tone="primary" size="sm">{{ selectedRun.periodKey }}</DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.common.status') }}</span>
          <DkBadge :tone="selectedRun.status === 'completed' ? 'success' : 'info'" size="sm">
            {{ selectedRun.status }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.poolBudget') }}</span>
          <strong class="dk-tabular">
            {{ formatMoneyCents(selectedRun.poolBudgetCents, selectedRun.currency) }}
          </strong>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.colDistributed') }}</span>
          <strong class="dk-tabular">
            {{ formatMoneyCents(selectedRun.distributedCents, selectedRun.currency) }}
          </strong>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.totalQualityScore') }}</span>
          <span class="dk-tabular">{{ formatNumber(selectedRun.totalQualityScore) }}</span>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.colWorks') }}</span>
          <span class="dk-tabular">
            {{
              t('commerce.settlement.incentives.worksEligibleExcluded', {
                eligible: formatNumber(selectedRun.eligibleWorkCount),
                excluded: formatNumber(selectedRun.excludedWorkCount),
              })
            }}
          </span>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.colCreators') }}</span>
          <strong class="dk-tabular">{{ formatNumber(selectedRun.settledCreatorCount) }}</strong>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.triggeredBy') }}</span>
          <code class="dk-code-pill dk-break">{{ selectedRun.triggeredBy }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.colStartedAt') }}</span>
          <span class="dk-tabular">{{ formatDateTime(selectedRun.startedAt) }}</span>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRun.completedAt">
          <span class="dk-muted-copy">{{ t('commerce.settlement.incentives.completedAt') }}</span>
          <span class="dk-tabular">{{ formatDateTime(selectedRun.completedAt) }}</span>
        </DkTonalRow>
      </div>
    </DkDrawer>

    <!-- Resolve Refund Dispute Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="resolveRefundDialogOpen"
      :title="
        resolveRefundAction === 'complete_refund'
          ? t('commerce.settlement.refunds.confirmRefundTitle')
          : t('commerce.settlement.refunds.confirmDismissTitle')
      "
      :impact-summary="
        t('commerce.settlement.refunds.confirmImpact', {
          orderId: resolveRefundTarget?.orderId ?? '',
          amount: resolveRefundTarget
            ? formatMoneyCents(resolveRefundTarget.grossCents, resolveRefundTarget.currency)
            : '—',
          action:
            resolveRefundAction === 'complete_refund'
              ? t('commerce.settlement.refunds.completeRefund')
              : t('commerce.settlement.refunds.dismissDispute'),
        })
      "
      :confirm-keyword="resolveRefundAction === 'complete_refund' ? 'REFUND' : 'DISMISS'"
      :keyword-label="t('commerce.common.confirmKeywordLabel')"
      :require-reason="true"
      :reason-label="t('commerce.common.auditReason')"
      :reason-placeholder="t('commerce.settlement.refunds.reasonPlaceholder')"
      :confirm-label="
        resolveRefundAction === 'complete_refund'
          ? t('commerce.settlement.refunds.completeRefund')
          : t('commerce.settlement.refunds.dismissDispute')
      "
      :cancel-label="t('commerce.common.cancel')"
      :loading="resolvingRefund"
      @confirm="confirmResolveRefund"
    />

    <!-- Manual Wallet Credit Danger Dialog (Keyword: CREDIT + Mandatory Audit Reason) -->
    <DkConfirmDangerDialog
      v-model:open="creditDialogOpen"
      :title="t('commerce.settlement.wallet.confirmTitle')"
      :impact-summary="
        t('commerce.settlement.wallet.confirmImpact', {
          uid: creditForm.uid.trim(),
          amount: creditPreviewAmount,
          cents: creditForm.amountCents.trim(),
          key: creditForm.idempotencyKey.trim(),
        })
      "
      confirm-keyword="CREDIT"
      :keyword-label="t('commerce.common.confirmKeywordLabel')"
      :require-reason="true"
      :reason-label="t('commerce.common.auditReason')"
      :reason-placeholder="t('commerce.settlement.wallet.reasonPlaceholder')"
      :confirm-label="t('commerce.settlement.wallet.confirmAction')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="crediting"
      @confirm="confirmCreditWallet"
    />

    <!-- Trigger Creator Incentive Settlement Run Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="triggerRunDialogOpen"
      :title="t('commerce.settlement.incentives.confirmRunTitle')"
      :impact-summary="
        t('commerce.settlement.incentives.confirmRunImpact', {
          periodKey: runPeriodKey.trim() || t('commerce.settlement.incentives.previousMonthAuto'),
        })
      "
      confirm-keyword="SETTLE"
      :keyword-label="t('commerce.common.confirmKeywordLabel')"
      :require-reason="false"
      :confirm-label="t('commerce.settlement.incentives.triggerAction')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="triggeringRun"
      @confirm="confirmTriggerRun"
    />
  </DkWorkPage>
</template>

<style scoped>

.dk-kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.dk-two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.dk-card-head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-bottom: 14px;
}

.dk-card-head h2 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 600;
}

.dk-card-sub {
  margin: 3px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-card-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.dk-section-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-section-heading {
  font-size: 14px;
  font-weight: 600;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.dk-idem-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.dk-telemetry-row {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-row-end {
  display: flex;
  justify-content: flex-end;
}

.dk-stack-sm {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-inline {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.dk-code-pill {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-low);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-cell-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.dk-cell-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  min-width: 0;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-muted-xs {
  font-size: 11px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-muted-block {
  margin: 8px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-chip-group,
.dk-row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dk-break {
  word-break: break-all;
}

@media (max-width: 1100px) {
  .dk-kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .dk-two-col {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .dk-kpi-grid,
  .dk-form-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
