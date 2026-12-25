<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminAssetPreview, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkIconButton,
  DkMediaThumb,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type { FeedGroupsGroup } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canWrite = computed(() => can({ allOf: ['admin.feed_groups.write'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const search = toRef(tableState, 'q')

const pendingQ = useQuery({
  queryKey: ['community', 'feed-groups', 'pending', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listPendingFeedGroups({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<readonly FeedGroupsGroup[]>(() => {
  const items = pendingQ.data.value?.items ?? []
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(g =>
    g.name.toLowerCase().includes(q)
    || g.groupId.toLowerCase().includes(q)
    || (g.ownerAccountId?.toLowerCase().includes(q) ?? false),
  )
})

const columns = computed<DkTableColumn<FeedGroupsGroup>[]>(() => [
  { key: 'cover', label: t('community.feedGroups.colCover'), width: '90px' },
  { key: 'name', label: t('community.feedGroups.colName'), minWidth: '210px' },
  { key: 'ownerAccountId', label: t('community.feedGroups.colOwner'), width: '170px' },
  { key: 'members', label: t('community.feedGroups.colMembers'), width: '90px', align: 'right' },
  { key: 'pendingReview', label: t('community.common.status'), width: '110px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '250px', align: 'right' },
])

const actionPending = ref(false)

async function approveRow(group: FeedGroupsGroup) {
  actionPending.value = true
  try {
    await api.approveFeedGroup(group.groupId)
    toast.success(t('community.feedGroups.approveSuccess', { name: group.name }))
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.feedGroups.approveFailed'))
  } finally {
    actionPending.value = false
  }
}

// Non-destructive Reject Cover / Name Dialog (POST /api/v1/admin/feed-groups/{groupId}/reject)
const rejectOpen = ref(false)
const rejectTarget = ref<FeedGroupsGroup | null>(null)
const rejecting = ref(false)
const rejectForm = reactive({
  clearCover: true,
  resetName: false,
  reason: '',
})

function openRejectDialog(group: FeedGroupsGroup) {
  rejectTarget.value = group
  rejectForm.clearCover = Boolean(group.cover)
  rejectForm.resetName = !group.cover
  rejectForm.reason = ''
  rejectOpen.value = true
}

async function submitReject() {
  if (!rejectTarget.value || (!rejectForm.clearCover && !rejectForm.resetName)) return
  rejecting.value = true
  try {
    await api.rejectFeedGroup(rejectTarget.value.groupId, {
      clearCover: rejectForm.clearCover,
      resetName: rejectForm.resetName,
      reason: rejectForm.reason.trim() || undefined,
    })
    toast.success(t('community.feedGroups.rejectSuccess', { name: rejectTarget.value.name }))
    rejectOpen.value = false
    rejectTarget.value = null
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.feedGroups.rejectFailed'))
  } finally {
    rejecting.value = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<FeedGroupsGroup | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteFeedGroup(deleteTarget.value.groupId)
    toast.success(t('community.feedGroups.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.feedGroups.deleteFailed'))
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
      row-key="groupId"
      :failed="pendingQ.isError.value"
      :loading="pendingQ.isFetching.value"
      :stale="pendingQ.isPlaceholderData.value"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        pendingQ.data.value
          ? {
            page: pendingQ.data.value.page,
            pageSize: pendingQ.data.value.pageSize,
            total: pendingQ.data.value.total,
            hasMore: pendingQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.feedGroups.emptyTitle')"
      :empty-description="t('community.feedGroups.emptyDesc')"
      @retry="pendingQ.refetch()"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.feedGroups.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="pendingQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="pendingQ.refetch()"
        />
      </template>

      <template #cell-cover="{ row }">
        <DkMediaThumb
          v-if="row.cover"
          :src="row.cover"
          :alt="row.name"
          :width="56"
          :height="40"
          rounded="sm"
        />
        <DkText v-else variant="caption" tone="muted">—</DkText>
      </template>

      <template #cell-name="{ row }">
        <DkCellMeta :primary="row.name" :secondary="row.groupId" mono-secondary />
      </template>

      <template #cell-ownerAccountId="{ row }">
        <DkText v-if="row.ownerAccountId" as="code" variant="mono" tone="muted" truncate>
          {{ row.ownerAccountId }}
        </DkText>
        <DkText v-else variant="caption" tone="muted">—</DkText>
      </template>

      <template #cell-members="{ row }">
        <DkText variant="body" tabular>{{ row.memberIds.length }}</DkText>
      </template>

      <template #cell-pendingReview="{ row }">
        <DkBadge :tone="row.pendingReview ? 'warning' : 'success'" size="sm">
          {{ row.pendingReview ? t('community.status.pending') : t('community.status.approved') }}
        </DkBadge>
      </template>

      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkStack v-if="canWrite" direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="filled" size="sm" icon="check" :loading="actionPending" @click="approveRow(row)">
            {{ t('community.common.approve') }}
          </DkButton>
          <DkButton variant="tonal" size="sm" icon="shield-alert" @click="openRejectDialog(row)">
            {{ t('community.feedGroups.sanitizeBtn') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteTarget = row; deleteOpen = true }" />
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Non-Destructive Reject Cover / Name Dialog -->
    <DkDialog
      v-model:open="rejectOpen"
      :title="t('community.feedGroups.rejectDialogTitle')"
      :description="rejectTarget?.name"
      size="md"
    >
      <DkStack v-if="rejectTarget" gap="md">
        <AdminAssetPreview v-if="rejectTarget.cover" :assets="[rejectTarget.cover]" />
        <DkSwitch v-model="rejectForm.clearCover" :label="t('community.feedGroups.clearCoverLabel')" :disabled="!rejectTarget.cover" />
        <DkSwitch v-model="rejectForm.resetName" :label="t('community.feedGroups.resetNameLabel')" />
        <DkField
          v-model="rejectForm.reason"
          type="textarea"
          :rows="2"
          :label="t('community.common.reason')"
          :placeholder="t('community.common.rejectReasonPlaceholder')"
          :maxlength="500"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="rejectOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="rejecting"
          :disabled="!rejectForm.clearCover && !rejectForm.resetName"
          @click="submitReject"
        >
          {{ t('community.feedGroups.sanitizeBtn') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.feedGroups.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.feedGroups.deleteImpact', { name: deleteTarget.name }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>
