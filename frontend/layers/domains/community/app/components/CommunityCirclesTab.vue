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
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { CirclesSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const route = useRoute()
const router = useRouter()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.circles.moderate'] }))

const page = ref(1)
const pageSize = ref(20)
const search = ref('')

const pendingQ = useQuery({
  queryKey: ['community', 'circles', 'pending', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listPendingCircles({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<CirclesSummary[]>(() => {
  const items = [...(pendingQ.data.value?.items ?? [])]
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
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="circleId"
      :failed="pendingQ.isError.value"
      @retry="pendingQ.refetch()"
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
        <div class="dk-cell-stack">
          <strong>{{ row.name }}</strong>
          <span class="dk-muted-copy">/{{ row.slug }}</span>
        </div>
      </template>

      <template #cell-joinMode="{ row }">
        <DkBadge tone="info" size="sm">{{ row.joinMode }}</DkBadge>
      </template>

      <template #cell-ownerUid="{ row }">
        <span class="dk-tabular dk-uid-accent">#{{ row.ownerUid }}</span>
      </template>

      <template #cell-createdAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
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

      <div v-if="detailQ.isLoading.value && !activeSummary" class="dk-drawer-stack">
        <DkSkeleton variant="detail" :lines="4" />
      </div>
      <div v-else-if="detailQ.isError.value && !activeSummary" class="dk-drawer-stack">
        <DkQueryError @retry="detailQ.refetch()" />
      </div>
      <div v-else-if="activeSummary" class="dk-drawer-stack">
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-tonal-list">
            <DkTonalRow>
              <span>{{ t('community.common.status') }}</span>
              <DkBadge :tone="activeSummary.status === 'active' ? 'success' : 'warning'" size="sm">
                {{ activeSummary.status }}
              </DkBadge>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.common.category') }}</span>
              <span>{{ activeSummary.category }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.circles.colJoinMode') }}</span>
              <span>{{ activeSummary.joinMode }}</span>
            </DkTonalRow>
            <DkTonalRow>
              <span>{{ t('community.circles.membersPosts') }}</span>
              <span class="dk-tabular">{{ activeSummary.memberCount }} / {{ activeSummary.postCount }}</span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="detailQ.isFetching.value || undefined">
          <DkLinearProgress v-if="detailQ.isFetching.value" attached="top" />
          <h3 class="dk-card-heading">{{ t('community.common.description') }}</h3>
          <p class="dk-pre-wrap">{{ activeSummary.description || '—' }}</p>
        </DkElevatedCard>

        <DkElevatedCard v-if="detailQ.data.value?.rules" padding="md">
          <h3 class="dk-card-heading">{{ t('community.circles.rulesHeading') }}</h3>
          <p class="dk-pre-wrap">{{ detailQ.data.value.rules }}</p>
        </DkElevatedCard>

        <DkElevatedCard v-if="canModerate" padding="md">
          <h3 class="dk-card-heading">{{ t('community.common.moderationDecision') }}</h3>
          <DkField
            v-model="rejectReason"
            type="textarea"
            :rows="3"
            :label="t('community.common.rejectReason')"
            :placeholder="t('community.common.rejectReasonPlaceholder')"
            :maxlength="500"
          />
          <div class="dk-decision-actions">
            <DkButton variant="danger" icon="x" :loading="submitting" @click="rejectActive">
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

.dk-progress-card {
  position: relative;
  overflow: hidden;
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

.dk-decision-actions {
  margin-top: 14px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
