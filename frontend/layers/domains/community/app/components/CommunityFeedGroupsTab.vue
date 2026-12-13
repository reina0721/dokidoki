<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkFilterBar,
  useToast,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import type { FeedGroupsGroup } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canWrite = computed(() => can({ allOf: ['admin.feed_groups.write'] }))

const page = ref(1)
const pageSize = ref(20)
const search = ref('')

const pendingQ = useQuery({
  queryKey: ['community', 'feed-groups', 'pending', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listPendingFeedGroups({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<FeedGroupsGroup[]>(() => {
  const items = [...(pendingQ.data.value?.items ?? [])]
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(g => g.name.toLowerCase().includes(q) || g.groupId.toLowerCase().includes(q))
})

const columns = computed<DkTableColumn<FeedGroupsGroup>[]>(() => [
  { key: 'name', label: t('community.feedGroups.colName'), minWidth: '220px' },
  { key: 'members', label: t('community.feedGroups.colMembers'), width: '110px', align: 'right' },
  { key: 'pendingReview', label: t('community.common.status'), width: '120px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '160px' },
  { key: 'actions', label: t('community.common.actions'), width: '180px', align: 'right' },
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
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="groupId"
      :failed="pendingQ.isError.value"
      @retry="pendingQ.refetch()"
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
      <template #cell-name="{ row }">
        <div class="dk-cell-stack">
          <strong>{{ row.name }}</strong>
          <span class="dk-muted-copy">{{ row.groupId }}</span>
        </div>
      </template>

      <template #cell-members="{ row }">
        <span class="dk-tabular">{{ row.memberIds.length }}</span>
      </template>

      <template #cell-pendingReview="{ row }">
        <DkBadge :tone="row.pendingReview ? 'warning' : 'success'" size="sm">
          {{ row.pendingReview ? t('community.status.pending') : t('community.status.approved') }}
        </DkBadge>
      </template>

      <template #cell-updatedAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>

      <template #cell-actions="{ row }">
        <div v-if="canWrite" class="dk-row-actions" @click.stop>
          <DkButton variant="filled" size="sm" icon="check" :loading="actionPending" @click="approveRow(row)">
            {{ t('community.common.approve') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteTarget = row; deleteOpen = true }" />
        </div>
      </template>
    </DkDataTable>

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

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
