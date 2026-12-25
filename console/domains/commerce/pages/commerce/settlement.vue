<script setup lang="ts">
import { HighSecSessionBanner, useHighSec, usePermission } from '~/platform/auth'
import {
  AdminUserPicker,
  reportApiErrorToast,
  useRouteQueryState,
  useUrlTableState,
  type PickedAdminUser,
} from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkIconButton,
  DkSection,
  DkSegmentedControl,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkSegmentOption,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef, watch } from 'vue'
import { HighSecCancelledError, useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  TELEMETRY_WORK_KINDS,
  formatMoneyCents,
  generateCreditIdempotencyKey,
  getPreviousMonthPeriodKey,
  isValidPeriodKey,
  parseMajorAmountToCents,
  type AdminCreditWalletResult,
  type AdminDebitWalletResult,
  type AdminPaymentOrder,
  type IncentiveRun,
  type IncentiveStatement,
  type IngestTelemetryResult,
  type LedgerEntry,
  type PaymentCallbackOutcome,
  type RefundDisputeOrder,
  type RefundDisputeResolveAction,
  type TelemetryIngestMode,
  type TelemetryItemRequest,
  type TelemetryWorkKind,
} from '../../types/commerce.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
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
type SettlementTabId = 'refunds' | 'wallet' | 'ledger' | 'orders' | 'incentives'
const activeTab = useRouteQueryState<SettlementTabId>('tab', 'refunds', {
  allowed: ['refunds', 'wallet', 'ledger', 'orders', 'incentives'] as const,
})

function generateDebitIdempotencyKey(): string {
  const rand = Math.random().toString(36).slice(2, 8)
  return `admin-debit-${Date.now()}-${rand}`
}

// ============================================================================
// 1. Refund Disputes (2 RequireBearerOnly Admin Endpoints)
// ============================================================================

const { state: refundTableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const refundPage = toRef(refundTableState, 'page')
const refundPageSize = toRef(refundTableState, 'pageSize')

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

const refundRows = computed<readonly RefundDisputeOrder[]>(() => refundsQ.data.value?.items ?? [])
const openRefundDisputeCount = computed(() => refundsQ.data.value?.total ?? refundRows.value.length)

const refundColumns = computed<DkTableColumn<RefundDisputeOrder>[]>(() => [
  { key: 'orderId', label: t('commerce.settlement.refunds.colOrderId'), width: '165px' },
  { key: 'parties', label: t('commerce.settlement.refunds.colParties'), minWidth: '180px' },
  { key: 'category', label: t('commerce.settlement.refunds.colCategory'), width: '125px' },
  { key: 'amounts', label: t('commerce.settlement.refunds.colAmounts'), width: '160px', align: 'right' },
  { key: 'provider', label: t('commerce.settlement.refunds.colProvider'), width: '145px' },
  { key: 'updatedAt', label: t('commerce.common.updatedAt'), width: '150px' },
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
  const target = resolveRefundTarget.value
  if (!target) return
  resolvingRefund.value = true
  try {
    const res = await api.resolveRefundDispute(target.orderId, {
      action: resolveRefundAction.value,
      reason: payload.reason,
    })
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
// 2. Wallet Inspector, Credit & Debit Reversal
// ============================================================================

const pickedWalletUid = ref<number | null>(null)
const pickedWalletUser = ref<PickedAdminUser | null>(null)
const walletCurrencyFilter = ref('CNY')
const walletMode = ref<'credit' | 'debit'>('credit')

const walletModeOptions = computed<DkSegmentOption[]>(() => [
  { value: 'credit', label: t('commerce.settlement.wallet.modeCredit') },
  { value: 'debit', label: t('commerce.settlement.wallet.modeDebit') },
])

const walletInspectQ = useQuery({
  queryKey: ['commerce', 'settlement', 'wallet-inspect', pickedWalletUid, walletCurrencyFilter],
  enabled: () => canWalletWrite.value && Boolean(pickedWalletUid.value && pickedWalletUid.value > 0),
  queryFn: ({ signal }) =>
    api.getAdminUserWallet(
      pickedWalletUid.value!,
      { currency: walletCurrencyFilter.value.trim().toUpperCase() || 'CNY', page: 1, pageSize: 10 },
      signal,
    ),
})

const creditForm = reactive({
  amountMajor: '',
  currency: 'CNY',
  idempotencyKey: generateCreditIdempotencyKey(),
})
const creditDialogOpen = ref(false)
const crediting = ref(false)
const lastCreditReceipt = ref<AdminCreditWalletResult | null>(null)
const sessionCredits = ref<AdminCreditWalletResult[]>([])

const debitForm = reactive({
  amountMajor: '',
  currency: 'CNY',
  referenceOrderId: '',
  idempotencyKey: generateDebitIdempotencyKey(),
})
const debitDialogOpen = ref(false)
const debiting = ref(false)
const lastDebitReceipt = ref<AdminDebitWalletResult | null>(null)

const creditUidNum = computed(() => pickedWalletUid.value ?? 0)
const creditAmountNum = computed(() => parseMajorAmountToCents(creditForm.amountMajor))
const creditAmountError = computed(() => {
  if (!creditForm.amountMajor.trim()) return undefined
  return creditAmountNum.value === null ? t('commerce.common.invalidMajorAmount') : undefined
})
const creditPreviewAmount = computed(() =>
  creditAmountNum.value !== null && creditAmountNum.value > 0
    ? formatMoneyCents(creditAmountNum.value, creditForm.currency || 'CNY')
    : '—',
)
const creditFormValid = computed(
  () =>
    Number.isSafeInteger(creditUidNum.value) &&
    creditUidNum.value > 0 &&
    creditAmountNum.value !== null &&
    creditAmountNum.value > 0 &&
    creditForm.currency.trim().length === 3 &&
    creditForm.idempotencyKey.trim().length > 0,
)

const debitAmountNum = computed(() => parseMajorAmountToCents(debitForm.amountMajor))
const debitAmountError = computed(() => {
  if (!debitForm.amountMajor.trim()) return undefined
  return debitAmountNum.value === null ? t('commerce.common.invalidMajorAmount') : undefined
})
const debitPreviewAmount = computed(() =>
  debitAmountNum.value !== null && debitAmountNum.value > 0
    ? formatMoneyCents(debitAmountNum.value, debitForm.currency || 'CNY')
    : '—',
)
const debitFormValid = computed(
  () =>
    Number.isSafeInteger(creditUidNum.value) &&
    creditUidNum.value > 0 &&
    debitAmountNum.value !== null &&
    debitAmountNum.value > 0 &&
    debitForm.currency.trim().length === 3 &&
    debitForm.referenceOrderId.trim().length > 0 &&
    debitForm.idempotencyKey.trim().length > 0,
)

function regenerateCreditKey() {
  creditForm.idempotencyKey = generateCreditIdempotencyKey()
}

function regenerateDebitKey() {
  debitForm.idempotencyKey = generateDebitIdempotencyKey()
}

function promptCreditWallet() {
  if (!creditFormValid.value) return
  creditDialogOpen.value = true
}

async function confirmCreditWallet(payload: { reason: string }) {
  if (!canWalletWrite.value) return
  if (!creditFormValid.value || creditAmountNum.value === null) return
  crediting.value = true
  try {
    const res = await api.creditUserWallet(creditUidNum.value, {
      amountCents: creditAmountNum.value,
      currency: creditForm.currency.trim().toUpperCase(),
      reason: payload.reason,
      idempotencyKey: creditForm.idempotencyKey.trim(),
    })
    lastCreditReceipt.value = res
    sessionCredits.value = [res, ...sessionCredits.value.slice(0, 19)]
    toast.success(
      t('commerce.settlement.wallet.creditSuccess', {
        uid: res.uid,
        amount: formatMoneyCents(res.amountCents, res.currency),
      }),
    )
    creditDialogOpen.value = false
    creditForm.amountMajor = ''
    creditForm.idempotencyKey = generateCreditIdempotencyKey()
    await walletInspectQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.wallet.creditFailed'))
  } finally {
    crediting.value = false
  }
}

function promptDebitWallet() {
  if (!debitFormValid.value) return
  debitDialogOpen.value = true
}

async function confirmDebitWallet(payload: { reason: string }) {
  if (!canWalletWrite.value) return
  if (!debitFormValid.value || debitAmountNum.value === null) return
  debiting.value = true
  try {
    const res = await api.debitUserWallet(creditUidNum.value, {
      amountCents: debitAmountNum.value,
      currency: debitForm.currency.trim().toUpperCase(),
      referenceOrderId: debitForm.referenceOrderId.trim(),
      reason: payload.reason,
      idempotencyKey: debitForm.idempotencyKey.trim(),
    })
    lastDebitReceipt.value = res
    toast.success(
      t('commerce.settlement.wallet.debitSuccess', {
        uid: res.uid,
        amount: formatMoneyCents(res.amountCents, res.currency),
      }),
    )
    debitDialogOpen.value = false
    debitForm.amountMajor = ''
    debitForm.referenceOrderId = ''
    debitForm.idempotencyKey = generateDebitIdempotencyKey()
    await walletInspectQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.wallet.debitFailed'))
  } finally {
    debiting.value = false
  }
}

// ============================================================================
// 3. Global Double-Entry Ledger & Global Orders Inspection
// ============================================================================

const ledgerPage = ref(1)
const ledgerPageSize = ref(20)
const ledgerUid = ref<number | null>(null)
const ledgerCategory = ref('')

const ledgerQ = useQuery({
  queryKey: ['commerce', 'settlement', 'ledger', ledgerPage, ledgerPageSize, ledgerUid, ledgerCategory],
  enabled: () => canWalletWrite.value && activeTab.value === 'ledger',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminLedger(
      {
        uid: ledgerUid.value ?? undefined,
        category: ledgerCategory.value.trim() || undefined,
        page: ledgerPage.value,
        pageSize: ledgerPageSize.value,
      },
      signal,
    ),
})

const ledgerColumns = computed<DkTableColumn<LedgerEntry>[]>(() => [
  { key: 'entryId', label: t('commerce.settlement.ledger.colEntry'), width: '175px' },
  { key: 'accounts', label: t('commerce.settlement.ledger.colAccounts'), minWidth: '240px' },
  { key: 'category', label: t('commerce.settlement.ledger.colCategory'), width: '150px' },
  { key: 'amountCents', label: t('commerce.settlement.ledger.colAmount'), width: '140px', align: 'right' },
  { key: 'createdAt', label: t('commerce.settlement.ledger.colCreatedAt'), width: '160px' },
])

const ordersPage = ref(1)
const ordersPageSize = ref(20)
const ordersStatus = ref('')
const ordersCategory = ref('')
const ordersBuyerUid = ref<number | null>(null)
const ordersRecipientUid = ref<number | null>(null)

const orderStatusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('commerce.common.allStatuses') },
  { value: 'pending', label: te(null, 'pending') },
  { value: 'settled', label: te(null, 'settled') },
  { value: 'failed', label: te(null, 'failed') },
  { value: 'refunded', label: te(null, 'refunded') },
  { value: 'refund_disputed', label: te(null, 'refund_disputed') },
])

const ordersQ = useQuery({
  queryKey: [
    'commerce',
    'settlement',
    'orders',
    ordersPage,
    ordersPageSize,
    ordersStatus,
    ordersCategory,
    ordersBuyerUid,
    ordersRecipientUid,
  ],
  enabled: () => canWalletWrite.value && activeTab.value === 'orders',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminOrders(
      {
        status: ordersStatus.value || undefined,
        category: ordersCategory.value.trim() || undefined,
        buyerUid: ordersBuyerUid.value ?? undefined,
        recipientUid: ordersRecipientUid.value ?? undefined,
        page: ordersPage.value,
        pageSize: ordersPageSize.value,
      },
      signal,
    ),
})

const ordersColumns = computed<DkTableColumn<AdminPaymentOrder>[]>(() => [
  { key: 'orderId', label: t('commerce.settlement.orders.colOrder'), width: '170px' },
  { key: 'parties', label: t('commerce.settlement.orders.colParties'), minWidth: '210px' },
  { key: 'category', label: t('commerce.settlement.orders.colCategory'), width: '130px' },
  { key: 'amounts', label: t('commerce.settlement.orders.colAmounts'), width: '160px', align: 'right' },
  { key: 'status', label: t('commerce.settlement.orders.colStatus'), width: '135px' },
  { key: 'createdAt', label: t('commerce.settlement.orders.colCreatedAt'), width: '155px' },
])

function orderStatusTone(status: string): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  if (status === 'settled') return 'success'
  if (status === 'refund_disputed') return 'danger'
  if (status === 'refunded' || status === 'pending') return 'warning'
  if (status === 'failed') return 'danger'
  return 'neutral'
}

// ============================================================================
// 4. Creator Incentives — Dry-Run, Statements, Telemetry & Settlement Runs
// ============================================================================

const runsPageQuery = useRouteQueryState('runsPage', '1')
const runsPageSizeQuery = useRouteQueryState('runsPageSize', '20')
const runsPage = computed({
  get: () => {
    const n = Number.parseInt(runsPageQuery.value, 10)
    return Number.isFinite(n) && n > 0 ? n : 1
  },
  set: (next: number) => {
    runsPageQuery.value = String(next)
  },
})
const runsPageSize = computed({
  get: () => {
    const n = Number.parseInt(runsPageSizeQuery.value, 10)
    return Number.isFinite(n) && n > 0 ? n : 20
  },
  set: (next: number) => {
    runsPageSizeQuery.value = String(next)
  },
})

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

const incentiveRuns = computed<readonly IncentiveRun[]>(() => runsQ.data.value?.items ?? [])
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
const statementsPage = ref(1)

const runStatementsQ = useQuery({
  queryKey: [
    'commerce',
    'settlement',
    'incentive-statements',
    () => selectedRun.value?.runId ?? '',
    statementsPage,
  ],
  enabled: () => Boolean(selectedRun.value?.runId) && runDrawerOpen.value && canIncentivesRead.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listIncentiveRunStatements(
      selectedRun.value!.runId,
      { page: statementsPage.value, pageSize: 20 },
      signal,
    ),
})

const statementColumns = computed<DkTableColumn<IncentiveStatement>[]>(() => [
  { key: 'creator', label: t('commerce.settlement.incentives.colCreator'), minWidth: '150px' },
  { key: 'totalAdjustedScore', label: t('commerce.settlement.incentives.colScore'), width: '105px', align: 'right' },
  { key: 'works', label: t('commerce.settlement.incentives.colWorksCount'), width: '90px', align: 'right' },
  { key: 'totalPayoutCents', label: t('commerce.settlement.incentives.colPayout'), width: '130px', align: 'right' },
])

function openRunDrawer(row: IncentiveRun) {
  selectedRun.value = row
  statementsPage.value = 1
  runDrawerOpen.value = true
}

// Dry-run & Trigger Settlement Run
const runPeriodKey = ref(getPreviousMonthPeriodKey())
const triggerRunDialogOpen = ref(false)
const triggeringRun = ref(false)
const dryRunning = ref(false)
const dryRunPreview = ref<IncentiveRun | null>(null)
const lastTriggeredRun = ref<IncentiveRun | null>(null)

const runPeriodValid = computed(() => {
  const trimmed = runPeriodKey.value.trim()
  return trimmed === '' || isValidPeriodKey(trimmed)
})

async function executeDryRunPreview() {
  if (!canIncentivesWrite.value) return
  if (!runPeriodValid.value) {
    toast.warning(t('commerce.settlement.incentives.invalidPeriod'))
    return
  }
  dryRunning.value = true
  try {
    const trimmed = runPeriodKey.value.trim()
    const res = await api.triggerIncentiveRun({
      ...(trimmed ? { periodKey: trimmed } : {}),
      dryRun: true,
    })
    dryRunPreview.value = res
    toast.success(
      t('commerce.settlement.incentives.dryRunSuccess', {
        periodKey: res.periodKey,
        distributed: formatMoneyCents(res.distributedCents, res.currency),
      }),
    )
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.settlement.incentives.dryRunFailed'))
  } finally {
    dryRunning.value = false
  }
}

function promptTriggerRun() {
  if (!runPeriodValid.value) {
    toast.warning(t('commerce.settlement.incentives.invalidPeriod'))
    return
  }
  triggerRunDialogOpen.value = true
}

async function confirmTriggerRun() {
  if (!canIncentivesWrite.value) return
  triggeringRun.value = true
  try {
    const trimmed = runPeriodKey.value.trim()
    const res = await api.triggerIncentiveRun(trimmed ? { periodKey: trimmed } : {})
    lastTriggeredRun.value = res
    dryRunPreview.value = null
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

function parseTelemetryJsonItems(rawJson: string): {
  items: TelemetryItemRequest[] | null
  errorKey?: 'commerce.settlement.incentives.jsonSyntaxError' | 'commerce.settlement.incentives.invalidJsonBatch'
  syntaxDetail?: string
} {
  const trimmed = rawJson.trim()
  if (!trimmed) {
    return { items: null }
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(trimmed)
  } catch (err) {
    return {
      items: null,
      errorKey: 'commerce.settlement.incentives.jsonSyntaxError',
      syntaxDetail: err instanceof Error ? err.message : 'Invalid JSON',
    }
  }
  if (!Array.isArray(parsed) || parsed.length === 0) {
    return { items: null, errorKey: 'commerce.settlement.incentives.invalidJsonBatch' }
  }
  const items: TelemetryItemRequest[] = []
  for (const raw of parsed) {
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) {
      return { items: null, errorKey: 'commerce.settlement.incentives.invalidJsonBatch' }
    }
    const rec = raw as Record<string, unknown>
    const workKind = String(rec.workKind ?? '').trim()
    const workId = String(rec.workId ?? '').trim()
    const effSec = Number(rec.effectiveCompletionSeconds)
    const interactions = Number(rec.weightedInteractions)
    if (!workKind || !workId || !Number.isFinite(effSec) || !Number.isFinite(interactions)) {
      return { items: null, errorKey: 'commerce.settlement.incentives.invalidJsonBatch' }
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
  return { items }
}

const telemetryPeriodValid = computed(() => isValidPeriodKey(telemetryPeriodKey.value.trim()))
const telemetryJsonCheck = computed(() => parseTelemetryJsonItems(telemetryJsonText.value))
const telemetryJsonError = computed(() => {
  if (!telemetryJsonMode.value || !telemetryJsonText.value.trim()) return undefined
  if (telemetryJsonCheck.value.errorKey === 'commerce.settlement.incentives.jsonSyntaxError') {
    return t('commerce.settlement.incentives.jsonSyntaxError', {
      detail: telemetryJsonCheck.value.syntaxDetail ?? '',
    })
  }
  if (telemetryJsonCheck.value.errorKey) {
    return t(telemetryJsonCheck.value.errorKey)
  }
  return undefined
})
const telemetryCanSubmit = computed(() => {
  if (!telemetryPeriodValid.value) return false
  if (telemetryJsonMode.value) {
    return telemetryJsonCheck.value.items !== null
  }
  return true
})

function buildTelemetryItemsPayload(): TelemetryItemRequest[] | null {
  if (telemetryJsonMode.value) {
    const res = telemetryJsonCheck.value
    if (!res.items) {
      toast.warning(t('commerce.settlement.incentives.invalidJsonBatch'))
      return null
    }
    return res.items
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

watch(highSec.explicitLockCount, () => {
  queryClient.removeQueries({ queryKey: ['commerce', 'settlement'] })
  refundDrawerOpen.value = false
  runDrawerOpen.value = false
  selectedRefund.value = null
  lastRefundResolution.value = null
  lastCreditReceipt.value = null
  lastDebitReceipt.value = null
  sessionCredits.value = []
  selectedRun.value = null
  dryRunPreview.value = null
  lastTriggeredRun.value = null
  lastTelemetryReceipt.value = null
})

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

function jumpToUser(uid?: number | null) {
  if (uid && uid > 0) {
    void navigateEntity({ kind: 'account', uid })
  }
}

const tabs = computed<DkTabItem[]>(() =>
  [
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
      id: 'ledger',
      label: t('commerce.settlement.tabLedger'),
      icon: 'file-text',
    },
    {
      id: 'orders',
      label: t('commerce.settlement.tabOrders'),
      icon: 'shopping-bag',
    },
    {
      id: 'incentives',
      label: t('commerce.settlement.tabIncentives'),
      icon: 'coins',
      badge: highSec.elevated.value && runsQ.isSuccess.value ? totalRunsCount.value : undefined,
    },
  ].filter(tab => (tab.id === 'incentives' ? canIncentivesRead.value : canWalletWrite.value)),
)

watch(
  tabs,
  (list) => {
    if (list.length && !list.some(tab => tab.id === activeTab.value)) {
      activeTab.value = list[0]!.id as SettlementTabId
    }
  },
  { immediate: true },
)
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

    <DkBanner tone="info">
      {{ t('commerce.settlement.externalGatewayScopeNotice') }}
    </DkBanner>

    <DkGrid cols="auto" min-item-width="210px" gap="md">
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
        :loading="highSec.elevated.value && refundsQ.isPending.value && !refundsQ.isFetched.value"
        :refreshing="highSec.elevated.value && refundsQ.isFetching.value && refundsQ.isFetched.value"
      />
      <DkStatCard
        v-if="canIncentivesRead"
        :label="t('commerce.settlement.kpiIncentiveRuns')"
        :value="highSec.elevated.value && runsQ.isSuccess.value ? formatNumber(totalRunsCount) : '—'"
        icon="coins"
        tone="primary"
        :loading="highSec.elevated.value && runsQ.isPending.value && !runsQ.isFetched.value"
        :refreshing="highSec.elevated.value && runsQ.isFetching.value && runsQ.isFetched.value"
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
        :loading="highSec.elevated.value && runsQ.isPending.value && !runsQ.isFetched.value"
        :refreshing="highSec.elevated.value && runsQ.isFetching.value && runsQ.isFetched.value"
      />
      <DkStatCard
        v-if="canWalletWrite"
        :label="t('commerce.settlement.kpiSessionCredits')"
        :value="formatNumber(sessionCredits.length)"
        :hint="t('commerce.settlement.kpiSessionCreditsHint')"
        icon="wallet"
        :loading="false"
        :refreshing="crediting || debiting"
      />
    </DkGrid>

    <DkTabs
      :model-value="activeTab"
      :items="tabs"
      :label="t('commerce.settlement.title')"
      @update:model-value="v => { activeTab = v as SettlementTabId }"
    />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- TAB 1: Refund Disputes -->
      <template v-if="canWalletWrite && activeTab === 'refunds'">
        <DkBanner
          v-if="lastRefundResolution"
          tone="success"
          :title="t('commerce.settlement.refunds.receiptTitle')"
        >
          <DkStack direction="row" align="center" gap="sm" wrap>
            <DkBadge tone="success" size="sm">{{ te(null, lastRefundResolution.status) }}</DkBadge>
            <DkText as="code" variant="mono">{{ lastRefundResolution.orderId }}</DkText>
            <DkText tabular>
              {{ formatMoneyCents(lastRefundResolution.grossCents, lastRefundResolution.currency) }}
              · {{ t('commerce.settlement.refunds.netLabel') }}
              {{ formatMoneyCents(lastRefundResolution.netCents, lastRefundResolution.currency) }}
            </DkText>
          </DkStack>
          <template #actions>
            <DkButton variant="text" size="sm" icon="x" @click="lastRefundResolution = null">
              {{ t('commerce.common.dismiss') }}
            </DkButton>
          </template>
        </DkBanner>

        <DkSection v-if="!highSec.elevated.value" padding="lg">
          <DkEmptyState
            icon="lock"
            :title="t('commerce.settlement.lockedEmptyTitle')"
            :description="t('commerce.settlement.refunds.lockedDesc')"
            :action-label="t('commerce.highSec.unlockButton')"
            @action="highSec.ensureElevated()"
          />
        </DkSection>

        <template v-else>
          <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.tableHint') }}</DkText>
            <DkButton
              variant="tonal"
              size="sm"
              icon="refresh"
              :loading="refundsQ.isFetching.value"
              @click="refundsQ.refetch()"
            >
              {{ t('commerce.common.refresh') }}
            </DkButton>
          </DkStack>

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
              <DkText as="code" variant="mono">{{ row.orderId }}</DkText>
            </template>

            <template #cell-parties="{ row }">
              <DkStack gap="xs">
                <DkButton
                  v-if="row.buyer?.uid"
                  variant="text"
                  size="sm"
                  class="dk-tabular"
                  @click.stop="jumpToUser(row.buyer.uid)"
                >
                  {{ row.buyer.nickname || row.buyer.username || `uid:${row.buyer.uid}` }}
                </DkButton>
                <DkText v-else variant="caption" tone="muted" truncate>{{ row.buyerAccountId }}</DkText>
                <DkButton
                  v-if="row.recipient?.uid"
                  variant="text"
                  size="sm"
                  class="dk-tabular"
                  @click.stop="jumpToUser(row.recipient.uid)"
                >
                  → {{ row.recipient.nickname || row.recipient.username || `uid:${row.recipient.uid}` }}
                </DkButton>
                <DkText v-else variant="caption" tone="muted" truncate>→ {{ row.recipientAccountId }}</DkText>
              </DkStack>
            </template>

            <template #cell-category="{ row }">
              <DkBadge tone="warning" size="sm">{{ te(null, row.category) }}</DkBadge>
            </template>

            <template #cell-amounts="{ row }">
              <DkStack align="end" gap="xs">
                <DkText as="strong" variant="body-strong" tabular>
                  {{ formatMoneyCents(row.grossCents, row.currency) }}
                </DkText>
                <DkText variant="caption" tone="muted" tabular>
                  {{ t('commerce.settlement.refunds.netLabel') }}
                  {{ formatMoneyCents(row.netCents, row.currency) }}
                </DkText>
              </DkStack>
            </template>

            <template #cell-provider="{ row }">
              <DkStack gap="xs">
                <DkText>{{ row.refundProvider || '—' }}</DkText>
                <DkText v-if="row.refundEventId" variant="caption" tone="muted">{{ row.refundEventId }}</DkText>
              </DkStack>
            </template>

            <template #cell-updatedAt="{ row }">
              <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
            </template>

            <template #cell-actions="{ row }">
              <DkStack v-if="canWalletWrite" direction="row" align="center" justify="end" gap="xs">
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
              </DkStack>
            </template>
          </DkDataTable>
        </template>
      </template>

      <!-- TAB 2: Wallet Inspector + Manual Credit / Debit Reversal -->
      <template v-else-if="canWalletWrite && activeTab === 'wallet'">
        <DkSection padding="lg" :busy="walletInspectQ.isFetching.value">
          <template #header>
            <DkStack direction="row" align="start" gap="sm">
              <DkIcon name="wallet" :size="18" />
              <DkStack gap="xs">
                <DkText as="h2" variant="section-title">{{ t('commerce.settlement.wallet.inspectTitle') }}</DkText>
                <DkText as="p" variant="caption" tone="muted">{{ t('commerce.settlement.wallet.inspectSubtitle') }}</DkText>
              </DkStack>
            </DkStack>
          </template>

          <DkGrid :cols="2" gap="md">
            <AdminUserPicker
              v-model="pickedWalletUid"
              :selected-user="pickedWalletUser"
              :label="t('commerce.settlement.wallet.pickUserLabel')"
              :placeholder="t('commerce.settlement.wallet.pickUserPlaceholder')"
              @select="u => { pickedWalletUser = u }"
            />
            <DkField
              v-model="walletCurrencyFilter"
              :label="t('commerce.common.currency')"
              placeholder="CNY"
              :maxlength="3"
            />
          </DkGrid>

          <template v-if="walletInspectQ.data.value">
            <DkGrid cols="auto" min-item-width="180px" gap="sm">
              <DkStatCard
                :label="t('commerce.settlement.wallet.balanceAvailable')"
                :value="formatMoneyCents(walletInspectQ.data.value.wallet.balanceCents, walletInspectQ.data.value.wallet.currency)"
                icon="wallet"
                tone="primary"
              />
              <DkStatCard
                :label="t('commerce.settlement.wallet.balanceFrozen')"
                :value="formatMoneyCents(walletInspectQ.data.value.wallet.frozenCents, walletInspectQ.data.value.wallet.currency)"
                icon="lock"
              />
              <DkStatCard
                :label="t('commerce.settlement.wallet.earningsAvailable')"
                :value="formatMoneyCents(walletInspectQ.data.value.wallet.earningsAvailableCents, walletInspectQ.data.value.wallet.currency)"
                icon="coins"
                :tone="walletInspectQ.data.value.wallet.earningsWithdrawalFrozen ? 'danger' : 'success'"
                :hint="
                  walletInspectQ.data.value.wallet.earningsWithdrawalFrozen
                    ? t('commerce.settlement.wallet.withdrawalFrozen')
                    : t('commerce.settlement.wallet.withdrawalNormal')
                "
              />
            </DkGrid>

            <DkStack v-if="walletInspectQ.data.value.entries.length > 0" gap="xs">
              <DkText as="strong" variant="body-strong">{{ t('commerce.settlement.wallet.recentEntriesTitle') }}</DkText>
              <DkTonalRow v-for="entry in walletInspectQ.data.value.entries.slice(0, 6)" :key="entry.entryId">
                <DkStack direction="row" align="center" gap="xs" wrap>
                  <DkBadge tone="neutral" size="sm">{{ te(null, entry.category) }}</DkBadge>
                  <DkText as="code" variant="mono">{{ entry.txId }}</DkText>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(entry.createdAt) }}</DkText>
                </DkStack>
                <DkText as="strong" variant="body-strong" tabular>
                  {{ formatMoneyCents(entry.amountCents, entry.currency) }}
                </DkText>
              </DkTonalRow>
            </DkStack>
          </template>

          <DkText v-else variant="caption" tone="muted">
            {{ t('commerce.settlement.wallet.emptyPickHint') }}
          </DkText>
        </DkSection>

        <DkGrid :cols="2" gap="lg">
          <DkSection padding="lg" :busy="crediting || debiting">
            <template #header>
              <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
                <DkStack gap="xs">
                  <DkText as="h2" variant="section-title">
                    {{
                      walletMode === 'credit'
                        ? t('commerce.settlement.wallet.title')
                        : t('commerce.settlement.wallet.debitTitle')
                    }}
                  </DkText>
                  <DkText as="p" variant="caption" tone="muted">
                    {{
                      walletMode === 'credit'
                        ? t('commerce.settlement.wallet.subtitle')
                        : t('commerce.settlement.wallet.debitSubtitle')
                    }}
                  </DkText>
                </DkStack>
                <DkSegmentedControl v-model="walletMode" :options="walletModeOptions" />
              </DkStack>
            </template>

            <template v-if="walletMode === 'credit'">
              <DkGrid :cols="2" gap="md">
                <DkField
                  v-model="creditForm.amountMajor"
                  :label="t('commerce.settlement.wallet.fieldAmountCents')"
                  placeholder="10.00"
                  :error="creditAmountError"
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
              </DkGrid>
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
            </template>

            <template v-else>
              <DkGrid :cols="2" gap="md">
                <DkField
                  v-model="debitForm.amountMajor"
                  :label="t('commerce.settlement.wallet.fieldDebitAmount')"
                  placeholder="10.00"
                  :error="debitAmountError"
                  :supporting-text="
                    t('commerce.common.formattedPreview', { value: debitPreviewAmount })
                  "
                  :required="true"
                />
                <DkField
                  v-model="debitForm.currency"
                  :label="t('commerce.common.currency')"
                  placeholder="CNY"
                  :maxlength="3"
                  :required="true"
                />
              </DkGrid>
              <DkField
                v-model="debitForm.referenceOrderId"
                :label="t('commerce.settlement.wallet.fieldReferenceOrderId')"
                :placeholder="t('commerce.settlement.wallet.referenceOrderPlaceholder')"
                :required="true"
              />
              <div class="dk-idem-row">
                <DkField
                  v-model="debitForm.idempotencyKey"
                  :label="t('commerce.settlement.wallet.fieldIdempotencyKey')"
                  :supporting-text="t('commerce.settlement.wallet.idempotencyHint')"
                  :required="true"
                />
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="refresh"
                  @click="regenerateDebitKey"
                >
                  {{ t('commerce.settlement.wallet.newKey') }}
                </DkButton>
              </div>
            </template>

            <template v-if="canWalletWrite" #footer>
              <DkButton
                v-if="walletMode === 'credit'"
                variant="danger"
                icon="shield-alert"
                :disabled="!creditFormValid"
                @click="promptCreditWallet"
              >
                {{ t('commerce.settlement.wallet.creditAction') }}
              </DkButton>
              <DkButton
                v-else
                variant="danger"
                icon="shield-alert"
                :disabled="!debitFormValid"
                @click="promptDebitWallet"
              >
                {{ t('commerce.settlement.wallet.debitAction') }}
              </DkButton>
            </template>
          </DkSection>

          <DkSection padding="lg">
            <template #header>
              <DkStack direction="row" align="start" gap="sm">
                <DkIcon name="shield-check" :size="18" />
                <DkStack gap="xs">
                  <DkText as="h2" variant="section-title">{{ t('commerce.settlement.wallet.receiptTitle') }}</DkText>
                  <DkText as="p" variant="caption" tone="muted">{{ t('commerce.settlement.wallet.receiptSubtitle') }}</DkText>
                </DkStack>
              </DkStack>
            </template>

            <DkStack v-if="walletMode === 'debit' && lastDebitReceipt" gap="sm">
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.fieldUid') }}</DkText>
                <DkButton variant="text" size="sm" class="dk-tabular" @click="jumpToUser(lastDebitReceipt.uid)">
                  uid:{{ lastDebitReceipt.uid }}
                </DkButton>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.fieldDebitAmount') }}</DkText>
                <DkText as="strong" variant="body-strong" tabular>
                  -{{ formatMoneyCents(lastDebitReceipt.amountCents, lastDebitReceipt.currency) }}
                </DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.balanceAfter') }}</DkText>
                <DkText as="strong" variant="body-strong" tabular>
                  {{ formatMoneyCents(lastDebitReceipt.balanceAfter, lastDebitReceipt.currency) }}
                </DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.fieldReferenceOrderId') }}</DkText>
                <DkText as="code" variant="mono">{{ lastDebitReceipt.referenceOrderId }}</DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.common.txId') }}</DkText>
                <DkText as="code" variant="mono">{{ lastDebitReceipt.txId }}</DkText>
              </DkTonalRow>
            </DkStack>

            <DkStack v-else-if="lastCreditReceipt" gap="sm">
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.fieldUid') }}</DkText>
                <DkButton
                  variant="text"
                  size="sm"
                  class="dk-tabular"
                  @click="jumpToUser(lastCreditReceipt.uid)"
                >
                  uid:{{ lastCreditReceipt.uid }}
                </DkButton>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.creditedAmount') }}</DkText>
                <DkStack direction="row" align="center" gap="xs" wrap>
                  <DkText as="strong" variant="body-strong" tabular>
                    {{ formatMoneyCents(lastCreditReceipt.amountCents, lastCreditReceipt.currency) }}
                  </DkText>
                  <DkBadge v-if="lastCreditReceipt.idempotent" tone="info" size="sm">
                    {{ t('commerce.common.idempotentReplay') }}
                  </DkBadge>
                </DkStack>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.wallet.balanceAfter') }}</DkText>
                <DkText as="strong" variant="body-strong" tabular>
                  {{ formatMoneyCents(lastCreditReceipt.balanceAfter, lastCreditReceipt.currency) }}
                </DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.common.txId') }}</DkText>
                <DkStack direction="row" align="center" gap="xs" wrap>
                  <DkText as="code" variant="mono">{{ lastCreditReceipt.txId }}</DkText>
                  <DkIconButton
                    icon="copy"
                    :label="t('commerce.settlement.copyTransactionId')"
                    @click="copyText(lastCreditReceipt.txId)"
                  />
                </DkStack>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.colOrderId') }}</DkText>
                <DkText as="code" variant="mono">{{ lastCreditReceipt.orderId }}</DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.common.createdAt') }}</DkText>
                <DkText tabular>{{ formatDateTime(lastCreditReceipt.createdAt) }}</DkText>
              </DkTonalRow>
            </DkStack>

            <DkText v-else as="p" variant="caption" tone="muted">
              {{ t('commerce.settlement.wallet.noReceiptYet') }}
            </DkText>
          </DkSection>
        </DkGrid>

        <DkSection
          v-if="sessionCredits.length > 0"
          padding="md"
          :title="t('commerce.settlement.wallet.sessionLogTitle')"
        >
          <DkStack gap="sm">
            <DkTonalRow v-for="rec in sessionCredits" :key="rec.txId">
              <DkStack direction="row" align="center" gap="xs" wrap>
                <DkText as="code" variant="mono">{{ rec.txId }}</DkText>
                <DkText tabular>uid:{{ rec.uid }}</DkText>
              </DkStack>
              <DkText as="strong" variant="body-strong" tabular>
                +{{ formatMoneyCents(rec.amountCents, rec.currency) }}
              </DkText>
            </DkTonalRow>
          </DkStack>
        </DkSection>
      </template>

      <!-- TAB 3: Global Double-Entry Ledger -->
      <template v-else-if="canWalletWrite && activeTab === 'ledger'">
        <DkDataTable
          :rows="ledgerQ.data.value?.items ?? []"
          :columns="ledgerColumns"
          row-key="entryId"
          :loading="ledgerQ.isFetching.value"
          :stale="ledgerQ.isPlaceholderData.value"
          :failed="ledgerQ.isError.value"
          @retry="ledgerQ.refetch()"
          :page="ledgerPage"
          :page-size="ledgerPageSize"
          :page-meta="
            ledgerQ.data.value
              ? {
                page: ledgerQ.data.value.page,
                pageSize: ledgerQ.data.value.pageSize,
                total: ledgerQ.data.value.total,
                hasMore: ledgerQ.data.value.hasMore,
              }
              : null
          "
          :empty-title="t('commerce.settlement.ledger.emptyTitle')"
          :empty-description="t('commerce.settlement.ledger.emptyDesc')"
          @update:page="p => { ledgerPage = p }"
          @update:page-size="s => { ledgerPageSize = s; ledgerPage = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="Boolean(ledgerUid || ledgerCategory)"
              :loading="ledgerQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { ledgerUid = null; ledgerCategory = ''; ledgerPage = 1 }"
              @refresh="ledgerQ.refetch()"
            >
              <AdminUserPicker
                v-model="ledgerUid"
                :label="t('commerce.settlement.ledger.filterUser')"
                :placeholder="t('commerce.settlement.wallet.pickUserPlaceholder')"
              />
              <DkField
                v-model="ledgerCategory"
                :label="t('commerce.settlement.ledger.filterCategory')"
                :placeholder="t('commerce.settlement.ledger.categoryPlaceholder')"
              />
            </DkFilterBar>
          </template>
          <template #cell-entryId="{ row }">
            <DkStack gap="xs">
              <DkText as="code" variant="mono">{{ row.txId }}</DkText>
              <DkText v-if="row.orderId" variant="caption" tone="muted">{{ row.orderId }}</DkText>
            </DkStack>
          </template>
          <template #cell-accounts="{ row }">
            <DkText as="code" variant="mono" class="dk-break">
              {{ row.debitAccount }} → {{ row.creditAccount }}
            </DkText>
          </template>
          <template #cell-category="{ row }">
            <DkBadge tone="info" size="sm">{{ te(null, row.category) }}</DkBadge>
          </template>
          <template #cell-amountCents="{ row }">
            <DkText as="strong" variant="body-strong" tabular>
              {{ formatMoneyCents(row.amountCents, row.currency) }}
            </DkText>
          </template>
          <template #cell-createdAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 4: Global Orders -->
      <template v-else-if="canWalletWrite && activeTab === 'orders'">
        <DkDataTable
          :rows="ordersQ.data.value?.items ?? []"
          :columns="ordersColumns"
          row-key="orderId"
          :loading="ordersQ.isFetching.value"
          :stale="ordersQ.isPlaceholderData.value"
          :failed="ordersQ.isError.value"
          @retry="ordersQ.refetch()"
          :page="ordersPage"
          :page-size="ordersPageSize"
          :page-meta="
            ordersQ.data.value
              ? {
                page: ordersQ.data.value.page,
                pageSize: ordersQ.data.value.pageSize,
                total: ordersQ.data.value.total,
                hasMore: ordersQ.data.value.hasMore,
              }
              : null
          "
          :empty-title="t('commerce.settlement.orders.emptyTitle')"
          :empty-description="t('commerce.settlement.orders.emptyDesc')"
          @update:page="p => { ordersPage = p }"
          @update:page-size="s => { ordersPageSize = s; ordersPage = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="Boolean(ordersStatus || ordersCategory || ordersBuyerUid || ordersRecipientUid)"
              :loading="ordersQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { ordersStatus = ''; ordersCategory = ''; ordersBuyerUid = null; ordersRecipientUid = null; ordersPage = 1 }"
              @refresh="ordersQ.refetch()"
            >
              <DkSelect
                v-model="ordersStatus"
                :label="t('commerce.settlement.orders.filterStatus')"
                :options="orderStatusOptions"
              />
              <DkField
                v-model="ordersCategory"
                :label="t('commerce.settlement.orders.filterCategory')"
                placeholder="charge"
              />
              <AdminUserPicker
                v-model="ordersBuyerUid"
                :label="t('commerce.settlement.orders.filterBuyer')"
                :placeholder="t('commerce.settlement.wallet.pickUserPlaceholder')"
              />
              <AdminUserPicker
                v-model="ordersRecipientUid"
                :label="t('commerce.settlement.orders.filterRecipient')"
                :placeholder="t('commerce.settlement.wallet.pickUserPlaceholder')"
              />
            </DkFilterBar>
          </template>
          <template #cell-orderId="{ row }">
            <DkStack gap="xs">
              <DkText as="code" variant="mono">{{ row.orderId }}</DkText>
              <DkText v-if="row.txId" variant="caption" tone="muted">{{ row.txId }}</DkText>
            </DkStack>
          </template>
          <template #cell-parties="{ row }">
            <DkStack gap="xs">
              <DkButton
                v-if="row.buyer?.uid"
                variant="text"
                size="sm"
                class="dk-tabular"
                @click.stop="jumpToUser(row.buyer.uid)"
              >
                {{ row.buyer.nickname || row.buyer.username || `uid:${row.buyer.uid}` }}
              </DkButton>
              <DkText v-else variant="caption" tone="muted" truncate>{{ row.buyerAccountId }}</DkText>
              <DkButton
                v-if="row.recipient?.uid"
                variant="text"
                size="sm"
                class="dk-tabular"
                @click.stop="jumpToUser(row.recipient.uid)"
              >
                → {{ row.recipient.nickname || row.recipient.username || `uid:${row.recipient.uid}` }}
              </DkButton>
              <DkText v-else variant="caption" tone="muted" truncate>→ {{ row.recipientAccountId }}</DkText>
            </DkStack>
          </template>
          <template #cell-category="{ row }">
            <DkBadge tone="neutral" size="sm">{{ te(null, row.category) }}</DkBadge>
          </template>
          <template #cell-amounts="{ row }">
            <DkStack align="end" gap="xs">
              <DkText as="strong" variant="body-strong" tabular>
                {{ formatMoneyCents(row.grossCents, row.currency) }}
              </DkText>
              <DkText variant="caption" tone="muted" tabular>
                {{ t('commerce.settlement.refunds.netLabel') }} {{ formatMoneyCents(row.netCents, row.currency) }}
              </DkText>
            </DkStack>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="orderStatusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 5: Creator Incentives (Dry-Run + Statements + Telemetry + Settlement Runs) -->
      <template v-else>
        <DkGrid :cols="2" gap="lg">
          <DkSection padding="lg" :busy="triggeringRun || dryRunning">
            <template #header>
              <DkStack direction="row" align="start" gap="sm">
                <DkIcon name="play" :size="18" />
                <DkStack gap="xs">
                  <DkText as="h2" variant="section-title">{{ t('commerce.settlement.incentives.triggerTitle') }}</DkText>
                  <DkText as="p" variant="caption" tone="muted">{{ t('commerce.settlement.incentives.triggerDesc') }}</DkText>
                </DkStack>
              </DkStack>
            </template>

            <DkField
              v-model="runPeriodKey"
              :label="t('commerce.settlement.incentives.fieldPeriodKey')"
              placeholder="2026-11"
              :supporting-text="t('commerce.settlement.incentives.periodKeyOptionalHint')"
              :error="!runPeriodValid ? t('commerce.settlement.incentives.invalidPeriod') : undefined"
            />

            <DkSection v-if="dryRunPreview" surface="low" padding="md">
              <template #header>
                <DkStack gap="xs">
                  <DkText as="strong" variant="body-strong">
                    {{ t('commerce.settlement.incentives.dryRunPreviewTitle') }} · {{ dryRunPreview.periodKey }}
                  </DkText>
                  <DkText variant="caption" tone="muted">
                    {{ t('commerce.settlement.incentives.dryRunPreviewDesc') }}
                  </DkText>
                </DkStack>
              </template>
              <DkStack gap="xs">
                <DkTonalRow>
                  <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.colDistributed') }}</DkText>
                  <DkText as="strong" variant="body-strong" tabular>
                    {{ formatMoneyCents(dryRunPreview.distributedCents, dryRunPreview.currency) }}
                    / {{ formatMoneyCents(dryRunPreview.poolBudgetCents, dryRunPreview.currency) }}
                  </DkText>
                </DkTonalRow>
                <DkTonalRow
                  v-for="stmt in (dryRunPreview.previewStatements ?? []).slice(0, 8)"
                  :key="stmt.statementId || stmt.creatorAccountId"
                >
                  <DkText variant="caption">
                    {{ stmt.creator?.nickname || stmt.creator?.username || (stmt.creator?.uid ? `uid:${stmt.creator.uid}` : stmt.creatorAccountId) }}
                    · {{ stmt.workBreakdown.length }}
                  </DkText>
                  <DkText as="strong" variant="body-strong" tabular>
                    {{ formatMoneyCents(stmt.totalPayoutCents, stmt.currency) }}
                  </DkText>
                </DkTonalRow>
              </DkStack>
            </DkSection>

            <DkTonalRow v-if="lastTriggeredRun">
              <DkStack gap="xs">
                <DkText as="strong" variant="body-strong">
                  {{ lastTriggeredRun.periodKey }} · {{ te(null, lastTriggeredRun.status) }}
                </DkText>
                <DkText variant="caption" tone="muted">
                  {{ lastTriggeredRun.runId }} ·
                  {{
                    t('commerce.settlement.incentives.creatorsSettled', {
                      count: lastTriggeredRun.settledCreatorCount,
                    })
                  }}
                </DkText>
              </DkStack>
              <DkText as="strong" variant="body-strong" tabular>
                {{ formatMoneyCents(lastTriggeredRun.distributedCents, lastTriggeredRun.currency) }}
              </DkText>
            </DkTonalRow>

            <template v-if="canIncentivesWrite" #footer>
              <DkButton
                variant="tonal"
                icon="eye"
                :disabled="!runPeriodValid"
                :loading="dryRunning"
                @click="executeDryRunPreview"
              >
                {{ t('commerce.settlement.incentives.dryRunAction') }}
              </DkButton>
              <DkButton
                variant="filled"
                icon="play"
                :disabled="!runPeriodValid"
                @click="promptTriggerRun"
              >
                {{ t('commerce.settlement.incentives.triggerAction') }}
              </DkButton>
            </template>
          </DkSection>

          <DkSection padding="lg" :busy="ingestingTelemetry">
            <template #header>
              <DkStack direction="row" align="start" gap="sm">
                <DkIcon name="upload" :size="18" />
                <DkStack gap="xs">
                  <DkText as="h2" variant="section-title">{{ t('commerce.settlement.incentives.telemetryTitle') }}</DkText>
                  <DkText as="p" variant="caption" tone="muted">{{ t('commerce.settlement.incentives.telemetryDesc') }}</DkText>
                </DkStack>
              </DkStack>
            </template>

            <DkGrid :cols="2" gap="md">
              <DkField
                v-model="telemetryPeriodKey"
                :label="t('commerce.settlement.incentives.fieldPeriodKey')"
                placeholder="2026-11"
                :error="!telemetryPeriodValid ? t('commerce.settlement.incentives.invalidPeriod') : undefined"
                :required="true"
              />
              <DkSelect
                v-model="telemetryMode"
                :label="t('commerce.settlement.incentives.fieldMode')"
                :options="telemetryModeOptions"
              />
            </DkGrid>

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
              :error="telemetryJsonError"
            />

            <DkStack v-else gap="sm">
              <DkSection
                v-for="row in telemetryRows"
                :key="row.key"
                surface="low"
                padding="sm"
              >
                <DkGrid :cols="2" gap="sm">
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
                </DkGrid>
                <DkGrid :cols="2" gap="sm">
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
                </DkGrid>
                <DkGrid :cols="2" gap="sm">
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
                </DkGrid>
                <template v-if="telemetryRows.length > 1" #footer>
                  <DkButton
                    variant="text"
                    size="sm"
                    icon="trash"
                    @click="removeTelemetryRow(row.key)"
                  >
                    {{ t('commerce.common.remove') }}
                  </DkButton>
                </template>
              </DkSection>

              <DkStack direction="row" align="center">
                <DkButton variant="tonal" size="sm" icon="plus" @click="addTelemetryRow">
                  {{ t('commerce.settlement.incentives.addWorkRow') }}
                </DkButton>
              </DkStack>
            </DkStack>

            <DkTonalRow v-if="lastTelemetryReceipt">
              <DkText tabular>{{ lastTelemetryReceipt.periodKey }}</DkText>
              <DkBadge tone="success" size="sm">
                {{
                  t('commerce.settlement.incentives.upsertedBadge', {
                    count: lastTelemetryReceipt.upserted,
                  })
                }}
              </DkBadge>
            </DkTonalRow>

            <template v-if="canIncentivesWrite" #footer>
              <DkButton
                variant="filled"
                icon="upload"
                :disabled="!telemetryCanSubmit"
                :loading="ingestingTelemetry"
                @click="submitTelemetryBatch"
              >
                {{ t('commerce.settlement.incentives.ingestAction') }}
              </DkButton>
            </template>
          </DkSection>
        </DkGrid>

        <DkSection v-if="!highSec.elevated.value" padding="lg">
          <DkEmptyState
            icon="lock"
            :title="t('commerce.settlement.lockedEmptyTitle')"
            :description="t('commerce.settlement.incentives.lockedDesc')"
            :action-label="t('commerce.highSec.unlockButton')"
            @action="highSec.ensureElevated()"
          />
        </DkSection>

        <template v-else>
          <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
            <DkText as="strong" variant="card-title">
              {{ t('commerce.settlement.incentives.runsHistoryTitle') }}
            </DkText>
            <DkButton
              variant="tonal"
              size="sm"
              icon="refresh"
              :loading="runsQ.isFetching.value"
              @click="runsQ.refetch()"
            >
              {{ t('commerce.common.refresh') }}
            </DkButton>
          </DkStack>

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
              <DkText as="code" variant="mono">{{ row.runId }}</DkText>
            </template>

            <template #cell-periodKey="{ row }">
              <DkBadge tone="primary" size="sm">{{ row.periodKey }}</DkBadge>
            </template>

            <template #cell-budget="{ row }">
              <DkStack align="end" gap="xs">
                <DkText as="strong" variant="body-strong" tabular>
                  {{ formatMoneyCents(row.distributedCents, row.currency) }}
                </DkText>
                <DkText variant="caption" tone="muted" tabular>
                  / {{ formatMoneyCents(row.poolBudgetCents, row.currency) }}
                </DkText>
              </DkStack>
            </template>

            <template #cell-works="{ row }">
              <DkText tabular>
                {{ formatNumber(row.eligibleWorkCount) }} / -{{ formatNumber(row.excludedWorkCount) }}
              </DkText>
            </template>

            <template #cell-settledCreatorCount="{ row }">
              <DkText as="strong" variant="body-strong" tabular>{{ formatNumber(row.settledCreatorCount) }}</DkText>
            </template>

            <template #cell-status="{ row }">
              <DkBadge :tone="row.status === 'completed' ? 'success' : 'info'" size="sm">
                {{ te(null, row.status) }}
              </DkBadge>
            </template>

            <template #cell-startedAt="{ row }">
              <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.startedAt) }}</DkText>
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
      <DkStack v-if="selectedRefund" gap="sm">
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.colOrderId') }}</DkText>
          <DkText as="code" variant="mono">{{ selectedRefund.orderId }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRefund.txId">
          <DkText variant="caption" tone="muted">{{ t('commerce.common.txId') }}</DkText>
          <DkText as="code" variant="mono">{{ selectedRefund.txId }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.colCategory') }}</DkText>
          <DkBadge tone="warning" size="sm">{{ te(null, selectedRefund.category) }}</DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.buyerAccount') }}</DkText>
          <DkButton
            v-if="selectedRefund.buyer?.uid"
            variant="text"
            size="sm"
            class="dk-tabular"
            @click="jumpToUser(selectedRefund.buyer.uid)"
          >
            {{ selectedRefund.buyer.nickname || selectedRefund.buyer.username }} (uid:{{ selectedRefund.buyer.uid }})
          </DkButton>
          <DkText v-else as="code" variant="mono" class="dk-break">{{ selectedRefund.buyerAccountId }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.recipientAccount') }}</DkText>
          <DkButton
            v-if="selectedRefund.recipient?.uid"
            variant="text"
            size="sm"
            class="dk-tabular"
            @click="jumpToUser(selectedRefund.recipient.uid)"
          >
            {{ selectedRefund.recipient.nickname || selectedRefund.recipient.username }} (uid:{{ selectedRefund.recipient.uid }})
          </DkButton>
          <DkText v-else as="code" variant="mono" class="dk-break">{{ selectedRefund.recipientAccountId }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.grossFeeNet') }}</DkText>
          <DkText tabular>
            {{ formatMoneyCents(selectedRefund.grossCents, selectedRefund.currency) }} ·
            {{ formatMoneyCents(selectedRefund.platformFeeCents, selectedRefund.currency) }} ·
            {{ formatMoneyCents(selectedRefund.netCents, selectedRefund.currency) }}
          </DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRefund.refundProvider || selectedRefund.refundProviderTxId">
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.colProvider') }}</DkText>
          <DkText as="code" variant="mono">
            {{ selectedRefund.refundProvider || '—' }} / {{ selectedRefund.refundProviderTxId || '—' }}
          </DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedRefund.disputeReason">
          <DkText variant="caption" tone="muted">{{ t('commerce.settlement.refunds.colReason') }}</DkText>
          <DkText class="dk-break">{{ selectedRefund.disputeReason }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.common.updatedAt') }}</DkText>
          <DkText tabular>{{ formatDateTime(selectedRefund.updatedAt) }}</DkText>
        </DkTonalRow>
      </DkStack>

      <template v-if="selectedRefund && canWalletWrite" #footer>
        <DkButton variant="tonal" @click="promptResolveRefund(selectedRefund, 'dismiss')">
          {{ t('commerce.settlement.refunds.dismissDispute') }}
        </DkButton>
        <DkButton variant="danger" @click="promptResolveRefund(selectedRefund, 'complete_refund')">
          {{ t('commerce.settlement.refunds.completeRefund') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Incentive Run Detail Drawer + Creator Statements -->
    <DkDrawer
      v-model:open="runDrawerOpen"
      :title="t('commerce.settlement.incentives.runDrawerTitle')"
      :subtitle="selectedRun?.runId"
      width="lg"
    >
      <DkStack v-if="selectedRun" gap="md">
        <DkStack gap="xs">
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.colPeriod') }}</DkText>
            <DkBadge tone="primary" size="sm">{{ selectedRun.periodKey }}</DkBadge>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.common.status') }}</DkText>
            <DkBadge :tone="selectedRun.status === 'completed' ? 'success' : 'info'" size="sm">
              {{ te(null, selectedRun.status) }}
            </DkBadge>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.poolBudget') }}</DkText>
            <DkText as="strong" variant="body-strong" tabular>
              {{ formatMoneyCents(selectedRun.poolBudgetCents, selectedRun.currency) }}
            </DkText>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.colDistributed') }}</DkText>
            <DkText as="strong" variant="body-strong" tabular>
              {{ formatMoneyCents(selectedRun.distributedCents, selectedRun.currency) }}
            </DkText>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.totalQualityScore') }}</DkText>
            <DkText tabular>{{ formatNumber(selectedRun.totalQualityScore) }}</DkText>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.colWorks') }}</DkText>
            <DkText tabular>
              {{
                t('commerce.settlement.incentives.worksEligibleExcluded', {
                  eligible: formatNumber(selectedRun.eligibleWorkCount),
                  excluded: formatNumber(selectedRun.excludedWorkCount),
                })
              }}
            </DkText>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.triggeredBy') }}</DkText>
            <DkText as="code" variant="mono" class="dk-break">{{ selectedRun.triggeredBy }}</DkText>
          </DkTonalRow>
          <DkTonalRow>
            <DkText variant="caption" tone="muted">{{ t('commerce.settlement.incentives.colStartedAt') }}</DkText>
            <DkText tabular>{{ formatDateTime(selectedRun.startedAt) }}</DkText>
          </DkTonalRow>
        </DkStack>

        <DkSection padding="md" :title="t('commerce.settlement.incentives.statementsTitle')">
          <DkDataTable
            :rows="runStatementsQ.data.value?.items ?? []"
            :columns="statementColumns"
            row-key="statementId"
            :loading="runStatementsQ.isFetching.value"
            :failed="runStatementsQ.isError.value"
            @retry="runStatementsQ.refetch()"
            :page="statementsPage"
            :page-size="20"
            :page-meta="
              runStatementsQ.data.value
                ? {
                  page: runStatementsQ.data.value.page,
                  pageSize: runStatementsQ.data.value.pageSize,
                  total: runStatementsQ.data.value.total,
                  hasMore: runStatementsQ.data.value.hasMore,
                }
                : null
            "
            :empty-title="t('commerce.settlement.incentives.emptyStatements')"
            @update:page="p => { statementsPage = p }"
          >
            <template #cell-creator="{ row }">
              <DkButton
                v-if="row.creator?.uid"
                variant="text"
                size="sm"
                class="dk-tabular"
                @click.stop="jumpToUser(row.creator.uid)"
              >
                {{ row.creator.nickname || row.creator.username || `uid:${row.creator.uid}` }}
              </DkButton>
              <DkText v-else as="code" variant="mono">{{ row.creatorAccountId || '—' }}</DkText>
            </template>
            <template #cell-totalAdjustedScore="{ row }">
              <DkText tabular>{{ row.totalAdjustedScore.toFixed(2) }}</DkText>
            </template>
            <template #cell-works="{ row }">
              <DkText tabular>{{ formatNumber(row.workBreakdown.length) }}</DkText>
            </template>
            <template #cell-totalPayoutCents="{ row }">
              <DkText as="strong" variant="body-strong" tabular>
                {{ formatMoneyCents(row.totalPayoutCents, row.currency) }}
              </DkText>
            </template>
          </DkDataTable>
        </DkSection>
      </DkStack>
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
          uid: String(creditUidNum),
          amount: creditPreviewAmount,
          cents: String(creditAmountNum ?? 0),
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

    <!-- Manual Wallet Debit Reversal Danger Dialog (Keyword: DEBIT + Mandatory Audit Reason) -->
    <DkConfirmDangerDialog
      v-model:open="debitDialogOpen"
      :title="t('commerce.settlement.wallet.confirmDebitTitle')"
      :impact-summary="
        t('commerce.settlement.wallet.confirmDebitImpact', {
          uid: String(creditUidNum),
          amount: debitPreviewAmount,
          orderId: debitForm.referenceOrderId.trim(),
        })
      "
      confirm-keyword="DEBIT"
      :keyword-label="t('commerce.common.confirmKeywordLabel')"
      :require-reason="true"
      :reason-label="t('commerce.common.auditReason')"
      :reason-placeholder="t('commerce.settlement.wallet.debitReasonPlaceholder')"
      :confirm-label="t('commerce.settlement.wallet.confirmDebitAction')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="debiting"
      @confirm="confirmDebitWallet"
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
.dk-idem-row {
  display: flex;
  align-items: flex-start;
  gap: var(--dk-space-2);
}

.dk-idem-row > :first-child {
  flex: 1 1 auto;
  min-inline-size: 0;
}

.dk-break {
  overflow-wrap: anywhere;
}
</style>
