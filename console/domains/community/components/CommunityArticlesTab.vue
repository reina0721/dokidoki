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
  DkCopyable,
  DkDataTable,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkIconButton,
  DkKeyValue,
  DkSection,
  DkSegmentedControl,
  DkSelect,
  DkSimpleTable,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  sanitizePreviewHtml,
  useToast,
  type DkKeyValueItem,
  type DkSegmentOption,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { ArticlesASTBlock, ArticlesSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const route = useRoute()
const router = useRouter()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.articles.moderate'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'pending' as 'all' | 'pending' | 'published' | 'rejected' | 'draft' | 'archived' | '',
    venue: 'all' as 'all' | 'circle' | 'standalone' | '',
    flags: 'all' as 'all' | 'flagged' | 'attachments' | '',
    circleId: '',
  },
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const filterStatus = toRef(tableState.filters, 'status')
const filterVenue = toRef(tableState.filters, 'venue')
const filterFlags = toRef(tableState.filters, 'flags')
const filterCircleId = toRef(tableState.filters, 'circleId')
const search = toRef(tableState, 'q')

const isDefaultPendingQueue = computed(() =>
  (!filterStatus.value || filterStatus.value === 'pending')
  && (!filterVenue.value || filterVenue.value === 'all')
  && (!filterFlags.value || filterFlags.value === 'all')
  && !filterCircleId.value.trim()
  && !search.value.trim(),
)

const pendingQ = useQuery({
  queryKey: ['community', 'articles', filterStatus, filterVenue, filterFlags, filterCircleId, search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    isDefaultPendingQueue.value
      ? api.listPendingArticles({ page: page.value, pageSize: pageSize.value }, signal)
      : api.listAdminArticles({
          status: filterStatus.value || 'all',
          venue: filterVenue.value || 'all',
          circleId: filterCircleId.value.trim() || undefined,
          flagged: filterFlags.value === 'flagged' ? true : undefined,
          hasAttachments: filterFlags.value === 'attachments' ? true : undefined,
          q: search.value.trim() || undefined,
          page: page.value,
          pageSize: pageSize.value,
        }, signal),
})

const filteredRows = computed<readonly ArticlesSummary[]>(() => pendingQ.data.value?.items ?? [])

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'pending', label: t('community.status.pending') },
  { value: 'published', label: t('community.status.published') },
  { value: 'rejected', label: t('community.status.rejected') },
  { value: 'draft', label: t('community.status.draft') },
  { value: 'archived', label: t('community.discovery.statusArchived') },
])

const venueOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.articles.venueAll') },
  { value: 'circle', label: t('community.articles.venueCircle') },
  { value: 'standalone', label: t('community.articles.venueStandalone') },
])

const flagFilterOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.articles.filterFlagsAll') },
  { value: 'flagged', label: t('community.articles.filterFlaggedOnly') },
  { value: 'attachments', label: t('community.articles.filterAttachmentsOnly') },
])

function statusTone(status: string): 'warning' | 'success' | 'danger' | 'neutral' {
  if (status === 'published') return 'success'
  if (status === 'rejected') return 'danger'
  if (status === 'pending') return 'warning'
  return 'neutral'
}

function collabTone(status: string): 'warning' | 'success' | 'danger' | 'neutral' {
  if (status === 'accepted') return 'success'
  if (status === 'pending') return 'warning'
  if (status === 'declined' || status === 'revoked') return 'danger'
  return 'neutral'
}

function formatPublicCode(item: { articleNo?: number; shortCode?: string; articleId: string }): string {
  const parts: string[] = []
  if (item.articleNo && item.articleNo > 0) parts.push(`cv${item.articleNo}`)
  if (item.shortCode) parts.push(item.shortCode)
  return parts.length > 0 ? parts.join(' · ') : item.articleId
}

function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`
}

function summarizeAstBlock(block: ArticlesASTBlock): string {
  if (block.type === 'heading') return `${'#'.repeat(block.level ?? 2)} ${block.text ?? ''}`.trim()
  if (block.type === 'paragraph' || block.type === 'quote') return block.text ?? ''
  if (block.type === 'list') return (block.items ?? []).join(' · ')
  if (block.type === 'callout') return `[${block.calloutKind ?? 'note'}] ${block.title ? `${block.title}: ` : ''}${block.text ?? ''}`.trim()
  if (block.type === 'details') {
    const childCount = block.children?.length ?? 0
    return `${block.spoiler ? '[Spoiler] ' : ''}${block.title || 'Details'} (${childCount})`
  }
  if (block.type === 'image') {
    const galleryCount = block.images?.length ?? (block.imageKey ? 1 : 0)
    return `${galleryCount} image(s)${block.caption ? ` — ${block.caption}` : ''}`
  }
  if (block.type === 'embed') {
    const at = block.startSeconds ? ` @${block.startSeconds}s` : ''
    return `${block.embedKind ?? 'embed'}:${block.embedId ?? ''}${at}`
  }
  if (block.type === 'attachment') return `attachment:${block.attachmentId ?? ''}`
  if (block.type === 'footnote_def') return `[^${block.footnoteId ?? ''}]: ${block.text ?? ''}`
  return block.text ?? block.title ?? ''
}

const hasActiveFilters = computed(() => Boolean(
  search.value
  || filterStatus.value !== 'pending'
  || (filterVenue.value && filterVenue.value !== 'all')
  || (filterFlags.value && filterFlags.value !== 'all')
  || filterCircleId.value.trim(),
))

function resetFilters() {
  search.value = ''
  filterStatus.value = 'pending'
  filterVenue.value = 'all'
  filterFlags.value = 'all'
  filterCircleId.value = ''
  page.value = 1
}

const pageMeta = computed(() => {
  const d = pendingQ.data.value
  if (!d) return null
  return { page: d.page, pageSize: d.pageSize, total: d.total, hasMore: d.hasMore }
})

const columns = computed<DkTableColumn<ArticlesSummary>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '250px' },
  { key: 'venue', label: t('community.articles.colVenue'), width: '165px' },
  { key: 'authorUid', label: t('community.common.author'), width: '125px' },
  { key: 'wordCount', label: t('community.articles.colWords'), width: '92px', align: 'right' },
  { key: 'status', label: t('community.common.status'), width: '108px' },
  { key: 'ageRating', label: t('community.common.ageRating'), width: '96px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '156px' },
  { key: 'actions', label: t('community.common.actions'), width: '156px', align: 'right' },
])

// --- Review Drawer & ?articleId= Deep-Link ---
const drawerOpen = ref(false)
const activeArticleRef = ref('')
const activeRow = ref<ArticlesSummary | null>(null)
const previewMode = ref<'rendered' | 'blocks' | 'diff'>('rendered')
const submitting = ref(false)
const reviewForm = reactive({
  youthPoolApproved: true,
  rejectReason: '',
})

const previewViewOptions = computed<DkSegmentOption[]>(() => [
  { value: 'rendered', label: t('community.articles.viewRendered'), icon: 'eye' },
  { value: 'blocks', label: t('community.articles.viewStructuredBlocks'), icon: 'layers' },
  { value: 'diff', label: t('community.articles.viewRevisionDiff'), icon: 'activity' },
])

const detailQ = useQuery({
  queryKey: computed(() => ['community', 'articles', 'detail', activeArticleRef.value, activeRow.value?.status ?? 'direct']),
  enabled: () => drawerOpen.value && Boolean(activeArticleRef.value),
  queryFn: ({ signal }) =>
    activeRow.value?.status === 'pending'
      ? api.getPendingArticle(activeArticleRef.value, signal)
      : api.getAdminArticle(activeArticleRef.value, signal),
})

const selectedDetail = computed(() => detailQ.data.value)
const currentArticle = computed<ArticlesSummary | null>(() => {
  if (selectedDetail.value) return selectedDetail.value
  if (activeRow.value) return activeRow.value
  return filteredRows.value.find(
    r => r.articleId === activeArticleRef.value
      || r.shortCode === activeArticleRef.value
      || (r.articleNo && `cv${r.articleNo}`.toLowerCase() === activeArticleRef.value.toLowerCase()),
  ) ?? null
})

const resolvedArticleId = computed(() => selectedDetail.value?.articleId || currentArticle.value?.articleId || '')
const currentRevisionNumber = computed(() => selectedDetail.value?.currentRevision ?? currentArticle.value?.currentRevision ?? 0)

const diffQ = useQuery({
  queryKey: computed(() => ['community', 'articles', 'diff', resolvedArticleId.value, currentRevisionNumber.value]),
  enabled: () =>
    drawerOpen.value
    && previewMode.value === 'diff'
    && Boolean(resolvedArticleId.value)
    && currentRevisionNumber.value >= 2,
  queryFn: ({ signal }) =>
    api.diffArticleRevisions(
      resolvedArticleId.value,
      currentRevisionNumber.value - 1,
      currentRevisionNumber.value,
      signal,
    ),
})

function syncFromRoute() {
  const raw = route.query.articleId
  const id = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  if (id.trim()) {
    activeArticleRef.value = id.trim()
    activeRow.value = null
    previewMode.value = 'rendered'
    reviewForm.rejectReason = ''
    drawerOpen.value = true
  }
}

syncFromRoute()

watch(() => route.query.articleId, syncFromRoute)

watch(selectedDetail, (detail) => {
  if (detail) {
    reviewForm.youthPoolApproved = detail.youthPoolApproved
  }
})

watch(drawerOpen, (open) => {
  if (!open && route.query.articleId) {
    const nextQuery = { ...route.query }
    delete nextQuery.articleId
    void router.replace({ query: nextQuery })
  }
})

const astBlocks = computed<readonly ArticlesASTBlock[]>(() => selectedDetail.value?.astBlocks ?? [])
const previewHtml = computed(() => sanitizePreviewHtml(selectedDetail.value?.sanitizedHtml ?? ''))
const hasPreviewBody = computed(() => Boolean(
  previewHtml.value.trim()
  || selectedDetail.value?.markdown?.trim()
  || astBlocks.value.length > 0,
))
const canDecide = computed(() =>
  canModerate.value
  && currentArticle.value?.status === 'pending'
  && Boolean(resolvedArticleId.value)
  && !detailQ.isFetching.value
  && !detailQ.isError.value
  && !submitting.value
  && hasPreviewBody.value,
)

const articleMetaItems = computed<DkKeyValueItem[]>(() => {
  const item = currentArticle.value
  if (!item) return []
  const publicCode = formatPublicCode(item)
  const reviewMode = selectedDetail.value?.publishReviewMode === 'strict_pre_review'
    ? t('community.articles.reviewModeStrict')
    : t('community.articles.reviewModeRiskTiered')
  const out: DkKeyValueItem[] = [
    { key: 'publicCode', label: t('community.articles.publicCodeLabel'), value: publicCode, mono: true },
    { key: 'status', label: t('community.common.status'), value: te(null, item.status) },
    { key: 'visibility', label: t('community.common.visibility'), value: te(null, item.visibility || 'public') },
    { key: 'words', label: t('community.articles.colWords'), value: formatNumber(item.wordCount), tabular: true },
    { key: 'revision', label: t('community.articles.revision'), value: `v${item.currentRevision}`, tabular: true },
    { key: 'reviewMode', label: t('community.articles.reviewModeLabel'), value: reviewMode },
  ]
  if ((item.tags?.length ?? 0) > 0) {
    out.push({ key: 'tags', label: t('community.common.tags'), value: item.tags.join(', ') })
  }
  return out
})

const templateFieldItems = computed<DkKeyValueItem[]>(() => {
  const map = selectedDetail.value?.templateValues ?? currentArticle.value?.templateValues
  if (!map) return []
  return Object.entries(map)
    .filter(([, val]) => Boolean(val && String(val).trim()))
    .map(([key, val]) => ({
      key,
      label: key,
      value: String(val),
    }))
})

function openReview(item: ArticlesSummary) {
  activeRow.value = item
  activeArticleRef.value = item.articleId
  previewMode.value = 'rendered'
  reviewForm.youthPoolApproved = item.youthPoolApproved
  reviewForm.rejectReason = ''
  drawerOpen.value = true
}

function openArticlesRuntimePolicy() {
  void router.push({ path: '/site/runtime-config', query: { namespace: 'articles' } })
}

async function approveActive() {
  const targetId = resolvedArticleId.value
  if (!targetId || !canDecide.value) return
  submitting.value = true
  try {
    await api.approveArticle(targetId, {
      youthPoolApproved: reviewForm.youthPoolApproved,
    })
    toast.success(t('community.articles.approveSuccess'))
    if (resolvedArticleId.value === targetId) drawerOpen.value = false
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.articles.approveFailed'))
  } finally {
    submitting.value = false
  }
}

async function rejectActive() {
  const targetId = resolvedArticleId.value
  if (!targetId || !canDecide.value) return
  submitting.value = true
  try {
    await api.rejectArticle(targetId, {
      reason: reviewForm.rejectReason.trim() || undefined,
    })
    toast.success(t('community.articles.rejectSuccess'))
    if (resolvedArticleId.value === targetId) drawerOpen.value = false
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.articles.rejectFailed'))
  } finally {
    submitting.value = false
  }
}

// --- Delete Danger Dialog ---
const deleteOpen = ref(false)
const deleteTarget = ref<ArticlesSummary | null>(null)
const deleting = ref(false)

function openDelete(item: ArticlesSummary) {
  deleteTarget.value = item
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  const targetId = deleteTarget.value.articleId
  deleting.value = true
  try {
    await api.deleteArticle(targetId)
    toast.success(t('community.articles.deleteSuccess'))
    deleteOpen.value = false
    if (resolvedArticleId.value === targetId) {
      drawerOpen.value = false
    }
    deleteTarget.value = null
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.articles.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="articleId"
      :failed="pendingQ.isError.value"
      :loading="pendingQ.isFetching.value"
      :stale="pendingQ.isPlaceholderData.value"
      :active-key="resolvedArticleId || null"
      :page="page"
      :page-size="pageSize"
      :page-meta="pageMeta"
      :empty-title="t('community.articles.emptyTitle')"
      :empty-description="t('community.articles.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @retry="pendingQ.refetch()"
      @row-click="openReview"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.articles.searchPlaceholder')"
          :show-reset="hasActiveFilters"
          :loading="pendingQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="resetFilters"
          @refresh="pendingQ.refetch()"
        >
          <DkSelect
            v-model="filterStatus"
            :label="t('community.common.status')"
            :options="statusOptions"
            @update:model-value="page = 1"
          />
          <DkSelect
            v-model="filterVenue"
            :label="t('community.articles.colVenue')"
            :options="venueOptions"
            @update:model-value="page = 1"
          />
          <DkSelect
            v-model="filterFlags"
            :label="t('community.articles.filterFlagsLabel')"
            :options="flagFilterOptions"
            @update:model-value="page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkStack gap="xs">
          <DkCellMeta
            :primary="row.title"
            :secondary="`${formatPublicCode(row)}${row.summary ? ` — ${row.summary}` : ''}`"
          />
          <DkStack
            v-if="row.flagged || row.circleOnly || row.hasMath || row.hasCode || (row.attachmentCount ?? 0) > 0"
            direction="row"
            gap="xs"
            align="center"
            wrap
          >
            <DkBadge v-if="row.flagged" tone="warning" size="sm">
              {{ t('community.articles.flaggedBadge') }}
            </DkBadge>
            <DkBadge v-if="row.circleOnly" tone="neutral" size="sm">
              {{ t('community.articles.circleOnlyBadge') }}
            </DkBadge>
            <DkBadge v-if="row.hasMath" tone="neutral" size="sm">
              {{ t('community.articles.hasMathBadge') }}
            </DkBadge>
            <DkBadge v-if="row.hasCode" tone="neutral" size="sm">
              {{ t('community.articles.hasCodeBadge') }}
            </DkBadge>
            <DkBadge v-if="(row.attachmentCount ?? 0) > 0" tone="info" size="sm">
              {{ t('community.articles.attachmentsCountBadge', { count: row.attachmentCount ?? 0 }) }}
            </DkBadge>
          </DkStack>
        </DkStack>
      </template>

      <template #cell-venue="{ row }">
        <DkStack v-if="row.circleId" gap="xs" align="start" @click.stop>
          <DkButton
            variant="tonal"
            size="sm"
            icon="users"
            @click="navigateToEntity({ kind: 'circle', circleId: row.circleId })"
          >
            {{ row.circle?.name || row.circle?.slug || t('community.articles.venueCircle') }}
          </DkButton>
          <DkText v-if="row.circle?.flairName" variant="caption" tone="muted">
            {{ row.circle.flairName }}
          </DkText>
        </DkStack>
        <DkText v-else variant="caption" tone="muted">
          {{ t('community.articles.venueStandalone') }}
        </DkText>
      </template>

      <template #cell-authorUid="{ row }">
        <DkStack gap="xs">
          <DkText variant="body-strong" tone="primary" tabular>#{{ row.authorUid }}</DkText>
          <DkText v-if="(row.collaboratorUids?.length ?? 0) > 0" variant="caption" tone="muted" tabular>
            {{ t('community.articles.coAuthorsCount', { count: row.collaboratorUids?.length ?? 0 }) }}
          </DkText>
        </DkStack>
      </template>

      <template #cell-wordCount="{ row }">
        <DkText variant="body" tabular>{{ formatNumber(row.wordCount) }}</DkText>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="statusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
      </template>

      <template #cell-ageRating="{ row }">
        <DkBadge :tone="row.ageRating === 'all' ? 'success' : 'warning'" size="sm">
          {{ te(null, row.ageRating) }}
        </DkBadge>
      </template>

      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="eye" @click="openReview(row)">
            {{ t('community.common.review') }}
          </DkButton>
          <DkIconButton v-if="canModerate" icon="trash" :label="t('community.common.delete')" @click="openDelete(row)" />
        </DkStack>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="currentArticle?.title || t('community.articles.reviewTitle')"
      :subtitle="currentArticle ? formatPublicCode(currentArticle) : activeArticleRef"
      width="xl"
    >
      <template #header-actions>
        <DkStack direction="row" gap="xs" align="center" wrap>
          <DkButton
            v-if="currentArticle?.circleId"
            variant="text"
            size="sm"
            icon="users"
            @click="navigateToEntity({ kind: 'circle', circleId: currentArticle.circleId })"
          >
            {{ currentArticle.circle?.name || t('community.articles.venueCircle') }}
          </DkButton>
          <DkButton
            v-if="currentArticle"
            variant="text"
            size="sm"
            icon="external-link"
            @click="navigateToEntity({ kind: 'account', uid: currentArticle.authorUid })"
          >
            UID #{{ currentArticle.authorUid }}
          </DkButton>
          <DkButton
            variant="tonal"
            size="sm"
            icon="sliders"
            @click="openArticlesRuntimePolicy"
          >
            {{ t('community.articles.openRuntimeConfig') }}
          </DkButton>
        </DkStack>
      </template>

      <DkAsyncBoundary
        :loading="detailQ.isFetching.value && !currentArticle"
        :failed="detailQ.isError.value && !currentArticle"
        :resolved="Boolean(currentArticle)"
        :has-data="Boolean(currentArticle)"
        :empty="false"
        :scope-key="activeArticleRef"
        :show-progress="false"
        skeleton-variant="detail"
        :skeleton-lines="5"
        @retry="detailQ.refetch()"
      >
        <DkStack v-if="currentArticle" gap="md">
          <DkSection surface="low">
            <DkKeyValue :items="articleMetaItems">
              <template #value-publicCode>
                <DkCopyable :value="formatPublicCode(currentArticle)" size="xs" />
              </template>
              <template #value-status>
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkBadge :tone="statusTone(currentArticle.status)" size="sm">
                    {{ te(null, currentArticle.status) }}
                  </DkBadge>
                  <DkBadge v-if="currentArticle.flagged" tone="warning" size="sm">
                    {{ t('community.articles.flaggedBadge') }}
                  </DkBadge>
                </DkStack>
              </template>
              <template #value-visibility>
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkText variant="body">{{ te(null, currentArticle.visibility || 'public') }}</DkText>
                  <DkBadge v-if="currentArticle.circleOnly" tone="neutral" size="sm">
                    {{ t('community.articles.circleOnlyBadge') }}
                  </DkBadge>
                </DkStack>
              </template>
            </DkKeyValue>
          </DkSection>

          <DkSection
            v-if="templateFieldItems.length > 0"
            :title="t('community.articles.templateFieldsHeading')"
          >
            <DkKeyValue :items="templateFieldItems" />
          </DkSection>

          <DkSection
            v-if="(selectedDetail?.collaborators?.length ?? 0) > 0"
            :title="t('community.articles.coAuthorsHeading')"
          >
            <DkStack gap="xs">
              <DkTonalRow
                v-for="collab in selectedDetail?.collaborators ?? []"
                :key="collab.uid"
                icon="user-check"
                :label="collab.user?.nickname ? `${collab.user.nickname} (#${collab.uid})` : `UID #${collab.uid}`"
                :description="collab.roleLabel"
                interactive
                @click="navigateToEntity({ kind: 'account', uid: collab.uid })"
              >
                <template #actions>
                  <DkBadge :tone="collabTone(collab.status)" size="sm">
                    {{ te(null, collab.status) }}
                  </DkBadge>
                </template>
              </DkTonalRow>
            </DkStack>
          </DkSection>

          <DkSection
            v-if="(selectedDetail?.attachments?.length ?? 0) > 0"
            :title="t('community.articles.attachmentsHeading')"
          >
            <DkStack gap="xs">
              <DkTonalRow
                v-for="att in selectedDetail?.attachments ?? []"
                :key="att.attachmentId"
                icon="hard-drive"
                :label="att.filename"
                :description="`${att.mimeType} · ${formatBytes(att.sizeBytes)} · ${t('community.articles.attachmentDownloads', { count: att.downloadCount })}`"
              >
                <template #actions>
                  <DkCopyable
                    :value="att.sha256"
                    :display-text="`${t('community.articles.attachmentDigest')}: ${att.sha256.slice(0, 12)}…`"
                    size="xs"
                  />
                </template>
              </DkTonalRow>
            </DkStack>
          </DkSection>

          <DkSection
            :title="t('community.articles.contentPreview')"
            :busy="detailQ.isFetching.value && detailQ.data.value !== undefined"
          >
            <DkStack gap="md">
              <DkSegmentedControl
                v-model="previewMode"
                :options="previewViewOptions"
                :label="t('community.articles.contentPreview')"
                hide-label
              />

              <DkAsyncBoundary
                v-if="previewMode !== 'diff'"
                :loading="detailQ.isFetching.value"
                :failed="detailQ.isError.value"
                :resolved="detailQ.data.value !== undefined"
                :has-data="hasPreviewBody"
                :empty="detailQ.data.value !== undefined && !hasPreviewBody"
                :scope-key="`${resolvedArticleId}:${previewMode}`"
                :show-progress="false"
                skeleton-variant="detail"
                :skeleton-lines="4"
                empty-icon="file-text"
                :empty-title="t('community.articles.noBody')"
                @retry="detailQ.refetch()"
              >
                <template v-if="previewMode === 'rendered'">
                  <!-- eslint-disable-next-line vue/no-v-html -->
                  <div v-if="previewHtml" class="dk-article-preview" v-html="previewHtml" />
                  <DkCodeBlock v-else-if="selectedDetail?.markdown" :code="selectedDetail.markdown" max-height="420px" />
                </template>

                <DkStack v-else gap="xs">
                  <template v-for="(block, idx) in astBlocks" :key="block.id || `${block.type}-${idx}`">
                    <DkTonalRow
                      v-if="block.type === 'paywall_divider'"
                      icon="lock"
                      :label="t('community.articles.paywallBoundary')"
                      :description="block.id || undefined"
                    >
                      <template #actions>
                        <DkBadge tone="warning" size="sm">{{ te(null, currentArticle.visibility) }}</DkBadge>
                      </template>
                    </DkTonalRow>

                    <DkStack v-else-if="block.type === 'code' || block.type === 'math_block' || block.type === 'mermaid'" gap="xs" class="dk-ast-code-card">
                      <DkStack direction="row" gap="xs" align="center" justify="between" wrap>
                        <DkStack direction="row" gap="xs" align="center" wrap>
                          <DkBadge tone="info" size="sm">
                            {{ block.type === 'math_block' ? t('community.articles.hasMathBadge') : (block.language || block.type) }}
                          </DkBadge>
                          <DkText v-if="block.filename" variant="caption" mono>{{ block.filename }}</DkText>
                          <DkText v-if="block.highlightLines" variant="caption" tone="muted" mono>
                            L{{ block.highlightLines }}
                          </DkText>
                        </DkStack>
                        <DkText v-if="block.id" variant="caption" tone="muted" mono>#{{ block.id }}</DkText>
                      </DkStack>
                      <DkCodeBlock :code="block.text || ''" max-height="260px" />
                    </DkStack>

                    <DkStack v-else-if="block.type === 'table'" gap="xs" class="dk-ast-code-card">
                      <DkStack direction="row" justify="between" align="center">
                        <DkBadge tone="neutral" size="sm">table</DkBadge>
                        <DkText v-if="block.id" variant="caption" tone="muted" mono>#{{ block.id }}</DkText>
                      </DkStack>
                      <DkSimpleTable max-height="240px">
                        <thead v-if="(block.headers?.length ?? 0) > 0">
                          <tr>
                            <th v-for="(header, hIdx) in block.headers" :key="hIdx">{{ header }}</th>
                          </tr>
                        </thead>
                        <tbody>
                          <tr v-for="(rCells, rIdx) in block.rows ?? []" :key="rIdx">
                            <td v-for="(cell, cIdx) in rCells" :key="cIdx">{{ cell }}</td>
                          </tr>
                        </tbody>
                      </DkSimpleTable>
                    </DkStack>

                    <DkTonalRow
                      v-else
                      :label="summarizeAstBlock(block)"
                      :description="block.id ? `#${block.id}` : undefined"
                    >
                      <template #actions>
                        <DkBadge tone="neutral" size="sm">{{ block.type }}</DkBadge>
                      </template>
                    </DkTonalRow>
                  </template>
                </DkStack>
              </DkAsyncBoundary>

              <template v-else>
                <DkEmptyState
                  v-if="currentRevisionNumber < 2"
                  icon="clock"
                  :title="t('community.articles.noDiffAvailable')"
                />
                <DkAsyncBoundary
                  v-else
                  :loading="diffQ.isFetching.value"
                  :failed="diffQ.isError.value"
                  :resolved="diffQ.data.value !== undefined"
                  :has-data="diffQ.data.value !== undefined"
                  :empty="false"
                  :scope-key="`diff:${resolvedArticleId}:${currentRevisionNumber}`"
                  :show-progress="false"
                  skeleton-variant="detail"
                  :skeleton-lines="4"
                  @retry="diffQ.refetch()"
                >
                  <DkStack v-if="diffQ.data.value" gap="sm">
                    <DkText variant="caption" tone="muted" tabular>
                      {{
                        t('community.articles.diffSummary', {
                          added: diffQ.data.value.summary.addedChars,
                          removed: diffQ.data.value.summary.removedChars,
                          changes: diffQ.data.value.summary.changeCount,
                          from: diffQ.data.value.fromRevision,
                          to: diffQ.data.value.toRevision,
                        })
                      }}
                    </DkText>
                    <pre class="dk-article-diff"><template
                      v-for="(seg, sIdx) in diffQ.data.value.segments"
                      :key="sIdx"
                    ><span :class="`dk-article-diff__seg--${seg.op}`">{{ seg.text }}</span></template></pre>
                  </DkStack>
                </DkAsyncBoundary>
              </template>
            </DkStack>
          </DkSection>

          <DkSection v-if="canModerate" :title="t('community.common.moderationDecision')">
            <DkStack v-if="currentArticle.status === 'pending'" gap="md">
              <DkSwitch
                v-model="reviewForm.youthPoolApproved"
                :label="t('community.common.youthPoolApproved')"
              />
              <DkField
                v-model="reviewForm.rejectReason"
                type="textarea"
                :rows="3"
                :label="t('community.common.rejectReason')"
                :placeholder="t('community.common.rejectReasonPlaceholder')"
                :maxlength="500"
              />
            </DkStack>

            <DkStack direction="row" align="center" justify="between" wrap gap="sm">
              <DkButton variant="text" icon="trash" :disabled="submitting" @click="openDelete(currentArticle)">
                {{ t('community.common.delete') }}
              </DkButton>
              <DkStack v-if="currentArticle.status === 'pending'" direction="row" align="center" gap="sm" wrap>
                <DkButton variant="danger" icon="x" :loading="submitting" :disabled="!canDecide" @click="rejectActive">
                  {{ t('community.common.reject') }}
                </DkButton>
                <DkButton variant="filled" icon="check" :loading="submitting" :disabled="!canDecide" @click="approveActive">
                  {{ t('community.common.approve') }}
                </DkButton>
              </DkStack>
            </DkStack>
          </DkSection>
        </DkStack>
      </DkAsyncBoundary>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.articles.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.articles.deleteImpact', { title: deleteTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>

<style scoped>
.dk-article-preview {
  font-size: var(--dk-text-base);
  line-height: var(--dk-leading-relaxed);
  overflow-wrap: anywhere;
}
.dk-article-preview :deep(img) {
  max-inline-size: 100%;
  height: auto;
}
.dk-article-preview :deep(pre) {
  white-space: pre-wrap;
}
.dk-article-preview :deep(table) {
  display: block;
  overflow: auto;
}
.dk-ast-code-card {
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}
.dk-article-diff {
  margin: 0;
  padding: 12px 14px;
  max-block-size: 380px;
  overflow: auto;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
  line-height: var(--dk-leading-relaxed);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.dk-article-diff__seg--insert {
  background: var(--dk-color-success-container);
  color: var(--dk-color-success);
}
.dk-article-diff__seg--delete {
  background: var(--dk-color-danger-container);
  color: var(--dk-color-danger);
  text-decoration: line-through;
}
</style>
