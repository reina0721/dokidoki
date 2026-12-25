<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkCodeBlock,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type { WikiEntrySummary, WikiProposalSummary, WikiRevisionSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.wiki.moderate'] }))

const viewMode = ref<'proposals' | 'entries'>('proposals')

// Global Pending Proposals Queue
const globalPropState = reactive({
  status: 'pending' as 'all' | 'pending' | 'approved' | 'rejected' | 'withdrawn',
  q: '',
  page: 1,
  pageSize: 20,
})

const globalProposalsQ = useQuery({
  queryKey: computed(() => [
    'community',
    'wiki',
    'global-proposals',
    globalPropState.status,
    globalPropState.q,
    globalPropState.page,
    globalPropState.pageSize,
  ]),
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminWikiProposals({
    status: globalPropState.status,
    q: globalPropState.q.trim() || undefined,
    page: globalPropState.page,
    pageSize: globalPropState.pageSize,
  }, signal),
})

// Entries Catalog
const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const search = toRef(tableState, 'q')
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')

const entriesQ = useQuery({
  queryKey: ['community', 'wiki', 'entries', search, page, pageSize],
  enabled: () => viewMode.value === 'entries',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listWikiEntries({ q: search.value.trim() || undefined, page: page.value, pageSize: pageSize.value }, signal),
})

const subTabs = computed<DkTabItem[]>(() => [
  {
    id: 'proposals',
    label: t('community.wiki.tabGlobalProposals'),
    icon: 'file-text',
    badge: globalProposalsQ.data.value?.total,
  },
  {
    id: 'entries',
    label: t('community.wiki.tabEntriesCatalog'),
    icon: 'book-open',
    badge: entriesQ.data.value?.total,
  },
])

const proposalStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'pending', label: t('community.status.pending') },
  { value: 'all', label: t('community.common.all') },
  { value: 'approved', label: t('community.status.approved') },
  { value: 'rejected', label: t('community.status.rejected') },
  { value: 'withdrawn', label: te(null, 'withdrawn') },
])

const globalProposalColumns = computed<DkTableColumn<WikiProposalSummary>[]>(() => [
  { key: 'proposedTitle', label: t('community.common.title'), minWidth: '220px' },
  { key: 'entry', label: t('community.wiki.colEntry'), width: '170px' },
  { key: 'proposerUid', label: t('community.common.author'), width: '100px' },
  { key: 'revisions', label: t('community.wiki.colRevision'), width: '130px' },
  { key: 'status', label: t('community.common.status'), width: '105px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '110px', align: 'right' },
])

const entryColumns = computed<DkTableColumn<WikiEntrySummary>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '210px' },
  { key: 'slug', label: t('community.wiki.colSlug'), width: '150px' },
  { key: 'currentRevision', label: t('community.wiki.colRevision'), width: '90px', align: 'right' },
  { key: 'locked', label: t('community.wiki.colLock'), width: '110px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '150px', align: 'right' },
])

// Selected Entry Governance Drawer (Lock / Unlock / Inline Rollback / Proposals)
const drawerOpen = ref(false)
const activeEntry = ref<WikiEntrySummary | null>(null)
const lockReason = ref('')
const submitting = ref(false)

const rollbackConfirmOpen = ref(false)
const rollbackTarget = ref<WikiRevisionSummary | null>(null)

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

function promptInlineRollback(rev: WikiRevisionSummary) {
  rollbackTarget.value = rev
  rollbackConfirmOpen.value = true
}

async function confirmInlineRollback(payload: { reason: string }) {
  if (!activeEntry.value || !rollbackTarget.value) return
  submitting.value = true
  try {
    const res = await api.rollbackWikiEntry(activeEntry.value.entryId, {
      targetRevision: rollbackTarget.value.revisionNumber,
      reason: payload.reason.trim() || undefined,
    })
    activeEntry.value = res.entry
    rollbackConfirmOpen.value = false
    rollbackTarget.value = null
    toast.success(t('community.wiki.rollbackSuccess', { rev: res.revision.revisionNumber }))
    await Promise.all([entriesQ.refetch(), revisionsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.rollbackFailed'))
  } finally {
    submitting.value = false
  }
}

// Proposal Review Dialog (with structured line diff)
const proposalDialogOpen = ref(false)
const activeProposal = ref<WikiProposalSummary | null>(null)
const showFullMarkdown = ref(false)
const proposalReview = reactive({
  reviewNote: '',
  forceMerge: false,
})

const proposalDetailQ = useQuery({
  queryKey: computed(() => ['community', 'wiki', 'proposal-detail', activeProposal.value?.proposalId ?? '']),
  enabled: () => proposalDialogOpen.value && Boolean(activeProposal.value?.proposalId),
  queryFn: ({ signal }) => api.getWikiProposalDetail(activeProposal.value!.proposalId, signal),
})

const diffLines = computed(() => {
  const segs = proposalDetailQ.data.value?.diffFromCurrent?.segments ?? []
  const lines: { op: 'equal' | 'insert' | 'delete'; text: string }[] = []
  for (const seg of segs) {
    const rawLines = seg.text.split('\n')
    for (let i = 0; i < rawLines.length; i += 1) {
      if (i === rawLines.length - 1 && rawLines[i] === '') continue
      lines.push({ op: seg.op, text: rawLines[i] ?? '' })
    }
  }
  return lines
})

function openProposalReview(p: WikiProposalSummary) {
  activeProposal.value = p
  proposalReview.reviewNote = ''
  proposalReview.forceMerge = false
  showFullMarkdown.value = false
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
    if (activeEntry.value?.entryId === res.entry.entryId) {
      activeEntry.value = res.entry
    }
    toast.success(t('community.wiki.proposalApproveSuccess'))
    proposalDialogOpen.value = false
    await Promise.all([globalProposalsQ.refetch(), entriesQ.refetch(), proposalsQ.refetch(), revisionsQ.refetch()])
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
    await Promise.all([globalProposalsQ.refetch(), proposalsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.wiki.proposalRejectFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkTabs v-model="viewMode" :items="subTabs" :label="t('community.content.tabs.wiki')" />

    <!-- View 1: Global Pending Proposals Queue -->
    <DkDataTable
      v-if="viewMode === 'proposals'"
      :rows="globalProposalsQ.data.value?.items ?? []"
      :columns="globalProposalColumns"
      row-key="proposalId"
      :failed="globalProposalsQ.isError.value"
      :loading="globalProposalsQ.isFetching.value"
      :stale="globalProposalsQ.isPlaceholderData.value"
      :page="globalPropState.page"
      :page-size="globalPropState.pageSize"
      :page-meta="
        globalProposalsQ.data.value
          ? {
            page: globalProposalsQ.data.value.page,
            pageSize: globalProposalsQ.data.value.pageSize,
            total: globalProposalsQ.data.value.total,
            hasMore: globalProposalsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.wiki.noProposals')"
      :row-action-label="t('community.common.review')"
      @retry="globalProposalsQ.refetch()"
      @row-click="openProposalReview"
      @update:page="p => { globalPropState.page = p }"
      @update:page-size="s => { globalPropState.pageSize = s; globalPropState.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="globalPropState.q"
          :search-placeholder="t('community.wiki.searchPlaceholder')"
          :show-reset="Boolean(globalPropState.q || globalPropState.status !== 'pending')"
          :loading="globalProposalsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { globalPropState.q = ''; globalPropState.status = 'pending'; globalPropState.page = 1 }"
          @refresh="globalProposalsQ.refetch()"
        >
          <DkSelect
            v-model="globalPropState.status"
            :label="t('community.common.status')"
            :options="proposalStatusOptions"
            @update:model-value="globalPropState.page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-proposedTitle="{ row }">
        <DkCellMeta :primary="row.proposedTitle" :secondary="row.changeSummary || row.proposalId" />
      </template>

      <template #cell-entry="{ row }">
        <DkCellMeta :primary="row.entryTitle || row.entryId" :secondary="row.entrySlug || ''" />
      </template>

      <template #cell-proposerUid="{ row }">
        <DkButton variant="text" size="sm" @click.stop="navigateToEntity({ kind: 'account', uid: row.proposerUid })">
          #{{ row.proposerUid }}
        </DkButton>
      </template>

      <template #cell-revisions="{ row }">
        <DkStack direction="row" gap="xs" align="center" wrap>
          <DkText variant="caption" tabular>
            r{{ row.baseRevision }} → r{{ row.currentRevision ?? row.baseRevision }}
          </DkText>
          <DkBadge v-if="row.isStale" tone="warning" size="sm">{{ t('community.wiki.staleBase') }}</DkBadge>
        </DkStack>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'pending' ? 'warning' : row.status === 'approved' ? 'success' : 'neutral'" size="sm">
          {{ te(null, row.status) }}
        </DkBadge>
      </template>

      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openProposalReview(row)">
          {{ t('community.common.review') }}
        </DkButton>
      </template>
    </DkDataTable>

    <!-- View 2: Wiki Entries Catalog -->
    <DkDataTable
      v-else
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
                <DkCellMeta
                  :primary="`r${rev.revisionNumber} · ${rev.changeSummary || rev.title}`"
                  :secondary="formatDateTime(rev.createdAt)"
                />
                <template #actions>
                  <DkBadge v-if="rev.revisionNumber === activeEntry.currentRevision" tone="success" size="sm">
                    {{ t('community.wiki.currentBadge') }}
                  </DkBadge>
                  <DkButton
                    v-else-if="canModerate"
                    variant="tonal"
                    size="sm"
                    icon="rotate-ccw"
                    :disabled="submitting"
                    @click="promptInlineRollback(rev)"
                  >
                    {{ t('community.wiki.rollbackInlineBtn') }}
                  </DkButton>
                </template>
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
              <template #actions>
                <DkStack direction="row" gap="xs" align="center">
                  <DkBadge :tone="proposalDetailQ.data.value.isStale ? 'warning' : 'success'" size="sm">
                    {{ proposalDetailQ.data.value.isStale ? t('community.wiki.staleBase') : t('community.wiki.cleanBase') }}
                  </DkBadge>
                  <DkButton variant="text" size="sm" @click="showFullMarkdown = !showFullMarkdown">
                    {{ showFullMarkdown ? t('community.wiki.viewDiffBtn') : t('community.wiki.viewFullMarkdownBtn') }}
                  </DkButton>
                </DkStack>
              </template>
            </DkTonalRow>

            <DkCodeBlock
              v-if="showFullMarkdown"
              :code="proposalDetailQ.data.value.proposedBodyMarkdown"
              max-height="320px"
            />
            <div v-else class="dk-wiki-diff" role="region" :aria-label="t('community.wiki.proposalReviewTitle')">
              <div
                v-for="(line, idx) in diffLines"
                :key="idx"
                class="dk-wiki-diff__line"
                :class="`dk-wiki-diff__line--${line.op}`"
              >
                <span class="dk-wiki-diff__sigil">{{ line.op === 'insert' ? '+' : line.op === 'delete' ? '-' : ' ' }}</span>
                <span class="dk-wiki-diff__text">{{ line.text || ' ' }}</span>
              </div>
            </div>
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

    <DkConfirmDangerDialog
      v-model:open="rollbackConfirmOpen"
      :title="t('community.wiki.rollbackTitle')"
      :impact-summary="
        rollbackTarget
          ? t('community.wiki.rollbackConfirmImpact', { rev: String(rollbackTarget.revisionNumber) })
          : undefined
      "
      :require-reason="false"
      :reason-label="t('community.wiki.rollbackReasonLabel')"
      :confirm-label="t('community.wiki.rollbackAction')"
      :cancel-label="t('community.common.cancel')"
      :loading="submitting"
      @confirm="confirmInlineRollback"
    />
  </DkStack>
</template>

<style scoped>
.dk-wiki-diff {
  max-height: 340px;
  overflow: auto;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  padding: 8px 0;
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
  line-height: 1.55;
}

.dk-wiki-diff__line {
  display: flex;
  gap: 8px;
  padding: 1px 12px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.dk-wiki-diff__line--insert {
  background: color-mix(in srgb, var(--dk-color-success, #2e7d32) 14%, transparent);
}

.dk-wiki-diff__line--delete {
  background: color-mix(in srgb, var(--md-sys-color-error) 14%, transparent);
}

.dk-wiki-diff__sigil {
  flex: none;
  width: 12px;
  font-weight: 700;
  opacity: 0.78;
}
</style>
