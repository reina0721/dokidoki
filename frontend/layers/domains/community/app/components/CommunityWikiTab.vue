<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkLinearProgress,
  DkQueryError,
  DkSkeleton,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type { WikiEntrySummary, WikiProposalSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.wiki.moderate'] }))

const search = ref('')
const page = ref(1)
const pageSize = ref(20)

const entriesQ = useQuery({
  queryKey: ['community', 'wiki', 'entries', search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listWikiEntries({ q: search.value.trim() || undefined, page: page.value, pageSize: pageSize.value }, signal),
})

const entryColumns = computed<DkTableColumn<WikiEntrySummary>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '210px' },
  { key: 'slug', label: t('community.wiki.colSlug'), width: '150px' },
  { key: 'currentRevision', label: t('community.wiki.colRevision'), width: '90px', align: 'right' },
  { key: 'locked', label: t('community.wiki.colLock'), width: '110px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '180px', align: 'right' },
])

// Selected Entry Governance Drawer (Lock / Unlock / Rollback / Proposals)
const drawerOpen = ref(false)
const activeEntry = ref<WikiEntrySummary | null>(null)
const lockReason = ref('')
const rollbackTargetRev = ref('1')
const rollbackReason = ref('')
const submitting = ref(false)

const proposalsQ = useQuery({
  queryKey: computed(() => ['community', 'wiki', 'proposals', activeEntry.value?.entryId ?? '']),
  enabled: () => drawerOpen.value && Boolean(activeEntry.value?.entryId),
  queryFn: ({ signal }) =>
    api.listWikiProposals(activeEntry.value!.entryId, { status: 'all', page: 1, pageSize: 50 }, signal),
})

const revisionsQ = useQuery({
  queryKey: computed(() => ['community', 'wiki', 'revisions', activeEntry.value?.entryId ?? '']),
  enabled: () => drawerOpen.value && Boolean(activeEntry.value?.entryId),
  queryFn: ({ signal }) =>
    api.listWikiRevisions(activeEntry.value!.entryId, { page: 1, pageSize: 30 }, signal),
})

function openEntryDrawer(entry: WikiEntrySummary) {
  activeEntry.value = entry
  lockReason.value = entry.lockReason ?? ''
  rollbackTargetRev.value = String(Math.max(1, entry.currentRevision - 1))
  rollbackReason.value = ''
  drawerOpen.value = true
}

async function lockEntry() {
  if (!activeEntry.value) return
  submitting.value = true
  try {
    const updated = await api.lockWikiEntry(activeEntry.value.entryId, {
      reason: lockReason.value.trim() || undefined,
    })
    activeEntry.value = updated
    toast.success(t('community.wiki.lockSuccess'))
    await entriesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.lockFailed'))
  } finally {
    submitting.value = false
  }
}

async function unlockEntry() {
  if (!activeEntry.value) return
  submitting.value = true
  try {
    const updated = await api.unlockWikiEntry(activeEntry.value.entryId)
    activeEntry.value = updated
    toast.success(t('community.wiki.unlockSuccess'))
    await entriesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.unlockFailed'))
  } finally {
    submitting.value = false
  }
}

async function rollbackEntry() {
  if (!activeEntry.value) return
  const targetRevision = Number.parseInt(rollbackTargetRev.value, 10)
  if (!Number.isSafeInteger(targetRevision) || targetRevision < 1) {
    toast.warning(t('community.wiki.invalidRevision'))
    return
  }
  submitting.value = true
  try {
    const res = await api.rollbackWikiEntry(activeEntry.value.entryId, {
      targetRevision,
      reason: rollbackReason.value.trim() || undefined,
    })
    activeEntry.value = res.entry
    toast.success(t('community.wiki.rollbackSuccess', { rev: res.revision.revisionNumber }))
    await Promise.all([entriesQ.refetch(), revisionsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.rollbackFailed'))
  } finally {
    submitting.value = false
  }
}

// Proposal Review Dialog
const proposalDialogOpen = ref(false)
const activeProposal = ref<WikiProposalSummary | null>(null)
const proposalReview = reactive({
  reviewNote: '',
  forceMerge: false,
})

const proposalDetailQ = useQuery({
  queryKey: computed(() => ['community', 'wiki', 'proposal-detail', activeProposal.value?.proposalId ?? '']),
  enabled: () => proposalDialogOpen.value && Boolean(activeProposal.value?.proposalId),
  queryFn: ({ signal }) => api.getWikiProposalDetail(activeProposal.value!.proposalId, signal),
})

function openProposalReview(p: WikiProposalSummary) {
  activeProposal.value = p
  proposalReview.reviewNote = ''
  proposalReview.forceMerge = false
  proposalDialogOpen.value = true
}

async function approveProposal() {
  if (!activeProposal.value) return
  submitting.value = true
  try {
    const res = await api.approveWikiProposal(activeProposal.value.proposalId, {
      reviewNote: proposalReview.reviewNote.trim() || undefined,
      forceMerge: proposalReview.forceMerge,
    })
    activeEntry.value = res.entry
    toast.success(t('community.wiki.proposalApproveSuccess'))
    proposalDialogOpen.value = false
    await Promise.all([entriesQ.refetch(), proposalsQ.refetch(), revisionsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.proposalApproveFailed'))
  } finally {
    submitting.value = false
  }
}

async function rejectProposal() {
  if (!activeProposal.value) return
  submitting.value = true
  try {
    await api.rejectWikiProposal(activeProposal.value.proposalId, {
      reviewNote: proposalReview.reviewNote.trim() || undefined,
    })
    toast.success(t('community.wiki.proposalRejectSuccess'))
    proposalDialogOpen.value = false
    await proposalsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.proposalRejectFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="[...(entriesQ.data.value?.items ?? [])]"
      :columns="entryColumns"
      row-key="entryId"
      :failed="entriesQ.isError.value"
      @retry="entriesQ.refetch()"
      :loading="entriesQ.isFetching.value"
      :stale="entriesQ.isPlaceholderData.value"
      :active-key="activeEntry?.entryId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        entriesQ.data.value
          ? {
            page: entriesQ.data.value.page,
            pageSize: entriesQ.data.value.pageSize,
            total: entriesQ.data.value.total,
            hasMore: entriesQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.wiki.emptyTitle')"
      :empty-description="t('community.wiki.emptyDesc')"
      :row-action-label="t('community.wiki.manageEntry')"
      @row-click="openEntryDrawer"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.wiki.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="entriesQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { search = ''; page = 1 }"
          @refresh="entriesQ.refetch()"
        />
      </template>
      <template #cell-title="{ row }">
        <div class="dk-cell-stack">
          <strong class="dk-truncate">{{ row.title }}</strong>
          <span class="dk-muted-copy dk-truncate">{{ row.summary || row.entryId }}</span>
        </div>
      </template>

      <template #cell-currentRevision="{ row }">
        <span class="dk-tabular">r{{ row.currentRevision }}</span>
      </template>

      <template #cell-locked="{ row }">
        <DkBadge :tone="row.locked ? 'warning' : 'success'" :icon="row.locked ? 'lock' : 'unlock'" size="sm">
          {{ row.locked ? t('community.wiki.locked') : t('community.wiki.unlocked') }}
        </DkBadge>
      </template>

      <template #cell-updatedAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>

      <template #cell-actions="{ row }">
        <DkButton variant="tonal" size="sm" icon="sliders" @click.stop="openEntryDrawer(row)">
          {{ t('community.wiki.manageEntry') }}
        </DkButton>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="activeEntry?.title || t('community.wiki.drawerTitle')"
      :subtitle="activeEntry ? `${activeEntry.slug} · r${activeEntry.currentRevision}` : undefined"
      width="xl"
    >
      <div v-if="activeEntry" class="dk-drawer-stack">
        <DkElevatedCard v-if="canModerate" padding="md">
          <h3 class="dk-card-heading">{{ t('community.wiki.lockControlTitle') }}</h3>
          <div class="dk-form-stack">
            <DkField
              v-model="lockReason"
              :label="t('community.wiki.lockReasonLabel')"
              :placeholder="t('community.wiki.lockReasonPlaceholder')"
              :maxlength="300"
            />
            <div class="dk-inline-actions">
              <DkButton
                v-if="!activeEntry.locked"
                variant="danger"
                size="sm"
                icon="lock"
                :loading="submitting"
                @click="lockEntry"
              >
                {{ t('community.wiki.lockAction') }}
              </DkButton>
              <DkButton
                v-else
                variant="filled"
                size="sm"
                icon="unlock"
                :loading="submitting"
                @click="unlockEntry"
              >
                {{ t('community.wiki.unlockAction') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="canModerate" class="dk-progress-card" padding="md" :aria-busy="revisionsQ.isFetching.value || undefined">
          <DkLinearProgress v-if="revisionsQ.isFetching.value && !revisionsQ.isLoading.value" attached="top" />
          <h3 class="dk-card-heading">{{ t('community.wiki.rollbackTitle') }}</h3>
          <div class="dk-form-row">
            <DkField v-model="rollbackTargetRev" type="number" :label="t('community.wiki.targetRevisionLabel')" />
            <DkField v-model="rollbackReason" :label="t('community.wiki.rollbackReasonLabel')" :maxlength="300" />
          </div>
          <div class="dk-inline-actions">
            <DkButton variant="tonal" size="sm" icon="rotate-ccw" :loading="submitting" @click="rollbackEntry">
              {{ t('community.wiki.rollbackAction') }}
            </DkButton>
          </div>
          <DkSkeleton v-if="revisionsQ.isLoading.value" class="dk-mt-sm" variant="queue" :lines="3" />
          <DkQueryError v-else-if="revisionsQ.isError.value" class="dk-mt-sm" @retry="revisionsQ.refetch()" />
          <div v-else-if="(revisionsQ.data.value?.items ?? []).length > 0" class="dk-tonal-list dk-mt-sm">
            <DkTonalRow v-for="rev in revisionsQ.data.value!.items" :key="rev.revisionNumber">
              <span>r{{ rev.revisionNumber }} · {{ rev.changeSummary || rev.title }}</span>
              <span class="dk-muted-copy dk-tabular">{{ formatDateTime(rev.createdAt) }}</span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="proposalsQ.isFetching.value || undefined">
          <DkLinearProgress v-if="proposalsQ.isFetching.value && !proposalsQ.isLoading.value" attached="top" />
          <h3 class="dk-card-heading">{{ t('community.wiki.proposalsTitle') }}</h3>
          <DkSkeleton v-if="proposalsQ.isLoading.value" variant="queue" :lines="3" />
          <DkQueryError v-else-if="proposalsQ.isError.value" @retry="proposalsQ.refetch()" />
          <div v-else-if="(proposalsQ.data.value?.items ?? []).length === 0" class="dk-muted-copy">
            {{ t('community.wiki.noProposals') }}
          </div>
          <div v-else class="dk-tonal-list">
            <DkTonalRow
              v-for="prop in proposalsQ.data.value!.items"
              :key="prop.proposalId"
              interactive
              :action-label="prop.proposedTitle"
              @click="openProposalReview(prop)"
            >
              <div class="dk-cell-stack">
                <strong>{{ prop.proposedTitle }}</strong>
                <span class="dk-muted-copy">
                  #{{ prop.proposerUid }} · base r{{ prop.baseRevision }} · {{ prop.changeSummary || prop.proposalId }}
                </span>
              </div>
              <template #actions>
                <div class="dk-row-actions">
                  <DkBadge :tone="prop.status === 'pending' ? 'warning' : prop.status === 'approved' ? 'success' : 'neutral'" size="sm">
                    {{ prop.status }}
                  </DkBadge>
                  <DkButton variant="tonal" size="sm" icon="eye" @click="openProposalReview(prop)">
                    {{ t('community.common.review') }}
                  </DkButton>
                </div>
              </template>
            </DkTonalRow>
          </div>
        </DkElevatedCard>
      </div>
    </DkDrawer>

    <DkDialog
      v-model:open="proposalDialogOpen"
      :title="activeProposal?.proposedTitle || t('community.wiki.proposalReviewTitle')"
      :description="activeProposal?.proposalId"
      size="lg"
    >
      <div v-if="activeProposal" class="dk-form-stack">
        <DkSkeleton v-if="proposalDetailQ.isLoading.value" variant="detail" :lines="4" />
        <DkQueryError v-else-if="proposalDetailQ.isError.value" @retry="proposalDetailQ.refetch()" />
        <div v-else-if="proposalDetailQ.data.value" class="dk-proposal-preview" :aria-busy="proposalDetailQ.isFetching.value || undefined">
          <DkLinearProgress v-if="proposalDetailQ.isFetching.value && !proposalDetailQ.isLoading.value" attached="top" />
          <DkTonalRow>
            <span>
              {{ t('community.wiki.diffStats', {
                added: proposalDetailQ.data.value.diffFromCurrent.summary.addedLines,
                removed: proposalDetailQ.data.value.diffFromCurrent.summary.removedLines,
              }) }}
            </span>
            <DkBadge :tone="proposalDetailQ.data.value.isStale ? 'warning' : 'success'" size="sm">
              {{ proposalDetailQ.data.value.isStale ? t('community.wiki.staleBase') : t('community.wiki.cleanBase') }}
            </DkBadge>
          </DkTonalRow>

          <pre class="dk-diff-box">{{ proposalDetailQ.data.value.proposedBodyMarkdown }}</pre>
        </div>

        <template v-if="canModerate && activeProposal.status === 'pending'">
          <DkField
            v-model="proposalReview.reviewNote"
            type="textarea"
            :rows="2"
            :label="t('community.wiki.reviewNoteLabel')"
            :maxlength="500"
          />
          <DkSwitch
            v-model="proposalReview.forceMerge"
            :label="t('community.wiki.forceMergeLabel')"
          />
        </template>
      </div>

      <template #footer>
        <DkButton variant="text" @click="proposalDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <template v-if="canModerate && activeProposal?.status === 'pending'">
          <DkButton variant="danger" icon="x" :loading="submitting" @click="rejectProposal">
            {{ t('community.common.reject') }}
          </DkButton>
          <DkButton variant="filled" icon="check" :loading="submitting" @click="approveProposal">
            {{ t('community.common.approve') }}
          </DkButton>
        </template>
      </template>
    </DkDialog>
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-cell-stack {
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 1.3;
}

.dk-truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-drawer-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-progress-card {
  position: relative;
  overflow: hidden;
}

.dk-proposal-preview {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-card-heading {
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 10px;
}

.dk-inline-actions {
  margin-top: 8px;
  display: flex;
  gap: 8px;
}

.dk-tonal-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-mt-sm {
  margin-top: 10px;
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-diff-box {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  font-family: inherit;
  font-size: 12.5px;
  line-height: 1.55;
  white-space: pre-wrap;
  max-height: 280px;
  overflow: auto;
}
</style>
