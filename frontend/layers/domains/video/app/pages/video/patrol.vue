<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkReviewPanel,
  DkWorkPage,
  DkRadio,
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkSelect,
  DkSkeleton,
  DkStageTransition,
  DkStatCard,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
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
    if ((raw === 'danmaku' || raw === 'migrate') && canModerateDanmaku.value) return raw
    return canModerateComments.value ? 'comments' : 'danmaku'
  },
  set: (v) => {
    urlState.state.filters.tab = v
  },
})

const patrolTabs = computed<DkTabItem[]>(() => [
  ...(canModerateComments.value ? [{ id: 'comments', label: t('video.patrol.tabComments'), icon: 'message-square' }] : []),
  ...(canModerateDanmaku.value ? [
    { id: 'danmaku', label: t('video.patrol.tabDanmaku'), icon: 'zap' },
    { id: 'migrate', label: t('video.patrol.tabMigrate'), icon: 'layers' },
  ] : []),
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
  enabled: () => canModerateComments.value && activeTab.value === 'comments' && Boolean(activeCommentVideoRef.value.trim()),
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
let threadRequest: AbortController | undefined
onBeforeUnmount(() => threadRequest?.abort())

async function inspectCommentThread(commentId?: string) {
  const id = (commentId ?? directCommentIdInput.value).trim()
  if (!isValidUuid(id)) {
    toast.warning(t('video.patrol.invalidCommentId'))
    return
  }
  threadRequest?.abort()
  const request = new AbortController()
  threadRequest = request
  directCommentIdInput.value = id
  loadingThread.value = true
  try {
    const thread = await api.getCommentThread(id, request.signal)
    if (!request.signal.aborted) inspectedThread.value = thread
  } catch (err) {
    if (request.signal.aborted) return
    inspectedThread.value = null
    reportApiErrorToast(err, t('video.patrol.threadLoadFailed'))
  } finally {
    if (threadRequest === request) loadingThread.value = false
  }
}

// Comment Delete Confirmation Dialog
const deleteCommentDialogOpen = ref(false)
const pendingDeleteCommentId = ref('')
const pendingDeleteCommentPreview = ref('')
const deletingComment = ref(false)

function openDeleteCommentDialog(commentId: string, previewText?: string) {
  if (!canModerateComments.value || deletingComment.value) return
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
  if (!id || !canModerateComments.value || deletingComment.value) return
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
  enabled: () => canModerateDanmaku.value && activeTab.value === 'danmaku' && Boolean(activeDanmakuVideoRef.value.trim()),
})

const danmakuFilter = computed(() => {
  const part = Number(danmakuForm.partId)
  const from = danmakuForm.fromSeconds.trim() === '' ? undefined : Number(danmakuForm.fromSeconds)
  const to = danmakuForm.toSeconds.trim() === '' ? undefined : Number(danmakuForm.toSeconds)
  const validPart = /^\d+$/.test(danmakuForm.partId.trim()) && Number.isInteger(part) && part >= 1 && part <= 10000
  const validFrom = from === undefined || (Number.isFinite(from) && from >= 0)
  const validTo = to === undefined || (Number.isFinite(to) && to >= 0)
  const ordered = from === undefined || to === undefined || from <= to
  return { part, from, to, validPart, validFrom, validTo, ordered }
})

const canLoadDanmaku = computed(() => {
  const { validPart, validFrom, validTo, ordered } = danmakuFilter.value
  return Boolean(danmakuForm.videoRef.trim()) && validPart && validFrom && validTo && ordered
})

function loadVideoDanmaku() {
  if (!canLoadDanmaku.value || !canModerateDanmaku.value) return
  const refToken = danmakuForm.videoRef.trim()
  const { part, from, to } = danmakuFilter.value
  const unchanged = refToken === activeDanmakuVideoRef.value && part === activeDanmakuPartId.value
    && danmakuForm.pool === activeDanmakuPool.value && from === activeDanmakuFrom.value && to === activeDanmakuTo.value
  activeDanmakuPartId.value = part
  activeDanmakuPool.value = danmakuForm.pool
  activeDanmakuFrom.value = from
  activeDanmakuTo.value = to
  activeDanmakuVideoRef.value = refToken
  urlState.state.filters.videoRef = refToken
  if (unchanged) void danmakuQuery.refetch()
}

const directDanmakuIdInput = ref('')
const deleteDanmakuDialogOpen = ref(false)
const pendingDeleteDanmakuId = ref('')
const pendingDeleteDanmakuPreview = ref('')
const deletingDanmaku = ref(false)

function openDeleteDanmakuDialog(danmakuId: string, previewText?: string) {
  if (!canModerateDanmaku.value || deletingDanmaku.value) return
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
  if (!id || !canModerateDanmaku.value || deletingDanmaku.value) return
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

const migrationOpen = ref(false)
const confirmedLimit = ref(0)

function requestMigration() {
  if (!canModerateDanmaku.value || migratingParts.value) return
  const limit = parsedMigrateLimit.value
  if (limit === null) {
    toast.warning(t('video.patrol.migrateInvalidLimit'))
    return
  }
  confirmedLimit.value = limit
  migrationOpen.value = true
}

async function runMigratePartsBatch() {
  if (!canModerateDanmaku.value || !migrationOpen.value || migratingParts.value) return
  const limit = confirmedLimit.value
  migratingParts.value = true
  try {
    const res = await api.migrateDanmakuParts({ limit })
    migrationOpen.value = false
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
  <DkWorkPage class="dk-patrol-page" :title="t('video.patrol.title')" :description="t('video.patrol.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="patrolTabs" />
    </template>

    <DkElevatedCard v-if="!canAccessPatrol" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('video.common.noPermission')"
        :description="t('video.patrol.noPermissionDesc')"
      />
    </DkElevatedCard>

    <DkStageTransition v-else :stage-key="activeTab" :order="patrolTabs.map(t => t.id)">
      <!-- TAB 1: Comments Patrol -->
      <template v-if="activeTab === 'comments'">
        <div class="dk-patrol-grid">
          <DkReviewPanel :busy="commentsQuery.isFetching.value">
            <template #heading>
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="search" :size="17" />
                  <h2 class="dk-section-title">{{ t('video.patrol.videoCommentsTitle') }}</h2>
                </div>
                <DkBadge v-if="commentsQuery.data.value" tone="neutral" size="sm" class="dk-tabular">
                  {{ formatNumber(commentsQuery.data.value.total ?? commentsQuery.data.value.items.length) }}
                </DkBadge>
              </div>
            </template>
            <template #tools>
              <div class="dk-lookup-controls">
                <DkField
                  v-model="commentVideoRefInput"
                  type="search"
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
                  :disabled="!commentVideoRefInput.trim()"
                  @click="loadVideoComments"
                >
                  {{ t('video.patrol.loadAction') }}
                </DkButton>
              </div>
            </template>
            <DkEmptyState
              v-if="!activeCommentVideoRef.trim()"
              icon="message-square"
              :title="t('video.patrol.enterVideoRefTitle')"
              :description="t('video.patrol.enterVideoRefCommentsDesc')"
            />

            <DkEmptyState
              v-else-if="commentsQuery.isError.value" icon="alert-triangle"
              :title="t('video.patrol.loadFailed')" :action-label="t('video.common.refresh')" @action="commentsQuery.refetch()"
            />
            <DkSkeleton
              v-else-if="commentsQuery.isFetching.value && (commentsQuery.data.value?.items ?? []).length === 0"
              variant="queue"
              :lines="4"
            />
            <DkEmptyState
              v-else-if="(commentsQuery.data.value?.items ?? []).length === 0 && !commentsQuery.isLoading.value"
              icon="message-square"
              :title="t('video.patrol.commentsEmpty')"
            />

            <div
              v-else
              class="dk-item-list"
              :class="{ 'dk-item-list--stale': commentsQuery.isPlaceholderData.value }"
              :inert="commentsQuery.isPlaceholderData.value || undefined"
            >
              <DkTonalRow
                v-for="item in (commentsQuery.data.value?.items ?? [])"
                :key="item.commentId"
                class="dk-comment-row"
              >
                <div class="dk-comment-row__body">
                  <div class="dk-comment-row__meta">
                    <span v-if="item.floor" class="dk-tabular dk-floor-tag">#{{ item.floor }}</span>
                    <DkButton variant="text" size="sm" @click="openAuthor(item.author.uid)">
                      {{ commentAuthorLabel(item) }} (UID {{ item.author.uid }})
                    </DkButton>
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
              <DkIconButton
                variant="tonal"
                icon="chevron-left"
                :label="t('video.common.previousPage')"
                :disabled="commentPage <= 1 || commentsQuery.isFetching.value"
                @click="commentPage = Math.max(1, commentPage - 1)"
              />
              <span class="dk-pager-num dk-tabular">#{{ commentPage }}</span>
              <DkIconButton
                variant="tonal"
                icon="chevron-right"
                :label="t('video.common.nextPage')"
                :disabled="!commentsQuery.data.value?.hasMore || commentsQuery.isFetching.value"
                @click="commentPage = commentPage + 1"
              />
            </div>
          </DkReviewPanel>

          <DkReviewPanel :busy="loadingThread">
            <template #heading>
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="trash" :size="17" />
                  <h2 class="dk-section-title">{{ t('video.patrol.directCommentTitle') }}</h2>
                </div>
              </div>
              <p class="dk-muted-copy">{{ t('video.patrol.directCommentDesc') }}</p>
            </template>
            <template #tools>
              <DkField
                v-model="directCommentIdInput"
                type="search"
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
            </template>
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
                    <DkButton variant="text" size="sm" @click="openAuthor(node.author.uid)">
                      {{ commentAuthorLabel(node) }}
                    </DkButton>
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
            <DkSkeleton
              v-else-if="loadingThread"
              variant="queue"
              :lines="3"
            />
            <DkEmptyState
              v-else icon="message-square"
              :title="t('video.patrol.threadPrompt')"
              :description="t('video.patrol.threadHint')"
            />
          </DkReviewPanel>
        </div>
      </template>

      <!-- TAB 2: Danmaku Patrol -->
      <template v-else-if="activeTab === 'danmaku'">
        <div class="dk-patrol-grid">
          <DkReviewPanel :busy="danmakuQuery.isFetching.value">
            <template #heading>
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="zap" :size="17" />
                  <h2 class="dk-section-title">{{ t('video.patrol.videoDanmakuTitle') }}</h2>
                </div>
                <DkBadge v-if="danmakuQuery.data.value" tone="neutral" size="sm" class="dk-tabular">
                  {{ formatNumber(danmakuQuery.data.value.length) }}
                </DkBadge>
              </div>
            </template>
            <template #tools>
              <div class="dk-danmaku-filters">
                <DkField
                  v-model="danmakuForm.videoRef"
                  type="search"
                  :label="t('video.patrol.videoRefLabel')"
                  :placeholder="t('video.patrol.videoRefPlaceholder')"
                  @enter="loadVideoDanmaku"
                />
                <DkField
                  v-model="danmakuForm.partId"
                  type="number"
                  :label="t('video.patrol.partIdLabel')"
                  :min="1" :max="10000" :step="1"
                  :error="!danmakuFilter.validPart ? t('video.patrol.invalidPart') : undefined"
                  @enter="loadVideoDanmaku"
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
                  :min="0" step="any"
                  :error="!danmakuFilter.validFrom ? t('video.patrol.invalidSeconds') : undefined"
                  @enter="loadVideoDanmaku"
                  placeholder="0"
                />
                <DkField
                  v-model="danmakuForm.toSeconds"
                  type="number"
                  :label="t('video.patrol.toSecLabel')"
                  :min="0" step="any"
                  :error="!danmakuFilter.validTo ? t('video.patrol.invalidSeconds') : !danmakuFilter.ordered ? t('video.patrol.invalidTimeOrder') : undefined"
                  @enter="loadVideoDanmaku"
                  placeholder="300"
                />
                <DkButton
                  variant="filled"
                  icon="search"
                  :loading="danmakuQuery.isFetching.value"
                  :disabled="!canLoadDanmaku"
                  @click="loadVideoDanmaku"
                >
                  {{ t('video.patrol.loadAction') }}
                </DkButton>
              </div>
            </template>
            <DkEmptyState
              v-if="!activeDanmakuVideoRef.trim()"
              icon="zap"
              :title="t('video.patrol.enterVideoRefTitle')"
              :description="t('video.patrol.enterVideoRefDanmakuDesc')"
            />

            <DkEmptyState
              v-else-if="danmakuQuery.isError.value" icon="alert-triangle"
              :title="t('video.patrol.loadFailed')" :action-label="t('video.common.refresh')" @action="danmakuQuery.refetch()"
            />
            <DkSkeleton
              v-else-if="danmakuQuery.isFetching.value && !danmakuQuery.data.value"
              variant="queue"
              :lines="4"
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
          </DkReviewPanel>

          <DkReviewPanel>
            <template #heading>
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="trash" :size="17" />
                  <h2 class="dk-section-title">{{ t('video.patrol.directDanmakuTitle') }}</h2>
                </div>
              </div>
              <p class="dk-muted-copy">{{ t('video.patrol.directDanmakuDesc') }}</p>
            </template>
            <template #tools>
              <DkField
                v-model="directDanmakuIdInput"
                type="search"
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
            </template>
            <DkEmptyState icon="shield-check" :title="t('video.patrol.reviewFirst')" :description="t('video.patrol.reviewFirstHint')" />
          </DkReviewPanel>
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
              <DkRadio
                v-for="preset in migrateBatchPresets"
                :key="preset"
                name="migration-batch-size"
                :value="String(preset)"
                v-model="migrateLimitInput"
                :label="formatNumber(preset)"
              />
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
              @enter="requestMigration"
            />
            <DkButton
              variant="maintenance"
              icon="play"
              :loading="migratingParts"
              :disabled="!canModerateDanmaku || parsedMigrateLimit === null"
              class="dk-lookup-btn"
              @click="requestMigration"
            >
              {{ t('video.patrol.migrateRunAction') }}
            </DkButton>
          </div>

          <div v-if="lastMigrateResult || migratingParts" class="dk-migrate-stats">
            <DkStatCard
              :label="t('video.patrol.migrateMatched')"
              :value="lastMigrateResult ? formatNumber(lastMigrateResult.matchedCount) : '—'"
              :loading="migratingParts && !lastMigrateResult"
              :refreshing="migratingParts && Boolean(lastMigrateResult)"
              icon="search"
            />
            <DkStatCard
              :label="t('video.patrol.migrateModified')"
              :value="lastMigrateResult ? formatNumber(lastMigrateResult.modifiedCount) : '—'"
              :hint="t('video.patrol.migrateSessionTotal', { total: formatNumber(cumulativeModified) })"
              :loading="migratingParts && !lastMigrateResult"
              :refreshing="migratingParts && Boolean(lastMigrateResult)"
              tone="success"
              icon="check-circle"
            />
            <DkStatCard
              :label="t('video.patrol.migrateRemaining')"
              :value="lastMigrateResult ? formatNumber(lastMigrateResult.remainingCount) : '—'"
              :loading="migratingParts && !lastMigrateResult"
              :refreshing="migratingParts && Boolean(lastMigrateResult)"
              :tone="lastMigrateResult && lastMigrateResult.remainingCount > 0 ? 'warning' : 'success'"
              icon="layers"
            />
          </div>

          <div v-if="lastMigrateResult && lastMigrateResult.remainingCount > 0" class="dk-btn-row">
            <DkButton
              variant="maintenance"
              icon="arrow-right"
              :loading="migratingParts"
              :disabled="!canModerateDanmaku || parsedMigrateLimit === null"
              @click="requestMigration"
            >
              {{ t('video.patrol.migrateNextBatch') }}
            </DkButton>
          </div>
        </DkElevatedCard>
      </template>
    </DkStageTransition>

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

    <DkConfirmDangerDialog
      v-model:open="migrationOpen"
      :title="t('video.patrol.migrateRunAction')"
      :impact-summary="t('video.patrol.migrateImpact', { limit: formatNumber(confirmedLimit) })"
      :require-reason="false"
      :loading="migratingParts"
      :confirm-label="t('video.patrol.migrateRunAction')"
      :cancel-label="t('video.common.cancel')"
      @confirm="runMigratePartsBatch"
    />

    <DkConfirmDangerDialog
      v-model:open="deleteCommentDialogOpen"
      :title="t('video.patrol.deleteCommentConfirmTitle')"
      :impact-summary="t('video.patrol.deleteCommentConfirmImpact', { preview: pendingDeleteCommentPreview, id: pendingDeleteCommentId })"
      confirm-keyword="DELETE"
      :require-reason="true"
      :reason-label="t('video.common.sessionNote')"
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
      :reason-label="t('video.common.sessionNote')"
      :reason-placeholder="t('video.patrol.deleteReasonPlaceholder')"
      :keyword-label="t('video.common.confirmKeywordLabel')"
      :confirm-label="t('video.patrol.deleteDanmakuAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingDanmaku"
      @confirm="confirmDeleteDanmaku"
    />
  </DkWorkPage>
</template>

<style scoped>

.dk-patrol-grid {
  display: grid;
  flex: 1 0 auto;
  grid-template-columns: minmax(0, 1.65fr) minmax(0, 1fr);
  gap: 16px;
  align-items: stretch;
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

.dk-lookup-controls,
.dk-danmaku-filters {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.dk-lookup-controls > *, .dk-danmaku-filters > * { min-width: 0; flex: 1 1 8.5rem; }
.dk-lookup-controls > :first-child, .dk-danmaku-filters > :first-child { flex: 2 1 12rem; }
.dk-lookup-controls > :last-child, .dk-danmaku-filters > :last-child { flex: 0 0 auto; }
.dk-section-head + .dk-muted-copy { margin-block-start: 6px; }


.dk-item-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  transition: opacity var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth);
}

.dk-item-list--stale {
  opacity: 0.6;
}

.dk-comment-row {
  align-items: flex-start;
  flex-wrap: wrap;
}

.dk-comment-row__body {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  flex: 1 1 12rem;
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
    flex: none;
    grid-template-columns: minmax(0, 1fr);
  }

  .dk-migrate-stats {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
