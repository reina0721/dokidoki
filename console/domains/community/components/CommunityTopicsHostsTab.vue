<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, AdminWorkPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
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
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef, watch } from 'vue'
import type { TopicsPinnedWorkRef, TopicsSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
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
  { key: 'actions', label: t('community.common.actions'), width: '150px', align: 'right' },
])

// Topic Governance Drawer (Profile + Lock + Pinned Works + Hosts + Timeline)
const drawerOpen = ref(false)
const activeTopic = ref<TopicsSummary | null>(null)
const newHostUid = ref<number | null>(null)
const drawerSubmitting = ref(false)

const detailQ = useQuery({
  queryKey: computed(() => ['community', 'topics', 'detail', activeTopic.value?.topicId ?? '']),
  enabled: () => drawerOpen.value && Boolean(activeTopic.value?.topicId),
  queryFn: ({ signal }) => api.getTopicDetail(activeTopic.value!.topicId, signal),
})

const timelineQ = useQuery({
  queryKey: computed(() => ['community', 'topics', 'timeline', activeTopic.value?.topicId ?? '']),
  enabled: () => drawerOpen.value && Boolean(activeTopic.value?.topicId),
  queryFn: ({ signal }) => api.listTopicTimeline(activeTopic.value!.topicId, { order: 'desc', page: 1, pageSize: 50 }, signal),
})

const metaForm = reactive({
  summary: '',
  category: '',
  locked: false,
  pinnedWorks: [] as TopicsPinnedWorkRef[],
})
const newPinnedKind = ref<TopicsPinnedWorkRef['workKind']>('video')
const newPinnedWorkId = ref('')
const savingMeta = ref(false)

const pinnedKindOptions = computed<DkSelectOption[]>(() => [
  { value: 'video', label: t('community.searchOps.docKind_video') },
  { value: 'article', label: t('community.searchOps.docKind_article') },
  { value: 'moment', label: t('community.searchOps.docKind_moment') },
  { value: 'circle_post', label: t('community.searchOps.docKind_post') },
  { value: 'illustration', label: t('community.searchOps.docKind_illustration') },
  { value: 'manga', label: t('community.searchOps.docKind_manga') },
  { value: 'photo', label: t('community.searchOps.docKind_photo') },
  { value: 'entry', label: t('community.searchOps.docKind_entry') },
])

watch(
  () => detailQ.data.value,
  (detail) => {
    if (!detail) return
    metaForm.summary = detail.summary ?? ''
    metaForm.category = detail.category ?? ''
    metaForm.locked = Boolean(detail.locked)
    metaForm.pinnedWorks = (detail.pinnedWorks ?? []).map(p => ({
      workKind: p.workKind as TopicsPinnedWorkRef['workKind'],
      workId: p.workId,
    }))
  },
  { immediate: true },
)

const hostItems = computed(() => detailQ.data.value?.hosts ?? [])
const timelineItems = computed(() => timelineQ.data.value?.items ?? [])

function openGovernanceDrawer(topic: TopicsSummary) {
  activeTopic.value = topic
  newHostUid.value = null
  newPinnedWorkId.value = ''
  timelineForm.title = ''
  timelineForm.summary = ''
  timelineForm.stageTag = ''
  drawerOpen.value = true
}

function addPinnedWork() {
  const workId = newPinnedWorkId.value.trim()
  if (!workId) return
  if (!metaForm.pinnedWorks.some(p => p.workKind === newPinnedKind.value && p.workId === workId)) {
    metaForm.pinnedWorks = [...metaForm.pinnedWorks, { workKind: newPinnedKind.value, workId }]
  }
  newPinnedWorkId.value = ''
}

function removePinnedWork(idx: number) {
  metaForm.pinnedWorks = metaForm.pinnedWorks.filter((_, i) => i !== idx)
}

async function saveTopicMetadata() {
  if (!activeTopic.value) return
  savingMeta.value = true
  try {
    await api.updateTopic(activeTopic.value.topicId, {
      summary: metaForm.summary.trim(),
      category: metaForm.category.trim(),
      locked: metaForm.locked,
      pinnedWorks: metaForm.pinnedWorks,
    })
    toast.success(t('community.topics.metaSaveSuccess'))
    await Promise.all([detailQ.refetch(), topicsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.metaSaveFailed'))
  } finally {
    savingMeta.value = false
  }
}

async function assignDrawerHost() {
  if (!activeTopic.value || !newHostUid.value) return
  const uid = newHostUid.value
  drawerSubmitting.value = true
  try {
    await api.assignTopicHost(activeTopic.value.topicId, uid)
    toast.success(t('community.topics.assignSuccess', { uid }))
    newHostUid.value = null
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

// Timeline Milestones
const timelineForm = reactive({
  title: '',
  summary: '',
  stageTag: '',
})
const timelineBusy = ref(false)

async function addTimelineEvent() {
  if (!activeTopic.value || !timelineForm.title.trim()) return
  timelineBusy.value = true
  try {
    await api.createTopicTimelineEvent(activeTopic.value.topicId, {
      title: timelineForm.title.trim(),
      summary: timelineForm.summary.trim() || undefined,
      stageTag: timelineForm.stageTag.trim() || undefined,
    })
    toast.success(t('community.topics.timelineCreateSuccess'))
    timelineForm.title = ''
    timelineForm.summary = ''
    timelineForm.stageTag = ''
    await Promise.all([timelineQ.refetch(), topicsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.timelineSaveFailed'))
  } finally {
    timelineBusy.value = false
  }
}

async function removeTimelineEvent(eventId: string) {
  if (!activeTopic.value) return
  timelineBusy.value = true
  try {
    await api.deleteTopicTimelineEvent(activeTopic.value.topicId, eventId)
    toast.success(t('community.topics.timelineDeleteSuccess'))
    await Promise.all([timelineQ.refetch(), topicsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.topics.timelineDeleteFailed'))
  } finally {
    timelineBusy.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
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
      :row-action-label="t('community.topics.manageTopicBtn')"
      @retry="topicsQ.refetch()"
      @row-click="openGovernanceDrawer"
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
        <DkButton variant="tonal" size="sm" icon="sliders" @click.stop="openGovernanceDrawer(row)">
          {{ t('community.topics.manageTopicBtn') }}
        </DkButton>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="activeTopic ? `#${activeTopic.name}` : t('community.topics.manageTopicBtn')"
      :subtitle="activeTopic?.topicId"
      width="lg"
    >
      <DkStack v-if="activeTopic" gap="lg">
        <!-- 1. Topic Metadata, Lock & Pinned Works -->
        <DkSection
          v-if="canManage"
          :title="t('community.topics.metaSectionTitle')"
          :busy="detailQ.isFetching.value && detailQ.data.value !== undefined"
        >
          <DkStack gap="md">
            <DkGrid min-item-width="180px" gap="md">
              <DkField v-model="metaForm.category" :label="t('community.common.category')" :maxlength="40" />
              <DkSwitch v-model="metaForm.locked" :label="t('community.topics.lockTopicLabel')" />
            </DkGrid>
            <DkField v-model="metaForm.summary" type="textarea" :rows="3" :label="t('community.common.summary')" :maxlength="500" />

            <DkStack gap="xs">
              <DkText variant="label">{{ t('community.topics.pinnedWorksLabel') }}</DkText>
              <DkGrid min-item-width="160px" gap="sm">
                <DkSelect v-model="newPinnedKind" :label="t('community.discovery.itemKind')" :options="pinnedKindOptions" />
                <AdminWorkPicker
                  v-model="newPinnedWorkId"
                  :kind="newPinnedKind === 'circle_post' ? 'post' : newPinnedKind"
                  :label="t('community.discovery.targetId')"
                />
              </DkGrid>
              <DkStack direction="row" justify="end">
                <DkButton variant="tonal" size="sm" icon="plus" :disabled="!newPinnedWorkId.trim()" @click="addPinnedWork">
                  {{ t('community.topics.addPinnedWorkBtn') }}
                </DkButton>
              </DkStack>

              <DkTonalRow v-for="(pw, idx) in metaForm.pinnedWorks" :key="`${pw.workKind}:${pw.workId}`">
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkBadge tone="info" size="sm">{{ te(null, pw.workKind) }}</DkBadge>
                  <DkText as="code" variant="mono">{{ pw.workId }}</DkText>
                </DkStack>
                <DkIconButton icon="trash" :label="t('community.common.delete')" @click="removePinnedWork(idx)" />
              </DkTonalRow>
            </DkStack>
          </DkStack>
          <template #footer>
            <DkButton variant="filled" size="sm" icon="check" :loading="savingMeta" @click="saveTopicMetadata">
              {{ t('community.common.save') }}
            </DkButton>
          </template>
        </DkSection>

        <!-- 2. Topic Hosts Management -->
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

          <DkStack gap="md">
            <DkStack v-if="canManage" gap="sm">
              <AdminUserPicker v-model="newHostUid" :label="t('community.topics.assignHost')" />
              <DkStack direction="row" justify="end">
                <DkButton
                  variant="filled"
                  size="sm"
                  icon="user-check"
                  :loading="drawerSubmitting"
                  :disabled="!newHostUid"
                  @click="assignDrawerHost"
                >
                  {{ t('community.topics.assignHost') }}
                </DkButton>
              </DkStack>
            </DkStack>

            <DkAsyncBoundary
              :loading="detailQ.isFetching.value"
              :failed="detailQ.isError.value"
              :resolved="detailQ.data.value !== undefined"
              :has-data="hostItems.length > 0"
              :empty="hostItems.length === 0"
              :scope-key="activeTopic.topicId"
              :show-progress="false"
              skeleton-variant="detail"
              :skeleton-lines="2"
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
          </DkStack>
        </DkSection>

        <!-- 3. Topic Timeline Milestones -->
        <DkSection
          :title="t('community.topics.timelineTitle')"
          :busy="timelineQ.isFetching.value && timelineQ.data.value !== undefined"
        >
          <DkStack gap="md">
            <DkStack v-if="canManage" gap="sm">
              <DkGrid min-item-width="180px" gap="sm">
                <DkField v-model="timelineForm.title" :label="t('community.common.title')" :maxlength="160" />
                <DkField v-model="timelineForm.stageTag" :label="t('community.topics.stageTagLabel')" :maxlength="32" />
              </DkGrid>
              <DkField v-model="timelineForm.summary" type="textarea" :rows="2" :label="t('community.common.summary')" :maxlength="2000" />
              <DkStack direction="row" justify="end">
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="plus"
                  :loading="timelineBusy"
                  :disabled="!timelineForm.title.trim()"
                  @click="addTimelineEvent"
                >
                  {{ t('community.topics.addMilestoneBtn') }}
                </DkButton>
              </DkStack>
            </DkStack>

            <DkAsyncBoundary
              :loading="timelineQ.isFetching.value"
              :failed="timelineQ.isError.value"
              :resolved="timelineQ.data.value !== undefined"
              :has-data="timelineItems.length > 0"
              :empty="timelineItems.length === 0"
              :scope-key="activeTopic.topicId"
              :show-progress="false"
              skeleton-variant="queue"
              :skeleton-lines="2"
              empty-icon="clock"
              :empty-title="t('community.topics.emptyTimeline')"
              @retry="timelineQ.refetch()"
            >
              <DkStack gap="sm">
                <DkTonalRow v-for="ev in timelineItems" :key="ev.eventId">
                  <DkStack gap="xs" class="dk-flex-fill">
                    <DkStack direction="row" gap="xs" align="center" wrap>
                      <DkBadge v-if="ev.stageTag" tone="primary" size="sm">{{ ev.stageTag }}</DkBadge>
                      <DkText variant="body-strong">{{ ev.title }}</DkText>
                    </DkStack>
                    <DkText v-if="ev.summary" variant="caption" tone="muted">{{ ev.summary }}</DkText>
                    <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(ev.occurredAt) }}</DkText>
                  </DkStack>
                  <DkIconButton
                    v-if="canManage"
                    icon="trash"
                    :label="t('community.common.delete')"
                    :disabled="timelineBusy"
                    @click="removeTimelineEvent(ev.eventId)"
                  />
                </DkTonalRow>
              </DkStack>
            </DkAsyncBoundary>
          </DkStack>
        </DkSection>
      </DkStack>
    </DkDrawer>
  </DkStack>
</template>

<style scoped>
.dk-flex-fill {
  flex: 1 1 auto;
  min-width: 0;
}
</style>
