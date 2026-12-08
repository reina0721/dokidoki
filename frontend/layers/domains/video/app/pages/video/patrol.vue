<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkSelect,
  DkStatCard,
  DkTabs,
  DkTonalRow,
  useToast,
  vRipple,
  type DkSelectOption,
  type DkTabItem,
} from '@dokidoki/ui'
import { computed, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  formatDanmakuTime,
  isValidUuid,
  type CommentItem,
  type CommentThread,
  type DanmakuItem,
  type DanmakuMigratePartsResult,
  type DanmakuPool,
} from '../../api/videoApi.ts'
import {
  useVideoApi,
  useVideoCommentsPagedQuery,
  useVideoDanmakuQuery,
} from '../../composables/useVideoQueries.ts'

interface PatrolLogEntry {
  id: string
  action: 'delete_comment' | 'delete_danmaku' | 'migrate_parts'
  target: string
  reason: string
  at: string
}

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const route = useRoute()
const toast = useToast()
const api = useVideoApi()

const canModerateComments = computed(() => can({ allOf: ['admin.comments.moderate'] }))
const canModerateDanmaku = computed(() => can({ allOf: ['admin.danmaku.moderate'] }))
const canAccessPatrol = computed(() => canModerateComments.value || canModerateDanmaku.value)

const urlState = useUrlTableState({
  pageSize: 20,
  filters: {
    tab: 'comments',
    videoRef: '',
  },
})

const activeTab = computed<'comments' | 'danmaku' | 'migrate'>({
  get: () => {
    const raw = urlState.state.filters.tab
    if (raw === 'danmaku' || raw === 'migrate') return raw
    return 'comments'
  },
  set: (v) => {
    urlState.state.filters.tab = v
  },
})

const patrolTabs = computed<DkTabItem[]>(() => [
  { id: 'comments', label: t('video.patrol.tabComments'), icon: 'message-square' },
  { id: 'danmaku', label: t('video.patrol.tabDanmaku'), icon: 'zap' },
  { id: 'migrate', label: t('video.patrol.tabMigrate'), icon: 'layers' },
])

// Shared session activity log
const patrolLog = ref<PatrolLogEntry[]>([])

function appendLog(action: PatrolLogEntry['action'], target: string, reason: string) {
  patrolLog.value.unshift({
    id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
    action,
    target,
    reason,
    at: new Date().toISOString(),
  })
  if (patrolLog.value.length > 30) {
    patrolLog.value.pop()
  }
}

// ---------------------------------------------------------------------------
// 1. Comments Patrol State
// ---------------------------------------------------------------------------
const commentVideoRefInput = ref(urlState.state.filters.videoRef || '')
const activeCommentVideoRef = ref(urlState.state.filters.videoRef || '')
const commentSortBy = ref<'floor' | 'hot' | 'createdAt'>('floor')
const commentSortOrder = ref<'asc' | 'desc'>('desc')
const commentPage = ref(1)

const commentSortByOptions = computed<DkSelectOption[]>(() => [
  { value: 'floor', label: t('video.patrol.sortFloor') },
  { value: 'hot', label: t('video.patrol.sortHot') },
  { value: 'createdAt', label: t('video.patrol.sortCreatedAt') },
])

const sortOrderOptions = computed<DkSelectOption[]>(() => [
  { value: 'desc', label: t('video.patrol.orderDesc') },
  { value: 'asc', label: t('video.patrol.orderAsc') },
])

const commentsQuery = useVideoCommentsPagedQuery({
  videoRef: activeCommentVideoRef,
  page: commentPage,
  pageSize: 20,
  sortBy: commentSortBy,
  sortOrder: commentSortOrder,
  enabled: () => activeTab.value === 'comments' && Boolean(activeCommentVideoRef.value.trim()),
})

function loadVideoComments() {
  const refToken = commentVideoRefInput.value.trim()
  if (!refToken) return
  commentPage.value = 1
  activeCommentVideoRef.value = refToken
  urlState.state.filters.videoRef = refToken
  void commentsQuery.refetch()
}

const directCommentIdInput = ref('')
const inspectedThread = ref<CommentThread | null>(null)
const loadingThread = ref(false)

async function inspectCommentThread(commentId?: string) {
  const id = (commentId ?? directCommentIdInput.value).trim()
  if (!isValidUuid(id)) {
    toast.warning(t('video.patrol.invalidCommentId'))
    return
  }
  directCommentIdInput.value = id
  loadingThread.value = true
  try {
    inspectedThread.value = await api.getCommentThread(id)
  } catch (err) {
    inspectedThread.value = null
    reportApiErrorToast(err, t('video.patrol.threadLoadFailed'))
  } finally {
    loadingThread.value = false
  }
}

// Comment Delete Confirmation Dialog
const deleteCommentDialogOpen = ref(false)
const pendingDeleteCommentId = ref('')
const pendingDeleteCommentPreview = ref('')
const deletingComment = ref(false)

function openDeleteCommentDialog(commentId: string, previewText?: string) {
  const id = commentId.trim()
  if (!isValidUuid(id)) {
    toast.warning(t('video.patrol.invalidCommentId'))
    return
  }
  pendingDeleteCommentId.value = id
  pendingDeleteCommentPreview.value = previewText || id
  deleteCommentDialogOpen.value = true
}

async function confirmDeleteComment(payload: { reason: string }) {
  const id = pendingDeleteCommentId.value.trim()
  if (!id) return
  deletingComment.value = true
  try {
    await api.deleteComment(id)
    appendLog('delete_comment', id, payload.reason)
    toast.success(t('video.patrol.commentDeleteSuccess', { id }))
    deleteCommentDialogOpen.value = false
    if (directCommentIdInput.value.trim() === id) {
      directCommentIdInput.value = ''
    }
    if (inspectedThread.value?.focusCommentId === id) {
      inspectedThread.value = null
    }
    if (activeCommentVideoRef.value.trim()) {
      void commentsQuery.refetch()
    }
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.commentDeleteFailed'))
  } finally {
    deletingComment.value = false
  }
}

// ---------------------------------------------------------------------------
// 2. Danmaku Patrol State
// ---------------------------------------------------------------------------
const danmakuForm = reactive({
  videoRef: urlState.state.filters.videoRef || '',
  partId: '1',
  pool: '' as DanmakuPool | '',
  fromSeconds: '',
  toSeconds: '',
})
const activeDanmakuVideoRef = ref(urlState.state.filters.videoRef || '')
const activeDanmakuPartId = ref(1)
const activeDanmakuPool = ref<DanmakuPool | ''>('')
const activeDanmakuFrom = ref<number | undefined>(undefined)
const activeDanmakuTo = ref<number | undefined>(undefined)

const danmakuPoolOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('video.patrol.poolAll') },
  { value: 'standard', label: t('video.patrol.poolStandard') },
  { value: 'advanced_script', label: t('video.patrol.poolAdvanced') },
  { value: 'subtitle_protected', label: t('video.patrol.poolSubtitle') },
])

const danmakuQuery = useVideoDanmakuQuery({
  videoRef: activeDanmakuVideoRef,
  partId: activeDanmakuPartId,
  pool: activeDanmakuPool,
  fromSeconds: activeDanmakuFrom,
  toSeconds: activeDanmakuTo,
  limit: 500,
  enabled: () => activeTab.value === 'danmaku' && Boolean(activeDanmakuVideoRef.value.trim()),
})

function loadVideoDanmaku() {
  const refToken = danmakuForm.videoRef.trim()
  if (!refToken) return
  const parsedPart = Number.parseInt(danmakuForm.partId.trim(), 10)
  activeDanmakuPartId.value = Number.isInteger(parsedPart) && parsedPart >= 1 && parsedPart <= 10000 ? parsedPart : 1
  activeDanmakuPool.value = danmakuForm.pool
  const fromNum = danmakuForm.fromSeconds.trim() !== '' ? Number(danmakuForm.fromSeconds) : undefined
  const toNum = danmakuForm.toSeconds.trim() !== '' ? Number(danmakuForm.toSeconds) : undefined
  activeDanmakuFrom.value = fromNum !== undefined && Number.isFinite(fromNum) && fromNum >= 0 ? fromNum : undefined
  activeDanmakuTo.value = toNum !== undefined && Number.isFinite(toNum) && toNum >= 0 ? toNum : undefined
  activeDanmakuVideoRef.value = refToken
  urlState.state.filters.videoRef = refToken
  void danmakuQuery.refetch()
}

const directDanmakuIdInput = ref('')
const deleteDanmakuDialogOpen = ref(false)
const pendingDeleteDanmakuId = ref('')
const pendingDeleteDanmakuPreview = ref('')
const deletingDanmaku = ref(false)

function openDeleteDanmakuDialog(danmakuId: string, previewText?: string) {
  const id = danmakuId.trim()
  if (!isValidUuid(id)) {
    toast.warning(t('video.patrol.invalidDanmakuId'))
    return
  }
  pendingDeleteDanmakuId.value = id
  pendingDeleteDanmakuPreview.value = previewText || id
  deleteDanmakuDialogOpen.value = true
}

async function confirmDeleteDanmaku(payload: { reason: string }) {
  const id = pendingDeleteDanmakuId.value.trim()
  if (!id) return
  deletingDanmaku.value = true
  try {
    await api.deleteDanmaku(id)
    appendLog('delete_danmaku', id, payload.reason)
    toast.success(t('video.patrol.danmakuDeleteSuccess', { id }))
    deleteDanmakuDialogOpen.value = false
    if (directDanmakuIdInput.value.trim() === id) {
      directDanmakuIdInput.value = ''
    }
    if (activeDanmakuVideoRef.value.trim()) {
      void danmakuQuery.refetch()
    }
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.danmakuDeleteFailed'))
  } finally {
    deletingDanmaku.value = false
  }
}

// ---------------------------------------------------------------------------
// 3. Multi-Part Danmaku Migration (POST /api/v1/admin/danmaku/migrate-parts)
//    Exact OpenAPI schema: DanmakuMigratePartsRequest { limit?: 1..50000 }
// ---------------------------------------------------------------------------
const migrateLimitInput = ref('1000')
const migratingParts = ref(false)
const lastMigrateResult = ref<DanmakuMigratePartsResult | null>(null)
const cumulativeModified = ref(0)
const migrateBatchPresets = [500, 1000, 5000, 10000]

const parsedMigrateLimit = computed<number | null>(() => {
  const raw = migrateLimitInput.value.trim()
  if (!/^\d+$/.test(raw)) return null
  const num = Number.parseInt(raw, 10)
  return Number.isInteger(num) && num >= 1 && num <= 50000 ? num : null
})

async function runMigratePartsBatch() {
  if (!canModerateDanmaku.value) return
  const limit = parsedMigrateLimit.value
  if (limit === null) {
    toast.warning(t('video.patrol.migrateInvalidLimit'))
    return
  }
  migratingParts.value = true
  try {
    const res = await api.migrateDanmakuParts({ limit })
    lastMigrateResult.value = res
    cumulativeModified.value += res.modifiedCount
    appendLog(
      'migrate_parts',
      `limit=${limit}`,
      t('video.patrol.migrateSummaryLog', {
        matched: res.matchedCount,
        modified: res.modifiedCount,
        remaining: res.remainingCount,
      }),
    )
    toast.success(
      t('video.patrol.migrateSuccess', {
        modified: res.modifiedCount,
        remaining: res.remainingCount,
      }),
    )
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.migrateFailed'))
  } finally {
    migratingParts.value = false
  }
}

// Sync deep-linked videoRef query param from router
watch(
  () => route.query.videoRef,
  (raw) => {
    const token = Array.isArray(raw) ? String(raw[0] ?? '') : raw ? String(raw) : ''
    if (token.trim()) {
      commentVideoRefInput.value = token.trim()
      activeCommentVideoRef.value = token.trim()
      danmakuForm.videoRef = token.trim()
      activeDanmakuVideoRef.value = token.trim()
    }
  },
  { immediate: true },
)

function openAuthor(uid: number) {
  if (!uid || uid <= 0) return
  void navigateToEntity({ kind: 'account', uid })
}

function commentAuthorLabel(item: CommentItem): string {
  return item.author.nickname || item.author.username || `UID ${item.author.uid}`
}

function danmakuColorStyle(item: DanmakuItem): string {
  return /^#[0-9a-f]{6}$/i.test(item.color) ? item.color : '#858d9d'
}
</script>

<template>
  <div class="dk-patrol-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('video.patrol.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('video.patrol.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkTabs v-model="activeTab" :items="patrolTabs" />
      </div>
    </header>

    <DkElevatedCard v-if="!canAccessPatrol" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('video.common.noPermission')"
        :description="t('video.patrol.noPermissionDesc')"
      />
    </DkElevatedCard>

    <!-- TAB 1: Comments Patrol -->
    <template v-else-if="activeTab === 'comments'">
      <div class="dk-patrol-grid">
        <!-- Direct Comment Delete & Thread Inspector -->
        <DkElevatedCard padding="md" class="dk-card-stack">
          <div class="dk-section-head">
            <div class="dk-section-head__title">
              <DkIcon name="trash" :size="17" />
              <h2 class="dk-section-title">{{ t('video.patrol.directCommentTitle') }}</h2>
            </div>
            <DkBadge tone="danger" size="sm">DELETE</DkBadge>
          </div>
          <p class="dk-muted-copy">{{ t('video.patrol.directCommentDesc') }}</p>

          <DkField
            v-model="directCommentIdInput"
            :label="t('video.patrol.commentIdLabel')"
            :placeholder="t('video.patrol.commentIdPlaceholder')"
            @enter="inspectCommentThread()"
          />

          <div class="dk-btn-row">
            <DkButton
              variant="tonal"
              size="sm"
              icon="eye"
              :loading="loadingThread"
              :disabled="!directCommentIdInput.trim()"
              @click="inspectCommentThread()"
            >
              {{ t('video.patrol.inspectThreadAction') }}
            </DkButton>
            <DkButton
              variant="danger"
              size="sm"
              icon="trash"
              :disabled="!canModerateComments || !directCommentIdInput.trim()"
              @click="openDeleteCommentDialog(directCommentIdInput)"
            >
              {{ t('video.patrol.deleteCommentAction') }}
            </DkButton>
          </div>

          <div v-if="inspectedThread" class="dk-thread-box">
            <div class="dk-thread-box__head">
              <span class="dk-meta-label">
                {{ t('video.patrol.threadChainTitle', { count: inspectedThread.comments.length }) }}
              </span>
              <DkButton variant="text" size="sm" icon="x" @click="inspectedThread = null">
                {{ t('video.common.close') }}
              </DkButton>
            </div>
            <DkTonalRow
              v-for="node in inspectedThread.comments"
              :key="node.commentId"
              :class="{ 'dk-row--focus': node.commentId === inspectedThread.focusCommentId }"
            >
              <div class="dk-comment-row__body">
                <div class="dk-comment-row__meta">
                  <button type="button" class="dk-inline-link" @click="openAuthor(node.author.uid)">
                    {{ commentAuthorLabel(node) }}
                  </button>
                  <DkBadge v-if="node.commentId === inspectedThread.focusCommentId" tone="primary" size="sm">
                    {{ t('video.patrol.focusBadge') }}
                  </DkBadge>
                  <DkBadge v-if="node.tombstoned" tone="warning" size="sm">
                    {{ t('video.patrol.tombstonedBadge') }}
                  </DkBadge>
                  <span v-if="node.createdAt" class="dk-muted-line">{{ formatDateTime(node.createdAt) }}</span>
                </div>
                <p class="dk-comment-row__text">{{ node.text || '—' }}</p>
              </div>
              <DkButton
                v-if="canModerateComments && !node.tombstoned"
                variant="danger"
                size="sm"
                icon="trash"
                @click="openDeleteCommentDialog(node.commentId, node.text)"
              >
                {{ t('video.common.delete') }}
              </DkButton>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

        <!-- Video Comments Browser -->
        <DkElevatedCard padding="md" class="dk-card-stack">
          <div class="dk-section-head">
            <div class="dk-section-head__title">
              <DkIcon name="search" :size="17" />
              <h2 class="dk-section-title">{{ t('video.patrol.videoCommentsTitle') }}</h2>
            </div>
            <DkBadge v-if="commentsQuery.data.value" tone="neutral" size="sm" class="dk-tabular">
              {{ formatNumber(commentsQuery.data.value.total ?? commentsQuery.data.value.items.length) }}
            </DkBadge>
          </div>

          <div class="dk-lookup-controls">
            <DkField
              v-model="commentVideoRefInput"
              :label="t('video.patrol.videoRefLabel')"
              :placeholder="t('video.patrol.videoRefPlaceholder')"
              @enter="loadVideoComments"
            />
            <DkSelect
              v-model="commentSortBy"
              :label="t('video.patrol.sortByLabel')"
              :options="commentSortByOptions"
            />
            <DkSelect
              v-model="commentSortOrder"
              :label="t('video.patrol.sortOrderLabel')"
              :options="sortOrderOptions"
            />
            <DkButton
              variant="filled"
              icon="search"
              :loading="commentsQuery.isFetching.value"
              class="dk-lookup-btn"
              @click="loadVideoComments"
            >
              {{ t('video.patrol.loadAction') }}
            </DkButton>
          </div>

          <DkEmptyState
            v-if="!activeCommentVideoRef.trim()"
            icon="message-square"
            :title="t('video.patrol.enterVideoRefTitle')"
            :description="t('video.patrol.enterVideoRefCommentsDesc')"
          />

          <DkEmptyState
            v-else-if="(commentsQuery.data.value?.items ?? []).length === 0 && !commentsQuery.isLoading.value"
            icon="message-square"
            :title="t('video.patrol.commentsEmpty')"
          />

          <div v-else class="dk-item-list">
            <DkTonalRow
              v-for="item in (commentsQuery.data.value?.items ?? [])"
              :key="item.commentId"
              class="dk-comment-row"
            >
              <div class="dk-comment-row__body">
                <div class="dk-comment-row__meta">
                  <span v-if="item.floor" class="dk-tabular dk-floor-tag">#{{ item.floor }}</span>
                  <button type="button" class="dk-inline-link" @click="openAuthor(item.author.uid)">
                    {{ commentAuthorLabel(item) }} (UID {{ item.author.uid }})
                  </button>
                  <DkBadge v-if="item.pinned" tone="primary" size="sm">{{ t('video.patrol.pinnedBadge') }}</DkBadge>
                  <DkBadge v-if="item.tombstoned" tone="warning" size="sm">{{ t('video.patrol.tombstonedBadge') }}</DkBadge>
                  <DkBadge v-if="item.replyCount" tone="neutral" size="sm" class="dk-tabular">
                    {{ t('video.patrol.repliesCount', { count: item.replyCount }) }}
                  </DkBadge>
                  <span v-if="item.createdAt" class="dk-muted-line">{{ formatDateTime(item.createdAt) }}</span>
                </div>
                <p class="dk-comment-row__text">{{ item.text || '—' }}</p>
                <code class="dk-mono-code">{{ item.commentId }}</code>
              </div>

              <div class="dk-comment-row__actions">
                <DkButton
                  variant="text"
                  size="sm"
                  icon="eye"
                  @click="inspectCommentThread(item.commentId)"
                >
                  {{ t('video.patrol.threadBtn') }}
                </DkButton>
                <DkButton
                  v-if="canModerateComments && !item.tombstoned"
                  variant="danger"
                  size="sm"
                  icon="trash"
                  @click="openDeleteCommentDialog(item.commentId, item.text)"
                >
                  {{ t('video.common.delete') }}
                </DkButton>
              </div>
            </DkTonalRow>
          </div>

          <div v-if="commentPage > 1 || commentsQuery.data.value?.hasMore" class="dk-pager">
            <DkButton
              variant="tonal"
              size="sm"
              icon="chevron-left"
              :disabled="commentPage <= 1 || commentsQuery.isFetching.value"
              @click="commentPage = Math.max(1, commentPage - 1)"
            />
            <span class="dk-pager-num dk-tabular">#{{ commentPage }}</span>
            <DkButton
              variant="tonal"
              size="sm"
              icon="chevron-right"
              :disabled="!commentsQuery.data.value?.hasMore || commentsQuery.isFetching.value"
              @click="commentPage = commentPage + 1"
            />
          </div>
        </DkElevatedCard>
      </div>
    </template>

    <!-- TAB 2: Danmaku Patrol -->
    <template v-else-if="activeTab === 'danmaku'">
      <div class="dk-patrol-grid">
        <!-- Direct Danmaku Delete -->
        <DkElevatedCard padding="md" class="dk-card-stack">
          <div class="dk-section-head">
            <div class="dk-section-head__title">
              <DkIcon name="trash" :size="17" />
              <h2 class="dk-section-title">{{ t('video.patrol.directDanmakuTitle') }}</h2>
            </div>
            <DkBadge tone="danger" size="sm">DELETE</DkBadge>
          </div>
          <p class="dk-muted-copy">{{ t('video.patrol.directDanmakuDesc') }}</p>

          <DkField
            v-model="directDanmakuIdInput"
            :label="t('video.patrol.danmakuIdLabel')"
            :placeholder="t('video.patrol.danmakuIdPlaceholder')"
            @enter="openDeleteDanmakuDialog(directDanmakuIdInput)"
          />

          <div class="dk-btn-row">
            <DkButton
              variant="danger"
              size="sm"
              icon="trash"
              :disabled="!canModerateDanmaku || !directDanmakuIdInput.trim()"
              @click="openDeleteDanmakuDialog(directDanmakuIdInput)"
            >
              {{ t('video.patrol.deleteDanmakuAction') }}
            </DkButton>
          </div>
        </DkElevatedCard>

        <!-- Video Danmaku Inspector -->
        <DkElevatedCard padding="md" class="dk-card-stack">
          <div class="dk-section-head">
            <div class="dk-section-head__title">
              <DkIcon name="zap" :size="17" />
              <h2 class="dk-section-title">{{ t('video.patrol.videoDanmakuTitle') }}</h2>
            </div>
            <DkBadge v-if="danmakuQuery.data.value" tone="neutral" size="sm" class="dk-tabular">
              {{ formatNumber(danmakuQuery.data.value.length) }}
            </DkBadge>
          </div>

          <div class="dk-danmaku-filters">
            <DkField
              v-model="danmakuForm.videoRef"
              :label="t('video.patrol.videoRefLabel')"
              :placeholder="t('video.patrol.videoRefPlaceholder')"
              @enter="loadVideoDanmaku"
            />
            <DkField
              v-model="danmakuForm.partId"
              type="number"
              :label="t('video.patrol.partIdLabel')"
              placeholder="1"
            />
            <DkSelect
              v-model="danmakuForm.pool"
              :label="t('video.patrol.poolLabel')"
              :options="danmakuPoolOptions"
            />
            <DkField
              v-model="danmakuForm.fromSeconds"
              type="number"
              :label="t('video.patrol.fromSecLabel')"
              placeholder="0"
            />
            <DkField
              v-model="danmakuForm.toSeconds"
              type="number"
              :label="t('video.patrol.toSecLabel')"
              placeholder="300"
            />
            <DkButton
              variant="filled"
              icon="search"
              :loading="danmakuQuery.isFetching.value"
              class="dk-lookup-btn"
              @click="loadVideoDanmaku"
            >
              {{ t('video.patrol.loadAction') }}
            </DkButton>
          </div>

          <DkEmptyState
            v-if="!activeDanmakuVideoRef.trim()"
            icon="zap"
            :title="t('video.patrol.enterVideoRefTitle')"
            :description="t('video.patrol.enterVideoRefDanmakuDesc')"
          />

          <DkEmptyState
            v-else-if="(danmakuQuery.data.value ?? []).length === 0 && !danmakuQuery.isLoading.value"
            icon="zap"
            :title="t('video.patrol.danmakuEmpty')"
          />

          <div v-else class="dk-item-list">
            <DkTonalRow
              v-for="dm in (danmakuQuery.data.value ?? [])"
              :key="dm.danmakuId"
              class="dk-comment-row"
            >
              <div class="dk-comment-row__body">
                <div class="dk-comment-row__meta">
                  <span
                    class="dk-color-dot"
                    :style="{ backgroundColor: danmakuColorStyle(dm) }"
                  />
                  <span class="dk-tabular dk-floor-tag">
                    P{{ dm.partId }} · {{ formatDanmakuTime(dm.timeSeconds) }}
                  </span>
                  <DkBadge tone="neutral" size="sm">{{ dm.mode }}</DkBadge>
                  <DkBadge :tone="dm.pool === 'standard' ? 'neutral' : 'info'" size="sm">
                    {{ dm.pool }}
                  </DkBadge>
                  <DkBadge v-if="dm.highWeight" tone="primary" size="sm">
                    +{{ dm.upvoteCount }}
                  </DkBadge>
                </div>
                <p class="dk-comment-row__text">{{ dm.text }}</p>
                <code class="dk-mono-code">{{ dm.danmakuId }}</code>
              </div>

              <div class="dk-comment-row__actions">
                <DkButton
                  v-if="canModerateDanmaku"
                  variant="danger"
                  size="sm"
                  icon="trash"
                  @click="openDeleteDanmakuDialog(dm.danmakuId, dm.text)"
                >
                  {{ t('video.common.delete') }}
                </DkButton>
              </div>
            </DkTonalRow>
          </div>
        </DkElevatedCard>
      </div>
    </template>

    <!-- TAB 3: Danmaku Multi-Part Legacy Backfill Migration -->
    <template v-else>
      <DkElevatedCard padding="lg" class="dk-card-stack">
        <div class="dk-section-head">
          <div class="dk-section-head__title">
            <DkIcon name="layers" :size="18" />
            <h2 class="dk-section-title">{{ t('video.patrol.migrateTitle') }}</h2>
          </div>
          <DkBadge tone="info" size="sm">POST /api/v1/admin/danmaku/migrate-parts</DkBadge>
        </div>

        <p class="dk-muted-copy">{{ t('video.patrol.migrateDesc') }}</p>

        <div class="dk-migrate-presets">
          <span class="dk-meta-label">{{ t('video.patrol.migratePresetsLabel') }}</span>
          <div class="dk-chip-list">
            <button
              v-for="preset in migrateBatchPresets"
              :key="preset"
              v-ripple
              type="button"
              class="dk-preset-pill dk-tabular"
              :class="{ 'dk-preset-pill--active': migrateLimitInput === String(preset) }"
              @click="migrateLimitInput = String(preset)"
            >
              {{ formatNumber(preset) }}
            </button>
          </div>
        </div>

        <div class="dk-migrate-form">
          <DkField
            v-model="migrateLimitInput"
            type="number"
            :label="t('video.patrol.migrateLimitLabel')"
            placeholder="1000"
            :supporting-text="t('video.patrol.migrateLimitHint')"
            :error="parsedMigrateLimit === null ? t('video.patrol.migrateInvalidLimit') : undefined"
            @enter="runMigratePartsBatch"
          />
          <DkButton
            variant="filled"
            icon="play"
            :loading="migratingParts"
            :disabled="!canModerateDanmaku || parsedMigrateLimit === null"
            class="dk-lookup-btn"
            @click="runMigratePartsBatch"
          >
            {{ t('video.patrol.migrateRunAction') }}
          </DkButton>
        </div>

        <div v-if="lastMigrateResult" class="dk-migrate-stats">
          <DkStatCard
            :label="t('video.patrol.migrateMatched')"
            :value="formatNumber(lastMigrateResult.matchedCount)"
            icon="search"
          />
          <DkStatCard
            :label="t('video.patrol.migrateModified')"
            :value="formatNumber(lastMigrateResult.modifiedCount)"
            :hint="t('video.patrol.migrateSessionTotal', { total: formatNumber(cumulativeModified) })"
            tone="success"
            icon="check-circle"
          />
          <DkStatCard
            :label="t('video.patrol.migrateRemaining')"
            :value="formatNumber(lastMigrateResult.remainingCount)"
            :tone="lastMigrateResult.remainingCount > 0 ? 'warning' : 'success'"
            icon="layers"
          />
        </div>

        <div v-if="lastMigrateResult && lastMigrateResult.remainingCount > 0" class="dk-btn-row">
          <DkButton
            variant="tonal"
            icon="arrow-right"
            :loading="migratingParts"
            :disabled="!canModerateDanmaku || parsedMigrateLimit === null"
            @click="runMigratePartsBatch"
          >
            {{ t('video.patrol.migrateNextBatch') }}
          </DkButton>
        </div>
      </DkElevatedCard>
    </template>

    <!-- Ephemeral Session Patrol Activity Log -->
    <DkElevatedCard v-if="patrolLog.length > 0" padding="md" class="dk-card-stack">
      <div class="dk-section-head">
        <div class="dk-section-head__title">
          <DkIcon name="list-checks" :size="17" />
          <h2 class="dk-section-title">{{ t('video.patrol.sessionLogTitle') }}</h2>
        </div>
        <DkButton variant="text" size="sm" @click="patrolLog = []">
          {{ t('video.common.clear') }}
        </DkButton>
      </div>
      <div class="dk-item-list">
        <DkTonalRow v-for="entry in patrolLog" :key="entry.id">
          <div class="dk-log-row__left">
            <DkBadge
              :tone="entry.action === 'migrate_parts' ? 'info' : 'danger'"
              size="sm"
            >
              {{ entry.action }}
            </DkBadge>
            <code class="dk-mono-code">{{ entry.target }}</code>
            <span class="dk-muted-line">{{ entry.reason }}</span>
          </div>
          <span class="dk-muted-line">{{ formatDateTime(entry.at) }}</span>
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <!-- Comment Delete Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteCommentDialogOpen"
      :title="t('video.patrol.deleteCommentConfirmTitle')"
      :impact-summary="t('video.patrol.deleteCommentConfirmImpact', { preview: pendingDeleteCommentPreview, id: pendingDeleteCommentId })"
      confirm-keyword="DELETE"
      :require-reason="true"
      :reason-label="t('video.common.auditReason')"
      :reason-placeholder="t('video.patrol.deleteReasonPlaceholder')"
      :keyword-label="t('video.common.confirmKeywordLabel')"
      :confirm-label="t('video.patrol.deleteCommentAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingComment"
      @confirm="confirmDeleteComment"
    />

    <!-- Danmaku Delete Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteDanmakuDialogOpen"
      :title="t('video.patrol.deleteDanmakuConfirmTitle')"
      :impact-summary="t('video.patrol.deleteDanmakuConfirmImpact', { preview: pendingDeleteDanmakuPreview, id: pendingDeleteDanmakuId })"
      confirm-keyword="DELETE"
      :require-reason="true"
      :reason-label="t('video.common.auditReason')"
      :reason-placeholder="t('video.patrol.deleteReasonPlaceholder')"
      :keyword-label="t('video.common.confirmKeywordLabel')"
      :confirm-label="t('video.patrol.deleteDanmakuAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingDanmaku"
      @confirm="confirmDeleteDanmaku"
    />
  </div>
</template>

<style scoped>
.dk-patrol-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-patrol-grid {
  display: grid;
  grid-template-columns: minmax(300px, 390px) minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}

.dk-card-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-section-head__title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-section-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-btn-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.dk-lookup-controls {
  display: grid;
  grid-template-columns: minmax(180px, 1fr) auto auto auto;
  gap: 10px;
  align-items: end;
}

.dk-danmaku-filters {
  display: grid;
  grid-template-columns: minmax(180px, 2fr) 90px 140px 100px 100px auto;
  gap: 10px;
  align-items: end;
}

.dk-lookup-btn {
  margin-bottom: 2px;
}

.dk-item-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-comment-row {
  align-items: flex-start;
}

.dk-comment-row__body {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-comment-row__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-comment-row__text {
  margin: 0;
  font-size: 13px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-word;
}

.dk-comment-row__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.dk-floor-tag {
  font-size: 12px;
  font-weight: 600;
  color: var(--md-sys-color-primary);
}

.dk-inline-link {
  border: none;
  background: transparent;
  padding: 0;
  color: var(--md-sys-color-primary);
  font-family: inherit;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}

.dk-inline-link:hover {
  text-decoration: underline;
}

.dk-mono-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11px;
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-all;
}

.dk-muted-line {
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-thread-box {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container);
}

.dk-thread-box__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-row--focus {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 50%, var(--md-sys-color-surface-container-low));
}

.dk-color-dot {
  width: 11px;
  height: 11px;
  border-radius: 50%;
  flex-shrink: 0;
}

.dk-pager {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.dk-pager-num {
  min-width: 28px;
  text-align: center;
  font-size: 12px;
  font-weight: 600;
}

.dk-meta-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-migrate-presets {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dk-chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-preset-pill {
  height: 30px;
  padding: 0 12px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 160ms var(--dk-ease-out-smooth);
}

.dk-preset-pill:hover {
  background: var(--md-sys-color-surface-container);
}

.dk-preset-pill--active {
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
}

.dk-migrate-form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 12px;
  max-width: 520px;
}

.dk-migrate-form > :first-child {
  flex: 1 1 260px;
}

.dk-migrate-stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 14px;
}

.dk-log-row__left {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

@media (max-width: 1080px) {
  .dk-patrol-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .dk-lookup-controls,
  .dk-danmaku-filters,
  .dk-migrate-stats {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
