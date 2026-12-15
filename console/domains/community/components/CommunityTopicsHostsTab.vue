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
  DkDataTable,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSection,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref, toRef } from 'vue'
import type { TopicsSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.topics.manage'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const search = toRef(tableState, 'q')
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')

const topicsQ = useQuery({
  queryKey: ['community', 'topics', 'list', search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listTopics({ q: search.value.trim() || undefined, sort: 'hot', page: page.value, pageSize: pageSize.value }, signal),
})

const columns = computed<DkTableColumn<TopicsSummary>[]>(() => [
  { key: 'name', label: t('community.topics.colName'), minWidth: '200px' },
  { key: 'category', label: t('community.common.category'), width: '120px' },
  { key: 'hostCount', label: t('community.topics.colHosts'), width: '90px', align: 'right' },
  { key: 'workCount', label: t('community.topics.colWorks'), width: '90px', align: 'right' },
  { key: 'locked', label: t('community.common.status'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

// Direct Host Assignment Bar
const directTopicRef = ref('')
const directHostUid = ref('')
const directSubmitting = ref(false)

async function assignDirectHost() {
  const refVal = directTopicRef.value.trim()
  const uid = Number.parseInt(directHostUid.value.trim(), 10)
  if (!refVal || !Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  directSubmitting.value = true
  try {
    await api.assignTopicHost(refVal, uid)
    toast.success(t('community.topics.assignSuccess', { uid }))
    directHostUid.value = ''
    await topicsQ.refetch()
    if (activeTopic.value) void detailQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.assignFailed'))
  } finally {
    directSubmitting.value = false
  }
}

async function revokeDirectHost() {
  const refVal = directTopicRef.value.trim()
  const uid = Number.parseInt(directHostUid.value.trim(), 10)
  if (!refVal || !Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  directSubmitting.value = true
  try {
    await api.revokeTopicHost(refVal, uid)
    toast.success(t('community.topics.revokeSuccess', { uid }))
    directHostUid.value = ''
    await topicsQ.refetch()
    if (activeTopic.value) void detailQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.revokeFailed'))
  } finally {
    directSubmitting.value = false
  }
}

// Topic Hosts Drawer
const drawerOpen = ref(false)
const activeTopic = ref<TopicsSummary | null>(null)
const newHostUid = ref('')
const drawerSubmitting = ref(false)

const detailQ = useQuery({
  queryKey: computed(() => ['community', 'topics', 'detail', activeTopic.value?.topicId ?? '']),
  enabled: () => drawerOpen.value && Boolean(activeTopic.value?.topicId),
  queryFn: ({ signal }) => api.getTopicDetail(activeTopic.value!.topicId, signal),
})

const hostItems = computed(() => detailQ.data.value?.hosts ?? [])

function openHostsDrawer(topic: TopicsSummary) {
  activeTopic.value = topic
  newHostUid.value = ''
  drawerOpen.value = true
}

async function assignDrawerHost() {
  if (!activeTopic.value) return
  const uid = Number.parseInt(newHostUid.value.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  drawerSubmitting.value = true
  try {
    await api.assignTopicHost(activeTopic.value.topicId, uid)
    toast.success(t('community.topics.assignSuccess', { uid }))
    newHostUid.value = ''
    await Promise.all([detailQ.refetch(), topicsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.assignFailed'))
  } finally {
    drawerSubmitting.value = false
  }
}

async function revokeDrawerHost(uid: number) {
  if (!activeTopic.value) return
  drawerSubmitting.value = true
  try {
    await api.revokeTopicHost(activeTopic.value.topicId, uid)
    toast.success(t('community.topics.revokeSuccess', { uid }))
    await Promise.all([detailQ.refetch(), topicsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.revokeFailed'))
  } finally {
    drawerSubmitting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkSection v-if="canManage" :title="t('community.topics.quickAssignTitle')">
      <DkGrid min-item-width="200px" gap="md">
        <DkField v-model="directTopicRef" :label="t('community.topics.topicRefLabel')" placeholder="anime-2026" />
        <DkField v-model="directHostUid" type="number" :label="t('community.topics.hostUidLabel')" />
      </DkGrid>
      <template #footer>
        <DkButton
          variant="danger"
          size="sm"
          icon="user-x"
          :loading="directSubmitting"
          :disabled="!directTopicRef.trim() || !directHostUid.trim()"
          @click="revokeDirectHost"
        >
          {{ t('community.topics.revokeHost') }}
        </DkButton>
        <DkButton
          variant="filled"
          size="sm"
          icon="user-check"
          :loading="directSubmitting"
          :disabled="!directTopicRef.trim() || !directHostUid.trim()"
          @click="assignDirectHost"
        >
          {{ t('community.topics.assignHost') }}
        </DkButton>
      </template>
    </DkSection>

    <DkDataTable
      :rows="topicsQ.data.value?.items ?? []"
      :columns="columns"
      row-key="topicId"
      :failed="topicsQ.isError.value"
      :loading="topicsQ.isFetching.value"
      :stale="topicsQ.isPlaceholderData.value"
      :active-key="activeTopic?.topicId ?? null"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        topicsQ.data.value
          ? {
            page: topicsQ.data.value.page,
            pageSize: topicsQ.data.value.pageSize,
            total: topicsQ.data.value.total,
            hasMore: topicsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.topics.emptyTitle')"
      :row-action-label="t('community.topics.manageHosts')"
      @retry="topicsQ.refetch()"
      @row-click="openHostsDrawer"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.topics.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="topicsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { search = ''; page = 1 }"
          @refresh="topicsQ.refetch()"
        />
      </template>

      <template #cell-name="{ row }">
        <DkCellMeta :primary="`#${row.name}`" :secondary="row.normalizedName" mono-secondary />
      </template>

      <template #cell-hostCount="{ row }">
        <DkText variant="body" tabular>{{ row.hostCount }}</DkText>
      </template>

      <template #cell-workCount="{ row }">
        <DkText variant="body" tabular>{{ formatNumber(row.workCount) }}</DkText>
      </template>

      <template #cell-locked="{ row }">
        <DkBadge :tone="row.locked ? 'warning' : 'success'" size="sm">
          {{ row.locked ? t('community.wiki.locked') : t('community.status.active') }}
        </DkBadge>
      </template>

      <template #cell-actions="{ row }">
        <DkButton variant="tonal" size="sm" icon="users" @click.stop="openHostsDrawer(row)">
          {{ t('community.topics.manageHosts') }}
        </DkButton>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="activeTopic ? `#${activeTopic.name}` : t('community.topics.manageHosts')"
      :subtitle="activeTopic?.topicId"
      width="md"
    >
      <DkStack v-if="activeTopic" gap="md">
        <DkSection v-if="canManage" :title="t('community.topics.assignHost')">
          <DkField v-model="newHostUid" type="number" :label="t('community.topics.hostUidLabel')" @enter="assignDrawerHost" />
          <template #footer>
            <DkButton
              variant="filled"
              size="sm"
              icon="user-check"
              :loading="drawerSubmitting"
              :disabled="!newHostUid.trim()"
              @click="assignDrawerHost"
            >
              {{ t('community.topics.assignHost') }}
            </DkButton>
          </template>
        </DkSection>

        <DkSection
          :title="t('community.topics.currentHosts')"
          :busy="detailQ.isFetching.value && detailQ.data.value !== undefined"
        >
          <template #actions>
            <DkIconButton
              icon="refresh"
              :label="t('community.common.refresh')"
              :disabled="detailQ.isFetching.value"
              @click="detailQ.refetch()"
            />
          </template>

          <DkAsyncBoundary
            :loading="detailQ.isFetching.value"
            :failed="detailQ.isError.value"
            :resolved="detailQ.data.value !== undefined"
            :has-data="hostItems.length > 0"
            :empty="hostItems.length === 0"
            :scope-key="activeTopic.topicId"
            :show-progress="false"
            skeleton-variant="detail"
            :skeleton-lines="3"
            empty-icon="users"
            :empty-title="t('community.topics.noHosts')"
            @retry="detailQ.refetch()"
          >
            <DkStack gap="sm">
              <DkTonalRow v-for="host in hostItems" :key="host.uid">
                <DkStack gap="xs" align="start">
                  <DkButton
                    variant="text"
                    size="sm"
                    @click="navigateToEntity({ kind: 'account', uid: host.uid })"
                  >
                    #{{ host.uid }} {{ host.user?.nickname || host.user?.username || '' }}
                  </DkButton>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(host.assignedAt) }}</DkText>
                </DkStack>
                <DkButton
                  v-if="canManage"
                  variant="danger"
                  size="sm"
                  icon="user-x"
                  :loading="drawerSubmitting"
                  @click="revokeDrawerHost(host.uid)"
                >
                  {{ t('community.topics.revokeHost') }}
                </DkButton>
              </DkTonalRow>
            </DkStack>
          </DkAsyncBoundary>
        </DkSection>
      </DkStack>
    </DkDrawer>
  </DkStack>
</template>
