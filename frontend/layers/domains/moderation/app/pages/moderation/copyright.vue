<script setup lang="ts">
import { usePermittedTabs } from '@dokidoki/platform-shell'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkIcon,
  DkSelect,
  DkStageTransition,
  DkTabs,
  DkTonalRow,
  sanitizePreviewHtml,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, reactive, ref } from 'vue'
import {
  buildSafeSnapshotHtml,
  type DmcaClaimStatus,
  type DmcaResolutionStatus,
  type SourceReplacementStatus,
  type StudioDMCAClaim,
  type StudioSourceReplacement,
} from '../../composables/moderationTypes.ts'
import {
  useApproveSourceReplacementMutation,
  useCopyrightClaimsQuery,
  useRejectSourceReplacementMutation,
  useResolveCopyrightClaimMutation,
  useSourceReplacementsQuery,
} from '../../composables/useModerationApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()
const { navigateToEntity } = useEntityNavigator()

const { activeTab, allowed } = usePermittedTabs({
  dmca: ['admin.copyright.moderate'],
  replacements: ['admin.videos.moderate'],
})

// -----------------------------------------------------------------------------
// Tab 1: DMCA Copyright Claims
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
const claimDecisionStatus = ref('upheld')
const claimNote = ref('')

const sanitizedClaimEvidence = computed(() =>
  buildSafeSnapshotHtml(selectedClaim.value?.evidenceSnapshot, sanitizePreviewHtml),
)

function openClaimDrawer(row: StudioDMCAClaim) {
  selectedClaim.value = row
  claimDecisionStatus.value = 'upheld'
  claimNote.value = ''
  claimDrawerOpen.value = true
}

async function submitResolveClaim() {
  if (!selectedClaim.value) return
  try {
    const updated = await resolveClaimMut.mutateAsync({
      claimId: selectedClaim.value.claimId,
      payload: {
        status: claimDecisionStatus.value as DmcaResolutionStatus,
        note: claimNote.value.trim() || undefined,
      },
    })
    selectedClaim.value = updated
    toast.success(t('moderation.copyright.claimResolved'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.copyright.claimResolveFailed'))
  }
}

// -----------------------------------------------------------------------------
// Tab 2: Studio Lossless Source Replacements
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
])

const dmcaDecisionOptions = computed<DkSelectOption[]>(() => [
  { value: 'upheld', label: t('moderation.copyright.dmca_upheld') },
  { value: 'rejected', label: t('moderation.copyright.dmca_rejected') },
  { value: 'counter_noticed', label: t('moderation.copyright.dmca_counter_noticed') },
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
  { key: 'status', label: t('moderation.copyright.colStatus'), width: '130px' },
  { key: 'createdAt', label: t('moderation.copyright.colCreatedAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '120px', align: 'right' },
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

function dmcaTone(status: DmcaClaimStatus): 'warning' | 'danger' | 'neutral' | 'info' {
  switch (status) {
    case 'open':
      return 'warning'
    case 'upheld':
      return 'danger'
    case 'counter_noticed':
      return 'info'
    default:
      return 'neutral'
  }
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
      <DkTabs v-model="activeTab" :items="tabs" />
    </template>

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: DMCA Claims -->
      <template v-if="activeTab === 'dmca'">
        <DkDataTable
          :rows="[...(claimsQ.data.value?.items ?? [])]"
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
            <span class="dk-cr-mono">{{ row.targetWorkKind }}:{{ row.targetWorkRef }}</span>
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

      <!-- Tab 2: Studio Source Replacements -->
      <template v-else-if="activeTab === 'replacements'">
        <DkDataTable
          :rows="[...(replacementsQ.data.value?.items ?? [])]"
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
            <span class="dk-cr-mono">
              {{ row.shortCode || (row.videoId ? `av${row.videoId}` : row.videoUuid) }}
            </span>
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
      <div v-if="selectedClaim" class="dk-drawer-stack">
        <div class="dk-drawer-badges">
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
        </div>

        <DkElevatedCard padding="md" tone="low">
          <div class="dk-kv-list">
            <DkTonalRow>
              <span class="dk-kv-label">{{ t('moderation.copyright.colClaimant') }}</span>
              <span>{{ selectedClaim.claimantName }} (uid:{{ selectedClaim.claimantUid }})</span>
            </DkTonalRow>
            <DkTonalRow>
              <span class="dk-kv-label">{{ t('moderation.copyright.claimantContact') }}</span>
              <span>{{ selectedClaim.claimantContact }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span class="dk-kv-label">{{ t('moderation.copyright.colBasis') }}</span>
              <span>{{ selectedClaim.claimBasis }}</span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard padding="md" tone="low">
          <h3 class="dk-subhead">{{ t('moderation.copyright.evidenceSnapshot') }}</h3>
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div v-if="sanitizedClaimEvidence" class="dk-evidence-html" v-html="sanitizedClaimEvidence" />
          <p v-else class="dk-muted">—</p>

          <div v-if="selectedClaim.attachmentKeys.length > 0" class="dk-chip-row">
            <DkBadge
              v-for="att in selectedClaim.attachmentKeys"
              :key="att"
              tone="neutral"
              size="sm"
              icon="file-text"
            >
              {{ att }}
            </DkBadge>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="selectedClaim.status === 'open'" padding="md">
          <h3 class="dk-subhead">{{ t('moderation.copyright.resolveClaimHeading') }}</h3>
          <div class="dk-form-stack">
            <DkSelect
              v-model="claimDecisionStatus"
              :label="t('moderation.copyright.resolutionStatusLabel')"
              :options="dmcaDecisionOptions"
            />
            <DkField
              v-model="claimNote"
              type="textarea"
              :rows="3"
              :label="t('moderation.copyright.reviewNoteLabel')"
              :placeholder="t('moderation.copyright.reviewNotePlaceholder')"
            />
            <div class="dk-form-submit">
              <DkButton
                :variant="claimDecisionStatus === 'upheld' ? 'danger' : 'filled'"
                icon="check"
                :loading="resolveClaimMut.isPending.value"
                @click="submitResolveClaim"
              >
                {{ t('moderation.copyright.submitClaimResolve') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-else padding="md" tone="low">
          <h3 class="dk-subhead">{{ t('moderation.copyright.resolutionOutcome') }}</h3>
          <p class="dk-body-text">{{ selectedClaim.resolutionNote || '—' }}</p>
          <p class="dk-muted dk-tabular">{{ formatDateTime(selectedClaim.resolvedAt) }}</p>
        </DkElevatedCard>
      </div>
    </DkDrawer>

    <!-- Studio Source Replacement Drawer -->
    <DkDrawer
      v-model:open="replacementDrawerOpen"
      :title="t('moderation.copyright.repDrawerTitle')"
      :subtitle="selectedReplacement?.replacementId"
      width="lg"
    >
      <div v-if="selectedReplacement" class="dk-drawer-stack">
        <div class="dk-drawer-badges">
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
        </div>

        <DkElevatedCard padding="md" tone="low">
          <h3 class="dk-subhead">{{ t('moderation.copyright.creatorReason') }}</h3>
          <p class="dk-body-text">{{ selectedReplacement.reason || '—' }}</p>
        </DkElevatedCard>

        <DkElevatedCard padding="md" tone="low">
          <h3 class="dk-subhead">
            {{ t('moderation.copyright.proposedParts', { count: selectedReplacement.parts.length }) }}
          </h3>
          <div class="dk-kv-list">
            <DkTonalRow v-for="(part, idx) in selectedReplacement.parts" :key="`${idx}-${part.link}`">
              <div class="dk-part-row">
                <div class="dk-part-top">
                  <DkIcon name="film" :size="14" />
                  <strong>{{ part.title || `Part ${part.partId ?? idx + 1}` }}</strong>
                  <span v-if="part.duration" class="dk-tabular dk-muted">{{ part.duration.toFixed(1) }}s</span>
                </div>
                <span class="dk-cr-mono dk-part-link">{{ part.link }}</span>
              </div>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="selectedReplacement.status === 'pending'" padding="md">
          <h3 class="dk-subhead">{{ t('moderation.copyright.repReviewHeading') }}</h3>
          <div class="dk-form-stack">
            <DkField
              v-model="replacementNote"
              type="textarea"
              :rows="3"
              :label="t('moderation.copyright.reviewNoteLabel')"
              :placeholder="t('moderation.copyright.repNotePlaceholder')"
            />
            <div class="dk-rep-actions">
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
            </div>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-else padding="md" tone="low">
          <h3 class="dk-subhead">{{ t('moderation.copyright.resolutionOutcome') }}</h3>
          <p class="dk-body-text">{{ selectedReplacement.reviewNote || '—' }}</p>
          <p class="dk-muted dk-tabular">{{ formatDateTime(selectedReplacement.reviewedAt) }}</p>
        </DkElevatedCard>
      </div>
    </DkDrawer>
  </DkWorkPage>
</template>

<style scoped>

.dk-cr-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-drawer-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-drawer-badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-kv-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-kv-label {
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-subhead {
  margin: 0 0 8px;
  font-size: 14px;
  font-weight: 600;
}

.dk-body-text {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.5;
  white-space: pre-wrap;
}

.dk-evidence-html {
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-lowest);
  font-size: 13px;
  line-height: 1.55;
  word-break: break-word;
}

.dk-chip-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.dk-part-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  width: 100%;
}

.dk-part-top {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}

.dk-part-link {
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-all;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-submit,
.dk-rep-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.dk-muted {
  margin: 6px 0 0;
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
