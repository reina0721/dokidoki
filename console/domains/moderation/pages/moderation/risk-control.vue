<script setup lang="ts">
import { usePermittedTabs } from '~/platform/shell'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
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
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, ref } from 'vue'
import type {
  RiskActorKind,
  RiskControlIncident,
  RiskControlQuarantinedActor,
  RiskIncidentKind,
  RiskIncidentStatus,
} from '../../composables/moderationTypes.ts'
import {
  useDismissRiskIncidentMutation,
  useQuarantinedActorsQuery,
  useReleaseQuarantinedActorMutation,
  useRiskIncidentsQuery,
  useRollbackRiskIncidentMutation,
} from '../../composables/useModerationApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()

const { activeTab, allowed } = usePermittedTabs({
  incidents: ['admin.risk.read'],
  quarantined: ['admin.risk.manage'],
})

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
// Quarantined Actors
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

const releaseActorMut = useReleaseQuarantinedActorMutation()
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

const totalFakeDeltaOnPage = computed(() =>
  (incidentsQ.data.value?.items ?? []).reduce((sum, item) => sum + (item.estimatedFakeDelta || 0), 0),
)
</script>

<template>
  <DkWorkPage class="dk-risk-page" :title="t('moderation.risk.title')" :description="t('moderation.risk.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="tabs" :label="t('moderation.risk.title')" />
    </template>

    <DkGrid :cols="3" gap="md">
      <DkStatCard
        :label="t('moderation.risk.kpiIncidents')"
        :value="incidentsQ.data.value?.total == null ? '—' : formatNumber(incidentsQ.data.value.total)"
        :hint="t('moderation.risk.kpiTotalHint')"
        :loading="allowed('incidents') && incidentsQ.isPending.value && incidentsQ.data.value === undefined"
        :refreshing="incidentsQ.isFetching.value && incidentsQ.data.value !== undefined"
        icon="shield-alert"
        :tone="(incidentsQ.data.value?.total ?? 0) > 0 ? 'warning' : 'default'"
      />
      <DkStatCard
        :label="t('moderation.risk.kpiFakeDelta')"
        :value="incidentsQ.data.value ? formatNumber(totalFakeDeltaOnPage) : '—'"
        :hint="t('moderation.risk.kpiPageScopeHint')"
        :loading="allowed('incidents') && incidentsQ.isPending.value && incidentsQ.data.value === undefined"
        :refreshing="incidentsQ.isFetching.value && incidentsQ.data.value !== undefined"
        icon="trending-up"
        tone="danger"
      />
      <DkStatCard
        :label="t('moderation.risk.kpiQuarantined')"
        :value="quarantinedQ.data.value?.total == null ? '—' : formatNumber(quarantinedQ.data.value.total)"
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
              @refresh="incidentsQ.refetch()"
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
              @refresh="quarantinedQ.refetch()"
            >
              <DkSelect
                v-model="incidentTable.filters.actorKind"
                :options="actorKindOptions"
                @update:model-value="incidentTable.filters.qPage = '1'"
              />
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

    <!-- Incident Detail Drawer -->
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
          <DkStack direction="row" gap="xs" wrap>
            <DkBadge
              v-for="acc in selectedIncident.suspectAccountIds"
              :key="acc"
              tone="neutral"
              size="sm"
            >
              {{ acc }}
            </DkBadge>
            <DkText v-if="selectedIncident.suspectAccountIds.length === 0" variant="caption" tone="muted">—</DkText>
          </DkStack>
        </DkSection>

        <DkSection :title="t('moderation.risk.suspectPrefixes')" surface="low">
          <DkStack direction="row" gap="xs" wrap>
            <DkBadge
              v-for="prefix in selectedIncident.suspectPeerPrefixes"
              :key="prefix"
              tone="info"
              size="sm"
            >
              {{ prefix }}
            </DkBadge>
            <DkText v-if="selectedIncident.suspectPeerPrefixes.length === 0" variant="caption" tone="muted">—</DkText>
          </DkStack>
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
