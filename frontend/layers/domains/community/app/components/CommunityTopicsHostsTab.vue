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
  DkLinearProgress,
  DkQueryError,
  DkSkeleton,
  DkTonalRow,
  useToast,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import type { TopicsSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.topics.manage'] }))

const search = ref('')
const page = ref(1)
const pageSize = ref(20)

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
  <div class="dk-tab-pane">
    <DkElevatedCard v-if="canManage" padding="md">
      <h3 class="dk-card-heading">{{ t('community.topics.quickAssignTitle') }}</h3>
      <div class="dk-form-row">
        <DkField v-model="directTopicRef" :label="t('community.topics.topicRefLabel')" placeholder="anime-2026" />
        <DkField v-model="directHostUid" type="number" :label="t('community.topics.hostUidLabel')" />
      </div>
      <div class="dk-inline-actions">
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
      </div>
    </DkElevatedCard>

    <DkDataTable
      :rows="[...(topicsQ.data.value?.items ?? [])]"
      :columns="columns"
      row-key="topicId"
      :failed="topicsQ.isError.value"
      @retry="topicsQ.refetch()"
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
        <div class="dk-cell-stack">
          <strong>#{{ row.name }}</strong>
          <span class="dk-muted-copy">{{ row.normalizedName }}</span>
        </div>
      </template>

      <template #cell-hostCount="{ row }">
        <span class="dk-tabular">{{ row.hostCount }}</span>
      </template>

      <template #cell-workCount="{ row }">
        <span class="dk-tabular">{{ formatNumber(row.workCount) }}</span>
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
      <div v-if="activeTopic" class="dk-drawer-stack">
        <DkElevatedCard v-if="canManage" padding="md">
          <h3 class="dk-card-heading">{{ t('community.topics.assignHost') }}</h3>
          <div class="dk-assign-row">
            <DkField v-model="newHostUid" type="number" :label="t('community.topics.hostUidLabel')" @enter="assignDrawerHost" />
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
          </div>
        </DkElevatedCard>

        <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="detailQ.isFetching.value || undefined">
          <DkLinearProgress v-if="detailQ.isFetching.value && !detailQ.isLoading.value" attached="top" />
          <h3 class="dk-card-heading">{{ t('community.topics.currentHosts') }}</h3>
          <DkSkeleton v-if="detailQ.isLoading.value" variant="detail" :lines="3" />
          <DkQueryError v-else-if="detailQ.isError.value" @retry="detailQ.refetch()" />
          <div v-else-if="(detailQ.data.value?.hosts ?? []).length === 0" class="dk-muted-copy">
            {{ t('community.topics.noHosts') }}
          </div>
          <div v-else class="dk-tonal-list">
            <DkTonalRow v-for="host in detailQ.data.value!.hosts" :key="host.uid">
              <div class="dk-cell-stack">
                <DkButton
                  variant="text"
                  size="sm"
                  @click="navigateToEntity({ kind: 'account', uid: host.uid })"
                >
                  #{{ host.uid }} {{ host.user?.nickname || host.user?.username || '' }}
                </DkButton>
                <span class="dk-muted-copy dk-tabular">{{ formatDateTime(host.assignedAt) }}</span>
              </div>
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

.dk-progress-card {
  position: relative;
  overflow: hidden;
}

.dk-card-heading {
  margin: 0 0 10px;
  font-size: 14px;
  font-weight: 600;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 10px;
}

.dk-inline-actions {
  margin-top: 10px;
  display: flex;
  gap: 8px;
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

.dk-drawer-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-assign-row {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}

.dk-tonal-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
</style>
