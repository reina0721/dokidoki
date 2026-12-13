<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkLinearProgress,
  DkQueryError,
  DkSkeleton,
  sanitizePreviewHtml,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type { ArticlesSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.articles.moderate'] }))

const page = ref(1)
const pageSize = ref(20)
const search = ref('')

const pendingQ = useQuery({
  queryKey: ['community', 'articles', 'pending', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listPendingArticles({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<ArticlesSummary[]>(() => {
  const items = [...(pendingQ.data.value?.items ?? [])]
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(a =>
    a.articleId.toLowerCase().includes(q)
    || a.title.toLowerCase().includes(q)
    || a.summary.toLowerCase().includes(q)
    || String(a.authorUid).includes(q),
  )
})

const pageMeta = computed(() => {
  const d = pendingQ.data.value
  if (!d) return null
  return { page: d.page, pageSize: d.pageSize, total: d.total, hasMore: d.hasMore }
})

const columns = computed<DkTableColumn<ArticlesSummary>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '240px' },
  { key: 'authorUid', label: t('community.common.author'), width: '110px' },
  { key: 'wordCount', label: t('community.articles.colWords'), width: '100px', align: 'right' },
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
  queryFn: ({ signal }) => api.getPendingArticle(activeArticle.value!.articleId, signal),
})

const selectedDetail = computed(() => {
  const detail = detailQ.data.value
  return detail?.articleId === activeArticle.value?.articleId && detail?.status === 'pending' ? detail : undefined
})
const previewHtml = computed(() => sanitizePreviewHtml(selectedDetail.value?.sanitizedHtml ?? ''))
const canDecide = computed(() => canModerate.value && !detailQ.isFetching.value && !detailQ.isError.value
  && !submitting.value && Boolean(previewHtml.value.trim() || selectedDetail.value?.markdown?.trim()))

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
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="articleId"
      :failed="pendingQ.isError.value"
      @retry="pendingQ.refetch()"
      :loading="pendingQ.isFetching.value"
      :stale="pendingQ.isPlaceholderData.value"
      :active-key="activeArticle?.articleId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="pageMeta"
      :empty-title="t('community.articles.emptyTitle')"
      :empty-description="t('community.articles.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @row-click="openReview"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.articles.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="pendingQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="pendingQ.refetch()"
        />
      </template>
      <template #cell-title="{ row }">
        <div class="dk-cell-stack">
          <strong class="dk-truncate">{{ row.title }}</strong>
          <span class="dk-muted-copy dk-truncate">{{ row.summary || row.articleId }}</span>
        </div>
      </template>

      <template #cell-authorUid="{ row }">
        <span class="dk-tabular dk-uid-accent">#{{ row.authorUid }}</span>
      </template>

      <template #cell-wordCount="{ row }">
        <span class="dk-tabular">{{ formatNumber(row.wordCount) }}</span>
      </template>

      <template #cell-ageRating="{ row }">
        <DkBadge :tone="row.ageRating === 'all' ? 'success' : 'warning'" size="sm">
          {{ row.ageRating }}
        </DkBadge>
      </template>

      <template #cell-createdAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
      </template>

      <template #cell-actions="{ row }">
        <div class="dk-row-actions" @click.stop>
          <DkButton variant="tonal" size="sm" icon="eye" @click="openReview(row)">
            {{ t('community.common.review') }}
          </DkButton>
          <DkIconButton v-if="canModerate" icon="trash" :label="t('community.common.delete')" @click="openDelete(row)" />
        </div>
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

      <div v-if="activeArticle" class="dk-drawer-stack">
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-tonal-list">
            <DkTonalRow>
              <span>{{ t('community.common.status') }}</span>
              <DkBadge tone="warning" size="sm">{{ activeArticle.status }}</DkBadge>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.articles.colWords') }}</span>
              <span class="dk-tabular">{{ formatNumber(activeArticle.wordCount) }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.articles.revision') }}</span>
              <span class="dk-tabular">v{{ activeArticle.currentRevision }}</span>
            </DkTonalRow>
            <DkTonalRow v-if="activeArticle.tags.length > 0">
              <span>{{ t('community.common.tags') }}</span>
              <span>{{ activeArticle.tags.join(', ') }}</span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard class="dk-preview-card" padding="md" :aria-busy="detailQ.isFetching.value || undefined">
          <DkLinearProgress v-if="detailQ.isFetching.value && !detailQ.isLoading.value" attached="top" />
          <h3 class="dk-card-heading">{{ t('community.articles.contentPreview') }}</h3>
          <DkSkeleton v-if="detailQ.isLoading.value" variant="detail" :lines="4" />
          <DkQueryError v-else-if="detailQ.isError.value" @retry="detailQ.refetch()" />
          <!-- eslint-disable-next-line vue/no-v-html -->
          <div v-else-if="previewHtml" class="dk-article-preview" v-html="previewHtml" />
          <pre v-else-if="selectedDetail?.markdown" class="dk-markdown-preview">{{ selectedDetail.markdown }}</pre>
          <p v-else class="dk-muted-copy">{{ t('community.articles.noBody') }}</p>
        </DkElevatedCard>

        <DkElevatedCard v-if="canModerate" padding="md">
          <h3 class="dk-card-heading">{{ t('community.common.moderationDecision') }}</h3>
          <div class="dk-form-stack">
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
          </div>
          <div class="dk-action-row">
            <DkButton variant="text" icon="trash" :disabled="submitting" @click="openDelete(activeArticle)">
              {{ t('community.common.delete') }}
            </DkButton>
            <div class="dk-action-row__right">
              <DkButton variant="danger" icon="x" :loading="submitting" :disabled="!canDecide" @click="rejectActive">
                {{ t('community.common.reject') }}
              </DkButton>
              <DkButton variant="filled" icon="check" :loading="submitting" :disabled="!canDecide" @click="approveActive">
                {{ t('community.common.approve') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>
      </div>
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

.dk-uid-accent {
  font-weight: 600;
  color: var(--md-sys-color-primary);
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-drawer-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-tonal-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-preview-card {
  position: relative;
  overflow: hidden;
}

.dk-card-heading {
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
}

.dk-article-preview {
  overflow-wrap: anywhere;
  line-height: 1.65;
}
.dk-article-preview :deep(img) { max-inline-size: 100%; height: auto; }
.dk-article-preview :deep(pre) { white-space: pre-wrap; }
.dk-article-preview :deep(table) { display: block; overflow: auto; }

.dk-markdown-preview {
  margin: 0;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  font-family: inherit;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-word;
  max-height: 360px;
  overflow: auto;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-action-row {
  margin-top: 14px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-action-row__right {
  display: flex;
  align-items: center;
  gap: 8px;
}
</style>
