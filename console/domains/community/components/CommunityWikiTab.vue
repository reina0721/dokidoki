<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkCodeBlock,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSection,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type { WikiEntrySummary, WikiProposalSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.wiki.moderate'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const search = toRef(tableState, 'q')
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')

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

const revisionItems = computed(() => revisionsQ.data.value?.items ?? [])
const proposalItems = computed(() => proposalsQ.data.value?.items ?? [])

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
  <DkStack gap="md">
    <DkDataTable
      :rows="entriesQ.data.value?.items ?? []"
      :columns="entryColumns"
      row-key="entryId"
      :failed="entriesQ.isError.value"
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
      @retry="entriesQ.refetch()"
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
        <DkCellMeta :primary="row.title" :secondary="row.summary || row.entryId" />
      </template>

      <template #cell-slug="{ row }">
        <DkText as="code" variant="mono" tone="muted" truncate>{{ row.slug }}</DkText>
      </template>

      <template #cell-currentRevision="{ row }">
        <DkText variant="body" tabular>r{{ row.currentRevision }}</DkText>
      </template>

      <template #cell-locked="{ row }">
        <DkBadge :tone="row.locked ? 'warning' : 'success'" :icon="row.locked ? 'lock' : 'unlock'" size="sm">
          {{ row.locked ? t('community.wiki.locked') : t('community.wiki.unlocked') }}
        </DkBadge>
      </template>

      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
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
      <DkStack v-if="activeEntry" gap="md">
        <DkSection
          v-if="canModerate"
          :title="t('community.wiki.lockControlTitle')"
          :surface="activeEntry.locked ? 'low' : 'card'"
        >
          <template #actions>
            <DkBadge :tone="activeEntry.locked ? 'warning' : 'success'" :icon="activeEntry.locked ? 'lock' : 'unlock'" size="sm">
              {{ activeEntry.locked ? t('community.wiki.locked') : t('community.wiki.unlocked') }}
            </DkBadge>
          </template>

          <DkField
            v-model="lockReason"
            :label="t('community.wiki.lockReasonLabel')"
            :placeholder="t('community.wiki.lockReasonPlaceholder')"
            :maxlength="300"
          />

          <template #footer>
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
          </template>
        </DkSection>

        <DkSection
          v-if="canModerate"
          :title="t('community.wiki.rollbackTitle')"
          :busy="revisionsQ.isFetching.value && revisionsQ.data.value !== undefined"
        >
          <template #actions>
            <DkIconButton
              icon="refresh"
              :label="t('community.common.refresh')"
              :disabled="revisionsQ.isFetching.value"
              @click="revisionsQ.refetch()"
            />
          </template>

          <DkGrid min-item-width="180px" gap="md">
            <DkField v-model="rollbackTargetRev" type="number" :label="t('community.wiki.targetRevisionLabel')" />
            <DkField v-model="rollbackReason" :label="t('community.wiki.rollbackReasonLabel')" :maxlength="300" />
          </DkGrid>

          <DkStack direction="row" justify="end">
            <DkButton variant="tonal" size="sm" icon="rotate-ccw" :loading="submitting" @click="rollbackEntry">
              {{ t('community.wiki.rollbackAction') }}
            </DkButton>
          </DkStack>

          <DkAsyncBoundary
            :loading="revisionsQ.isFetching.value"
            :failed="revisionsQ.isError.value"
            :resolved="revisionsQ.data.value !== undefined"
            :has-data="revisionItems.length > 0"
            :empty="revisionItems.length === 0"
            :scope-key="activeEntry.entryId"
            :show-progress="false"
            skeleton-variant="queue"
            :skeleton-lines="3"
            @retry="revisionsQ.refetch()"
          >
            <template #empty>
              <span />
            </template>

            <DkStack gap="sm">
              <DkTonalRow v-for="rev in revisionItems" :key="rev.revisionNumber">
                <DkText variant="body" tabular>r{{ rev.revisionNumber }} · {{ rev.changeSummary || rev.title }}</DkText>
                <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(rev.createdAt) }}</DkText>
              </DkTonalRow>
            </DkStack>
          </DkAsyncBoundary>
        </DkSection>

        <DkSection
          :title="t('community.wiki.proposalsTitle')"
          :busy="proposalsQ.isFetching.value && proposalsQ.data.value !== undefined"
        >
          <template #actions>
            <DkIconButton
              icon="refresh"
              :label="t('community.common.refresh')"
              :disabled="proposalsQ.isFetching.value"
              @click="proposalsQ.refetch()"
            />
          </template>

          <DkAsyncBoundary
            :loading="proposalsQ.isFetching.value"
            :failed="proposalsQ.isError.value"
            :resolved="proposalsQ.data.value !== undefined"
            :has-data="proposalItems.length > 0"
            :empty="proposalItems.length === 0"
            :scope-key="activeEntry.entryId"
            :show-progress="false"
            skeleton-variant="queue"
            :skeleton-lines="3"
            empty-icon="book-open"
            :empty-title="t('community.wiki.noProposals')"
            @retry="proposalsQ.refetch()"
          >
            <DkStack gap="sm">
              <DkTonalRow
                v-for="prop in proposalItems"
                :key="prop.proposalId"
                interactive
                :action-label="prop.proposedTitle"
                @click="openProposalReview(prop)"
              >
                <DkCellMeta
                  :primary="prop.proposedTitle"
                  :secondary="`#${prop.proposerUid} · base r${prop.baseRevision} · ${prop.changeSummary || prop.proposalId}`"
                />
                <template #actions>
                  <DkStack direction="row" gap="sm" align="center">
                    <DkBadge :tone="prop.status === 'pending' ? 'warning' : prop.status === 'approved' ? 'success' : 'neutral'" size="sm">
                      {{ te(null, prop.status) }}
                    </DkBadge>
                    <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openProposalReview(prop)">
                      {{ t('community.common.review') }}
                    </DkButton>
                  </DkStack>
                </template>
              </DkTonalRow>
            </DkStack>
          </DkAsyncBoundary>
        </DkSection>
      </DkStack>
    </DkDrawer>

    <DkDialog
      v-model:open="proposalDialogOpen"
      :title="activeProposal?.proposedTitle || t('community.wiki.proposalReviewTitle')"
      :description="activeProposal?.proposalId"
      size="lg"
    >
      <DkStack v-if="activeProposal" gap="md">
        <DkAsyncBoundary
          :loading="proposalDetailQ.isFetching.value"
          :failed="proposalDetailQ.isError.value"
          :resolved="proposalDetailQ.data.value !== undefined"
          :has-data="proposalDetailQ.data.value !== undefined"
          :empty="false"
          :scope-key="activeProposal.proposalId"
          skeleton-variant="detail"
          :skeleton-lines="4"
          @retry="proposalDetailQ.refetch()"
        >
          <DkStack v-if="proposalDetailQ.data.value" gap="sm">
            <DkTonalRow>
              <DkText variant="body" tabular>
                {{ t('community.wiki.diffStats', {
                  added: proposalDetailQ.data.value.diffFromCurrent.summary.addedLines,
                  removed: proposalDetailQ.data.value.diffFromCurrent.summary.removedLines,
                }) }}
              </DkText>
              <DkBadge :tone="proposalDetailQ.data.value.isStale ? 'warning' : 'success'" size="sm">
                {{ proposalDetailQ.data.value.isStale ? t('community.wiki.staleBase') : t('community.wiki.cleanBase') }}
              </DkBadge>
            </DkTonalRow>

            <DkCodeBlock :code="proposalDetailQ.data.value.proposedBodyMarkdown" max-height="280px" />
          </DkStack>
        </DkAsyncBoundary>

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
      </DkStack>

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
  </DkStack>
</template>
