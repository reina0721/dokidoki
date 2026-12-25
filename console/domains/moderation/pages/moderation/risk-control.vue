<script setup lang="ts">
import { usePermittedTabs } from '~/platform/shell'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState, type PickedAdminUser } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkStatCard,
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
  RiskActorKind,
  RiskControlIncident,
  RiskControlQuarantinedActor,
  RiskIncidentKind,
  RiskIncidentStatus,
} from '../../composables/moderationTypes.ts'
import {
  useCreateQuarantinedActorMutation,
  useDismissRiskIncidentMutation,
  useQuarantinedActorsQuery,
  useReleaseQuarantinedActorMutation,
  useRiskIncidentsQuery,
  useRiskSummaryQuery,
  useRollbackRiskIncidentMutation,
} from '../../composables/useModerationApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()

const { activeTab, allowed } = usePermittedTabs({
  incidents: ['admin.risk.read'],
  quarantined: ['admin.risk.manage'],
})

// Authoritative server-wide summary KPIs
const summaryQ = useRiskSummaryQuery(() => allowed('incidents'))

// -----------------------------------------------------------------------------
// Anti-Fraud Incidents
// -----------------------------------------------------------------------------
const { state: incidentTable, hasActiveFilters, reset: resetIncidents } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'detected',
    kind: '',
    actorKind: '',
    qPage: '1',
    qPageSize: '20',
  },
})

const incidentsQ = useRiskIncidentsQuery(() => ({
  status: incidentTable.filters.status as 'all' | RiskIncidentStatus | '',
  kind: incidentTable.filters.kind as RiskIncidentKind | '',
  page: incidentTable.page,
  pageSize: incidentTable.pageSize,
}), () => allowed('incidents'))

const dismissMut = useDismissRiskIncidentMutation()
const rollbackMut = useRollbackRiskIncidentMutation()

const selectedIncident = ref<RiskControlIncident | null>(null)
const incidentDrawerOpen = ref(false)

// Rollback danger dialog
const rollbackTarget = ref<RiskControlIncident | null>(null)
const rollbackOpen = ref(false)

// Dismiss dialog
const dismissTarget = ref<RiskControlIncident | null>(null)
const dismissOpen = ref(false)
const dismissReason = ref('')

function openIncidentDrawer(row: RiskControlIncident) {
  selectedIncident.value = row
  incidentDrawerOpen.value = true
}

function promptRollback(row: RiskControlIncident) {
  rollbackTarget.value = row
  rollbackOpen.value = true
}

function promptDismiss(row: RiskControlIncident) {
  dismissTarget.value = row
  dismissReason.value = ''
  dismissOpen.value = true
}

async function confirmRollback(payload: { reason: string }) {
  if (!rollbackTarget.value) return
  try {
    const res = await rollbackMut.mutateAsync({
      incidentId: rollbackTarget.value.incidentId,
      reason: payload.reason,
    })
    if (selectedIncident.value?.incidentId === res.incident.incidentId) {
      selectedIncident.value = res.incident
    }
    toast.success(
      res.alreadyRolledBack
        ? t('moderation.risk.rollbackAlreadyApplied')
        : t('moderation.risk.rollbackSuccess'),
    )
    rollbackOpen.value = false
    rollbackTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.risk.rollbackFailed'))
  }
}

async function confirmDismiss() {
  if (!dismissTarget.value) return
  try {
    const updated = await dismissMut.mutateAsync({
      incidentId: dismissTarget.value.incidentId,
      reason: dismissReason.value.trim() || undefined,
    })
    if (selectedIncident.value?.incidentId === updated.incidentId) {
      selectedIncident.value = updated
    }
    toast.success(t('moderation.risk.dismissSuccess'))
    dismissOpen.value = false
    dismissTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.risk.dismissFailed'))
  }
}

// -----------------------------------------------------------------------------
// Quarantined Actors + Manual Quarantine Dialog
// -----------------------------------------------------------------------------
const quarantinedPage = computed(() =>
  Math.max(1, Number.parseInt(incidentTable.filters.qPage || '1', 10) || 1),
)
const quarantinedPageSize = computed(() =>
  Math.min(100, Math.max(1, Number.parseInt(incidentTable.filters.qPageSize || '20', 10) || 20)),
)

const quarantinedQ = useQuarantinedActorsQuery(
  () => ({
    actorKind: (incidentTable.filters.actorKind || '') as RiskActorKind | '',
    page: quarantinedPage.value,
    pageSize: quarantinedPageSize.value,
  }),
  () => allowed('quarantined'),
)

const createQuarantineMut = useCreateQuarantinedActorMutation()
const releaseActorMut = useReleaseQuarantinedActorMutation()

const quarantineDialogOpen = ref(false)
const pickedQuarantineUser = ref<PickedAdminUser | null>(null)
const quarantineForm = reactive({
  actorKind: 'peer' as RiskActorKind,
  accountId: '',
  remotePeer: '',
  actorKey: '',
  durationSeconds: '86400',
  riskScore: '0.95',
  reason: '',
})

function openManualQuarantine(preset?: { actorKind: RiskActorKind; accountId?: string; remotePeer?: string; actorKey?: string; reason?: string }) {
  pickedQuarantineUser.value = null
  quarantineForm.actorKind = preset?.actorKind ?? 'peer'
  quarantineForm.accountId = preset?.accountId ?? ''
  quarantineForm.remotePeer = preset?.remotePeer ?? ''
  quarantineForm.actorKey = preset?.actorKey ?? ''
  quarantineForm.durationSeconds = '86400'
  quarantineForm.riskScore = '0.95'
  quarantineForm.reason = preset?.reason ?? ''
  quarantineDialogOpen.value = true
}

function onQuarantineUserPicked(u: PickedAdminUser | null) {
  pickedQuarantineUser.value = u
  quarantineForm.accountId = u?.accountId ?? ''
}

async function submitManualQuarantine() {
  const reason = quarantineForm.reason.trim()
  if (!reason) {
    toast.warning(t('moderation.validation.reasonRequired'))
    return
  }
  const durationSeconds = Number.parseInt(quarantineForm.durationSeconds, 10)
  const riskScore = Number.parseFloat(quarantineForm.riskScore)
  try {
    await createQuarantineMut.mutateAsync({
      actorKind: quarantineForm.actorKind,
      accountId: quarantineForm.actorKind === 'account' ? quarantineForm.accountId.trim() || undefined : undefined,
      remotePeer: quarantineForm.actorKind === 'peer' ? quarantineForm.remotePeer.trim() || undefined : undefined,
      actorKey: quarantineForm.actorKind === 'prefix' ? quarantineForm.actorKey.trim() || undefined : undefined,
      reason,
      durationSeconds: Number.isFinite(durationSeconds) && durationSeconds > 0 ? durationSeconds : 86400,
      riskScore: Number.isFinite(riskScore) ? Math.max(0, Math.min(1, riskScore)) : 0.95,
    })
    toast.success(t('moderation.risk.quarantineCreated'))
    quarantineDialogOpen.value = false
  } catch (err) {
    reportApiErrorToast(err, t('moderation.risk.quarantineCreateFailed'))
  }
}

const releaseTarget = ref<RiskControlQuarantinedActor | null>(null)
const releaseOpen = ref(false)

function promptReleaseActor(row: RiskControlQuarantinedActor) {
  releaseTarget.value = row
  releaseOpen.value = true
}

async function confirmReleaseActor() {
  if (!releaseTarget.value) return
  try {
    await releaseActorMut.mutateAsync(releaseTarget.value.actorKey)
    toast.success(t('moderation.risk.releaseSuccess'))
    releaseOpen.value = false
    releaseTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.risk.releaseFailed'))
  }
}

const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'incidents',
    label: t('moderation.risk.tabIncidents'),
    icon: 'shield-alert',
    badge: incidentsQ.data.value?.total,
  },
  {
    id: 'quarantined',
    label: t('moderation.risk.tabQuarantined'),
    icon: 'lock',
    badge: quarantinedQ.data.value?.total,
  },
].filter(tab => allowed(tab.id)))

const incidentStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'detected', label: t('moderation.risk.status_detected') },
  { value: 'rolled_back', label: t('moderation.risk.status_rolled_back') },
  { value: 'dismissed', label: t('moderation.risk.status_dismissed') },
])

const incidentKindOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('moderation.risk.allKinds') },
  { value: 'fake_views', label: t('moderation.risk.kind_fake_views') },
  { value: 'fake_likes', label: t('moderation.risk.kind_fake_likes') },
  { value: 'fake_follows', label: t('moderation.risk.kind_fake_follows') },
])

const actorKindOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('moderation.risk.allActorKinds') },
  { value: 'account', label: t('moderation.risk.actor_account') },
  { value: 'peer', label: t('moderation.risk.actor_peer') },
  { value: 'prefix', label: t('moderation.risk.actor_prefix') },
])

const quarantineActorKindOptions = computed<DkSelectOption[]>(() => [
  { value: 'account', label: t('moderation.risk.actor_account') },
  { value: 'peer', label: t('moderation.risk.actor_peer') },
  { value: 'prefix', label: t('moderation.risk.actor_prefix') },
])

const quarantineDurationOptions = computed<DkSelectOption[]>(() => [
  { value: '3600', label: t('moderation.duration.1h') },
  { value: '86400', label: t('moderation.duration.24h') },
  { value: '604800', label: t('moderation.duration.7d') },
  { value: '2592000', label: t('moderation.duration.30d') },
])

const incidentColumns = computed<DkTableColumn<RiskControlIncident>[]>(() => [
  { key: 'kind', label: t('moderation.risk.colKind'), width: '130px' },
  { key: 'target', label: t('moderation.risk.colTarget'), minWidth: '170px' },
  { key: 'estimatedFakeDelta', label: t('moderation.risk.colFakeDelta'), width: '120px', align: 'right' },
  { key: 'confidence', label: t('moderation.risk.colConfidence'), width: '110px', align: 'right' },
  { key: 'status', label: t('moderation.risk.colStatus'), width: '120px' },
  { key: 'detectedAt', label: t('moderation.risk.colDetectedAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '210px', align: 'right' },
])

const quarantinedColumns = computed<DkTableColumn<RiskControlQuarantinedActor>[]>(() => [
  { key: 'actorKey', label: t('moderation.risk.colActorKey'), minWidth: '200px' },
  { key: 'actorKind', label: t('moderation.risk.colActorKind'), width: '110px' },
  { key: 'riskScore', label: t('moderation.risk.colRiskScore'), width: '100px', align: 'right' },
  { key: 'reason', label: t('moderation.risk.colReason'), minWidth: '180px' },
  { key: 'expiresAt', label: t('moderation.risk.colExpiresAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '130px', align: 'right' },
])

function incidentStatusTone(status: RiskIncidentStatus): 'danger' | 'success' | 'neutral' {
  if (status === 'detected') return 'danger'
  if (status === 'rolled_back') return 'success'
  return 'neutral'
}
</script>

<template>
  <DkWorkPage class="dk-risk-page" :title="t('moderation.risk.title')" :description="t('moderation.risk.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="tabs" :label="t('moderation.risk.title')" />
    </template>

    <DkGrid :cols="3" gap="md">
      <DkStatCard
        :label="t('moderation.risk.kpiIncidents')"
        :value="summaryQ.data.value == null ? '—' : formatNumber(summaryQ.data.value.detectedCount)"
        :hint="summaryQ.data.value ? t('moderation.risk.kpiDetectedOfTotal', { total: formatNumber(summaryQ.data.value.totalIncidents) }) : t('moderation.risk.kpiTotalHint')"
        :loading="allowed('incidents') && summaryQ.isPending.value && summaryQ.data.value === undefined"
        :refreshing="summaryQ.isFetching.value && summaryQ.data.value !== undefined"
        icon="shield-alert"
        :tone="(summaryQ.data.value?.detectedCount ?? 0) > 0 ? 'warning' : 'default'"
      />
      <DkStatCard
        :label="t('moderation.risk.kpiFakeDelta')"
        :value="summaryQ.data.value == null ? '—' : formatNumber(summaryQ.data.value.detectedEstimatedFakeDelta)"
        :hint="summaryQ.data.value ? t('moderation.risk.kpiRolledBackHint', { delta: formatNumber(summaryQ.data.value.totalRolledBackDelta) }) : t('moderation.risk.kpiTotalHint')"
        :loading="allowed('incidents') && summaryQ.isPending.value && summaryQ.data.value === undefined"
        :refreshing="summaryQ.isFetching.value && summaryQ.data.value !== undefined"
        icon="trending-up"
        tone="danger"
      />
      <DkStatCard
        :label="t('moderation.risk.kpiQuarantined')"
        :value="summaryQ.data.value == null ? (quarantinedQ.data.value?.total == null ? '—' : formatNumber(quarantinedQ.data.value.total)) : formatNumber(summaryQ.data.value.activeQuarantinedCount)"
        :hint="t('moderation.risk.kpiTotalHint')"
        :loading="allowed('quarantined') && quarantinedQ.isPending.value && quarantinedQ.data.value === undefined"
        :refreshing="quarantinedQ.isFetching.value && quarantinedQ.data.value !== undefined"
        icon="lock"
        tone="primary"
      />
    </DkGrid>

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: Anti-Fraud Incidents -->
      <template v-if="activeTab === 'incidents'">
        <DkDataTable
          :rows="incidentsQ.data.value?.items ?? []"
          :columns="incidentColumns"
          row-key="incidentId"
          :failed="incidentsQ.isError.value"
          @retry="incidentsQ.refetch()"
          :loading="incidentsQ.isFetching.value"
          :stale="incidentsQ.isPlaceholderData.value"
          :page-meta="incidentsQ.data.value ? {
            page: incidentsQ.data.value.page,
            pageSize: incidentsQ.data.value.pageSize,
            total: incidentsQ.data.value.total,
            hasMore: incidentsQ.data.value.hasMore,
          } : null"
          :page="incidentTable.page"
          :page-size="incidentTable.pageSize"
          :empty-title="t('moderation.risk.incidentsEmptyTitle')"
          :empty-description="t('moderation.risk.incidentsEmptyDesc')"
          :row-action-label="t('moderation.common.inspect')"
          @row-click="openIncidentDrawer"
          @update:page="p => { incidentTable.page = p }"
          @update:page-size="s => { incidentTable.pageSize = s; incidentTable.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="hasActiveFilters"
              :loading="incidentsQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="resetIncidents"
              @refresh="() => { incidentsQ.refetch(); summaryQ.refetch() }"
            >
              <DkSelect
                v-model="incidentTable.filters.status"
                :options="incidentStatusOptions"
                @update:model-value="incidentTable.page = 1"
              />
              <DkSelect
                v-model="incidentTable.filters.kind"
                :options="incidentKindOptions"
                @update:model-value="incidentTable.page = 1"
              />
            </DkFilterBar>
          </template>
          <template #cell-kind="{ row }">
            <DkBadge tone="warning" size="sm">
              {{ t(`moderation.risk.kind_${row.kind}`) }}
            </DkBadge>
          </template>
          <template #cell-target="{ row }">
            <DkText variant="mono">{{ row.targetKind }}:{{ row.targetId }}</DkText>
          </template>
          <template #cell-estimatedFakeDelta="{ row }">
            <DkText variant="body-strong" tone="danger" tabular>-{{ formatNumber(row.estimatedFakeDelta) }}</DkText>
          </template>
          <template #cell-confidence="{ row }">
            <span class="dk-tabular">{{ (row.confidence * 100).toFixed(0) }}%</span>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="incidentStatusTone(row.status)" size="sm">
              {{ t(`moderation.risk.status_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-detectedAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.detectedAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkStack direction="row" gap="xs" align="center" justify="end">
              <DkButton
                v-if="allowed('quarantined') && row.status === 'detected'"
                variant="text"
                size="sm"
                @click.stop="promptDismiss(row)"
              >
                {{ t('moderation.risk.dismiss') }}
              </DkButton>
              <DkButton
                v-if="allowed('quarantined') && row.status === 'detected'"
                variant="danger"
                size="sm"
                icon="rotate-ccw"
                @click.stop="promptRollback(row)"
              >
                {{ t('moderation.risk.rollback') }}
              </DkButton>
              <DkButton
                v-else
                variant="text"
                size="sm"
                icon="eye"
                @click.stop="openIncidentDrawer(row)"
              >
                {{ t('moderation.common.inspect') }}
              </DkButton>
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- Tab 2: Quarantined Actors -->
      <template v-else-if="activeTab === 'quarantined'">
        <DkDataTable
          :rows="quarantinedQ.data.value?.items ?? []"
          :columns="quarantinedColumns"
          row-key="actorKey"
          :failed="quarantinedQ.isError.value"
          @retry="quarantinedQ.refetch()"
          :loading="quarantinedQ.isFetching.value"
          :stale="quarantinedQ.isPlaceholderData.value"
          :page-meta="quarantinedQ.data.value ? {
            page: quarantinedQ.data.value.page,
            pageSize: quarantinedQ.data.value.pageSize,
            total: quarantinedQ.data.value.total,
            hasMore: quarantinedQ.data.value.hasMore,
          } : null"
          :page="quarantinedPage"
          :page-size="quarantinedPageSize"
          :empty-title="t('moderation.risk.quarantinedEmptyTitle')"
          :empty-description="t('moderation.risk.quarantinedEmptyDesc')"
          @update:page="p => { incidentTable.filters.qPage = String(p) }"
          @update:page-size="s => { incidentTable.filters.qPageSize = String(s); incidentTable.filters.qPage = '1' }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="Boolean(incidentTable.filters.actorKind)"
              :loading="quarantinedQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="() => { incidentTable.filters.actorKind = ''; incidentTable.filters.qPage = '1' }"
              @refresh="() => { quarantinedQ.refetch(); summaryQ.refetch() }"
            >
              <DkSelect
                v-model="incidentTable.filters.actorKind"
                :options="actorKindOptions"
                @update:model-value="incidentTable.filters.qPage = '1'"
              />
              <template #actions>
                <DkButton variant="filled" size="sm" icon="lock" @click="openManualQuarantine()">
                  {{ t('moderation.risk.addQuarantineBtn') }}
                </DkButton>
              </template>
            </DkFilterBar>
          </template>
          <template #cell-actorKey="{ row }">
            <DkText variant="mono">{{ row.actorKey }}</DkText>
          </template>
          <template #cell-actorKind="{ row }">
            <DkBadge tone="info" size="sm">
              {{ t(`moderation.risk.actor_${row.actorKind}`) }}
            </DkBadge>
          </template>
          <template #cell-riskScore="{ row }">
            <DkBadge :tone="row.riskScore >= 0.8 ? 'danger' : 'warning'" size="sm">
              {{ row.riskScore.toFixed(2) }}
            </DkBadge>
          </template>
          <template #cell-expiresAt="{ row }">
            <span class="dk-tabular">{{ row.expiresAt ? formatDateTime(row.expiresAt) : '—' }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton
              variant="tonal"
              size="sm"
              icon="unlock"
              @click.stop="promptReleaseActor(row)"
            >
              {{ t('moderation.risk.release') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- Incident Detail Drawer (Actionable Suspect Accounts & Prefixes) -->
    <DkDrawer
      v-model:open="incidentDrawerOpen"
      :title="t('moderation.risk.drawerTitle')"
      :subtitle="selectedIncident?.incidentId"
      width="lg"
    >
      <DkStack v-if="selectedIncident" gap="md">
        <DkStack direction="row" gap="sm" wrap>
          <DkBadge :tone="incidentStatusTone(selectedIncident.status)">
            {{ t(`moderation.risk.status_${selectedIncident.status}`) }}
          </DkBadge>
          <DkBadge tone="warning">
            {{ t(`moderation.risk.kind_${selectedIncident.kind}`) }}
          </DkBadge>
          <DkBadge tone="danger">
            -{{ formatNumber(selectedIncident.estimatedFakeDelta) }}
          </DkBadge>
        </DkStack>

        <DkSection surface="low">
          <DkKeyValue
            :items="[
              {
                key: 'target',
                label: t('moderation.risk.colTarget'),
                value: `${selectedIncident.targetKind}:${selectedIncident.targetId}`,
                mono: true,
              },
              {
                key: 'window',
                label: t('moderation.risk.windowLabel'),
                value: `${formatDateTime(selectedIncident.windowStart)} → ${formatDateTime(selectedIncident.windowEnd)}`,
                tabular: true,
              },
              {
                key: 'confidence',
                label: t('moderation.risk.colConfidence'),
                value: `${(selectedIncident.confidence * 100).toFixed(1)}%`,
                tabular: true,
              },
              ...(selectedIncident.rollbackApplied
                ? [{
                  key: 'rollback',
                  label: t('moderation.risk.rollbackHook'),
                  value: `${selectedIncident.rollbackHookKind || 'default'} (-${formatNumber(selectedIncident.rollbackDelta ?? 0)})`,
                  tabular: true,
                }]
                : []),
            ]"
          />
        </DkSection>

        <DkSection :title="t('moderation.risk.suspectAccounts')" surface="low">
          <DkStack v-if="selectedIncident.suspectAccountIds.length > 0" gap="xs">
            <DkTonalRow v-for="acc in selectedIncident.suspectAccountIds" :key="acc">
              <DkText variant="mono">{{ acc }}</DkText>
              <template v-if="allowed('quarantined')" #actions>
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="lock"
                  @click="openManualQuarantine({
                    actorKind: 'account',
                    accountId: acc,
                    reason: `Incident ${selectedIncident.incidentId} (${selectedIncident.kind})`,
                  })"
                >
                  {{ t('moderation.risk.quarantineNowBtn') }}
                </DkButton>
              </template>
            </DkTonalRow>
          </DkStack>
          <DkText v-else variant="caption" tone="muted">—</DkText>
        </DkSection>

        <DkSection :title="t('moderation.risk.suspectPrefixes')" surface="low">
          <DkStack v-if="selectedIncident.suspectPeerPrefixes.length > 0" gap="xs">
            <DkTonalRow v-for="prefix in selectedIncident.suspectPeerPrefixes" :key="prefix">
              <DkText variant="mono">{{ prefix }}</DkText>
              <template v-if="allowed('quarantined')" #actions>
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="lock"
                  @click="openManualQuarantine({
                    actorKind: 'prefix',
                    actorKey: prefix.startsWith('prefix:') ? prefix : `prefix:${prefix}`,
                    reason: `Incident ${selectedIncident.incidentId} (${selectedIncident.kind})`,
                  })"
                >
                  {{ t('moderation.risk.quarantineNowBtn') }}
                </DkButton>
              </template>
            </DkTonalRow>
          </DkStack>
          <DkText v-else variant="caption" tone="muted">—</DkText>
        </DkSection>
      </DkStack>

      <template v-if="allowed('quarantined') && selectedIncident?.status === 'detected'" #footer>
        <DkButton variant="tonal" @click="promptDismiss(selectedIncident)">
          {{ t('moderation.risk.dismiss') }}
        </DkButton>
        <DkButton variant="danger" icon="rotate-ccw" @click="promptRollback(selectedIncident)">
          {{ t('moderation.risk.rollback') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Manual Quarantine Dialog -->
    <DkDialog
      v-model:open="quarantineDialogOpen"
      :title="t('moderation.risk.addQuarantineTitle')"
      :description="t('moderation.risk.addQuarantineDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkSelect
          v-model="quarantineForm.actorKind"
          :label="t('moderation.risk.colActorKind')"
          :options="quarantineActorKindOptions"
        />

        <template v-if="quarantineForm.actorKind === 'account'">
          <AdminUserPicker
            :model-value="pickedQuarantineUser?.uid ?? null"
            :selected-user="pickedQuarantineUser"
            :label="t('moderation.userGov.uidLookupLabel')"
            @select="onQuarantineUserPicked"
          />
          <DkField
            v-model="quarantineForm.accountId"
            :label="t('moderation.risk.accountIdLabel')"
            placeholder="account UUID"
          />
        </template>
        <DkField
          v-else-if="quarantineForm.actorKind === 'peer'"
          v-model="quarantineForm.remotePeer"
          :label="t('moderation.risk.peerIpLabel')"
          placeholder="203.0.113.42"
        />
        <DkField
          v-else
          v-model="quarantineForm.actorKey"
          :label="t('moderation.risk.prefixKeyLabel')"
          placeholder="prefix:203.0.113.0/24"
        />

        <DkGrid :cols="2" gap="sm">
          <DkSelect
            v-model="quarantineForm.durationSeconds"
            :label="t('moderation.userGov.durationLabel')"
            :options="quarantineDurationOptions"
          />
          <DkField
            v-model="quarantineForm.riskScore"
            type="number"
            :min="0"
            :max="1"
            :step="0.05"
            :label="t('moderation.risk.colRiskScore')"
          />
        </DkGrid>

        <DkField
          v-model="quarantineForm.reason"
          type="textarea"
          :rows="2"
          :label="t('moderation.risk.colReason')"
          :placeholder="t('moderation.risk.auditReasonPlaceholder')"
          required
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="quarantineDialogOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton
          variant="danger"
          icon="lock"
          :loading="createQuarantineMut.isPending.value"
          @click="submitManualQuarantine"
        >
          {{ t('moderation.risk.addQuarantineBtn') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Rollback Counter Confirmation (DkConfirmDangerDialog) -->
    <DkConfirmDangerDialog
      v-model:open="rollbackOpen"
      :title="t('moderation.risk.rollbackConfirmTitle')"
      :description="t('moderation.risk.rollbackConfirmDesc')"
      :impact-summary="
        rollbackTarget
          ? t('moderation.risk.rollbackConfirmImpact', {
            delta: String(rollbackTarget.estimatedFakeDelta),
            target: `${rollbackTarget.targetKind}:${rollbackTarget.targetId}`,
          })
          : undefined
      "
      confirm-keyword="ROLLBACK"
      :reason-label="t('moderation.risk.auditReasonLabel')"
      :reason-placeholder="t('moderation.risk.auditReasonPlaceholder')"
      :confirm-label="t('moderation.risk.rollback')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="rollbackMut.isPending.value"
      @confirm="confirmRollback"
    />

    <!-- Dismiss False Positive Dialog -->
    <DkDialog
      v-model:open="dismissOpen"
      :title="t('moderation.risk.dismissDialogTitle')"
      :description="dismissTarget?.incidentId"
      size="sm"
    >
      <DkField
        v-model="dismissReason"
        type="textarea"
        :rows="3"
        :label="t('moderation.risk.auditReasonLabel')"
        :placeholder="t('moderation.risk.dismissReasonPlaceholder')"
      />
      <template #footer>
        <DkButton variant="text" @click="dismissOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="dismissMut.isPending.value" @click="confirmDismiss">
          {{ t('moderation.risk.dismissConfirm') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Release Quarantined Actor Confirmation -->
    <DkConfirmDangerDialog
      v-model:open="releaseOpen"
      :title="t('moderation.risk.releaseConfirmTitle')"
      :impact-summary="
        releaseTarget
          ? t('moderation.risk.releaseConfirmImpact', { actorKey: releaseTarget.actorKey })
          : undefined
      "
      :require-reason="false"
      :confirm-label="t('moderation.risk.release')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="releaseActorMut.isPending.value"
      @confirm="confirmReleaseActor"
    />
  </DkWorkPage>
</template>
