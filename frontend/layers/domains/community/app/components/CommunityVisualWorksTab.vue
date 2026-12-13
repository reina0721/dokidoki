<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkSelect,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  CommunityAgeRating,
  VisualWorksKind,
  VisualWorksSensitivity,
  VisualWorksWork,
} from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.visualworks.moderate'] }))

const page = ref(1)
const pageSize = ref(20)
const filterStatus = ref<'pending' | 'published' | 'rejected' | ''>('pending')
const filterKind = ref<VisualWorksKind | ''>('')
const filterSensitivity = ref<VisualWorksSensitivity | ''>('')
const search = ref('')

const worksQ = useQuery({
  queryKey: ['community', 'visual-works', filterStatus, filterKind, filterSensitivity, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminVisualWorks(
      {
        status: filterStatus.value,
        kind: filterKind.value,
        sensitivity: filterSensitivity.value,
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const filteredRows = computed<VisualWorksWork[]>(() => {
  const items = [...(worksQ.data.value?.items ?? [])]
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(w =>
    w.workId.toLowerCase().includes(q)
    || w.title.toLowerCase().includes(q)
    || String(w.authorUid).includes(q),
  )
})

const pageMeta = computed(() => {
  const d = worksQ.data.value
  if (!d) return null
  return { page: d.page, pageSize: d.pageSize, total: d.total, hasMore: d.hasMore }
})

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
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
  { key: 'actions', label: t('community.common.actions'), width: '110px', align: 'right' },
])

const drawerOpen = ref(false)
const activeWork = ref<VisualWorksWork | null>(null)
const submitting = ref(false)
const reviewForm = reactive({
  ageRating: 'all' as CommunityAgeRating,
  youthPoolApproved: true,
  rejectReason: '',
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

function resetFilters() {
  search.value = ''
  filterStatus.value = 'pending'
  filterKind.value = ''
  filterSensitivity.value = ''
  page.value = 1
}
</script>

<template>
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="workId"
      :failed="worksQ.isError.value"
      @retry="worksQ.refetch()"
      :loading="worksQ.isFetching.value"
      :stale="worksQ.isPlaceholderData.value"
      :active-key="activeWork?.workId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="pageMeta"
      :empty-title="t('community.visualWorks.emptyTitle')"
      :empty-description="t('community.visualWorks.emptyDesc')"
      :row-action-label="t('community.common.review')"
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
        <div class="dk-cell-stack">
          <strong class="dk-truncate">{{ row.title }}</strong>
          <span class="dk-muted-copy dk-tabular">{{ row.pageCount }}p · {{ row.aigcDeclaration }}</span>
        </div>
      </template>

      <template #cell-kind="{ row }">
        <DkBadge tone="info" size="sm">{{ row.kind }}</DkBadge>
      </template>

      <template #cell-authorUid="{ row }">
        <span class="dk-tabular dk-uid-accent">#{{ row.authorUid }}</span>
      </template>

      <template #cell-sensitivityRating="{ row }">
        <DkBadge :tone="row.sensitivityRating === 'all_ages' ? 'neutral' : 'warning'" size="sm">
          {{ row.sensitivityRating }}
        </DkBadge>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="statusTone(row.status)" size="sm">{{ row.status }}</DkBadge>
      </template>

      <template #cell-createdAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
      </template>

      <template #cell-actions="{ row }">
        <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openReview(row)">
          {{ t('community.common.review') }}
        </DkButton>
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

      <div v-if="activeWork" class="dk-drawer-stack">
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-tonal-list">
            <DkTonalRow>
              <span>{{ t('community.visualWorks.colKind') }}</span>
              <DkBadge tone="info" size="sm">{{ activeWork.kind }}</DkBadge>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.visualWorks.colSensitivity') }}</span>
              <span>{{ activeWork.sensitivityRating }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.visualWorks.aigcLabel') }}</span>
              <span>{{ activeWork.aigcDeclaration }} {{ activeWork.aigcModelNote ? `(${activeWork.aigcModelNote})` : '' }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.visualWorks.pagesCount') }}</span>
              <span class="dk-tabular">{{ activeWork.pageCount }}</span>
            </DkTonalRow>
            <DkTonalRow v-if="activeWork.dominantColors.length > 0">
              <span>{{ t('community.visualWorks.palette') }}</span>
              <div class="dk-swatch-row">
                <span
                  v-for="hex in activeWork.dominantColors"
                  :key="hex"
                  class="dk-swatch"
                  :style="{ backgroundColor: hex }"
                  :title="hex"
                />
              </div>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="activeWork.description" padding="md">
          <h3 class="dk-card-heading">{{ t('community.common.description') }}</h3>
          <p class="dk-pre-wrap">{{ activeWork.description }}</p>
        </DkElevatedCard>

        <DkElevatedCard v-if="activeWork.pages.length > 0" padding="md">
          <h3 class="dk-card-heading">{{ t('community.visualWorks.assetsHeading') }}</h3>
          <div class="dk-tonal-list">
            <DkTonalRow v-for="pg in activeWork.pages" :key="pg.pageId">
              <span class="dk-tabular">#{{ pg.pageOrder }}</span>
              <code class="dk-code-clip">{{ pg.assetKey }}</code>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="canModerate" padding="md">
          <h3 class="dk-card-heading">{{ t('community.common.moderationDecision') }}</h3>
          <div class="dk-form-stack">
            <div class="dk-form-row">
              <DkSelect
                v-model="reviewForm.ageRating"
                :label="t('community.common.ageRating')"
                :options="ageRatingOptions"
              />
              <DkSwitch
                v-model="reviewForm.youthPoolApproved"
                :label="t('community.common.youthPoolApproved')"
              />
            </div>
            <DkField
              v-model="reviewForm.rejectReason"
              type="textarea"
              :rows="3"
              :label="t('community.common.rejectReason')"
              :placeholder="t('community.visualWorks.rejectReasonPlaceholder')"
              :maxlength="500"
            />
          </div>
          <div class="dk-decision-actions">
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
          </div>
        </DkElevatedCard>
      </div>
    </DkDrawer>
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

.dk-card-heading {
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
}

.dk-pre-wrap {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.6;
  white-space: pre-wrap;
}

.dk-swatch-row {
  display: inline-flex;
  gap: 6px;
}

.dk-swatch {
  width: 18px;
  height: 18px;
  border-radius: var(--dk-radius-pill);
  box-shadow: var(--dk-shadow-card);
}

.dk-code-clip {
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 75%;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 12px;
  align-items: center;
}

.dk-decision-actions {
  margin-top: 14px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
