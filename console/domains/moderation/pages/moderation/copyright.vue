<script setup lang="ts">
import { usePermittedTabs, useEntityNavigator } from '~/platform/shell'
import { AdminAssetPreview, reportApiErrorToast, useApiClient, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkTabs,
  DkText,
  DkTonalRow,
  sanitizePreviewHtml,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import {
  buildSafeSnapshotHtml,
  type DmcaClaimStatus,
  type DmcaResolutionStatus,
  type SourceReplacementStatus,
  type StudioCollisionAlert,
  type StudioCollisionAlertStatus,
  type StudioDMCAClaim,
  type StudioSourceReplacement,
  type TranscodeAdminPlaybackData,
} from '../../composables/moderationTypes.ts'
import {
  useApproveSourceReplacementMutation,
  useCopyrightAlertsQuery,
  useCopyrightClaimsQuery,
  useRejectSourceReplacementMutation,
  useResolveCopyrightClaimMutation,
  useSourceReplacementsQuery,
  useUpdateCopyrightAlertMutation,
} from '../../composables/useModerationApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()
const apiClient = useApiClient()
const { navigateToEntity } = useEntityNavigator()

const { activeTab, allowed } = usePermittedTabs({
  dmca: ['admin.copyright.moderate'],
  alerts: ['admin.copyright.moderate'],
  replacements: ['admin.videos.moderate'],
})

// -----------------------------------------------------------------------------
// Tab 1: DMCA Copyright Claims (Full State Machine + Video Linkage Guardrail)
// -----------------------------------------------------------------------------
const { state: dmcaTable, hasActiveFilters, reset: resetDmca } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'open',
  },
})

const claimsQ = useCopyrightClaimsQuery(() => ({
  status: (dmcaTable.filters.status || 'all') as 'all' | DmcaClaimStatus,
  page: dmcaTable.page,
  pageSize: dmcaTable.pageSize,
}), () => activeTab.value === 'dmca')

const resolveClaimMut = useResolveCopyrightClaimMutation()

const selectedClaim = ref<StudioDMCAClaim | null>(null)
const claimDrawerOpen = ref(false)
const claimDecisionStatus = ref<DmcaResolutionStatus>('upheld')
const claimNote = ref('')
const dmcaConfirmOpen = ref(false)

const sanitizedClaimEvidence = computed(() =>
  buildSafeSnapshotHtml(selectedClaim.value?.evidenceSnapshot, sanitizePreviewHtml),
)

const availableDmcaDecisions = computed<DkSelectOption[]>(() => {
  const st = selectedClaim.value?.status
  if (st === 'open') {
    return [
      { value: 'upheld', label: t('moderation.copyright.dmca_upheld') },
      { value: 'rejected', label: t('moderation.copyright.dmca_rejected') },
      { value: 'counter_noticed', label: t('moderation.copyright.dmca_counter_noticed') },
    ]
  }
  if (st === 'upheld') {
    return [
      { value: 'counter_noticed', label: t('moderation.copyright.dmca_counter_noticed') },
      { value: 'restored', label: t('moderation.copyright.dmca_restored') },
    ]
  }
  if (st === 'counter_noticed') {
    return [
      { value: 'restored', label: t('moderation.copyright.dmca_restored') },
      { value: 'upheld_final', label: t('moderation.copyright.dmca_upheld_final') },
    ]
  }
  return []
})

const canTransitionClaim = computed(() => availableDmcaDecisions.value.length > 0)

function openClaimDrawer(row: StudioDMCAClaim) {
  selectedClaim.value = row
  if (row.status === 'open') claimDecisionStatus.value = 'upheld'
  else if (row.status === 'upheld') claimDecisionStatus.value = 'counter_noticed'
  else if (row.status === 'counter_noticed') claimDecisionStatus.value = 'restored'
  claimNote.value = ''
  claimDrawerOpen.value = true
}

function requestResolveClaim() {
  if (!selectedClaim.value) return
  if (claimDecisionStatus.value === 'upheld' || claimDecisionStatus.value === 'upheld_final' || claimDecisionStatus.value === 'restored') {
    dmcaConfirmOpen.value = true
    return
  }
  void submitResolveClaim()
}

async function submitResolveClaim() {
  if (!selectedClaim.value) return
  try {
    const updated = await resolveClaimMut.mutateAsync({
      claimId: selectedClaim.value.claimId,
      payload: {
        status: claimDecisionStatus.value,
        note: claimNote.value.trim() || undefined,
      },
    })
    selectedClaim.value = updated
    dmcaConfirmOpen.value = false
    toast.success(t('moderation.copyright.claimResolved'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.copyright.claimResolveFailed'))
  }
}

// -----------------------------------------------------------------------------
// Tab 2: Fingerprint Collision Alerts
// -----------------------------------------------------------------------------
const alertState = reactive({
  status: 'open' as 'all' | StudioCollisionAlertStatus,
  page: 1,
  pageSize: 20,
})
const alertsQ = useCopyrightAlertsQuery(
  () => ({
    status: alertState.status,
    page: alertState.page,
    pageSize: alertState.pageSize,
  }),
  () => activeTab.value === 'alerts',
)
const updateAlertMut = useUpdateCopyrightAlertMutation()
const mutatingAlertId = ref<string | null>(null)

async function setAlertStatus(alert: StudioCollisionAlert, status: StudioCollisionAlertStatus) {
  mutatingAlertId.value = alert.alertId
  try {
    await updateAlertMut.mutateAsync({ alertId: alert.alertId, payload: { status } })
    toast.success(t('moderation.copyright.alertUpdated'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.copyright.alertUpdateFailed'))
  } finally {
    mutatingAlertId.value = null
  }
}

// -----------------------------------------------------------------------------
// Tab 3: Studio Lossless Source Replacements + Live Stream vs Proposed Preview
// -----------------------------------------------------------------------------
const replacementState = reactive({
  status: 'pending',
  page: 1,
  pageSize: 20,
})

const replacementsQ = useSourceReplacementsQuery(
  () => ({
    status: replacementState.status as 'all' | SourceReplacementStatus,
    page: replacementState.page,
    pageSize: replacementState.pageSize,
  }),
  () => activeTab.value === 'replacements',
)

const approveReplacementMut = useApproveSourceReplacementMutation()
const rejectReplacementMut = useRejectSourceReplacementMutation()

const selectedReplacement = ref<StudioSourceReplacement | null>(null)
const replacementDrawerOpen = ref(false)
const replacementNote = ref('')

// Fetch current live admin playback stream for side-by-side comparison
const livePlaybackQ = useQuery({
  queryKey: computed(() => ['moderation', 'copyright', 'live-playback', selectedReplacement.value?.videoUuid ?? '']),
  enabled: () => replacementDrawerOpen.value && Boolean(selectedReplacement.value?.videoUuid),
  queryFn: async ({ signal }) => {
    const uuid = selectedReplacement.value!.videoUuid
    try {
      return await apiClient.requestData<TranscodeAdminPlaybackData>(
        `/api/v1/admin/videos/${encodeURIComponent(uuid)}/playback`,
        { signal },
      )
    } catch {
      return null
    }
  },
})

const currentLiveStreamUrl = computed(() => {
  const pb = livePlaybackQ.data.value
  return pb?.fallbackPreviewUrl || pb?.sourceLink || pb?.hlsMasterUrl || ''
})

function isDirectPlayableMedia(url?: string): boolean {
  if (!url) return false
  return /\.(mp4|webm|ogg|mov)(\?.*)?$/i.test(url.trim())
}

function openReplacementDrawer(row: StudioSourceReplacement) {
  selectedReplacement.value = row
  replacementNote.value = ''
  replacementDrawerOpen.value = true
}

async function submitApproveReplacement() {
  if (!selectedReplacement.value) return
  try {
    const updated = await approveReplacementMut.mutateAsync({
      replacementId: selectedReplacement.value.replacementId,
      note: replacementNote.value.trim() || undefined,
    })
    selectedReplacement.value = updated
    toast.success(t('moderation.copyright.replacementApproved'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.copyright.replacementActionFailed'))
  }
}

async function submitRejectReplacement() {
  if (!selectedReplacement.value) return
  try {
    const updated = await rejectReplacementMut.mutateAsync({
      replacementId: selectedReplacement.value.replacementId,
      note: replacementNote.value.trim() || undefined,
    })
    selectedReplacement.value = updated
    toast.success(t('moderation.copyright.replacementRejected'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.copyright.replacementActionFailed'))
  }
}

const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'dmca',
    label: t('moderation.copyright.tabDmca'),
    icon: 'file-text',
    badge: claimsQ.data.value?.total,
  },
  {
    id: 'alerts',
    label: t('moderation.copyright.tabAlerts'),
    icon: 'shield-alert',
    badge: alertsQ.data.value?.total,
  },
  {
    id: 'replacements',
    label: t('moderation.copyright.tabReplacements'),
    icon: 'film',
    badge: replacementsQ.data.value?.total,
  },
].filter(tab => allowed(tab.id)))

const dmcaStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'open', label: t('moderation.copyright.dmca_open') },
  { value: 'upheld', label: t('moderation.copyright.dmca_upheld') },
  { value: 'rejected', label: t('moderation.copyright.dmca_rejected') },
  { value: 'counter_noticed', label: t('moderation.copyright.dmca_counter_noticed') },
  { value: 'restored', label: t('moderation.copyright.dmca_restored') },
  { value: 'upheld_final', label: t('moderation.copyright.dmca_upheld_final') },
])

const alertStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'open', label: t('moderation.copyright.alert_open') },
  { value: 'acknowledged', label: t('moderation.copyright.alert_acknowledged') },
  { value: 'dismissed', label: t('moderation.copyright.alert_dismissed') },
])

const replacementStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'pending', label: t('moderation.copyright.rep_pending') },
  { value: 'approved', label: t('moderation.copyright.rep_approved') },
  { value: 'rejected', label: t('moderation.copyright.rep_rejected') },
])

const dmcaColumns = computed<DkTableColumn<StudioDMCAClaim>[]>(() => [
  { key: 'claimantName', label: t('moderation.copyright.colClaimant'), width: '160px' },
  { key: 'target', label: t('moderation.copyright.colTargetWork'), minWidth: '170px' },
  { key: 'claimBasis', label: t('moderation.copyright.colBasis'), minWidth: '200px' },
  { key: 'status', label: t('moderation.copyright.colStatus'), width: '135px' },
  { key: 'createdAt', label: t('moderation.copyright.colCreatedAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '120px', align: 'right' },
])

const alertColumns = computed<DkTableColumn<StudioCollisionAlert>[]>(() => [
  { key: 'source', label: t('moderation.copyright.colSourceWork'), minWidth: '170px' },
  { key: 'matched', label: t('moderation.copyright.colMatchedWork'), minWidth: '170px' },
  { key: 'metrics', label: t('moderation.copyright.colCollisionMetrics'), width: '185px' },
  { key: 'status', label: t('moderation.copyright.colStatus'), width: '120px' },
  { key: 'createdAt', label: t('moderation.copyright.colCreatedAt'), width: '155px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '190px', align: 'right' },
])

const replacementColumns = computed<DkTableColumn<StudioSourceReplacement>[]>(() => [
  { key: 'video', label: t('moderation.copyright.colVideo'), minWidth: '180px' },
  { key: 'authorUid', label: t('moderation.copyright.colAuthor'), width: '110px' },
  { key: 'parts', label: t('moderation.copyright.colParts'), width: '100px', align: 'right' },
  { key: 'reason', label: t('moderation.copyright.colReason'), minWidth: '180px' },
  { key: 'status', label: t('moderation.copyright.colStatus'), width: '120px' },
  { key: 'createdAt', label: t('moderation.copyright.colCreatedAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '120px', align: 'right' },
])

function dmcaTone(status: DmcaClaimStatus): 'warning' | 'danger' | 'neutral' | 'info' | 'success' {
  switch (status) {
    case 'open':
      return 'warning'
    case 'upheld':
    case 'upheld_final':
      return 'danger'
    case 'counter_noticed':
      return 'info'
    case 'restored':
      return 'success'
    default:
      return 'neutral'
  }
}

function alertTone(status: StudioCollisionAlertStatus): 'warning' | 'info' | 'neutral' {
  if (status === 'open') return 'warning'
  if (status === 'acknowledged') return 'info'
  return 'neutral'
}

function replacementTone(status: SourceReplacementStatus): 'warning' | 'success' | 'danger' {
  if (status === 'approved') return 'success'
  if (status === 'rejected') return 'danger'
  return 'warning'
}
</script>

<template>
  <DkWorkPage class="dk-cr-page" :title="t('moderation.copyright.title')" :description="t('moderation.copyright.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="tabs" :label="t('moderation.copyright.title')" />
    </template>

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: DMCA Claims -->
      <template v-if="activeTab === 'dmca'">
        <DkDataTable
          :rows="claimsQ.data.value?.items ?? []"
          :columns="dmcaColumns"
          row-key="claimId"
          :failed="claimsQ.isError.value"
          @retry="claimsQ.refetch()"
          :loading="claimsQ.isFetching.value"
          :stale="claimsQ.isPlaceholderData.value"
          :page-meta="claimsQ.data.value ? {
            page: claimsQ.data.value.page,
            pageSize: claimsQ.data.value.pageSize,
            total: claimsQ.data.value.total,
            hasMore: claimsQ.data.value.hasMore,
          } : null"
          :page="dmcaTable.page"
          :page-size="dmcaTable.pageSize"
          :empty-title="t('moderation.copyright.dmcaEmptyTitle')"
          :empty-description="t('moderation.copyright.dmcaEmptyDesc')"
          :row-action-label="t('moderation.common.inspect')"
          @row-click="openClaimDrawer"
          @update:page="p => { dmcaTable.page = p }"
          @update:page-size="s => { dmcaTable.pageSize = s; dmcaTable.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="hasActiveFilters"
              :loading="claimsQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="resetDmca"
              @refresh="claimsQ.refetch()"
            >
              <DkSelect
                v-model="dmcaTable.filters.status"
                :options="dmcaStatusOptions"
                @update:model-value="dmcaTable.page = 1"
              />
            </DkFilterBar>
          </template>
          <template #cell-target="{ row }">
            <DkText variant="mono">{{ row.targetWorkKind }}:{{ row.targetWorkRef }}</DkText>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="dmcaTone(row.status)" size="sm">
              {{ t(`moderation.copyright.dmca_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openClaimDrawer(row)">
              {{ t('moderation.common.inspect') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- Tab 2: Fingerprint Collision Alerts -->
      <template v-else-if="activeTab === 'alerts'">
        <DkDataTable
          :rows="alertsQ.data.value?.items ?? []"
          :columns="alertColumns"
          row-key="alertId"
          :failed="alertsQ.isError.value"
          @retry="alertsQ.refetch()"
          :loading="alertsQ.isFetching.value"
          :stale="alertsQ.isPlaceholderData.value"
          :page-meta="alertsQ.data.value ? {
            page: alertsQ.data.value.page,
            pageSize: alertsQ.data.value.pageSize,
            total: alertsQ.data.value.total,
            hasMore: alertsQ.data.value.hasMore,
          } : null"
          :page="alertState.page"
          :page-size="alertState.pageSize"
          :empty-title="t('moderation.copyright.alertsEmptyTitle')"
          :empty-description="t('moderation.copyright.alertsEmptyDesc')"
          @update:page="p => { alertState.page = p }"
          @update:page-size="s => { alertState.pageSize = s; alertState.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="alertState.status !== 'open'"
              :loading="alertsQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="() => { alertState.status = 'open'; alertState.page = 1 }"
              @refresh="alertsQ.refetch()"
            >
              <DkSelect
                v-model="alertState.status"
                :options="alertStatusOptions"
                @update:model-value="alertState.page = 1"
              />
            </DkFilterBar>
          </template>

          <template #cell-source="{ row }">
            <DkText variant="mono">{{ row.sourceWorkKind }}:{{ row.sourceWorkRef }}</DkText>
          </template>
          <template #cell-matched="{ row }">
            <DkText variant="mono">{{ row.matchedWorkKind }}:{{ row.matchedWorkRef }}</DkText>
          </template>
          <template #cell-metrics="{ row }">
            <DkText variant="caption" tabular>
              Hamming {{ row.minHammingDistance }} · Audio {{ Math.round(row.audioSimilarity * 100) }}%
            </DkText>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="alertTone(row.status)" size="sm">
              {{ t(`moderation.copyright.alert_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkStack direction="row" gap="xs" align="center" justify="end">
              <DkButton
                v-if="row.status !== 'acknowledged'"
                variant="tonal"
                size="sm"
                :loading="mutatingAlertId === row.alertId"
                @click.stop="setAlertStatus(row, 'acknowledged')"
              >
                {{ t('moderation.copyright.ackAlertBtn') }}
              </DkButton>
              <DkButton
                v-if="row.status !== 'dismissed'"
                variant="text"
                size="sm"
                :loading="mutatingAlertId === row.alertId"
                @click.stop="setAlertStatus(row, 'dismissed')"
              >
                {{ t('moderation.copyright.dismissAlertBtn') }}
              </DkButton>
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- Tab 3: Studio Source Replacements -->
      <template v-else-if="activeTab === 'replacements'">
        <DkDataTable
          :rows="replacementsQ.data.value?.items ?? []"
          :columns="replacementColumns"
          row-key="replacementId"
          :failed="replacementsQ.isError.value"
          @retry="replacementsQ.refetch()"
          :loading="replacementsQ.isFetching.value"
          :stale="replacementsQ.isPlaceholderData.value"
          :page-meta="replacementsQ.data.value ? {
            page: replacementsQ.data.value.page,
            pageSize: replacementsQ.data.value.pageSize,
            total: replacementsQ.data.value.total,
            hasMore: replacementsQ.data.value.hasMore,
          } : null"
          :page="replacementState.page"
          :page-size="replacementState.pageSize"
          :empty-title="t('moderation.copyright.repEmptyTitle')"
          :empty-description="t('moderation.copyright.repEmptyDesc')"
          :row-action-label="t('moderation.common.inspect')"
          @row-click="openReplacementDrawer"
          @update:page="p => { replacementState.page = p }"
          @update:page-size="s => { replacementState.pageSize = s; replacementState.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="replacementState.status !== 'pending'"
              :loading="replacementsQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="() => { replacementState.status = 'pending'; replacementState.page = 1 }"
              @refresh="replacementsQ.refetch()"
            >
              <DkSelect
                v-model="replacementState.status"
                :options="replacementStatusOptions"
                @update:model-value="replacementState.page = 1"
              />
            </DkFilterBar>
          </template>
          <template #cell-video="{ row }">
            <DkText variant="mono">
              {{ row.shortCode || (row.videoId ? `av${row.videoId}` : row.videoUuid) }}
            </DkText>
          </template>
          <template #cell-authorUid="{ row }">
            <span class="dk-tabular">uid:{{ row.authorUid }}</span>
          </template>
          <template #cell-parts="{ row }">
            <DkBadge tone="info" size="sm">{{ row.parts.length }}</DkBadge>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="replacementTone(row.status)" size="sm">
              {{ t(`moderation.copyright.rep_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openReplacementDrawer(row)">
              {{ t('moderation.common.inspect') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- DMCA Claim Detail & Adjudication Drawer -->
    <DkDrawer
      v-model:open="claimDrawerOpen"
      :title="t('moderation.copyright.dmcaDrawerTitle')"
      :subtitle="selectedClaim?.claimId"
      width="lg"
    >
      <DkStack v-if="selectedClaim" gap="md">
        <DkStack direction="row" gap="sm" align="center" wrap>
          <DkBadge :tone="dmcaTone(selectedClaim.status)">
            {{ t(`moderation.copyright.dmca_${selectedClaim.status}`) }}
          </DkBadge>
          <DkBadge tone="primary">
            {{ selectedClaim.targetWorkKind }}:{{ selectedClaim.targetWorkRef }}
          </DkBadge>
          <DkButton
            v-if="selectedClaim.targetWorkKind === 'video'"
            variant="text"
            size="sm"
            icon="video"
            @click="navigateToEntity({ kind: 'video', videoUuid: selectedClaim.targetWorkRef })"
          >
            {{ t('moderation.copyright.openVideo') }}
          </DkButton>
        </DkStack>

        <DkSection surface="low">
          <DkKeyValue
            :items="[
              {
                key: 'claimant',
                label: t('moderation.copyright.colClaimant'),
                value: `${selectedClaim.claimantName} (uid:${selectedClaim.claimantUid})`,
              },
              {
                key: 'contact',
                label: t('moderation.copyright.claimantContact'),
                value: selectedClaim.claimantContact,
              },
              {
                key: 'basis',
                label: t('moderation.copyright.colBasis'),
                value: selectedClaim.claimBasis,
              },
            ]"
          />
        </DkSection>

        <DkSection :title="t('moderation.copyright.evidenceSnapshot')" surface="low">
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div v-if="sanitizedClaimEvidence" class="dk-evidence-html" v-html="sanitizedClaimEvidence" />
          <DkText v-else as="p" variant="caption" tone="muted">—</DkText>

          <AdminAssetPreview
            v-if="selectedClaim.attachmentKeys.length > 0"
            :assets="selectedClaim.attachmentKeys"
            :thumb-width="112"
            :thumb-height="84"
          />
        </DkSection>

        <DkSection v-if="canTransitionClaim" :title="t('moderation.copyright.resolveClaimHeading')">
          <DkStack gap="md">
            <DkSelect
              v-model="claimDecisionStatus"
              :label="t('moderation.copyright.resolutionStatusLabel')"
              :options="availableDmcaDecisions"
            />
            <DkField
              v-model="claimNote"
              type="textarea"
              :rows="3"
              :label="t('moderation.copyright.reviewNoteLabel')"
              :placeholder="t('moderation.copyright.reviewNotePlaceholder')"
            />
            <DkStack direction="row" justify="end">
              <DkButton
                :variant="claimDecisionStatus === 'upheld' || claimDecisionStatus === 'upheld_final' ? 'danger' : 'filled'"
                icon="check"
                :loading="resolveClaimMut.isPending.value"
                @click="requestResolveClaim"
              >
                {{ t('moderation.copyright.submitClaimResolve') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>

        <DkSection v-if="selectedClaim.resolutionNote || selectedClaim.resolvedAt" :title="t('moderation.copyright.resolutionOutcome')" surface="low">
          <DkText as="p" variant="body" class="dk-prewrap">{{ selectedClaim.resolutionNote || '—' }}</DkText>
          <DkText as="p" variant="caption" tone="muted" tabular>{{ formatDateTime(selectedClaim.resolvedAt) }}</DkText>
        </DkSection>
      </DkStack>
    </DkDrawer>

    <!-- DMCA Linkage Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="dmcaConfirmOpen"
      :title="t('moderation.copyright.dmcaConfirmTitle')"
      :impact-summary="
        selectedClaim
          ? t(
            claimDecisionStatus === 'restored'
              ? 'moderation.copyright.dmcaRestoreImpact'
              : 'moderation.copyright.dmcaTakedownImpact',
            { work: `${selectedClaim.targetWorkKind}:${selectedClaim.targetWorkRef}` },
          )
          : undefined
      "
      :require-reason="false"
      :confirm-label="t('moderation.copyright.submitClaimResolve')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="resolveClaimMut.isPending.value"
      @confirm="submitResolveClaim"
    />

    <!-- Studio Source Replacement Drawer (Side-by-Side Live vs Proposed Preview) -->
    <DkDrawer
      v-model:open="replacementDrawerOpen"
      :title="t('moderation.copyright.repDrawerTitle')"
      :subtitle="selectedReplacement?.replacementId"
      width="xl"
    >
      <DkStack v-if="selectedReplacement" gap="md">
        <DkStack direction="row" gap="sm" align="center" wrap>
          <DkBadge :tone="replacementTone(selectedReplacement.status)">
            {{ t(`moderation.copyright.rep_${selectedReplacement.status}`) }}
          </DkBadge>
          <DkButton
            variant="text"
            size="sm"
            icon="video"
            @click="
              navigateToEntity({
                kind: 'video',
                videoUuid: selectedReplacement.videoUuid,
                videoId: selectedReplacement.videoId,
                shortCode: selectedReplacement.shortCode,
              })
            "
          >
            {{ selectedReplacement.shortCode || selectedReplacement.videoUuid }}
          </DkButton>
          <DkButton
            variant="text"
            size="sm"
            icon="user"
            @click="navigateToEntity({ kind: 'account', uid: selectedReplacement.authorUid })"
          >
            uid:{{ selectedReplacement.authorUid }}
          </DkButton>
        </DkStack>

        <DkSection :title="t('moderation.copyright.creatorReason')" surface="low">
          <DkText as="p" variant="body" class="dk-prewrap">{{ selectedReplacement.reason || '—' }}</DkText>
        </DkSection>

        <DkGrid :cols="2" gap="md">
          <DkSection :title="t('moderation.copyright.currentLiveStream')" surface="low">
            <DkStack gap="sm">
              <video
                v-if="currentLiveStreamUrl"
                :src="currentLiveStreamUrl"
                controls
                preload="metadata"
                class="dk-compare-video"
              />
              <DkText v-else variant="caption" tone="muted">
                {{ t('moderation.copyright.noCurrentStream') }}
              </DkText>
              <DkButton
                v-if="currentLiveStreamUrl"
                variant="tonal"
                size="sm"
                icon="external-link"
                :href="currentLiveStreamUrl"
                target="_blank"
                rel="noopener noreferrer"
              >
                {{ t('moderation.copyright.openStreamUrl') }}
              </DkButton>
            </DkStack>
          </DkSection>

          <DkSection
            :title="t('moderation.copyright.proposedParts', { count: selectedReplacement.parts.length })"
            surface="low"
          >
            <DkStack gap="sm">
              <DkTonalRow v-for="(part, idx) in selectedReplacement.parts" :key="`${idx}-${part.link}`">
                <DkStack gap="xs" class="dk-part-stack">
                  <DkStack direction="row" gap="xs" align="center" wrap>
                    <DkIcon name="film" :size="14" />
                    <DkText as="strong" variant="body-strong">
                      {{ part.title || `Part ${part.partId ?? idx + 1}` }}
                    </DkText>
                    <DkText v-if="part.duration" variant="caption" tone="muted" tabular>
                      {{ part.duration.toFixed(1) }}s
                    </DkText>
                  </DkStack>
                  <video
                    v-if="isDirectPlayableMedia(part.link)"
                    :src="part.link"
                    controls
                    preload="metadata"
                    class="dk-compare-video"
                  />
                  <DkText variant="mono" tone="muted" class="dk-break-all">{{ part.link }}</DkText>
                  <DkButton
                    v-if="part.link"
                    variant="text"
                    size="sm"
                    icon="external-link"
                    :href="part.link"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    {{ t('moderation.copyright.openStreamUrl') }}
                  </DkButton>
                </DkStack>
              </DkTonalRow>
            </DkStack>
          </DkSection>
        </DkGrid>

        <DkSection v-if="selectedReplacement.status === 'pending'" :title="t('moderation.copyright.repReviewHeading')">
          <DkStack gap="md">
            <DkField
              v-model="replacementNote"
              type="textarea"
              :rows="3"
              :label="t('moderation.copyright.reviewNoteLabel')"
              :placeholder="t('moderation.copyright.repNotePlaceholder')"
            />
            <DkStack direction="row" gap="sm" justify="end">
              <DkButton
                variant="danger"
                icon="x"
                :loading="rejectReplacementMut.isPending.value"
                @click="submitRejectReplacement"
              >
                {{ t('moderation.copyright.rejectReplacement') }}
              </DkButton>
              <DkButton
                variant="filled"
                icon="check"
                :loading="approveReplacementMut.isPending.value"
                @click="submitApproveReplacement"
              >
                {{ t('moderation.copyright.approveReplacement') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>

        <DkSection v-else :title="t('moderation.copyright.resolutionOutcome')" surface="low">
          <DkText as="p" variant="body" class="dk-prewrap">{{ selectedReplacement.reviewNote || '—' }}</DkText>
          <DkText as="p" variant="caption" tone="muted" tabular>
            {{ formatDateTime(selectedReplacement.reviewedAt) }}
          </DkText>
        </DkSection>
      </DkStack>
    </DkDrawer>
  </DkWorkPage>
</template>

<style scoped>
.dk-prewrap {
  white-space: pre-wrap;
}

.dk-break-all {
  word-break: break-all;
}

.dk-evidence-html {
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  font-size: var(--dk-text-body);
  line-height: var(--dk-leading-relaxed);
  word-break: break-word;
}

.dk-compare-video {
  width: 100%;
  max-height: 220px;
  border-radius: var(--dk-radius-sm);
  background: #000;
}

.dk-part-stack {
  width: 100%;
  min-width: 0;
}
</style>
