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
  DkDrawer,
  DkField,
  DkFilterBar,
  DkIconButton,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  sanitizePreviewHtml,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type { ArticlesSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.articles.moderate'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'pending' as 'all' | 'pending' | 'published' | 'rejected' | 'draft' | 'archived' | '',
  },
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const filterStatus = toRef(tableState.filters, 'status')
const search = toRef(tableState, 'q')

const pendingQ = useQuery({
  queryKey: ['community', 'articles', filterStatus, search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminArticles({
    status: filterStatus.value || 'all',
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

function statusTone(status: string): 'warning' | 'success' | 'danger' | 'neutral' {
  if (status === 'published') return 'success'
  if (status === 'rejected') return 'danger'
  if (status === 'pending') return 'warning'
  return 'neutral'
}

const pageMeta = computed(() => {
  const d = pendingQ.data.value
  if (!d) return null
  return { page: d.page, pageSize: d.pageSize, total: d.total, hasMore: d.hasMore }
})

const columns = computed<DkTableColumn<ArticlesSummary>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '240px' },
  { key: 'authorUid', label: t('community.common.author'), width: '110px' },
  { key: 'wordCount', label: t('community.articles.colWords'), width: '96px', align: 'right' },
  { key: 'status', label: t('community.common.status'), width: '105px' },
  { key: 'ageRating', label: t('community.common.ageRating'), width: '96px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '160px' },
  { key: 'actions', label: t('community.common.actions'), width: '160px', align: 'right' },
])

// --- Review Drawer ---
const drawerOpen = ref(false)
const activeArticle = ref<ArticlesSummary | null>(null)
const submitting = ref(false)
const reviewForm = reactive({
  youthPoolApproved: true,
  rejectReason: '',
})

const detailQ = useQuery({
  queryKey: computed(() => ['community', 'articles', 'detail', activeArticle.value?.articleId ?? '']),
  enabled: () => drawerOpen.value && Boolean(activeArticle.value?.articleId),
  queryFn: ({ signal }) => api.getAdminArticle(activeArticle.value!.articleId, signal),
})

const selectedDetail = computed(() => {
  const detail = detailQ.data.value
  return detail?.articleId === activeArticle.value?.articleId ? detail : undefined
})
const previewHtml = computed(() => sanitizePreviewHtml(selectedDetail.value?.sanitizedHtml ?? ''))
const hasPreviewBody = computed(() => Boolean(previewHtml.value.trim() || selectedDetail.value?.markdown?.trim()))
const canDecide = computed(() => canModerate.value && activeArticle.value?.status === 'pending'
  && !detailQ.isFetching.value && !detailQ.isError.value && !submitting.value && hasPreviewBody.value)

const articleMetaItems = computed<DkKeyValueItem[]>(() => {
  const item = activeArticle.value
  if (!item) return []
  const out: DkKeyValueItem[] = [
    { key: 'status', label: t('community.common.status'), value: te(null, item.status) },
    { key: 'words', label: t('community.articles.colWords'), value: formatNumber(item.wordCount), tabular: true },
    { key: 'revision', label: t('community.articles.revision'), value: `v${item.currentRevision}`, tabular: true },
  ]
  if (item.tags.length > 0) {
    out.push({ key: 'tags', label: t('community.common.tags'), value: item.tags.join(', ') })
  }
  return out
})

function openReview(item: ArticlesSummary) {
  activeArticle.value = item
  reviewForm.youthPoolApproved = item.youthPoolApproved
  reviewForm.rejectReason = ''
  drawerOpen.value = true
}

async function approveActive() {
  const item = activeArticle.value
  if (!item || !canDecide.value) return
  submitting.value = true
  try {
    await api.approveArticle(item.articleId, {
      youthPoolApproved: reviewForm.youthPoolApproved,
    })
    toast.success(t('community.articles.approveSuccess'))
    if (activeArticle.value?.articleId === item.articleId) drawerOpen.value = false
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.articles.approveFailed'))
  } finally {
    submitting.value = false
  }
}

async function rejectActive() {
  const item = activeArticle.value
  if (!item || !canDecide.value) return
  submitting.value = true
  try {
    await api.rejectArticle(item.articleId, {
      reason: reviewForm.rejectReason.trim() || undefined,
    })
    toast.success(t('community.articles.rejectSuccess'))
    if (activeArticle.value?.articleId === item.articleId) drawerOpen.value = false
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
  deleting.value = true
  try {
    await api.deleteArticle(deleteTarget.value.articleId)
    toast.success(t('community.articles.deleteSuccess'))
    deleteOpen.value = false
    if (activeArticle.value?.articleId === deleteTarget.value.articleId) {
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
      :active-key="activeArticle?.articleId ?? null"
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
          :show-reset="Boolean(search || filterStatus !== 'pending')"
          :loading="pendingQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { search = ''; filterStatus = 'pending'; page = 1 }"
          @refresh="pendingQ.refetch()"
        >
          <DkSelect
            v-model="filterStatus"
            :label="t('community.common.status')"
            :options="statusOptions"
            @update:model-value="page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.summary || row.articleId" />
      </template>

      <template #cell-authorUid="{ row }">
        <DkText variant="body-strong" tone="primary" tabular>#{{ row.authorUid }}</DkText>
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
      :title="activeArticle?.title || t('community.articles.reviewTitle')"
      :subtitle="activeArticle?.articleId"
      width="xl"
    >
      <template #header-actions>
        <DkButton
          v-if="activeArticle"
          variant="text"
          size="sm"
          icon="external-link"
          @click="navigateToEntity({ kind: 'account', uid: activeArticle.authorUid })"
        >
          UID #{{ activeArticle.authorUid }}
        </DkButton>
      </template>

      <DkStack v-if="activeArticle" gap="md">
        <DkSection surface="low">
          <DkKeyValue :items="articleMetaItems">
            <template #value-status>
              <DkBadge :tone="statusTone(activeArticle.status)" size="sm">{{ te(null, activeArticle.status) }}</DkBadge>
            </template>
          </DkKeyValue>
        </DkSection>

        <DkSection
          :title="t('community.articles.contentPreview')"
          :busy="detailQ.isFetching.value && detailQ.data.value !== undefined"
        >
          <DkAsyncBoundary
            :loading="detailQ.isFetching.value"
            :failed="detailQ.isError.value"
            :resolved="detailQ.data.value !== undefined"
            :has-data="hasPreviewBody"
            :empty="detailQ.data.value !== undefined && !hasPreviewBody"
            :scope-key="activeArticle.articleId"
            :show-progress="false"
            skeleton-variant="detail"
            :skeleton-lines="4"
            empty-icon="file-text"
            :empty-title="t('community.articles.noBody')"
            @retry="detailQ.refetch()"
          >
            <!-- eslint-disable-next-line vue/no-v-html -->
            <div v-if="previewHtml" class="dk-article-preview" v-html="previewHtml" />
            <DkCodeBlock v-else-if="selectedDetail?.markdown" :code="selectedDetail.markdown" max-height="360px" />
          </DkAsyncBoundary>
        </DkSection>

        <DkSection v-if="canModerate" :title="t('community.common.moderationDecision')">
          <DkStack v-if="activeArticle.status === 'pending'" gap="md">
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
            <DkButton variant="text" icon="trash" :disabled="submitting" @click="openDelete(activeArticle)">
              {{ t('community.common.delete') }}
            </DkButton>
            <DkStack v-if="activeArticle.status === 'pending'" direction="row" align="center" gap="sm" wrap>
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
</style>
