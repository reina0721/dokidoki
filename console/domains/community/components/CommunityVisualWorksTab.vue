<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminAssetPreview, reportApiErrorToast, useUrlTableState, type AdminPreviewItem } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type {
  CommunityAgeRating,
  VisualWorksKind,
  VisualWorksSensitivity,
  VisualWorksWork,
} from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.visualworks.moderate'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'pending' as 'all' | 'pending' | 'published' | 'rejected' | '',
    kind: '' as VisualWorksKind | '',
    sensitivity: '' as VisualWorksSensitivity | '',
  },
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const filterStatus = toRef(tableState.filters, 'status')
const filterKind = toRef(tableState.filters, 'kind')
const filterSensitivity = toRef(tableState.filters, 'sensitivity')
const search = toRef(tableState, 'q')

const worksQ = useQuery({
  queryKey: ['community', 'visual-works', filterStatus, filterKind, filterSensitivity, search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminVisualWorks(
      {
        status: filterStatus.value || 'all',
        kind: filterKind.value,
        sensitivity: filterSensitivity.value,
        q: search.value.trim() || undefined,
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const filteredRows = computed<readonly VisualWorksWork[]>(() => worksQ.data.value?.items ?? [])

const pageMeta = computed(() => {
  const d = worksQ.data.value
  if (!d) return null
  return { page: d.page, pageSize: d.pageSize, total: d.total, hasMore: d.hasMore }
})

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'pending', label: t('community.status.pending') },
  { value: 'published', label: t('community.status.published') },
  { value: 'rejected', label: t('community.status.rejected') },
])

const kindOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  { value: 'illustration', label: t('community.visualWorks.kindIllustration') },
  { value: 'manga', label: t('community.visualWorks.kindManga') },
  { value: 'photo', label: t('community.visualWorks.kindPhoto') },
])

const sensitivityOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  { value: 'all_ages', label: t('community.visualWorks.sensAllAges') },
  { value: 'sensitive_mask', label: t('community.visualWorks.sensMask') },
  { value: 'spoiler', label: t('community.visualWorks.sensSpoiler') },
])

const ageRatingOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.ageRating.all') },
  { value: 'teen', label: t('community.ageRating.teen') },
  { value: 'mature', label: t('community.ageRating.mature') },
  { value: 'adult', label: t('community.ageRating.adult') },
])

const columns = computed<DkTableColumn<VisualWorksWork>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'kind', label: t('community.visualWorks.colKind'), width: '110px' },
  { key: 'authorUid', label: t('community.common.author'), width: '100px' },
  { key: 'sensitivityRating', label: t('community.visualWorks.colSensitivity'), width: '130px' },
  { key: 'status', label: t('community.common.status'), width: '105px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '160px' },
  { key: 'actions', label: t('community.common.actions'), width: '150px', align: 'right' },
])

const drawerOpen = ref(false)
const activeWork = ref<VisualWorksWork | null>(null)
const submitting = ref(false)
const deleteOpen = ref(false)
const deleteTarget = ref<VisualWorksWork | null>(null)
const deleting = ref(false)
const reviewForm = reactive({
  ageRating: 'all' as CommunityAgeRating,
  youthPoolApproved: true,
  rejectReason: '',
})

const workPreviewAssets = computed<AdminPreviewItem[]>(() => {
  const w = activeWork.value
  if (!w) return []
  return w.pages.map(pg => ({
    key: pg.assetKey,
    label: `#${pg.pageOrder}`,
    caption: pg.width && pg.height ? `${pg.width}×${pg.height}` : undefined,
  }))
})

const workMetaItems = computed<DkKeyValueItem[]>(() => {
  const w = activeWork.value
  if (!w) return []
  const items: DkKeyValueItem[] = [
    { key: 'kind', label: t('community.visualWorks.colKind'), value: te(null, w.kind) },
    { key: 'sensitivity', label: t('community.visualWorks.colSensitivity'), value: te(null, w.sensitivityRating) },
    {
      key: 'aigc',
      label: t('community.visualWorks.aigcLabel'),
      value: w.aigcModelNote ? `${w.aigcDeclaration} (${w.aigcModelNote})` : w.aigcDeclaration,
    },
    { key: 'pages', label: t('community.visualWorks.pagesCount'), value: w.pageCount, tabular: true },
  ]
  if (w.dominantColors.length > 0) {
    items.push({ key: 'palette', label: t('community.visualWorks.palette') })
  }
  return items
})

function openReview(item: VisualWorksWork) {
  activeWork.value = item
  reviewForm.ageRating = item.ageRating || 'all'
  reviewForm.youthPoolApproved = item.youthPoolApproved
  reviewForm.rejectReason = item.rejectReason ?? ''
  drawerOpen.value = true
}

function statusTone(status: string): 'warning' | 'success' | 'danger' | 'neutral' {
  if (status === 'published') return 'success'
  if (status === 'rejected') return 'danger'
  if (status === 'pending') return 'warning'
  return 'neutral'
}

async function approveActive() {
  const item = activeWork.value
  if (!item) return
  submitting.value = true
  try {
    await api.approveVisualWork(item.workId, {
      ageRating: reviewForm.ageRating,
      youthPoolApproved: reviewForm.youthPoolApproved,
    })
    toast.success(t('community.visualWorks.approveSuccess'))
    drawerOpen.value = false
    await worksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.visualWorks.approveFailed'))
  } finally {
    submitting.value = false
  }
}

async function rejectActive() {
  const item = activeWork.value
  if (!item) return
  const reason = reviewForm.rejectReason.trim()
  if (!reason) {
    toast.warning(t('community.visualWorks.rejectReasonRequired'))
    return
  }
  submitting.value = true
  try {
    await api.rejectVisualWork(item.workId, { reason })
    toast.success(t('community.visualWorks.rejectSuccess'))
    drawerOpen.value = false
    await worksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.visualWorks.rejectFailed'))
  } finally {
    submitting.value = false
  }
}

function openDelete(item: VisualWorksWork) {
  deleteTarget.value = item
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteVisualWork(deleteTarget.value.workId)
    toast.success(t('community.visualWorks.deleteSuccess'))
    deleteOpen.value = false
    if (activeWork.value?.workId === deleteTarget.value.workId) {
      drawerOpen.value = false
    }
    deleteTarget.value = null
    await worksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.visualWorks.deleteFailed'))
  } finally {
    deleting.value = false
  }
}

function resetFilters() {
  search.value = ''
  filterStatus.value = 'pending'
  filterKind.value = ''
  filterSensitivity.value = ''
  page.value = 1
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="workId"
      :failed="worksQ.isError.value"
      :loading="worksQ.isFetching.value"
      :stale="worksQ.isPlaceholderData.value"
      :active-key="activeWork?.workId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="pageMeta"
      :empty-title="t('community.visualWorks.emptyTitle')"
      :empty-description="t('community.visualWorks.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @retry="worksQ.refetch()"
      @row-click="openReview"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.visualWorks.searchPlaceholder')"
          :show-reset="Boolean(search || filterKind || filterSensitivity || filterStatus !== 'pending')"
          :loading="worksQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="resetFilters"
          @refresh="worksQ.refetch()"
        >
          <DkSelect
            v-model="filterStatus"
            :label="t('community.common.status')"
            :options="statusOptions"
            @update:model-value="page = 1"
          />
          <DkSelect
            v-model="filterKind"
            :label="t('community.visualWorks.colKind')"
            :options="kindOptions"
            @update:model-value="page = 1"
          />
          <DkSelect
            v-model="filterSensitivity"
            :label="t('community.visualWorks.colSensitivity')"
            :options="sensitivityOptions"
            @update:model-value="page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="`${row.pageCount}p · ${row.aigcDeclaration}`" tabular />
      </template>

      <template #cell-kind="{ row }">
        <DkBadge tone="info" size="sm">{{ te(null, row.kind) }}</DkBadge>
      </template>

      <template #cell-authorUid="{ row }">
        <DkText variant="body-strong" tone="primary" tabular>#{{ row.authorUid }}</DkText>
      </template>

      <template #cell-sensitivityRating="{ row }">
        <DkBadge :tone="row.sensitivityRating === 'all_ages' ? 'neutral' : 'warning'" size="sm">
          {{ te(null, row.sensitivityRating) }}
        </DkBadge>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="statusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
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
      :title="activeWork?.title || t('community.visualWorks.reviewTitle')"
      :subtitle="activeWork?.workId"
      width="lg"
    >
      <template #header-actions>
        <DkButton
          v-if="activeWork"
          variant="text"
          size="sm"
          icon="external-link"
          @click="navigateToEntity({ kind: 'account', uid: activeWork.authorUid })"
        >
          UID #{{ activeWork.authorUid }}
        </DkButton>
      </template>

      <DkStack v-if="activeWork" gap="md">
        <DkSection surface="low">
          <DkKeyValue :items="workMetaItems">
            <template #value-kind>
              <DkBadge tone="info" size="sm">{{ te(null, activeWork.kind) }}</DkBadge>
            </template>
            <template #value-palette>
              <DkStack direction="row" gap="xs" align="center" wrap>
                <span
                  v-for="hex in activeWork.dominantColors"
                  :key="hex"
                  class="dk-swatch"
                  :style="{ backgroundColor: hex }"
                  :title="hex"
                />
              </DkStack>
            </template>
          </DkKeyValue>
        </DkSection>

        <DkSection v-if="activeWork.description" :title="t('community.common.description')">
          <DkText as="p" variant="body" class="dk-prose-pre">{{ activeWork.description }}</DkText>
        </DkSection>

        <DkSection v-if="activeWork.pages.length > 0" :title="t('community.visualWorks.assetsHeading')">
          <AdminAssetPreview :assets="workPreviewAssets" :thumb-width="148" :thumb-height="112" />
        </DkSection>

        <DkSection v-if="canModerate" :title="t('community.common.moderationDecision')">
          <DkStack gap="md">
            <DkGrid min-item-width="170px" gap="md">
              <DkSelect
                v-model="reviewForm.ageRating"
                :label="t('community.common.ageRating')"
                :options="ageRatingOptions"
              />
              <DkSwitch
                v-model="reviewForm.youthPoolApproved"
                :label="t('community.common.youthPoolApproved')"
              />
            </DkGrid>
            <DkField
              v-model="reviewForm.rejectReason"
              type="textarea"
              :rows="3"
              :label="t('community.common.rejectReason')"
              :placeholder="t('community.visualWorks.rejectReasonPlaceholder')"
              :maxlength="500"
            />
          </DkStack>

          <template #footer>
            <DkButton variant="text" icon="trash" :disabled="submitting" @click="openDelete(activeWork)">
              {{ t('community.common.delete') }}
            </DkButton>
            <DkButton
              variant="danger"
              icon="x"
              :loading="submitting"
              :disabled="!reviewForm.rejectReason.trim()"
              @click="rejectActive"
            >
              {{ t('community.common.reject') }}
            </DkButton>
            <DkButton variant="filled" icon="check" :loading="submitting" @click="approveActive">
              {{ t('community.common.approve') }}
            </DkButton>
          </template>
        </DkSection>
      </DkStack>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.visualWorks.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.visualWorks.deleteImpact', { title: deleteTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>

<style scoped>
.dk-prose-pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.dk-swatch {
  inline-size: 18px;
  block-size: 18px;
  border-radius: var(--dk-radius-pill);
  box-shadow: var(--dk-shadow-card);
}
</style>
