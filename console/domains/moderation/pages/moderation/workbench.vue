<script setup lang="ts">
import { isWorkspaceShortcut, usePermittedTabs } from '~/platform/shell'
import { useAuth } from '~/platform/auth'
import { AdminAssetPreview, reportApiErrorToast, useApiClient, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkWorkPage,
  DkQueryError,
  DkQueueItem,
  DkBadge,
  DkBanner,
  DkButton,
  DkIconButton,
  DkCheckbox,
  DkDialog,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkKbd,
  DkMasterDetailLayout,
  DkRefreshVeil,
  DkSelect,
  DkSkeleton,
  DkSkeletonForm,
  DkSkeletonKeyValue,
  DkStack,
  DkStageTransition,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  sanitizePreviewHtml,
  useToast,
  type DkSelectOption,
  type DkTabItem,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import WorkbenchQaPanel from '../../components/WorkbenchQaPanel.vue'
import {
  buildSafeSnapshotHtml,
  CASE_DECISIONS,
  formatLeaseCountdown,
  MODERATION_CAPABILITIES,
  MODERATION_REASON_CATEGORIES,
  type ModerationBatchResolveResult,
  type ModerationCapability,
  type ModerationCase,
  type ModerationCaseDecision,
  type ModerationCaseSort,
  type ModerationCaseStatus,
  type ModerationReasonCategory,
} from '../../composables/moderationTypes.ts'
import {
  useBatchResolveModerationCasesMutation,
  useClaimModerationCaseMutation,
  useCreateJuryCaseMutation,
  useModerationCaseDetailQuery,
  useModerationCasesQuery,
  useReleaseModerationCaseMutation,
  useReopenModerationCaseMutation,
  useResolveModerationCaseMutation,
} from '../../composables/useModerationApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const toast = useToast()
const route = useRoute()
const auth = useAuth()
const apiClient = useApiClient()
const { navigateToEntity } = useEntityNavigator()

const { activeTab, allowed } = usePermittedTabs({
  queue: ['admin.moderation.cases.review'],
  qa: ['admin.moderation.qa.manage'],
})

const { state: tableState, hasActiveFilters, reset: resetTable } = useUrlTableState({
  pageSize: 20,
  sort: 'priority',
  filters: {
    status: 'open',
    targetType: '',
    minPriority: '',
    caseId: '',
  },
})

const casesQ = useModerationCasesQuery(() => ({
  status: tableState.filters.status as 'all' | ModerationCaseStatus | '',
  targetType: tableState.filters.targetType,
  minPriority: tableState.filters.minPriority,
  q: tableState.q,
  sort: (tableState.sort || 'priority') as ModerationCaseSort,
  page: tableState.page,
  pageSize: tableState.pageSize,
}), () => activeTab.value === 'queue')

// Best-effort reviewer account directory for hydrating UUID -> nickname (#uid)
const reviewerDirQ = useQuery({
  queryKey: ['moderation', 'reviewer-directory'],
  staleTime: 5 * 60 * 1000,
  enabled: () => activeTab.value === 'queue',
  queryFn: async ({ signal }) => {
    try {
      const page = await apiClient.requestList<{ accountId: string; uid: number; nickname?: string; username?: string }>(
        '/api/v1/admin/users',
        { query: { page: 1, pageSize: 100 }, signal },
      )
      const map: Record<string, string> = {}
      for (const u of page.items) {
        map[u.accountId] = `${u.nickname || u.username || 'User'} (#${u.uid})`
      }
      return map
    } catch {
      return {} as Record<string, string>
    }
  },
})

function formatActorLabel(accountId?: string): string {
  if (!accountId) return '—'
  if (auth.profile.value?.accountId === accountId) {
    const me = auth.profile.value
    return `${me.nickname || me.username || 'Me'} (#${me.uid})`
  }
  const hit = reviewerDirQ.data.value?.[accountId]
  if (hit) return hit
  return accountId.length > 14 ? `${accountId.slice(0, 8)}…` : accountId
}

const casesList = computed<readonly ModerationCase[]>(() => casesQ.data.value?.items ?? [])

// Keep selected case synced with URL query (?caseId=...)
watch(
  () => route.query.caseId,
  (val) => {
    const next = Array.isArray(val) ? String(val[0] ?? '') : val ? String(val) : ''
    if (next && next !== tableState.filters.caseId) {
      tableState.filters.caseId = next
      activeTab.value = 'queue'
    }
  },
)

watch(
  casesList,
  (items) => {
    if (!tableState.filters.caseId && items.length > 0 && items[0]) {
      tableState.filters.caseId = items[0].caseId
    }
  },
  { immediate: true },
)

const activeCaseId = computed(() => activeTab.value === 'queue' ? tableState.filters.caseId : '')
const caseDetailQ = useModerationCaseDetailQuery(activeCaseId)
const activeCase = computed(() => {
  const current = caseDetailQ.data.value?.case
  return !caseDetailQ.isError.value && current?.caseId === activeCaseId.value ? current : null
})
const sanitizedSnapshotBody = computed(() =>
  buildSafeSnapshotHtml(activeCase.value?.snapshot?.body, sanitizePreviewHtml),
)

// Live 1-second clock for lease lock countdown
const nowMs = ref(Date.now())
let clockTimer: ReturnType<typeof setInterval> | null = null

const leaseInfo = computed(() =>
  formatLeaseCountdown(activeCase.value?.leaseExpiresAt, nowMs.value),
)

const isLeasedByMe = computed(() => {
  const c = activeCase.value
  const myId = auth.profile.value?.accountId
  return Boolean(c?.leasedBy && myId && c.leasedBy === myId && leaseInfo.value.active)
})

const canAdjudicateActive = computed(() => {
  const st = activeCase.value?.status
  return allowed('queue') && (st === 'open' || st === 'in_review') && (!leaseInfo.value.active || isLeasedByMe.value)
})

const canReopenActive = computed(() => {
  const st = activeCase.value?.status
  return allowed('queue') && (st === 'resolved' || st === 'dismissed')
})

// Mutations
const claimMut = useClaimModerationCaseMutation()
const releaseMut = useReleaseModerationCaseMutation()
const resolveMut = useResolveModerationCaseMutation()
const reopenMut = useReopenModerationCaseMutation()
const batchResolveMut = useBatchResolveModerationCasesMutation()
const createJuryMut = useCreateJuryCaseMutation()

// Multi-select for batch resolve
const selectedCaseIds = ref<string[]>([])
const selectedSet = computed(() => new Set(selectedCaseIds.value))
const allPageSelected = computed(
  () => casesList.value.length > 0 && casesList.value.every(c => selectedSet.value.has(c.caseId)),
)

function toggleSelectAll(checked: boolean) {
  selectedCaseIds.value = checked ? casesList.value.map(c => c.caseId) : []
}

function toggleSelectCase(caseId: string, checked: boolean) {
  const next = new Set(selectedCaseIds.value)
  if (checked) next.add(caseId)
  else next.delete(caseId)
  selectedCaseIds.value = Array.from(next)
}

const hasSwitchedCase = ref(false)

function selectCase(caseId: string) {
  if (tableState.filters.caseId && tableState.filters.caseId !== caseId) {
    hasSwitchedCase.value = true
  }
  tableState.filters.caseId = caseId
}

function queueItemTitle(item: ModerationCase): string {
  return item.snapshot?.title || `${item.targetType}:${item.targetId}`
}

// Inline single-case resolution form
const initialResolveDraft = () => ({
  decision: 'dismiss',
  reason: '',
  violationClause: '',
  alsoRestrictCapability: false,
  capability: 'comment',
  durationSeconds: '86400',
  creditDelta: '0',
})

const resolveForm = reactive(initialResolveDraft())

// Quick resolve dialog (triggered by keyboard A / R)
const singleConfirm = ref(false)
const reopenConfirmOpen = ref(false)
const quickResolveOpen = ref(false)
const quickResolveDecision = ref<ModerationCaseDecision>('dismiss')
const quickResolveReason = ref('')

// Batch resolve dialog + danger confirmation
const batchOpen = ref(false)
const batchConfirmOpen = ref(false)
const batchResult = ref<ModerationBatchResolveResult | null>(null)
const batchForm = reactive({
  decision: 'dismiss',
  reason: '',
  violationClause: '',
  alsoRestrictCapability: false,
  capability: 'comment',
  durationSeconds: '86400',
  creditDelta: '0',
})

// Send to Jury quick dialog
const juryDialogOpen = ref(false)
const juryReasonCategory = ref('other')
const juryContextText = ref('')

watch(activeCaseId, () => {
  singleConfirm.value = false
  quickResolveOpen.value = false
  juryDialogOpen.value = false
  quickResolveReason.value = ''
  juryReasonCategory.value = 'other'
  juryContextText.value = ''
  Object.assign(resolveForm, initialResolveDraft())
}, { flush: 'sync' })

const queueBadge = computed(() => {
  const total = casesQ.data.value?.total
  return total == null ? '—' : total > 99 ? '99+' : total
})
const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'queue',
    label: t('moderation.workbench.tabQueue'),
    icon: 'shield-check',
    badge: queueBadge.value,
  },
  {
    id: 'qa',
    label: t('moderation.workbench.tabQa'),
    icon: 'list-checks',
  },
].filter(tab => allowed(tab.id)))

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'open', label: t('moderation.status.open') },
  { value: 'in_review', label: t('moderation.status.in_review') },
  { value: 'resolved', label: t('moderation.status.resolved') },
  { value: 'dismissed', label: t('moderation.status.dismissed') },
])

const sortOptions = computed<DkSelectOption[]>(() => [
  { value: 'priority', label: t('moderation.workbench.sortPriority') },
  { value: 'latest', label: t('moderation.workbench.sortLatest') },
])

const decisionOptions = computed<DkSelectOption[]>(() =>
  CASE_DECISIONS.map(d => ({
    value: d,
    label: t(`moderation.decision.${d}`),
  })),
)

const capabilityOptions = computed<DkSelectOption[]>(() =>
  MODERATION_CAPABILITIES.map(c => ({
    value: c,
    label: t(`moderation.capabilities.${c}`),
  })),
)

const durationOptions = computed<DkSelectOption[]>(() => [
  { value: '3600', label: t('moderation.duration.1h') },
  { value: '86400', label: t('moderation.duration.24h') },
  { value: '604800', label: t('moderation.duration.7d') },
  { value: '2592000', label: t('moderation.duration.30d') },
  { value: '0', label: t('moderation.duration.permanent') },
])

const reasonCategoryOptions = computed<DkSelectOption[]>(() =>
  MODERATION_REASON_CATEGORIES.map(r => ({
    value: r,
    label: t(`moderation.reasonCategory.${r}`),
  })),
)

function statusTone(status: ModerationCaseStatus): 'warning' | 'info' | 'success' | 'neutral' {
  switch (status) {
    case 'open':
      return 'warning'
    case 'in_review':
      return 'info'
    case 'resolved':
      return 'success'
    default:
      return 'neutral'
  }
}

async function handleClaim(caseId = activeCaseId.value) {
  if (!caseId) return
  try {
    await claimMut.mutateAsync(caseId)
    toast.success(t('moderation.workbench.claimSuccess'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.workbench.claimFailed'))
  }
}

async function handleRelease(caseId = activeCaseId.value) {
  if (!caseId) return
  try {
    await releaseMut.mutateAsync(caseId)
    toast.info(t('moderation.workbench.releaseSuccess'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.workbench.releaseFailed'))
  }
}

function buildResolveBody(form: {
  decision: string
  reason: string
  violationClause: string
  alsoRestrictCapability?: boolean
  capability: string
  durationSeconds: string
  creditDelta: string
}) {
  const duration = Number.parseInt(form.durationSeconds, 10)
  const delta = Number.parseInt(form.creditDelta, 10)
  const decision = form.decision as ModerationCaseDecision
  const applyCap = decision === 'restrict_capability' || (decision === 'remove_content' && Boolean(form.alsoRestrictCapability))
  const applyCredit = decision === 'deduct_credit' || decision === 'restrict_capability' || decision === 'remove_content'
  return {
    decision,
    reason: form.reason.trim() || undefined,
    violationClause: form.violationClause.trim() || undefined,
    capability: applyCap ? (form.capability as ModerationCapability) : undefined,
    durationSeconds:
      applyCap && Number.isFinite(duration) && duration >= 0
        ? duration
        : undefined,
    creditDelta:
      applyCredit &&
      Number.isFinite(delta) &&
      delta !== 0
        ? delta
        : undefined,
  }
}

async function confirmReopenCase(payload: { reason: string }) {
  const caseId = activeCaseId.value
  if (!caseId || reopenMut.isPending.value) return
  try {
    await reopenMut.mutateAsync({ caseId, payload: { reason: payload.reason.trim() || undefined } })
    reopenConfirmOpen.value = false
    toast.success(t('moderation.workbench.reopenSuccess'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.workbench.reopenFailed'))
  }
}

async function submitSingleResolve() {
  const caseId = activeCaseId.value
  if (!caseId || resolveMut.isPending.value || !canAdjudicateActive.value) return
  try {
    await resolveMut.mutateAsync({
      caseId,
      payload: buildResolveBody(resolveForm),
    })
    toast.success(t('moderation.workbench.resolveSuccess'))
    if (activeCaseId.value !== caseId) return
    singleConfirm.value = false
    resolveForm.reason = ''
    resolveForm.violationClause = ''
  } catch (err) {
    reportApiErrorToast(err, t('moderation.workbench.resolveFailed'))
  }
}

async function submitQuickResolve() {
  const caseId = activeCaseId.value
  if (!caseId || resolveMut.isPending.value || !canAdjudicateActive.value) return
  try {
    await resolveMut.mutateAsync({
      caseId,
      payload: {
        decision: quickResolveDecision.value,
        reason: quickResolveReason.value.trim() || undefined,
      },
    })
    toast.success(t('moderation.workbench.resolveSuccess'))
    if (activeCaseId.value !== caseId) return
    quickResolveOpen.value = false
    quickResolveReason.value = ''
  } catch (err) {
    reportApiErrorToast(err, t('moderation.workbench.resolveFailed'))
  }
}

function openBatchDialog() {
  batchResult.value = null
  batchForm.decision = 'dismiss'
  batchForm.reason = ''
  batchForm.violationClause = ''
  batchForm.alsoRestrictCapability = false
  batchForm.creditDelta = '0'
  batchOpen.value = true
}

function requestBatchResolve() {
  if (selectedCaseIds.value.length === 0) return
  if (batchForm.decision !== 'dismiss') {
    batchConfirmOpen.value = true
    return
  }
  void submitBatchResolve()
}

async function submitBatchResolve() {
  if (selectedCaseIds.value.length === 0) return
  try {
    const res = await batchResolveMut.mutateAsync({
      caseIds: [...selectedCaseIds.value],
      ...buildResolveBody(batchForm),
    })
    batchResult.value = res
    batchConfirmOpen.value = false
    toast.success(
      t('moderation.workbench.batchResolveSummary', {
        succeeded: res.succeeded.length,
        failed: res.failed.length,
      }),
    )
    if (res.failed.length === 0) {
      selectedCaseIds.value = []
      batchOpen.value = false
    } else {
      selectedCaseIds.value = res.failed.map(f => f.caseId)
    }
  } catch (err) {
    reportApiErrorToast(err, t('moderation.workbench.batchResolveFailed'))
  }
}

async function submitEscalateToJury() {
  if (!activeCase.value || !canAdjudicateActive.value || createJuryMut.isPending.value) return
  try {
    const res = await createJuryMut.mutateAsync({
      caseId: activeCase.value.caseId,
      targetType: activeCase.value.targetType,
      targetId: activeCase.value.targetId,
      title: activeCase.value.snapshot?.title || undefined,
      body: activeCase.value.snapshot?.body || undefined,
      contextText: juryContextText.value.trim() || undefined,
      reasonCategory: juryReasonCategory.value as ModerationReasonCategory,
    })
    toast.success(t('moderation.jury.dispatchSuccess', { id: res.juryCaseId }))
    juryDialogOpen.value = false
    juryContextText.value = ''
  } catch (err) {
    reportApiErrorToast(err, t('moderation.jury.dispatchFailed'))
  }
}

function inspectCaseFromQa(caseId: string) {
  if (!allowed('queue')) return
  tableState.filters.caseId = caseId
  activeTab.value = 'queue'
}

// Keyboard shortcuts: J / K / Enter / A / R
function onKeydown(ev: KeyboardEvent) {
  if (activeTab.value !== 'queue') return
  if (batchOpen.value || quickResolveOpen.value || juryDialogOpen.value) return
  if (!isWorkspaceShortcut(ev)) return

  const key = ev.key.toLowerCase()
  const items = casesList.value
  const currentIdx = items.findIndex(c => c.caseId === activeCaseId.value)

  if (key === 'j') {
    if (items.length === 0) return
    ev.preventDefault()
    const nextIdx = currentIdx < 0 ? 0 : Math.min(items.length - 1, currentIdx + 1)
    if (items[nextIdx]) selectCase(items[nextIdx].caseId)
  } else if (key === 'k') {
    if (items.length === 0) return
    ev.preventDefault()
    const prevIdx = currentIdx <= 0 ? 0 : currentIdx - 1
    if (items[prevIdx]) selectCase(items[prevIdx].caseId)
  } else if (key === 'enter' && activeCaseId.value && canAdjudicateActive.value && !isLeasedByMe.value) {
    ev.preventDefault()
    void handleClaim(activeCaseId.value)
  } else if (key === 'a' && activeCaseId.value && canAdjudicateActive.value) {
    ev.preventDefault()
    quickResolveDecision.value = 'dismiss'
    quickResolveReason.value = ''
    quickResolveOpen.value = true
  } else if (key === 'r' && activeCaseId.value && canAdjudicateActive.value) {
    ev.preventDefault()
    quickResolveDecision.value = 'remove_content'
    quickResolveReason.value = ''
    quickResolveOpen.value = true
  }
}

onMounted(() => {
  clockTimer = setInterval(() => {
    nowMs.value = Date.now()
  }, 1000)
  window.addEventListener('keydown', onKeydown)
})

onBeforeUnmount(() => {
  if (clockTimer) clearInterval(clockTimer)
  window.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <DkWorkPage class="dk-mod-page" :title="t('moderation.workbench.title')" :description="t('moderation.workbench.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="tabs" :label="t('moderation.workbench.title')" />
    </template>

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Review Queue Tab -->
      <template v-if="activeTab === 'queue'">
        <DkFilterBar
          v-model:search="tableState.q"
          class="dk-queue-filters"
          :search-placeholder="t('moderation.workbench.searchPlaceholder')"
          :show-reset="hasActiveFilters"
          :loading="casesQ.isFetching.value"
          :reset-label="t('moderation.common.reset')"
          :refresh-label="t('moderation.common.refresh')"
          @reset="resetTable"
          @refresh="casesQ.refetch()"
        >
          <DkSelect
            v-model="tableState.filters.status"
            :label="t('moderation.qa.colStatus')"
            :options="statusOptions"
            @update:model-value="tableState.page = 1"
          />
          <DkSelect
            v-model="tableState.sort"
            :label="t('moderation.workbench.sortLabel')"
            :options="sortOptions"
            @update:model-value="tableState.page = 1"
          />
          <DkField
            v-model="tableState.filters.targetType"
            :label="t('moderation.jury.targetTypeLabel')"
            :placeholder="t('moderation.workbench.targetTypePlaceholder')"
            @enter="tableState.page = 1"
          />
          <DkField
            v-model="tableState.filters.minPriority"
            type="number"
            :label="t('moderation.workbench.minPriorityPlaceholder')"
            @enter="tableState.page = 1"
          />
          <template #actions>
            <DkButton
              v-if="selectedCaseIds.length > 0"
              variant="filled"
              size="sm"
              icon="list-checks"
              @click="openBatchDialog"
            >
              {{ t('moderation.workbench.batchResolveBtn', { count: selectedCaseIds.length }) }}
            </DkButton>
          </template>
        </DkFilterBar>

        <DkMasterDetailLayout
          rail-sizing="fluid"
          master-variant="plain"
          master-width="420px"
          :detail-hidden="!activeCaseId && casesList.length === 0"
          :master-aria-label="t('moderation.workbench.tabQueue')"
        >
          <template #master>
            <DkElevatedCard padding="sm" class="dk-queue-card">
              <div v-if="casesList.length" class="dk-queue-toolbar">
                <DkCheckbox
                  :model-value="allPageSelected"
                  :indeterminate="selectedCaseIds.length > 0 && !allPageSelected"
                  :label="t('moderation.workbench.selectPage')"
                  @update:model-value="toggleSelectAll"
                />
                <span class="dk-queue-total dk-tabular">
                  {{ t('moderation.common.totalCount', { count: casesQ.data.value?.total ?? 0 }) }}
                </span>
              </div>

              <DkRefreshVeil :active="casesQ.isFetching.value && casesQ.data.value !== undefined">
                <DkQueryError v-if="casesQ.isError.value" @retry="casesQ.refetch()" />
                <DkSkeleton
                  v-else-if="casesQ.isPending.value && casesQ.data.value === undefined"
                  variant="queue"
                  :lines="5"
                />

                <DkEmptyState
                  v-else-if="casesList.length === 0"
                  icon="shield-check"
                  :title="t('moderation.workbench.emptyQueueTitle')"
                  :description="t('moderation.workbench.emptyQueueDesc')"
                />

                <div
                  v-else
                  class="dk-queue-list"
                  role="radiogroup"
                  :aria-label="t('moderation.workbench.tabQueue')"
                >
                  <DkQueueItem
                    v-for="item in casesList"
                    :key="item.caseId"
                    selectable
                    selection-role="radio"
                    :active="item.caseId === activeCaseId"
                    :selected="selectedSet.has(item.caseId)"
                    :title="queueItemTitle(item)"
                    :action-label="queueItemTitle(item)"
                    :select-label="`${t('moderation.workbench.caseIdLabel')} ${item.caseId} · ${queueItemTitle(item)}`"
                    @select="selectCase(item.caseId)"
                    @update:selected="checked => toggleSelectCase(item.caseId, checked)"
                  >
                    <template #badges>
                      <DkBadge :tone="statusTone(item.status)" size="sm">
                        {{ t(`moderation.status.${item.status}`) }}
                      </DkBadge>
                      <DkBadge :tone="item.escalated ? 'danger' : 'primary'" size="sm">
                        P{{ item.priorityScore }}
                      </DkBadge>
                      <DkBadge v-if="item.escalated" tone="danger" size="sm" icon="alert-triangle">
                        {{ t('moderation.workbench.escalated') }}
                      </DkBadge>
                      <span class="dk-queue-item__reports dk-tabular">
                        {{ t('moderation.workbench.reportsBadge', { count: item.reportCount }) }}
                      </span>
                    </template>
                    <template #meta>
                      <span class="dk-queue-item__meta-line dk-tabular">
                        <span>{{ item.targetType }}:{{ item.targetId }}</span>
                        <span v-if="item.leasedBy" class="dk-queue-item__lease" :title="item.leasedBy">
                          <DkIcon name="lock" :size="11" /> {{ formatActorLabel(item.leasedBy) }}
                        </span>
                      </span>
                    </template>
                  </DkQueueItem>
                </div>
              </DkRefreshVeil>

              <footer v-if="casesList.length || tableState.page > 1" class="dk-queue-pager">
                <span v-if="casesList.length" class="dk-kbd-chip dk-queue-nav-hint">
                  <DkKbd size="xs">J</DkKbd>/<DkKbd size="xs">K</DkKbd> {{ t('moderation.workbench.kbdNav') }}
                </span>
                <DkIconButton
                  variant="tonal"
                  icon="chevron-left"
                  :label="t('moderation.common.previousPage')"
                  :disabled="tableState.page <= 1 || casesQ.isFetching.value"
                  @click="tableState.page = Math.max(1, tableState.page - 1)"
                />
                <span class="dk-tabular dk-queue-pager__num">#{{ tableState.page }}</span>
                <DkIconButton
                  variant="tonal"
                  icon="chevron-right"
                  :label="t('moderation.common.nextPage')"
                  :disabled="!casesQ.data.value?.hasMore || casesQ.isFetching.value"
                  @click="tableState.page += 1"
                />
              </footer>
            </DkElevatedCard>
          </template>

          <template #detail>
            <DkElevatedCard v-if="!activeCaseId" padding="lg">
              <DkEmptyState
                icon="shield"
                :title="t('moderation.workbench.selectCaseTitle')"
                :description="t('moderation.workbench.selectCaseDesc')"
              />
            </DkElevatedCard>

            <DkStack
              v-else-if="caseDetailQ.isPending.value && !activeCase"
              gap="md"
            >
              <DkSkeletonForm :fields="3" :show-actions="true" />
              <DkSkeletonKeyValue :items="4" :columns="2" />
            </DkStack>

            <DkElevatedCard v-else-if="caseDetailQ.isError.value || !activeCase" padding="lg">
              <DkQueryError @retry="caseDetailQ.refetch()" />
            </DkElevatedCard>

            <DkStageTransition
              v-else
              :stage-key="activeCase.caseId"
              :appear="hasSwitchedCase"
              layout="block"
            >
              <DkRefreshVeil :active="caseDetailQ.isFetching.value">
                <DkStack gap="md">
                  <!-- Case Header & Lease Lock Card -->
                  <DkElevatedCard padding="md" class="dk-detail-header-card">
                    <DkStack gap="md">
                      <DkStack direction="row" gap="md" align="start" justify="between" wrap>
                        <DkStack gap="xs">
                          <DkStack direction="row" gap="xs" wrap>
                            <DkBadge :tone="statusTone(activeCase.status)">
                              {{ t(`moderation.status.${activeCase.status}`) }}
                            </DkBadge>
                            <DkBadge :tone="activeCase.escalated ? 'danger' : 'primary'">
                              {{ t('moderation.workbench.priorityLabel', { score: activeCase.priorityScore }) }}
                            </DkBadge>
                            <DkBadge v-if="activeCase.decision" tone="info">
                              {{ t(`moderation.decision.${activeCase.decision}`) }}
                            </DkBadge>
                          </DkStack>
                          <h2 class="dk-detail-title">
                            {{ activeCase.snapshot?.title || `${activeCase.targetType} / ${activeCase.targetId}` }}
                          </h2>
                          <DkStack direction="row" gap="sm" align="center" wrap>
                            <DkText variant="caption" tone="muted" tabular>
                              {{ t('moderation.workbench.caseIdLabel') }}: {{ activeCase.caseId }}
                            </DkText>
                            <DkText variant="mono" tone="muted">
                              {{ activeCase.targetType }}:{{ activeCase.targetId }}
                            </DkText>
                            <DkButton
                              v-if="activeCase.subjectUid"
                              variant="text" size="sm"
                              @click="navigateToEntity({ kind: 'account', uid: activeCase.subjectUid })"
                            >
                              <DkIcon name="user" :size="13" />
                              uid:{{ activeCase.subjectUid }}
                            </DkButton>
                          </DkStack>
                        </DkStack>

                        <DkStack direction="row" gap="sm" wrap>
                          <DkButton
                            v-if="canAdjudicateActive && !isLeasedByMe"
                            variant="filled"
                            size="sm"
                            icon="lock"
                            :loading="claimMut.isPending.value"
                            @click="handleClaim()"
                          >
                            {{ t('moderation.workbench.claimLease') }}
                          </DkButton>
                          <DkButton
                            v-if="canAdjudicateActive && isLeasedByMe"
                            variant="tonal"
                            size="sm"
                            icon="unlock"
                            :loading="releaseMut.isPending.value"
                            @click="handleRelease()"
                          >
                            {{ t('moderation.workbench.releaseLease') }}
                          </DkButton>
                          <DkButton
                            v-if="canAdjudicateActive"
                            variant="tonal"
                            size="sm"
                            icon="scale"
                            @click="juryDialogOpen = true"
                          >
                            {{ t('moderation.workbench.escalateJury') }}
                          </DkButton>
                          <DkButton
                            v-if="canReopenActive"
                            variant="tonal"
                            size="sm"
                            icon="rotate-ccw"
                            :loading="reopenMut.isPending.value"
                            @click="reopenConfirmOpen = true"
                          >
                            {{ t('moderation.workbench.reopenCase') }}
                          </DkButton>
                        </DkStack>
                      </DkStack>

                      <!-- Lease Lock Countdown Banner -->
                      <DkBanner
                        :tone="leaseInfo.active ? 'info' : 'neutral'"
                        :icon="leaseInfo.active ? 'clock' : 'unlock'"
                      >
                        <span v-if="activeCase.leasedBy && leaseInfo.active" class="dk-tabular" :title="activeCase.leasedBy">
                          {{
                            t('moderation.workbench.leaseOwnerCountdown', {
                              owner: formatActorLabel(activeCase.leasedBy),
                              remaining: leaseInfo.label,
                            })
                          }}
                        </span>
                        <span v-else-if="activeCase.leasedBy" :title="activeCase.leasedBy">
                          {{ t('moderation.workbench.leaseExpired', { owner: formatActorLabel(activeCase.leasedBy) }) }}
                        </span>
                        <span v-else>
                          {{ t('moderation.workbench.leaseUnclaimed') }}
                        </span>
                      </DkBanner>
                    </DkStack>
                  </DkElevatedCard>

                  <!-- Frozen Evidence Snapshot (XSS-safe via sanitizePreviewHtml) -->
                  <DkElevatedCard padding="md">
                    <DkStack gap="md">
                      <div class="dk-section-heading">
                        <DkIcon name="eye" :size="16" />
                        <DkText as="h3" variant="card-title">{{ t('moderation.workbench.snapshotTitle') }}</DkText>
                        <span class="dk-section-sub dk-tabular">
                          {{ formatDateTime(activeCase.snapshot?.createdAt || activeCase.createdAt) }}
                        </span>
                      </div>

                      <!-- eslint-disable-next-line vue/no-v-html -->
                      <div v-if="sanitizedSnapshotBody" class="dk-snapshot-html" v-html="sanitizedSnapshotBody" />
                      <DkText v-else as="p" variant="caption" tone="muted">
                        {{ t('moderation.workbench.emptySnapshotBody') }}
                      </DkText>

                      <AdminAssetPreview
                        v-if="(activeCase.snapshot?.mediaKeys ?? []).length > 0"
                        :assets="activeCase.snapshot!.mediaKeys"
                        :thumb-width="112"
                        :thumb-height="84"
                      />

                      <DkStack v-if="Object.keys(activeCase.reasonCounts ?? {}).length > 0" direction="row" gap="xs" wrap>
                        <DkBadge
                          v-for="(cnt, reason) in activeCase.reasonCounts"
                          :key="reason"
                          tone="warning"
                          size="sm"
                          icon="flag"
                        >
                          {{ te(null, String(reason)) }}: {{ cnt }}
                        </DkBadge>
                      </DkStack>
                    </DkStack>
                  </DkElevatedCard>

                  <!-- Adjudication Form -->
                  <DkElevatedCard v-if="canAdjudicateActive" padding="md">
                    <DkStack gap="md">
                      <div class="dk-section-heading">
                        <DkIcon name="shield-check" :size="16" />
                        <DkText as="h3" variant="card-title">{{ t('moderation.workbench.adjudicateTitle') }}</DkText>
                        <div class="dk-kbd-hints">
                          <span v-if="!isLeasedByMe" class="dk-kbd-chip">
                            <DkKbd size="xs">Enter</DkKbd> {{ t('moderation.workbench.kbdClaim') }}
                          </span>
                          <span class="dk-kbd-chip">
                            <DkKbd size="xs">A</DkKbd> {{ t('moderation.workbench.kbdApprove') }}
                          </span>
                          <span class="dk-kbd-chip">
                            <DkKbd size="xs">R</DkKbd> {{ t('moderation.workbench.kbdRemove') }}
                          </span>
                        </div>
                      </div>

                      <DkSwitch
                        v-if="resolveForm.decision === 'remove_content'"
                        v-model="resolveForm.alsoRestrictCapability"
                        :label="t('moderation.workbench.alsoRestrictCapability')"
                      />

                      <DkGrid :cols="2" gap="sm">
                        <DkSelect
                          v-model="resolveForm.decision"
                          :label="t('moderation.workbench.decisionLabel')"
                          :options="decisionOptions"
                        />
                        <DkField
                          v-model="resolveForm.violationClause"
                          :label="t('moderation.userGov.clauseLabel')"
                          :placeholder="t('moderation.userGov.clausePlaceholder')"
                        />
                        <DkSelect
                          v-if="resolveForm.decision === 'restrict_capability' || (resolveForm.decision === 'remove_content' && resolveForm.alsoRestrictCapability)"
                          v-model="resolveForm.capability"
                          :label="t('moderation.userGov.capabilityLabel')"
                          :options="capabilityOptions"
                        />
                        <DkSelect
                          v-if="resolveForm.decision === 'restrict_capability' || (resolveForm.decision === 'remove_content' && resolveForm.alsoRestrictCapability)"
                          v-model="resolveForm.durationSeconds"
                          :label="t('moderation.userGov.durationLabel')"
                          :options="durationOptions"
                        />
                        <DkField
                          v-if="resolveForm.decision === 'deduct_credit' || resolveForm.decision === 'restrict_capability' || resolveForm.decision === 'remove_content'"
                          v-model="resolveForm.creditDelta"
                          type="number"
                          :label="t('moderation.userGov.creditDeltaLabel')"
                        />
                      </DkGrid>

                      <DkField
                        v-model="resolveForm.reason"
                        type="textarea"
                        :rows="2"
                        :label="t('moderation.workbench.resolutionReasonLabel')"
                        :placeholder="t('moderation.workbench.resolutionReasonPlaceholder')"
                      />

                      <DkStack direction="row" justify="end">
                        <DkButton
                          :variant="resolveForm.decision === 'dismiss' ? 'filled' : 'danger'"
                          icon="check"
                          :loading="resolveMut.isPending.value"
                          @click="singleConfirm = true"
                        >
                          {{ t('moderation.workbench.submitResolve') }}
                        </DkButton>
                      </DkStack>
                    </DkStack>
                  </DkElevatedCard>

                  <!-- Merged User Reports -->
                  <DkElevatedCard padding="md">
                    <DkStack gap="md">
                      <div class="dk-section-heading">
                        <DkIcon name="flag" :size="16" />
                        <DkText as="h3" variant="card-title">
                          {{ t('moderation.workbench.reportsTitle', { count: caseDetailQ.data.value?.reports.length ?? 0 }) }}
                        </DkText>
                      </div>

                      <DkText v-if="(caseDetailQ.data.value?.reports ?? []).length === 0" variant="caption" tone="muted">
                        {{ t('moderation.workbench.noReports') }}
                      </DkText>
                      <DkStack v-else gap="sm">
                        <DkTonalRow v-for="rep in caseDetailQ.data.value?.reports ?? []" :key="rep.reportId">
                          <DkStack gap="xs">
                            <DkStack direction="row" gap="sm" align="center" wrap>
                              <DkBadge tone="warning" size="sm">{{ te(null, rep.reasonCategory) }}</DkBadge>
                              <DkText v-if="rep.reporterUid" variant="caption" tone="muted" tabular>
                                uid:{{ rep.reporterUid }}
                              </DkText>
                              <DkText variant="caption" tone="muted" tabular>
                                {{ formatDateTime(rep.createdAt) }}
                              </DkText>
                            </DkStack>
                            <DkText v-if="rep.description" as="p" variant="body">{{ rep.description }}</DkText>
                            <AdminAssetPreview
                              v-if="(rep.evidenceKeys ?? []).length > 0"
                              :assets="rep.evidenceKeys"
                              :thumb-width="88"
                              :thumb-height="64"
                            />
                          </DkStack>
                        </DkTonalRow>
                      </DkStack>
                    </DkStack>
                  </DkElevatedCard>

                  <!-- Immutable Action History -->
                  <DkElevatedCard padding="md">
                    <DkStack gap="md">
                      <div class="dk-section-heading">
                        <DkIcon name="activity" :size="16" />
                        <DkText as="h3" variant="card-title">
                          {{ t('moderation.workbench.actionsTitle', { count: caseDetailQ.data.value?.actions.length ?? 0 }) }}
                        </DkText>
                      </div>

                      <DkText v-if="(caseDetailQ.data.value?.actions ?? []).length === 0" variant="caption" tone="muted">
                        {{ t('moderation.workbench.noActions') }}
                      </DkText>
                      <DkStack v-else gap="sm">
                        <DkTonalRow v-for="act in caseDetailQ.data.value?.actions ?? []" :key="act.actionId">
                          <DkStack gap="xs">
                            <DkStack direction="row" gap="sm" align="center" wrap>
                              <DkBadge tone="info" size="sm">{{ te(null, act.decision) }}</DkBadge>
                              <DkText variant="caption" tone="muted" :title="act.actorAccountId">
                                {{ formatActorLabel(act.actorAccountId) }}
                              </DkText>
                              <DkText v-if="act.capability" variant="caption" tone="muted">{{ te(null, act.capability) }}</DkText>
                              <DkText v-if="act.creditDelta" variant="caption" tone="muted" tabular>
                                {{ act.creditDelta }}
                              </DkText>
                              <DkText variant="caption" tone="muted" tabular>
                                {{ formatDateTime(act.createdAt) }}
                              </DkText>
                            </DkStack>
                            <DkText v-if="act.reason" as="p" variant="body">{{ act.reason }}</DkText>
                          </DkStack>
                        </DkTonalRow>
                      </DkStack>
                    </DkStack>
                  </DkElevatedCard>
                </DkStack>
              </DkRefreshVeil>
            </DkStageTransition>
          </template>
        </DkMasterDetailLayout>
      </template>

      <!-- QA Sampling Tab -->
      <WorkbenchQaPanel
        v-else-if="activeTab === 'qa'"
        :active="activeTab === 'qa'"
        :can-inspect-cases="allowed('queue')"
        @inspect-case="inspectCaseFromQa"
      />
    </DkStageTransition>

    <!-- Quick Keyboard Resolve Dialog (A / R) -->
    <DkConfirmDangerDialog
      v-model:open="singleConfirm" :title="t('moderation.workbench.submitResolve')" :require-reason="false"
      :impact-summary="[activeCaseId, t(`moderation.decision.${resolveForm.decision}`), resolveForm.decision === 'restrict_capability' ? durationOptions.find(item => item.value === resolveForm.durationSeconds)?.label : undefined, resolveForm.reason].filter(Boolean).join(' · ')"
      :confirm-label="t('moderation.workbench.submitResolve')" :cancel-label="t('moderation.common.cancel')"
      :loading="resolveMut.isPending.value" @confirm="submitSingleResolve"
    />
    <DkDialog
      v-model:open="quickResolveOpen"
      :title="
        quickResolveDecision === 'dismiss'
          ? t('moderation.workbench.quickDismissTitle')
          : t('moderation.workbench.quickRemoveTitle')
      "
      :description="activeCaseId"
      size="sm"
    >
      <DkField
        v-model="quickResolveReason"
        :label="t('moderation.workbench.resolutionReasonLabel')"
        :placeholder="t('moderation.workbench.resolutionReasonPlaceholder')"
        @enter="submitQuickResolve"
      />
      <template #footer>
        <DkButton variant="text" @click="quickResolveOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton
          :variant="quickResolveDecision === 'dismiss' ? 'filled' : 'danger'"
          :loading="resolveMut.isPending.value"
          @click="submitQuickResolve"
        >
          {{ t('moderation.workbench.submitResolve') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Batch Resolve Dialog -->
    <DkDialog
      v-model:open="batchOpen"
      :title="t('moderation.workbench.batchDialogTitle', { count: selectedCaseIds.length })"
      :description="t('moderation.workbench.batchDialogDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkSelect
          v-model="batchForm.decision"
          :label="t('moderation.workbench.decisionLabel')"
          :options="decisionOptions"
        />
        <DkSwitch
          v-if="batchForm.decision === 'remove_content'"
          v-model="batchForm.alsoRestrictCapability"
          :label="t('moderation.workbench.alsoRestrictCapability')"
        />
        <DkSelect
          v-if="batchForm.decision === 'restrict_capability' || (batchForm.decision === 'remove_content' && batchForm.alsoRestrictCapability)"
          v-model="batchForm.capability"
          :label="t('moderation.userGov.capabilityLabel')"
          :options="capabilityOptions"
        />
        <DkSelect
          v-if="batchForm.decision === 'restrict_capability' || (batchForm.decision === 'remove_content' && batchForm.alsoRestrictCapability)"
          v-model="batchForm.durationSeconds"
          :label="t('moderation.userGov.durationLabel')"
          :options="durationOptions"
        />
        <DkField
          v-if="batchForm.decision === 'deduct_credit' || batchForm.decision === 'restrict_capability' || batchForm.decision === 'remove_content'"
          v-model="batchForm.creditDelta"
          type="number"
          :label="t('moderation.userGov.creditDeltaLabel')"
        />
        <DkField
          v-model="batchForm.violationClause"
          :label="t('moderation.userGov.clauseLabel')"
          :placeholder="t('moderation.userGov.clausePlaceholder')"
        />
        <DkField
          v-model="batchForm.reason"
          type="textarea"
          :rows="3"
          :label="t('moderation.workbench.resolutionReasonLabel')"
          :placeholder="t('moderation.workbench.resolutionReasonPlaceholder')"
        />

        <DkBanner
          v-if="batchResult && batchResult.failed.length > 0"
          tone="danger"
          :title="t('moderation.workbench.batchFailedCount', { count: batchResult.failed.length })"
        >
          <DkStack gap="xs">
            <DkStack
              v-for="fail in batchResult.failed"
              :key="fail.caseId"
              direction="row"
              justify="between"
            >
              <DkText variant="mono" tabular>{{ fail.caseId }}</DkText>
              <DkText variant="mono">{{ fail.code }}</DkText>
            </DkStack>
          </DkStack>
        </DkBanner>
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="batchOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton
          :variant="batchForm.decision === 'dismiss' ? 'filled' : 'danger'"
          :loading="batchResolveMut.isPending.value"
          @click="requestBatchResolve"
        >
          {{ t('moderation.workbench.confirmBatchResolve') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Batch Punitive Confirmation -->
    <DkConfirmDangerDialog
      v-model:open="batchConfirmOpen"
      :title="t('moderation.workbench.batchDialogTitle', { count: selectedCaseIds.length })"
      :impact-summary="t('moderation.workbench.batchDangerImpact', {
        count: selectedCaseIds.length,
        decision: t(`moderation.decision.${batchForm.decision}`),
      })"
      :require-reason="false"
      :confirm-label="t('moderation.workbench.confirmBatchResolve')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="batchResolveMut.isPending.value"
      @confirm="submitBatchResolve"
    />

    <!-- Reopen Resolved/Dismissed Case Confirmation -->
    <DkConfirmDangerDialog
      v-model:open="reopenConfirmOpen"
      :title="t('moderation.workbench.reopenCaseTitle')"
      :impact-summary="t('moderation.workbench.reopenCaseImpact', { id: activeCaseId })"
      :require-reason="true"
      :reason-label="t('moderation.workbench.reopenReasonLabel')"
      :reason-placeholder="t('moderation.workbench.reopenReasonPlaceholder')"
      :confirm-label="t('moderation.workbench.reopenCase')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="reopenMut.isPending.value"
      @confirm="confirmReopenCase"
    />

    <!-- Escalate Case to Community Jury Dialog -->
    <DkDialog
      v-model:open="juryDialogOpen"
      :title="t('moderation.workbench.escalateJury')"
      :description="activeCaseId"
      size="sm"
    >
      <DkStack gap="md">
        <DkSelect
          v-model="juryReasonCategory"
          :label="t('moderation.jury.reasonCategoryLabel')"
          :options="reasonCategoryOptions"
        />
        <DkField
          v-model="juryContextText"
          type="textarea"
          :rows="3"
          :label="t('moderation.jury.contextLabel')"
          :placeholder="t('moderation.jury.contextPlaceholder')"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="juryDialogOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="createJuryMut.isPending.value" @click="submitEscalateToJury">
          {{ t('moderation.jury.dispatchSubmit') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkWorkPage>
</template>

<style scoped>
.dk-kbd-hints {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-inline-start: auto;
}

.dk-kbd-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--md-sys-color-on-surface-variant);
  font-size: var(--dk-text-2xs);
}

.dk-queue-filters {
  container: queue-filters / inline-size;
}

.dk-queue-filters :deep(.dk-filter-bar__controls) {
  display: grid;
  grid-template-columns: minmax(8rem, 1fr) minmax(8.75rem, 1fr) minmax(11.5rem, 1.45fr) minmax(6.75rem, .8fr);
  flex: 1 1 37rem;
  max-inline-size: min(100%, 47rem);
}

.dk-queue-filters :deep(.dk-select) { min-inline-size: 0; inline-size: 100%; }

@container queue-filters (max-width: 42rem) {
  .dk-queue-filters :deep(.dk-filter-bar__controls) {
    flex-basis: 100%;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@container queue-filters (max-width: 25rem) {
  .dk-queue-filters :deep(.dk-filter-bar__controls) { grid-template-columns: minmax(0, 1fr); }
}

.dk-queue-card {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-detail-header-card {
  position: relative;
  overflow: hidden;
}

.dk-queue-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 6px;
}

.dk-queue-total {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-queue-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 540px;
  overflow-y: auto;
}

.dk-queue-item__reports {
  margin-left: auto;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-queue-item__meta-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-queue-item__lease {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--md-sys-color-primary);
}

.dk-queue-pager {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 6px;
}

.dk-queue-nav-hint { margin-inline-end: auto; }

.dk-queue-pager__num {
  font-size: var(--dk-text-sm);
  font-weight: var(--dk-weight-semibold);
}

.dk-detail-title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-semibold);
}

.dk-section-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  color: var(--md-sys-color-on-surface);
}

.dk-section-sub {
  margin-left: auto;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-snapshot-html {
  padding: 14px 16px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  font-size: var(--dk-text-base);
  line-height: var(--dk-leading-relaxed);
  word-break: break-word;
}

.dk-snapshot-html :deep(p) {
  margin: 0 0 8px;
}

.dk-snapshot-html :deep(p:last-child) {
  margin-bottom: 0;
}
</style>
