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
  DkSelect,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type { CommunityAgeRating, MomentsMoment } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.moments.moderate'] }))

const page = ref(1)
const pageSize = ref(20)
const search = ref('')

const pendingQ = useQuery({
  queryKey: ['community', 'moments', 'pending', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listPendingMoments({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<MomentsMoment[]>(() => {
  const items = [...(pendingQ.data.value?.items ?? [])]
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(m =>
    m.momentId.toLowerCase().includes(q)
    || String(m.authorUid).includes(q)
    || (m.title?.toLowerCase().includes(q) ?? false)
    || (m.body?.toLowerCase().includes(q) ?? false)
    || m.topics.some(topic => topic.toLowerCase().includes(q)),
  )
})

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
  { key: 'media', label: t('community.moments.colMedia'), width: '90px', align: 'right' },
  { key: 'ageRating', label: t('community.common.ageRating'), width: '100px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '160px' },
  { key: 'actions', label: t('community.common.actions'), width: '160px', align: 'right' },
])

// --- Review Drawer ---
const drawerOpen = ref(false)
const activeMoment = ref<MomentsMoment | null>(null)
const submitting = ref(false)
const reviewForm = reactive({
  ageRating: 'all' as CommunityAgeRating,
  youthPoolApproved: true,
  rejectReason: '',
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
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="momentId"
      :failed="pendingQ.isError.value"
      @retry="pendingQ.refetch()"
      :loading="pendingQ.isFetching.value"
      :stale="pendingQ.isPlaceholderData.value"
      :active-key="activeMoment?.momentId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="pageMeta"
      :empty-title="t('community.moments.emptyTitle')"
      :empty-description="t('community.moments.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @row-click="openReview"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.moments.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="pendingQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="pendingQ.refetch()"
        />
      </template>
      <template #cell-authorUid="{ row }">
        <span class="dk-tabular dk-uid-accent">#{{ row.authorUid }}</span>
      </template>

      <template #cell-kind="{ row }">
        <DkBadge tone="info" size="sm">{{ row.kind }}</DkBadge>
      </template>

      <template #cell-content="{ row }">
        <div class="dk-cell-stack">
          <strong v-if="row.title" class="dk-truncate">{{ row.title }}</strong>
          <span class="dk-muted-copy dk-truncate">{{ row.body || row.momentId }}</span>
        </div>
      </template>

      <template #cell-media="{ row }">
        <span class="dk-tabular">{{ row.media.length }}</span>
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

      <div v-if="activeMoment" class="dk-drawer-stack">
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-tonal-list">
            <DkTonalRow>
              <span>{{ t('community.moments.colKind') }}</span>
              <DkBadge tone="info" size="sm">{{ activeMoment.kind }}</DkBadge>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.common.visibility') }}</span>
              <span>{{ activeMoment.visibility }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.common.status') }}</span>
              <DkBadge tone="warning" size="sm">{{ activeMoment.status }}</DkBadge>
            </DkTonalRow>
            <DkTonalRow v-if="activeMoment.topics.length > 0">
              <span>{{ t('community.common.topics') }}</span>
              <span>{{ activeMoment.topics.join(', ') }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.moments.colMedia') }}</span>
              <span class="dk-tabular">{{ activeMoment.media.length }}</span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard padding="md">
          <h3 class="dk-card-heading">{{ t('community.moments.bodyHeading') }}</h3>
          <p class="dk-pre-wrap">{{ activeMoment.body || '—' }}</p>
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
              :placeholder="t('community.common.rejectReasonPlaceholder')"
              :maxlength="500"
            />
          </div>
          <div class="dk-action-row">
            <DkButton variant="text" icon="trash" :disabled="submitting" @click="openDelete(activeMoment)">
              {{ t('community.common.delete') }}
            </DkButton>
            <div class="dk-action-row__right">
              <DkButton variant="danger" icon="x" :loading="submitting" @click="rejectActive">
                {{ t('community.common.reject') }}
              </DkButton>
              <DkButton variant="filled" icon="check" :loading="submitting" @click="approveActive">
                {{ t('community.common.approve') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>
      </div>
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
  word-break: break-word;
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
