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
  DkKeyValue,
  DkSection,
  DkStack,
  DkText,
  useToast,
  type DkKeyValueItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref, toRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { CirclesSummary } from '../api/communityApi.ts'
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
  filters: {},
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const search = toRef(tableState, 'q')

const pendingQ = useQuery({
  queryKey: ['community', 'circles', 'pending', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listPendingCircles({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<readonly CirclesSummary[]>(() => {
  const items = pendingQ.data.value?.items ?? []
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(c =>
    c.name.toLowerCase().includes(q)
    || c.slug.toLowerCase().includes(q)
    || c.category.toLowerCase().includes(q)
    || c.circleId.toLowerCase().includes(q),
  )
})

const columns = computed<DkTableColumn<CirclesSummary>[]>(() => [
  { key: 'name', label: t('community.circles.colName'), minWidth: '210px' },
  { key: 'category', label: t('community.common.category'), width: '120px' },
  { key: 'joinMode', label: t('community.circles.colJoinMode'), width: '130px' },
  { key: 'ownerUid', label: t('community.circles.colOwner'), width: '100px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '120px', align: 'right' },
])

// Drawer + entityRoutes deep-link (?circleId=...)
const drawerOpen = ref(false)
const activeCircleId = ref<string>('')
const rejectReason = ref('')
const submitting = ref(false)

const detailQ = useQuery({
  queryKey: computed(() => ['community', 'circles', 'detail', activeCircleId.value]),
  enabled: () => drawerOpen.value && Boolean(activeCircleId.value),
  queryFn: ({ signal }) => api.getCircleDetail(activeCircleId.value, signal),
})

function syncFromRoute() {
  const raw = route.query.circleId
  const id = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  if (id.trim()) {
    activeCircleId.value = id.trim()
    rejectReason.value = ''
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
  drawerOpen.value = true
}

const activeSummary = computed<CirclesSummary | null>(() => {
  if (detailQ.data.value) return detailQ.data.value
  return pendingQ.data.value?.items.find(c => c.circleId === activeCircleId.value) ?? null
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
    await pendingQ.refetch()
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
    await pendingQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.circles.rejectFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="circleId"
      :failed="pendingQ.isError.value"
      :loading="pendingQ.isFetching.value"
      :stale="pendingQ.isPlaceholderData.value"
      :active-key="activeCircleId || null"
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
      :empty-title="t('community.circles.emptyTitle')"
      :empty-description="t('community.circles.emptyDesc')"
      :row-action-label="t('community.common.review')"
      @retry="pendingQ.refetch()"
      @row-click="openCircle"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.circles.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="pendingQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="pendingQ.refetch()"
        />
      </template>

      <template #cell-name="{ row }">
        <DkCellMeta :primary="row.name" :secondary="`/${row.slug}`" mono-secondary />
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
        <DkButton
          v-if="activeSummary"
          variant="text"
          size="sm"
          icon="external-link"
          @click="navigateToEntity({ kind: 'account', uid: activeSummary.ownerUid })"
        >
          UID #{{ activeSummary.ownerUid }}
        </DkButton>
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
                <DkBadge :tone="activeSummary.status === 'active' ? 'success' : 'warning'" size="sm">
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

          <DkSection v-if="canModerate" :title="t('community.common.moderationDecision')">
            <DkField
              v-model="rejectReason"
              type="textarea"
              :rows="3"
              :label="t('community.common.rejectReason')"
              :placeholder="t('community.common.rejectReasonPlaceholder')"
              :maxlength="500"
            />
            <template #footer>
              <DkButton variant="danger" icon="x" :loading="submitting" @click="rejectActive">
                {{ t('community.common.reject') }}
              </DkButton>
              <DkButton variant="filled" icon="check" :loading="submitting" @click="approveActive">
                {{ t('community.common.approve') }}
              </DkButton>
            </template>
          </DkSection>
        </DkStack>
      </DkAsyncBoundary>
    </DkDrawer>
  </DkStack>
</template>

<style scoped>
.dk-prose-pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
