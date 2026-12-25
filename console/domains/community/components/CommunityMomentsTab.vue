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
import type { CommunityAgeRating, MomentsMoment } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.moments.moderate'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'pending' as 'all' | 'pending' | 'published' | 'rejected' | '',
  },
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const filterStatus = toRef(tableState.filters, 'status')
const search = toRef(tableState, 'q')

const pendingQ = useQuery({
  queryKey: ['community', 'moments', filterStatus, search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminMoments({
    status: filterStatus.value || 'all',
    q: search.value.trim() || undefined,
    page: page.value,
    pageSize: pageSize.value,
  }, signal),
})

const filteredRows = computed<readonly MomentsMoment[]>(() => pendingQ.data.value?.items ?? [])

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'pending', label: t('community.status.pending') },
  { value: 'published', label: t('community.status.published') },
  { value: 'rejected', label: t('community.status.rejected') },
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

const ageRatingOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.ageRating.all') },
  { value: 'teen', label: t('community.ageRating.teen') },
  { value: 'mature', label: t('community.ageRating.mature') },
  { value: 'adult', label: t('community.ageRating.adult') },
])

const columns = computed<DkTableColumn<MomentsMoment>[]>(() => [
  { key: 'authorUid', label: t('community.common.author'), width: '110px' },
  { key: 'kind', label: t('community.moments.colKind'), width: '96px' },
  { key: 'content', label: t('community.moments.colContent'), minWidth: '240px' },
  { key: 'media', label: t('community.moments.colMedia'), width: '80px', align: 'right' },
  { key: 'status', label: t('community.common.status'), width: '105px' },
  { key: 'ageRating', label: t('community.common.ageRating'), width: '100px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '160px' },
  { key: 'actions', label: t('community.common.actions'), width: '160px', align: 'right' },
])

const momentPreviewAssets = computed<AdminPreviewItem[]>(() => {
  const m = activeMoment.value
  if (!m) return []
  const items: AdminPreviewItem[] = []
  m.media.forEach((media, idx) => {
    if (media.imageKey) {
      items.push({
        key: media.imageKey,
        label: `#${idx + 1} (${media.kind})`,
      })
    }
    if (media.motionVideoKey) {
      items.push({
        key: media.motionVideoKey,
        label: `#${idx + 1} motion`,
      })
    }
  })
  return items
})

// --- Review Drawer ---
const drawerOpen = ref(false)
const activeMoment = ref<MomentsMoment | null>(null)
const submitting = ref(false)
const reviewForm = reactive({
  ageRating: 'all' as CommunityAgeRating,
  youthPoolApproved: true,
  rejectReason: '',
})

const momentMetaItems = computed<DkKeyValueItem[]>(() => {
  const m = activeMoment.value
  if (!m) return []
  const items: DkKeyValueItem[] = [
    { key: 'kind', label: t('community.moments.colKind'), value: te(null, m.kind) },
    { key: 'visibility', label: t('community.common.visibility'), value: te(null, m.visibility) },
    { key: 'status', label: t('community.common.status'), value: te(null, m.status) },
  ]
  if (m.topics.length > 0) {
    items.push({ key: 'topics', label: t('community.common.topics'), value: m.topics.join(', ') })
  }
  items.push({ key: 'media', label: t('community.moments.colMedia'), value: m.media.length, tabular: true })
  return items
})

function openReview(item: MomentsMoment) {
  activeMoment.value = item
  reviewForm.ageRating = item.ageRating || 'all'
  reviewForm.youthPoolApproved = item.youthPoolApproved
  reviewForm.rejectReason = ''
  drawerOpen.value = true
}

async function approveActive() {
  const item = activeMoment.value
  if (!item) return
  submitting.value = true
  try {
    await api.approveMoment(item.momentId, {
      ageRating: reviewForm.ageRating,
      youthPoolApproved: reviewForm.youthPoolApproved,
    })
    toast.success(t('community.moments.approveSuccess'))
    drawerOpen.value = false
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.moments.approveFailed'))
  } finally {
    submitting.value = false
  }
}

async function rejectActive() {
  const item = activeMoment.value
  if (!item) return
  submitting.value = true
  try {
    await api.rejectMoment(item.momentId, {
      reason: reviewForm.rejectReason.trim() || undefined,
    })
    toast.success(t('community.moments.rejectSuccess'))
    drawerOpen.value = false
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.moments.rejectFailed'))
  } finally {
    submitting.value = false
  }
}

// --- Delete Danger Dialog ---
const deleteOpen = ref(false)
const deleteTarget = ref<MomentsMoment | null>(null)
const deleting = ref(false)

function openDelete(item: MomentsMoment) {
  deleteTarget.value = item
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteMoment(deleteTarget.value.momentId)
    toast.success(t('community.moments.deleteSuccess'))
    deleteOpen.value = false
    if (activeMoment.value?.momentId === deleteTarget.value.momentId) {
      drawerOpen.value = false
    }
    deleteTarget.value = null
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.moments.deleteFailed'))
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
      row-key="momentId"
      :failed="pendingQ.isError.value"
      :loading="pendingQ.isFetching.value"
      :stale="pendingQ.isPlaceholderData.value"
      :active-key="activeMoment?.momentId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="pageMeta"
      :empty-title="t('community.moments.emptyTitle')"
      :empty-description="t('community.moments.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @retry="pendingQ.refetch()"
      @row-click="openReview"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.moments.searchPlaceholder')"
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

      <template #cell-authorUid="{ row }">
        <DkText variant="body-strong" tone="primary" tabular>#{{ row.authorUid }}</DkText>
      </template>

      <template #cell-kind="{ row }">
        <DkBadge tone="info" size="sm">{{ te(null, row.kind) }}</DkBadge>
      </template>

      <template #cell-content="{ row }">
        <DkCellMeta v-if="row.title" :primary="row.title" :secondary="row.body || row.momentId" />
        <DkText v-else variant="caption" tone="muted" truncate>{{ row.body || row.momentId }}</DkText>
      </template>

      <template #cell-media="{ row }">
        <DkText variant="body" tabular>{{ row.media.length }}</DkText>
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
      :title="activeMoment?.title || t('community.moments.reviewTitle')"
      :subtitle="activeMoment?.momentId"
      width="lg"
    >
      <template #header-actions>
        <DkButton
          v-if="activeMoment"
          variant="text"
          size="sm"
          icon="external-link"
          @click="navigateToEntity({ kind: 'account', uid: activeMoment.authorUid })"
        >
          UID #{{ activeMoment.authorUid }}
        </DkButton>
      </template>

      <DkStack v-if="activeMoment" gap="md">
        <DkSection surface="low">
          <DkKeyValue :items="momentMetaItems">
            <template #value-kind>
              <DkBadge tone="info" size="sm">{{ te(null, activeMoment.kind) }}</DkBadge>
            </template>
            <template #value-status>
              <DkBadge :tone="statusTone(activeMoment.status)" size="sm">{{ te(null, activeMoment.status) }}</DkBadge>
            </template>
          </DkKeyValue>
        </DkSection>

        <DkSection :title="t('community.moments.bodyHeading')">
          <DkText as="p" variant="body" class="dk-prose-pre">{{ activeMoment.body || '—' }}</DkText>
        </DkSection>

        <DkSection v-if="momentPreviewAssets.length > 0" :title="t('community.moments.mediaHeading')">
          <AdminAssetPreview :assets="momentPreviewAssets" :thumb-width="140" :thumb-height="104" />
        </DkSection>

        <DkSection v-if="canModerate" :title="t('community.common.moderationDecision')">
          <DkStack v-if="activeMoment.status === 'pending'" gap="md">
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
              :placeholder="t('community.common.rejectReasonPlaceholder')"
              :maxlength="500"
            />
          </DkStack>

          <DkStack direction="row" align="center" justify="between" wrap gap="sm">
            <DkButton variant="text" icon="trash" :disabled="submitting" @click="openDelete(activeMoment)">
              {{ t('community.common.delete') }}
            </DkButton>
            <DkStack v-if="activeMoment.status === 'pending'" direction="row" align="center" gap="sm" wrap>
              <DkButton variant="danger" icon="x" :loading="submitting" @click="rejectActive">
                {{ t('community.common.reject') }}
              </DkButton>
              <DkButton variant="filled" icon="check" :loading="submitting" @click="approveActive">
                {{ t('community.common.approve') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>
      </DkStack>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.moments.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.moments.deleteImpact', { id: deleteTarget.momentId }) : undefined"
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
</style>
