<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
  type DkKeyValueItem,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref, toRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { CirclesStatus, CirclesSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const route = useRoute()
const router = useRouter()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.circles.moderate'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'all' as 'all' | CirclesStatus,
  },
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const search = toRef(tableState, 'q')
const statusFilter = toRef(tableState.filters, 'status')

const statusFilterOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'pending', label: t('community.status.pending') },
  { value: 'active', label: t('community.status.active') },
  { value: 'frozen', label: t('community.circles.statusFrozen') },
  { value: 'rejected', label: t('community.status.rejected') },
  { value: 'archived', label: t('community.discovery.statusArchived') },
])

function statusTone(status: CirclesStatus): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'active') return 'success'
  if (status === 'pending') return 'warning'
  if (status === 'frozen' || status === 'rejected') return 'danger'
  return 'neutral'
}

const circlesQ = useQuery({
  queryKey: ['community', 'circles', 'admin-list', statusFilter, search, page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminCircles(
      {
        status: statusFilter.value,
        q: search.value,
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const columns = computed<DkTableColumn<CirclesSummary>[]>(() => [
  { key: 'name', label: t('community.circles.colName'), minWidth: '210px' },
  { key: 'status', label: t('community.common.status'), width: '110px' },
  { key: 'category', label: t('community.common.category'), width: '110px' },
  { key: 'joinMode', label: t('community.circles.colJoinMode'), width: '120px' },
  { key: 'ownerUid', label: t('community.circles.colOwner'), width: '95px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '120px', align: 'right' },
])

// Drawer + entityRoutes deep-link (?circleId=...)
const drawerOpen = ref(false)
const activeCircleId = ref<string>('')
const rejectReason = ref('')
const govReason = ref('')
const transferOwnerUid = ref<number | null>(null)
const transferConfirmOpen = ref(false)
const submitting = ref(false)

const detailQ = useQuery({
  queryKey: computed(() => ['community', 'circles', 'detail', activeCircleId.value]),
  enabled: () => drawerOpen.value && Boolean(activeCircleId.value),
  queryFn: ({ signal }) => api.getCircleDetail(activeCircleId.value, signal),
})

const modLogsQ = useQuery({
  queryKey: computed(() => ['community', 'circles', 'mod-logs', activeCircleId.value]),
  enabled: () => drawerOpen.value && Boolean(activeCircleId.value),
  queryFn: ({ signal }) => api.listCircleModLogs(activeCircleId.value, { page: 1, pageSize: 10 }, signal),
})

function openMountedCirclePosts() {
  if (!activeCircleId.value) return
  void router.push({
    path: '/community/content',
    query: {
      tab: 'articles',
      status: 'all',
      venue: 'circle',
      circleId: activeCircleId.value,
    },
  })
}

function syncFromRoute() {
  const raw = route.query.circleId
  const id = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  if (id.trim()) {
    activeCircleId.value = id.trim()
    rejectReason.value = ''
    govReason.value = ''
    transferOwnerUid.value = null
    drawerOpen.value = true
  }
}

syncFromRoute()

watch(() => route.query.circleId, syncFromRoute)

watch(drawerOpen, (open) => {
  if (!open && route.query.circleId) {
    const nextQuery = { ...route.query }
    delete nextQuery.circleId
    void router.replace({ query: nextQuery })
  }
})

function openCircle(circle: CirclesSummary) {
  activeCircleId.value = circle.circleId
  rejectReason.value = ''
  govReason.value = ''
  transferOwnerUid.value = null
  drawerOpen.value = true
}

const activeSummary = computed<CirclesSummary | null>(() => {
  if (detailQ.data.value) return detailQ.data.value
  return circlesQ.data.value?.items.find(c => c.circleId === activeCircleId.value) ?? null
})

const circleMetaItems = computed<DkKeyValueItem[]>(() => {
  const summary = activeSummary.value
  if (!summary) return []
  return [
    { key: 'status', label: t('community.common.status'), value: te(null, summary.status) },
    { key: 'category', label: t('community.common.category'), value: te(null, summary.category) },
    { key: 'joinMode', label: t('community.circles.colJoinMode'), value: te(null, summary.joinMode) },
    {
      key: 'membersPosts',
      label: t('community.circles.membersPosts'),
      value: `${summary.memberCount} / ${summary.postCount}`,
      tabular: true,
    },
  ]
})

async function approveActive() {
  if (!activeCircleId.value) return
  submitting.value = true
  try {
    await api.approveCircle(activeCircleId.value)
    toast.success(t('community.circles.approveSuccess'))
    drawerOpen.value = false
    await circlesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.circles.approveFailed'))
  } finally {
    submitting.value = false
  }
}

async function rejectActive() {
  if (!activeCircleId.value) return
  submitting.value = true
  try {
    await api.rejectCircle(activeCircleId.value, {
      reason: rejectReason.value.trim() || undefined,
    })
    toast.success(t('community.circles.rejectSuccess'))
    drawerOpen.value = false
    await circlesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.circles.rejectFailed'))
  } finally {
    submitting.value = false
  }
}

async function toggleFreezeCircle(targetStatus: 'frozen' | 'active') {
  if (!activeCircleId.value) return
  submitting.value = true
  try {
    await api.updateAdminCircle(activeCircleId.value, {
      status: targetStatus,
      reason: govReason.value.trim() || undefined,
    })
    toast.success(targetStatus === 'frozen' ? t('community.circles.freezeSuccess') : t('community.circles.unfreezeSuccess'))
    govReason.value = ''
    await Promise.all([detailQ.refetch(), circlesQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.circles.governanceFailed'))
  } finally {
    submitting.value = false
  }
}

async function confirmOwnerTransfer() {
  if (!activeCircleId.value || !transferOwnerUid.value) return
  submitting.value = true
  try {
    await api.updateAdminCircle(activeCircleId.value, {
      ownerUid: transferOwnerUid.value,
      reason: govReason.value.trim() || undefined,
    })
    toast.success(t('community.circles.transferOwnerSuccess', { uid: transferOwnerUid.value }))
    transferConfirmOpen.value = false
    transferOwnerUid.value = null
    govReason.value = ''
    await Promise.all([detailQ.refetch(), circlesQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.circles.governanceFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="circlesQ.data.value?.items ?? []"
      :columns="columns"
      row-key="circleId"
      :failed="circlesQ.isError.value"
      :loading="circlesQ.isFetching.value"
      :stale="circlesQ.isPlaceholderData.value"
      :active-key="activeCircleId || null"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        circlesQ.data.value
          ? {
            page: circlesQ.data.value.page,
            pageSize: circlesQ.data.value.pageSize,
            total: circlesQ.data.value.total,
            hasMore: circlesQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.circles.emptyTitle')"
      :empty-description="t('community.circles.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @retry="circlesQ.refetch()"
      @row-click="openCircle"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.circles.searchPlaceholder')"
          :show-reset="Boolean(search || statusFilter !== 'all')"
          :loading="circlesQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { search = ''; statusFilter = 'all'; page = 1 }"
          @refresh="circlesQ.refetch()"
        >
          <DkSelect
            v-model="statusFilter"
            :label="t('community.common.status')"
            :options="statusFilterOptions"
            @update:model-value="page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-name="{ row }">
        <DkCellMeta :primary="row.name" :secondary="`/${row.slug}`" mono-secondary />
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="statusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
      </template>

      <template #cell-joinMode="{ row }">
        <DkBadge tone="info" size="sm">{{ te(null, row.joinMode) }}</DkBadge>
      </template>

      <template #cell-ownerUid="{ row }">
        <DkText variant="body-strong" tone="primary" tabular>#{{ row.ownerUid }}</DkText>
      </template>

      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openCircle(row)">
          {{ t('community.common.review') }}
        </DkButton>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="activeSummary?.name || t('community.circles.reviewTitle')"
      :subtitle="activeCircleId"
      width="lg"
    >
      <template #header-actions>
        <DkStack direction="row" gap="xs" align="center" wrap>
          <DkButton
            v-if="activeCircleId"
            variant="tonal"
            size="sm"
            icon="file-text"
            @click="openMountedCirclePosts"
          >
            {{ t('community.circles.viewMountedPostsBtn') }}
          </DkButton>
          <DkButton
            v-if="activeSummary"
            variant="text"
            size="sm"
            icon="external-link"
            @click="navigateToEntity({ kind: 'account', uid: activeSummary.ownerUid })"
          >
            UID #{{ activeSummary.ownerUid }}
          </DkButton>
        </DkStack>
      </template>

      <DkAsyncBoundary
        :loading="detailQ.isFetching.value"
        :failed="detailQ.isError.value"
        :resolved="activeSummary !== null"
        :has-data="activeSummary !== null"
        :empty="false"
        :scope-key="activeCircleId"
        :show-progress="false"
        skeleton-variant="detail"
        :skeleton-lines="4"
        @retry="detailQ.refetch()"
      >
        <DkStack v-if="activeSummary" gap="md">
          <DkSection surface="low">
            <DkKeyValue :items="circleMetaItems">
              <template #value-status>
                <DkBadge :tone="statusTone(activeSummary.status)" size="sm">
                  {{ te(null, activeSummary.status) }}
                </DkBadge>
              </template>
            </DkKeyValue>
          </DkSection>

          <DkSection :title="t('community.common.description')" :busy="detailQ.isFetching.value">
            <DkText as="p" variant="body" class="dk-prose-pre">{{ activeSummary.description || '—' }}</DkText>
          </DkSection>

          <DkSection v-if="detailQ.data.value?.rules" :title="t('community.circles.rulesHeading')">
            <DkText as="p" variant="body" class="dk-prose-pre">{{ detailQ.data.value.rules }}</DkText>
          </DkSection>

          <DkSection
            :title="t('community.circles.modLogsHeading')"
            :busy="modLogsQ.isFetching.value && modLogsQ.data.value !== undefined"
          >
            <DkStack v-if="(modLogsQ.data.value?.items.length ?? 0) > 0" gap="xs">
              <DkTonalRow
                v-for="entry in modLogsQ.data.value?.items ?? []"
                :key="entry.logId"
                icon="shield"
                :label="`${entry.action} · ${entry.targetType}:${entry.targetId}`"
                :description="`${entry.actor?.nickname ? `${entry.actor.nickname} (#${entry.actorUid})` : `UID #${entry.actorUid}`}${entry.reason ? ` — ${entry.reason}` : ''}`"
              >
                <template #actions>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(entry.createdAt) }}</DkText>
                </template>
              </DkTonalRow>
            </DkStack>
            <DkText v-else variant="caption" tone="muted">
              {{ t('community.circles.emptyModLogs') }}
            </DkText>
          </DkSection>

          <!-- Creation Review (only for pending / rejected) -->
          <DkSection
            v-if="canModerate && (activeSummary.status === 'pending' || activeSummary.status === 'rejected')"
            :title="t('community.common.moderationDecision')"
          >
            <DkField
              v-if="activeSummary.status === 'pending'"
              v-model="rejectReason"
              type="textarea"
              :rows="3"
              :label="t('community.common.rejectReason')"
              :placeholder="t('community.common.rejectReasonPlaceholder')"
              :maxlength="500"
            />
            <template #footer>
              <DkButton
                v-if="activeSummary.status === 'pending'"
                variant="danger"
                icon="x"
                :loading="submitting"
                @click="rejectActive"
              >
                {{ t('community.common.reject') }}
              </DkButton>
              <DkButton variant="filled" icon="check" :loading="submitting" @click="approveActive">
                {{ t('community.common.approve') }}
              </DkButton>
            </template>
          </DkSection>

          <!-- Lifecycle Governance (Freeze/Unfreeze & Owner Transfer) -->
          <DkSection
            v-if="canModerate && (activeSummary.status === 'active' || activeSummary.status === 'frozen')"
            :title="t('community.circles.governanceTitle')"
            :description="t('community.circles.governanceDesc')"
          >
            <DkStack gap="md">
              <DkField
                v-model="govReason"
                :label="t('community.common.reason')"
                :placeholder="t('community.circles.governanceReasonPlaceholder')"
                :maxlength="500"
              />
              <DkStack direction="row" gap="sm" wrap>
                <DkButton
                  v-if="activeSummary.status === 'active'"
                  variant="danger"
                  size="sm"
                  icon="lock"
                  :loading="submitting"
                  @click="toggleFreezeCircle('frozen')"
                >
                  {{ t('community.circles.freezeBtn') }}
                </DkButton>
                <DkButton
                  v-if="activeSummary.status === 'frozen'"
                  variant="filled"
                  size="sm"
                  icon="unlock"
                  :loading="submitting"
                  @click="toggleFreezeCircle('active')"
                >
                  {{ t('community.circles.unfreezeBtn') }}
                </DkButton>
              </DkStack>

              <AdminUserPicker
                v-model="transferOwnerUid"
                :label="t('community.circles.transferOwnerLabel')"
              />
              <DkStack direction="row" justify="end">
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="user-check"
                  :disabled="!transferOwnerUid || transferOwnerUid === activeSummary.ownerUid"
                  :loading="submitting"
                  @click="transferConfirmOpen = true"
                >
                  {{ t('community.circles.transferOwnerBtn') }}
                </DkButton>
              </DkStack>
            </DkStack>
          </DkSection>
        </DkStack>
      </DkAsyncBoundary>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="transferConfirmOpen"
      :title="t('community.circles.transferOwnerBtn')"
      :impact-summary="
        activeSummary && transferOwnerUid
          ? t('community.circles.transferOwnerImpact', { name: activeSummary.name, uid: transferOwnerUid })
          : undefined
      "
      :require-reason="false"
      :confirm-label="t('community.circles.transferOwnerBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="submitting"
      @confirm="confirmOwnerTransfer"
    />
  </DkStack>
</template>

<style scoped>
.dk-prose-pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
