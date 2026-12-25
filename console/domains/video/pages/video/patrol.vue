<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkCheckbox,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkMediaThumb,
  DkSection,
  DkSelect,
  DkSkeletonKeyValue,
  DkStack,
  DkStageTransition,
  DkTabs,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  formatDanmakuTime,
  type AdminDanmakuItem,
  type CommentItem,
  type CommentThread,
  type DanmakuPool,
  type FavoriteFolderItem,
  type SubtitleTrackItem,
  type VideoCollectionItem,
} from '../../api/videoApi.ts'
import {
  useAdminCollectionsPagedQuery,
  useAdminCommentsPagedQuery,
  useAdminDanmakuPagedQuery,
  useAdminFavoritesPagedQuery,
  useAdminSubtitlesPagedQuery,
  useVideoApi,
} from '../../composables/useVideoQueries.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const route = useRoute()
const toast = useToast()
const api = useVideoApi()

const canModerateComments = computed(() => can({ allOf: ['admin.comments.moderate'] }))
const canModerateDanmaku = computed(() => can({ allOf: ['admin.danmaku.moderate'] }))
const canModerateVideos = computed(() => can({ allOf: ['admin.videos.moderate'] }))
const canModerateSubtitles = computed(() => can({ allOf: ['admin.subtitles.moderate'] }))
const canReviewModeration = computed(() => can({ allOf: ['admin.moderation.cases.review'] }))
const canAccessCurations = computed(() => canModerateVideos.value || canModerateSubtitles.value || canReviewModeration.value)
const canAccessPatrol = computed(() => canModerateComments.value || canModerateDanmaku.value || canAccessCurations.value)

function pickQueryToken(v: unknown): string {
  return (Array.isArray(v) ? String(v[0] ?? '') : v ? String(v) : '').trim()
}

const urlState = useUrlTableState({
  pageSize: 20,
  filters: {
    tab: 'comments',
    videoRef: '',
  },
})

const activeTab = computed<'comments' | 'danmaku' | 'curations'>({
  get: () => {
    const raw = urlState.state.filters.tab
    if (raw === 'danmaku' && canModerateDanmaku.value) return 'danmaku'
    if (raw === 'curations' && canAccessCurations.value) return 'curations'
    if (canModerateComments.value) return 'comments'
    if (canModerateDanmaku.value) return 'danmaku'
    return 'curations'
  },
  set: (v) => {
    urlState.state.filters.tab = v
  },
})

// ---------------------------------------------------------------------------
// 1. Global Comments Patrol State
// ---------------------------------------------------------------------------
const initialTargetRef = (urlState.state.filters.videoRef || urlState.state.q || '').trim()

const commentState = reactive({
  q: '',
  targetType: '',
  targetRef: initialTargetRef,
  authorUid: '',
  status: 'all' as 'all' | 'active' | 'tombstoned',
  page: 1,
  pageSize: 20,
})

const parsedCommentAuthorUid = computed<number | undefined>(() => {
  const raw = commentState.authorUid.trim()
  if (!/^\d+$/.test(raw)) return undefined
  const n = Number.parseInt(raw, 10)
  return Number.isSafeInteger(n) && n > 0 ? n : undefined
})

const commentsQ = useAdminCommentsPagedQuery(
  () => ({
    q: commentState.q,
    targetType: commentState.targetType,
    targetRef: commentState.targetRef,
    authorUid: parsedCommentAuthorUid.value,
    status: commentState.status,
    page: commentState.page,
    pageSize: commentState.pageSize,
  }),
  () => canModerateComments.value && activeTab.value === 'comments',
)

const selectedCommentIds = ref<string[]>([])
const selectedCommentSet = computed(() => new Set(selectedCommentIds.value))
const commentRows = computed(() => commentsQ.data.value?.items ?? [])
const allCommentsSelected = computed(
  () => commentRows.value.length > 0 && commentRows.value.every(c => selectedCommentSet.value.has(c.commentId)),
)

function toggleAllComments(checked: boolean) {
  selectedCommentIds.value = checked ? commentRows.value.map(c => c.commentId) : []
}

function toggleCommentRow(id: string, checked: boolean) {
  const next = new Set(selectedCommentIds.value)
  if (checked) next.add(id)
  else next.delete(id)
  selectedCommentIds.value = Array.from(next)
}

const commentTargetTypeOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('video.patrol.allTargetTypes') },
  { value: 'video', label: te(null, 'video') },
  { value: 'article', label: te(null, 'article') },
  { value: 'moment', label: te(null, 'moment') },
  { value: 'visual_work', label: te(null, 'visual_work') },
  { value: 'circle_post', label: te(null, 'circle_post') },
])

const commentStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('video.catalog.filterStatusAll') },
  { value: 'active', label: te(null, 'active') },
  { value: 'tombstoned', label: t('video.patrol.tombstonedBadge') },
])

const commentColumns = computed<DkTableColumn<CommentItem>[]>(() => [
  { key: 'select', label: '', width: '44px' },
  { key: 'author', label: t('video.patrol.colAuthor'), width: '160px' },
  { key: 'text', label: t('video.patrol.colContent'), minWidth: '280px' },
  { key: 'target', label: t('video.patrol.colTarget'), width: '160px' },
  { key: 'createdAt', label: t('video.patrol.colTime'), width: '150px' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '160px', align: 'right' },
])

// Thread Drawer
const threadDrawerOpen = ref(false)
const inspectedThread = ref<CommentThread | null>(null)
const loadingThread = ref(false)
let threadAbort: AbortController | undefined
onBeforeUnmount(() => threadAbort?.abort())

async function openCommentThread(commentId: string) {
  threadAbort?.abort()
  const ac = new AbortController()
  threadAbort = ac
  threadDrawerOpen.value = true
  loadingThread.value = true
  inspectedThread.value = null
  try {
    const res = await api.getCommentThread(commentId, ac.signal)
    if (!ac.signal.aborted) inspectedThread.value = res
  } catch (err) {
    if (!ac.signal.aborted) {
      reportApiErrorToast(err, t('video.patrol.threadLoadFailed'))
    }
  } finally {
    if (threadAbort === ac) loadingThread.value = false
  }
}

// Single & Batch Delete Comment
const deleteCommentDialogOpen = ref(false)
const pendingDeleteCommentId = ref('')
const pendingDeleteCommentPreview = ref('')
const deletingComment = ref(false)
const batchDeleteCommentsOpen = ref(false)

function openDeleteCommentDialog(commentId: string, previewText?: string) {
  pendingDeleteCommentId.value = commentId
  pendingDeleteCommentPreview.value = previewText || commentId
  deleteCommentDialogOpen.value = true
}

async function confirmDeleteComment() {
  const id = pendingDeleteCommentId.value.trim()
  if (!id || deletingComment.value) return
  deletingComment.value = true
  try {
    await api.deleteComment(id)
    toast.success(t('video.patrol.commentDeleteSuccess', { id }))
    deleteCommentDialogOpen.value = false
    selectedCommentIds.value = selectedCommentIds.value.filter(x => x !== id)
    if (inspectedThread.value?.focusCommentId === id) {
      threadDrawerOpen.value = false
    }
    await commentsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.commentDeleteFailed'))
  } finally {
    deletingComment.value = false
  }
}

async function confirmBatchDeleteComments() {
  if (selectedCommentIds.value.length === 0 || deletingComment.value) return
  deletingComment.value = true
  try {
    const res = await api.batchDeleteComments({ commentIds: [...selectedCommentIds.value] })
    toast.success(t('video.patrol.batchDeleteSuccess', { count: res.deletedCount }))
    batchDeleteCommentsOpen.value = false
    selectedCommentIds.value = []
    await commentsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.commentDeleteFailed'))
  } finally {
    deletingComment.value = false
  }
}

// ---------------------------------------------------------------------------
// 2. Global Danmaku Patrol State
// ---------------------------------------------------------------------------
const danmakuState = reactive({
  q: '',
  videoRef: initialTargetRef,
  authorUid: '',
  pool: '' as DanmakuPool | '',
  page: 1,
  pageSize: 20,
})

const parsedDanmakuAuthorUid = computed<number | undefined>(() => {
  const raw = danmakuState.authorUid.trim()
  if (!/^\d+$/.test(raw)) return undefined
  const n = Number.parseInt(raw, 10)
  return Number.isSafeInteger(n) && n > 0 ? n : undefined
})

const danmakuQ = useAdminDanmakuPagedQuery(
  () => ({
    q: danmakuState.q,
    videoRef: danmakuState.videoRef,
    authorUid: parsedDanmakuAuthorUid.value,
    pool: danmakuState.pool,
    page: danmakuState.page,
    pageSize: danmakuState.pageSize,
  }),
  () => canModerateDanmaku.value && activeTab.value === 'danmaku',
)

const selectedDanmakuIds = ref<string[]>([])
const selectedDanmakuSet = computed(() => new Set(selectedDanmakuIds.value))
const danmakuRows = computed(() => danmakuQ.data.value?.items ?? [])
const allDanmakuSelected = computed(
  () => danmakuRows.value.length > 0 && danmakuRows.value.every(d => selectedDanmakuSet.value.has(d.danmakuId)),
)

function toggleAllDanmaku(checked: boolean) {
  selectedDanmakuIds.value = checked ? danmakuRows.value.map(d => d.danmakuId) : []
}

function toggleDanmakuRow(id: string, checked: boolean) {
  const next = new Set(selectedDanmakuIds.value)
  if (checked) next.add(id)
  else next.delete(id)
  selectedDanmakuIds.value = Array.from(next)
}

const danmakuPoolOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('video.patrol.poolAll') },
  { value: 'standard', label: t('video.patrol.poolStandard') },
  { value: 'advanced_script', label: t('video.patrol.poolAdvanced') },
  { value: 'subtitle_protected', label: t('video.patrol.poolSubtitle') },
])

const danmakuColumns = computed<DkTableColumn<AdminDanmakuItem>[]>(() => [
  { key: 'select', label: '', width: '44px' },
  { key: 'authorUid', label: t('video.patrol.colAuthor'), width: '110px' },
  { key: 'text', label: t('video.patrol.colContent'), minWidth: '260px' },
  { key: 'position', label: t('video.patrol.colPosition'), width: '160px' },
  { key: 'pool', label: t('video.patrol.poolLabel'), width: '125px' },
  { key: 'createdAt', label: t('video.patrol.colTime'), width: '150px' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '100px', align: 'right' },
])

const deleteDanmakuDialogOpen = ref(false)
const pendingDeleteDanmakuId = ref('')
const pendingDeleteDanmakuPreview = ref('')
const deletingDanmaku = ref(false)
const batchDeleteDanmakuOpen = ref(false)

function openDeleteDanmakuDialog(danmakuId: string, previewText?: string) {
  pendingDeleteDanmakuId.value = danmakuId
  pendingDeleteDanmakuPreview.value = previewText || danmakuId
  deleteDanmakuDialogOpen.value = true
}

async function confirmDeleteDanmaku() {
  const id = pendingDeleteDanmakuId.value.trim()
  if (!id || deletingDanmaku.value) return
  deletingDanmaku.value = true
  try {
    await api.deleteDanmaku(id)
    toast.success(t('video.patrol.danmakuDeleteSuccess', { id }))
    deleteDanmakuDialogOpen.value = false
    selectedDanmakuIds.value = selectedDanmakuIds.value.filter(x => x !== id)
    await danmakuQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.danmakuDeleteFailed'))
  } finally {
    deletingDanmaku.value = false
  }
}

async function confirmBatchDeleteDanmaku() {
  if (selectedDanmakuIds.value.length === 0 || deletingDanmaku.value) return
  deletingDanmaku.value = true
  try {
    const res = await api.batchDeleteDanmaku({ danmakuIds: [...selectedDanmakuIds.value] })
    toast.success(t('video.patrol.batchDeleteSuccess', { count: res.affectedCount }))
    batchDeleteDanmakuOpen.value = false
    selectedDanmakuIds.value = []
    await danmakuQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.danmakuDeleteFailed'))
  } finally {
    deletingDanmaku.value = false
  }
}

// ---------------------------------------------------------------------------
// 3. Curations Patrol: Collections, Subtitles & Public Favorites
// ---------------------------------------------------------------------------
const curationKind = ref<'collections' | 'subtitles' | 'favorites'>(
  canModerateVideos.value ? 'collections' : canModerateSubtitles.value ? 'subtitles' : 'favorites',
)

const curationTabs = computed<DkTabItem[]>(() => [
  ...(canModerateVideos.value ? [{ id: 'collections', label: t('video.patrol.subCollections'), icon: 'layers' }] : []),
  ...(canModerateSubtitles.value ? [{ id: 'subtitles', label: t('video.patrol.subSubtitles'), icon: 'file-text' }] : []),
  ...(canReviewModeration.value ? [{ id: 'favorites', label: t('video.patrol.subFavorites'), icon: 'bookmark' }] : []),
])

const collectionsState = reactive({ q: '', visibility: 'all' as 'all' | 'public' | 'private', page: 1, pageSize: 20 })
const collectionsQ = useAdminCollectionsPagedQuery(
  () => ({
    q: collectionsState.q,
    visibility: collectionsState.visibility,
    page: collectionsState.page,
    pageSize: collectionsState.pageSize,
  }),
  () => canModerateVideos.value && activeTab.value === 'curations' && curationKind.value === 'collections',
)

const subtitlesState = reactive({ q: '', videoRef: initialTargetRef, source: '' as '' | 'creator' | 'crowd' | 'asr', page: 1, pageSize: 20 })
const subtitlesQ = useAdminSubtitlesPagedQuery(
  () => ({
    q: subtitlesState.q,
    videoRef: subtitlesState.videoRef,
    source: subtitlesState.source,
    page: subtitlesState.page,
    pageSize: subtitlesState.pageSize,
  }),
  () => canModerateSubtitles.value && activeTab.value === 'curations' && curationKind.value === 'subtitles',
)

const favoritesState = reactive({ q: '', visibility: 'public' as 'all' | 'public' | 'private', page: 1, pageSize: 20 })
const favoritesQ = useAdminFavoritesPagedQuery(
  () => ({
    q: favoritesState.q,
    visibility: favoritesState.visibility,
    page: favoritesState.page,
    pageSize: favoritesState.pageSize,
  }),
  () => canReviewModeration.value && activeTab.value === 'curations' && curationKind.value === 'favorites',
)

const visibilitySimpleOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('video.catalog.filterVisibilityAll') },
  { value: 'public', label: te(null, 'public') },
  { value: 'private', label: te(null, 'private') },
])

const subtitleSourceOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('video.patrol.allSources') },
  { value: 'creator', label: te(null, 'creator') },
  { value: 'crowd', label: te(null, 'crowd') },
  { value: 'asr', label: te(null, 'asr') },
])

const collectionColumns = computed<DkTableColumn<VideoCollectionItem>[]>(() => [
  { key: 'title', label: t('video.patrol.colTitle'), minWidth: '220px' },
  { key: 'owner', label: t('video.patrol.colAuthor'), width: '130px' },
  { key: 'kind', label: t('video.patrol.colKind'), width: '110px' },
  { key: 'visibility', label: t('video.catalog.colVisibility'), width: '110px' },
  { key: 'subscriberCount', label: t('video.tags.subscribersLabel'), width: '100px', align: 'right' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '110px', align: 'right' },
])

const subtitleColumns = computed<DkTableColumn<SubtitleTrackItem>[]>(() => [
  { key: 'label', label: t('video.patrol.colTitle'), minWidth: '200px' },
  { key: 'videoUuid', label: t('video.patrol.colTarget'), width: '190px' },
  { key: 'source', label: t('video.patrol.colSource'), width: '110px' },
  { key: 'cueCount', label: t('video.patrol.colCues'), width: '90px', align: 'right' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '140px', align: 'right' },
])

const favoriteColumns = computed<DkTableColumn<FavoriteFolderItem>[]>(() => [
  { key: 'title', label: t('video.patrol.colTitle'), minWidth: '220px' },
  { key: 'ownerUid', label: t('video.patrol.colAuthor'), width: '110px' },
  { key: 'visibility', label: t('video.catalog.colVisibility'), width: '110px' },
  { key: 'subscriberCount', label: t('video.tags.subscribersLabel'), width: '100px', align: 'right' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '210px', align: 'right' },
])

const deleteCollectionTarget = ref<VideoCollectionItem | null>(null)
const deleteCollectionOpen = ref(false)
const deletingCollection = ref(false)

async function confirmDeleteCollection() {
  if (!deleteCollectionTarget.value || deletingCollection.value) return
  deletingCollection.value = true
  try {
    await api.deleteAdminCollection(deleteCollectionTarget.value.collectionId)
    toast.success(t('video.patrol.collectionDeleted'))
    deleteCollectionOpen.value = false
    deleteCollectionTarget.value = null
    await collectionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.collectionDeleteFailed'))
  } finally {
    deletingCollection.value = false
  }
}

const deleteSubtitleTarget = ref<SubtitleTrackItem | null>(null)
const deleteSubtitleOpen = ref(false)
const deletingSubtitle = ref(false)

async function confirmDeleteSubtitle() {
  if (!deleteSubtitleTarget.value || deletingSubtitle.value) return
  deletingSubtitle.value = true
  try {
    await api.deleteSubtitleTrack(deleteSubtitleTarget.value.videoUuid, deleteSubtitleTarget.value.subtitleId)
    toast.success(t('video.patrol.subtitleDeleted'))
    deleteSubtitleOpen.value = false
    deleteSubtitleTarget.value = null
    await subtitlesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.subtitleDeleteFailed'))
  } finally {
    deletingSubtitle.value = false
  }
}

const mutatingFavoriteId = ref<number | null>(null)

async function forceFavoritePrivate(folder: FavoriteFolderItem) {
  mutatingFavoriteId.value = folder.favoriteId
  try {
    await api.updateAdminFavorite(folder.favoriteId, { visibility: 'private' })
    toast.success(t('video.patrol.favoriteUpdated'))
    await favoritesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.favoriteUpdateFailed'))
  } finally {
    mutatingFavoriteId.value = null
  }
}

async function clearFavoriteCover(folder: FavoriteFolderItem) {
  mutatingFavoriteId.value = folder.favoriteId
  try {
    await api.updateAdminFavorite(folder.favoriteId, { clearCover: true })
    toast.success(t('video.patrol.favoriteUpdated'))
    await favoritesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.patrol.favoriteUpdateFailed'))
  } finally {
    mutatingFavoriteId.value = null
  }
}

const patrolTabs = computed<DkTabItem[]>(() => [
  ...(canModerateComments.value ? [{ id: 'comments', label: t('video.patrol.tabComments'), icon: 'message-square', badge: commentsQ.data.value?.total }] : []),
  ...(canModerateDanmaku.value ? [{ id: 'danmaku', label: t('video.patrol.tabDanmaku'), icon: 'zap', badge: danmakuQ.data.value?.total }] : []),
  ...(canAccessCurations.value ? [{ id: 'curations', label: t('video.patrol.tabCurations'), icon: 'layers' }] : []),
])

watch(
  () => [route.query.videoRef, route.query.q] as const,
  ([rawVideoRef, rawQ]) => {
    const token = pickQueryToken(rawVideoRef) || pickQueryToken(rawQ)
    if (token) {
      commentState.targetRef = token
      danmakuState.videoRef = token
      subtitlesState.videoRef = token
    }
  },
  { immediate: true },
)

function openAuthor(uid?: number) {
  if (!uid || uid <= 0) return
  void navigateToEntity({ kind: 'account', uid })
}

function commentAuthorLabel(item: CommentItem): string {
  return item.author.nickname || item.author.username || `UID ${item.author.uid}`
}

function danmakuColorStyle(item: AdminDanmakuItem): string {
  return /^#[0-9a-f]{6}$/i.test(item.color)
    ? item.color
    : 'var(--dk-sidebar-muted, var(--md-sys-color-on-surface-variant))'
}

function resetCommentFilters() {
  commentState.q = ''
  commentState.targetType = ''
  commentState.targetRef = ''
  commentState.authorUid = ''
  commentState.status = 'all'
  commentState.page = 1
}

function resetDanmakuFilters() {
  danmakuState.q = ''
  danmakuState.videoRef = ''
  danmakuState.authorUid = ''
  danmakuState.pool = ''
  danmakuState.page = 1
}
</script>

<template>
  <DkWorkPage class="dk-patrol-page" :title="t('video.patrol.title')" :description="t('video.patrol.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="patrolTabs" :label="t('video.patrol.title')" />
    </template>

    <DkElevatedCard v-if="!canAccessPatrol" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('video.common.noPermission')"
        :description="t('video.patrol.noPermissionDesc')"
      />
    </DkElevatedCard>

    <DkStageTransition v-else :stage-key="activeTab" :order="patrolTabs.map(tab => tab.id)">
      <!-- TAB 1: Global Comments Patrol Stream -->
      <template v-if="activeTab === 'comments'">
        <DkDataTable
          :rows="commentRows"
          :columns="commentColumns"
          row-key="commentId"
          :failed="commentsQ.isError.value"
          :loading="commentsQ.isFetching.value"
          :stale="commentsQ.isPlaceholderData.value"
          :page="commentState.page"
          :page-size="commentState.pageSize"
          :page-meta="commentsQ.data.value ? {
            page: commentsQ.data.value.page,
            pageSize: commentsQ.data.value.pageSize,
            total: commentsQ.data.value.total,
            hasMore: commentsQ.data.value.hasMore,
          } : null"
          :empty-title="t('video.patrol.commentsEmpty')"
          @retry="commentsQ.refetch()"
          @update:page="p => { commentState.page = p; selectedCommentIds = [] }"
          @update:page-size="s => { commentState.pageSize = s; commentState.page = 1; selectedCommentIds = [] }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="commentState.q"
              :search-placeholder="t('video.patrol.commentSearchPlaceholder')"
              :show-reset="Boolean(commentState.q || commentState.targetType || commentState.targetRef || commentState.authorUid || commentState.status !== 'all')"
              :loading="commentsQ.isFetching.value"
              :reset-label="t('video.common.reset')"
              :refresh-label="t('video.common.refresh')"
              @reset="resetCommentFilters"
              @refresh="commentsQ.refetch()"
            >
              <DkSelect
                v-model="commentState.targetType"
                :options="commentTargetTypeOptions"
                @update:model-value="commentState.page = 1"
              />
              <DkField
                v-model="commentState.targetRef"
                :placeholder="t('video.patrol.videoRefPlaceholder')"
                @enter="commentState.page = 1"
              />
              <DkField
                v-model="commentState.authorUid"
                type="number"
                :placeholder="t('video.catalog.authorUidPlaceholder')"
                @enter="commentState.page = 1"
              />
              <DkSelect
                v-model="commentState.status"
                :options="commentStatusOptions"
                @update:model-value="commentState.page = 1"
              />
              <template #actions>
                <DkStack direction="row" gap="sm" align="center">
                  <DkCheckbox
                    v-if="commentRows.length > 0"
                    :model-value="allCommentsSelected"
                    :indeterminate="selectedCommentIds.length > 0 && !allCommentsSelected"
                    :label="t('video.pending.selectPage')"
                    @update:model-value="toggleAllComments"
                  />
                  <DkButton
                    v-if="selectedCommentIds.length > 0"
                    variant="danger"
                    size="sm"
                    icon="trash"
                    @click="batchDeleteCommentsOpen = true"
                  >
                    {{ t('video.patrol.batchDeleteBtn', { count: selectedCommentIds.length }) }}
                  </DkButton>
                </DkStack>
              </template>
            </DkFilterBar>
          </template>

          <template #cell-select="{ row }">
            <DkCheckbox
              :model-value="selectedCommentSet.has(row.commentId)"
              :label="row.commentId"
              hide-label
              @update:model-value="checked => toggleCommentRow(row.commentId, checked)"
            />
          </template>

          <template #cell-author="{ row }">
            <DkButton variant="text" size="sm" @click.stop="openAuthor(row.author.uid)">
              {{ commentAuthorLabel(row) }} (#{{ row.author.uid }})
            </DkButton>
          </template>

          <template #cell-text="{ row }">
            <DkStack gap="xs">
              <DkStack direction="row" gap="xs" align="center" wrap>
                <DkBadge v-if="row.pinned" tone="primary" size="sm">{{ t('video.patrol.pinnedBadge') }}</DkBadge>
                <DkBadge v-if="row.tombstoned" tone="warning" size="sm">{{ t('video.patrol.tombstonedBadge') }}</DkBadge>
                <DkBadge v-if="row.replyCount" tone="neutral" size="sm" class="dk-tabular">
                  {{ t('video.patrol.repliesCount', { count: row.replyCount }) }}
                </DkBadge>
              </DkStack>
              <DkText as="p" variant="body" class="dk-comment-row__text">{{ row.text || '—' }}</DkText>
            </DkStack>
          </template>

          <template #cell-target="{ row }">
            <DkText as="code" variant="mono" tone="muted" truncate>
              {{ [row.targetType || 'video', row.targetId || row.videoUuid].filter(Boolean).join(':') }}
            </DkText>
          </template>

          <template #cell-createdAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
          </template>

          <template #cell-actions="{ row }">
            <DkStack direction="row" gap="xs" justify="end" @click.stop>
              <DkButton variant="text" size="sm" icon="eye" @click="openCommentThread(row.commentId)">
                {{ t('video.patrol.threadBtn') }}
              </DkButton>
              <DkButton
                v-if="!row.tombstoned"
                variant="danger"
                size="sm"
                icon="trash"
                @click="openDeleteCommentDialog(row.commentId, row.text)"
              >
                {{ t('video.common.delete') }}
              </DkButton>
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Global Danmaku Patrol Stream (with authorUid) -->
      <template v-else-if="activeTab === 'danmaku'">
        <DkDataTable
          :rows="danmakuRows"
          :columns="danmakuColumns"
          row-key="danmakuId"
          :failed="danmakuQ.isError.value"
          :loading="danmakuQ.isFetching.value"
          :stale="danmakuQ.isPlaceholderData.value"
          :page="danmakuState.page"
          :page-size="danmakuState.pageSize"
          :page-meta="danmakuQ.data.value ? {
            page: danmakuQ.data.value.page,
            pageSize: danmakuQ.data.value.pageSize,
            total: danmakuQ.data.value.total,
            hasMore: danmakuQ.data.value.hasMore,
          } : null"
          :empty-title="t('video.patrol.danmakuEmpty')"
          @retry="danmakuQ.refetch()"
          @update:page="p => { danmakuState.page = p; selectedDanmakuIds = [] }"
          @update:page-size="s => { danmakuState.pageSize = s; danmakuState.page = 1; selectedDanmakuIds = [] }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="danmakuState.q"
              :search-placeholder="t('video.patrol.danmakuSearchPlaceholder')"
              :show-reset="Boolean(danmakuState.q || danmakuState.videoRef || danmakuState.authorUid || danmakuState.pool)"
              :loading="danmakuQ.isFetching.value"
              :reset-label="t('video.common.reset')"
              :refresh-label="t('video.common.refresh')"
              @reset="resetDanmakuFilters"
              @refresh="danmakuQ.refetch()"
            >
              <DkField
                v-model="danmakuState.videoRef"
                :placeholder="t('video.patrol.videoRefPlaceholder')"
                @enter="danmakuState.page = 1"
              />
              <DkField
                v-model="danmakuState.authorUid"
                type="number"
                :placeholder="t('video.catalog.authorUidPlaceholder')"
                @enter="danmakuState.page = 1"
              />
              <DkSelect
                v-model="danmakuState.pool"
                :options="danmakuPoolOptions"
                @update:model-value="danmakuState.page = 1"
              />
              <template #actions>
                <DkStack direction="row" gap="sm" align="center">
                  <DkCheckbox
                    v-if="danmakuRows.length > 0"
                    :model-value="allDanmakuSelected"
                    :indeterminate="selectedDanmakuIds.length > 0 && !allDanmakuSelected"
                    :label="t('video.pending.selectPage')"
                    @update:model-value="toggleAllDanmaku"
                  />
                  <DkButton
                    v-if="selectedDanmakuIds.length > 0"
                    variant="danger"
                    size="sm"
                    icon="trash"
                    @click="batchDeleteDanmakuOpen = true"
                  >
                    {{ t('video.patrol.batchDeleteBtn', { count: selectedDanmakuIds.length }) }}
                  </DkButton>
                </DkStack>
              </template>
            </DkFilterBar>
          </template>

          <template #cell-select="{ row }">
            <DkCheckbox
              :model-value="selectedDanmakuSet.has(row.danmakuId)"
              :label="row.danmakuId"
              hide-label
              @update:model-value="checked => toggleDanmakuRow(row.danmakuId, checked)"
            />
          </template>

          <template #cell-authorUid="{ row }">
            <DkButton variant="text" size="sm" @click.stop="openAuthor(row.authorUid)">
              UID #{{ row.authorUid }}
            </DkButton>
          </template>

          <template #cell-text="{ row }">
            <DkStack direction="row" gap="xs" align="center">
              <span class="dk-color-dot" :style="{ backgroundColor: danmakuColorStyle(row) }" />
              <DkText as="p" variant="body" class="dk-comment-row__text">{{ row.text }}</DkText>
            </DkStack>
          </template>

          <template #cell-position="{ row }">
            <DkCellMeta
              :primary="`P${row.partId} · ${formatDanmakuTime(row.timeSeconds)}`"
              :secondary="row.videoId ? `av${row.videoId}` : (row.videoUuid || '—')"
              tabular
            />
          </template>

          <template #cell-pool="{ row }">
            <DkStack direction="row" gap="xs" wrap>
              <DkBadge tone="neutral" size="sm">{{ te(null, row.mode) }}</DkBadge>
              <DkBadge :tone="row.pool === 'standard' ? 'neutral' : 'info'" size="sm">{{ te(null, row.pool) }}</DkBadge>
            </DkStack>
          </template>

          <template #cell-createdAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
          </template>

          <template #cell-actions="{ row }">
            <DkButton
              variant="danger"
              size="sm"
              icon="trash"
              @click.stop="openDeleteDanmakuDialog(row.danmakuId, row.text)"
            >
              {{ t('video.common.delete') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 3: Collections, Subtitles & Public Favorites Patrol -->
      <template v-else>
        <DkStack gap="md">
          <DkTabs v-model="curationKind" :items="curationTabs" :label="t('video.patrol.tabCurations')" />

          <DkDataTable
            v-if="curationKind === 'collections'"
            :rows="collectionsQ.data.value?.items ?? []"
            :columns="collectionColumns"
            row-key="collectionId"
            :failed="collectionsQ.isError.value"
            :loading="collectionsQ.isFetching.value"
            :stale="collectionsQ.isPlaceholderData.value"
            :page="collectionsState.page"
            :page-size="collectionsState.pageSize"
            :page-meta="collectionsQ.data.value ? {
              page: collectionsQ.data.value.page,
              pageSize: collectionsQ.data.value.pageSize,
              total: collectionsQ.data.value.total,
              hasMore: collectionsQ.data.value.hasMore,
            } : null"
            :empty-title="t('video.patrol.collectionsEmpty')"
            @retry="collectionsQ.refetch()"
            @update:page="p => { collectionsState.page = p }"
            @update:page-size="s => { collectionsState.pageSize = s; collectionsState.page = 1 }"
          >
            <template #toolbar>
              <DkFilterBar
                v-model:search="collectionsState.q"
                :search-placeholder="t('video.patrol.collectionsSearchPlaceholder')"
                :show-reset="Boolean(collectionsState.q || collectionsState.visibility !== 'all')"
                :loading="collectionsQ.isFetching.value"
                :reset-label="t('video.common.reset')"
                :refresh-label="t('video.common.refresh')"
                @reset="() => { collectionsState.q = ''; collectionsState.visibility = 'all'; collectionsState.page = 1 }"
                @refresh="collectionsQ.refetch()"
              >
                <DkSelect
                  v-model="collectionsState.visibility"
                  :options="visibilitySimpleOptions"
                  @update:model-value="collectionsState.page = 1"
                />
              </DkFilterBar>
            </template>
            <template #cell-title="{ row }">
              <DkCellMeta :primary="row.title" :secondary="row.description || row.collectionId">
                <template v-if="row.cover" #leading>
                  <DkMediaThumb :src="row.cover" :alt="row.title" :width="64" :height="40" rounded="sm" />
                </template>
              </DkCellMeta>
            </template>
            <template #cell-owner="{ row }">
              <DkButton variant="text" size="sm" @click.stop="openAuthor(row.owner.uid)">
                {{ row.owner.nickname || row.owner.username || `UID ${row.owner.uid}` }}
              </DkButton>
            </template>
            <template #cell-kind="{ row }">
              <DkBadge tone="info" size="sm">{{ te(null, row.kind) }}</DkBadge>
            </template>
            <template #cell-visibility="{ row }">
              <DkBadge :tone="row.visibility === 'public' ? 'success' : 'neutral'" size="sm">
                {{ te(null, row.visibility) }}
              </DkBadge>
            </template>
            <template #cell-subscriberCount="{ row }">
              <DkText variant="body" tabular>{{ formatNumber(row.subscriberCount) }}</DkText>
            </template>
            <template #cell-actions="{ row }">
              <DkButton
                variant="danger"
                size="sm"
                icon="trash"
                @click.stop="deleteCollectionTarget = row; deleteCollectionOpen = true"
              >
                {{ t('video.common.delete') }}
              </DkButton>
            </template>
          </DkDataTable>

          <DkDataTable
            v-else-if="curationKind === 'subtitles'"
            :rows="subtitlesQ.data.value?.items ?? []"
            :columns="subtitleColumns"
            row-key="subtitleId"
            :failed="subtitlesQ.isError.value"
            :loading="subtitlesQ.isFetching.value"
            :stale="subtitlesQ.isPlaceholderData.value"
            :page="subtitlesState.page"
            :page-size="subtitlesState.pageSize"
            :page-meta="subtitlesQ.data.value ? {
              page: subtitlesQ.data.value.page,
              pageSize: subtitlesQ.data.value.pageSize,
              total: subtitlesQ.data.value.total,
              hasMore: subtitlesQ.data.value.hasMore,
            } : null"
            :empty-title="t('video.patrol.subtitlesEmpty')"
            @retry="subtitlesQ.refetch()"
            @update:page="p => { subtitlesState.page = p }"
            @update:page-size="s => { subtitlesState.pageSize = s; subtitlesState.page = 1 }"
          >
            <template #toolbar>
              <DkFilterBar
                v-model:search="subtitlesState.q"
                :search-placeholder="t('video.patrol.subtitlesSearchPlaceholder')"
                :show-reset="Boolean(subtitlesState.q || subtitlesState.videoRef || subtitlesState.source)"
                :loading="subtitlesQ.isFetching.value"
                :reset-label="t('video.common.reset')"
                :refresh-label="t('video.common.refresh')"
                @reset="() => { subtitlesState.q = ''; subtitlesState.videoRef = ''; subtitlesState.source = ''; subtitlesState.page = 1 }"
                @refresh="subtitlesQ.refetch()"
              >
                <DkField
                  v-model="subtitlesState.videoRef"
                  :placeholder="t('video.patrol.videoRefPlaceholder')"
                  @enter="subtitlesState.page = 1"
                />
                <DkSelect
                  v-model="subtitlesState.source"
                  :options="subtitleSourceOptions"
                  @update:model-value="subtitlesState.page = 1"
                />
              </DkFilterBar>
            </template>
            <template #cell-label="{ row }">
              <DkCellMeta :primary="`${row.label} (${row.language})`" :secondary="`P${row.partId} · ${row.format}`" tabular />
            </template>
            <template #cell-videoUuid="{ row }">
              <DkText as="code" variant="mono" tone="muted" truncate>{{ row.videoUuid }}</DkText>
            </template>
            <template #cell-source="{ row }">
              <DkBadge tone="info" size="sm">{{ te(null, row.source) }}</DkBadge>
            </template>
            <template #cell-cueCount="{ row }">
              <DkText variant="body" tabular>{{ formatNumber(row.cueCount) }}</DkText>
            </template>
            <template #cell-actions="{ row }">
              <DkStack direction="row" gap="xs" justify="end" @click.stop>
                <DkButton
                  v-if="row.vttUrl"
                  variant="text"
                  size="sm"
                  icon="external-link"
                  :href="row.vttUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                >
                  VTT
                </DkButton>
                <DkButton
                  variant="danger"
                  size="sm"
                  icon="trash"
                  @click="deleteSubtitleTarget = row; deleteSubtitleOpen = true"
                >
                  {{ t('video.common.delete') }}
                </DkButton>
              </DkStack>
            </template>
          </DkDataTable>

          <DkDataTable
            v-else
            :rows="favoritesQ.data.value?.items ?? []"
            :columns="favoriteColumns"
            row-key="favoriteId"
            :failed="favoritesQ.isError.value"
            :loading="favoritesQ.isFetching.value"
            :stale="favoritesQ.isPlaceholderData.value"
            :page="favoritesState.page"
            :page-size="favoritesState.pageSize"
            :page-meta="favoritesQ.data.value ? {
              page: favoritesQ.data.value.page,
              pageSize: favoritesQ.data.value.pageSize,
              total: favoritesQ.data.value.total,
              hasMore: favoritesQ.data.value.hasMore,
            } : null"
            :empty-title="t('video.patrol.favoritesEmpty')"
            @retry="favoritesQ.refetch()"
            @update:page="p => { favoritesState.page = p }"
            @update:page-size="s => { favoritesState.pageSize = s; favoritesState.page = 1 }"
          >
            <template #toolbar>
              <DkFilterBar
                v-model:search="favoritesState.q"
                :search-placeholder="t('video.patrol.favoritesSearchPlaceholder')"
                :show-reset="Boolean(favoritesState.q || favoritesState.visibility !== 'public')"
                :loading="favoritesQ.isFetching.value"
                :reset-label="t('video.common.reset')"
                :refresh-label="t('video.common.refresh')"
                @reset="() => { favoritesState.q = ''; favoritesState.visibility = 'public'; favoritesState.page = 1 }"
                @refresh="favoritesQ.refetch()"
              >
                <DkSelect
                  v-model="favoritesState.visibility"
                  :options="visibilitySimpleOptions"
                  @update:model-value="favoritesState.page = 1"
                />
              </DkFilterBar>
            </template>
            <template #cell-title="{ row }">
              <DkCellMeta :primary="row.title" :secondary="row.description || `#${row.favoriteId}`">
                <template v-if="row.cover" #leading>
                  <DkMediaThumb :src="row.cover" :alt="row.title" :width="60" :height="40" rounded="sm" />
                </template>
              </DkCellMeta>
            </template>
            <template #cell-ownerUid="{ row }">
              <DkButton variant="text" size="sm" @click.stop="openAuthor(row.ownerUid)">
                UID #{{ row.ownerUid }}
              </DkButton>
            </template>
            <template #cell-visibility="{ row }">
              <DkBadge :tone="row.visibility === 'public' ? 'success' : 'neutral'" size="sm">
                {{ te(null, row.visibility) }}
              </DkBadge>
            </template>
            <template #cell-subscriberCount="{ row }">
              <DkText variant="body" tabular>{{ formatNumber(row.subscriberCount ?? 0) }}</DkText>
            </template>
            <template #cell-actions="{ row }">
              <DkStack direction="row" gap="xs" justify="end" @click.stop>
                <DkButton
                  v-if="row.visibility === 'public'"
                  variant="warning"
                  size="sm"
                  icon="lock"
                  :loading="mutatingFavoriteId === row.favoriteId"
                  @click="forceFavoritePrivate(row)"
                >
                  {{ t('video.patrol.forcePrivateAction') }}
                </DkButton>
                <DkButton
                  v-if="row.cover"
                  variant="tonal"
                  size="sm"
                  icon="x"
                  :loading="mutatingFavoriteId === row.favoriteId"
                  @click="clearFavoriteCover(row)"
                >
                  {{ t('video.patrol.clearCoverAction') }}
                </DkButton>
              </DkStack>
            </template>
          </DkDataTable>
        </DkStack>
      </template>
    </DkStageTransition>

    <!-- Thread Context Drawer -->
    <DkDrawer
      v-model:open="threadDrawerOpen"
      :title="t('video.patrol.threadChainTitle', { count: inspectedThread?.comments.length ?? 0 })"
      :subtitle="inspectedThread?.focusCommentId"
      width="lg"
    >
      <DkSkeletonKeyValue v-if="loadingThread" :items="4" :columns="1" />
      <DkStack v-else-if="inspectedThread" gap="sm">
        <DkTonalRow
          v-for="node in inspectedThread.comments"
          :key="node.commentId"
          :class="{ 'dk-row--focus': node.commentId === inspectedThread.focusCommentId }"
        >
          <div class="dk-comment-row__body">
            <DkStack direction="row" gap="xs" align="center" wrap>
              <DkButton variant="text" size="sm" @click="openAuthor(node.author.uid)">
                {{ commentAuthorLabel(node) }} (#{{ node.author.uid }})
              </DkButton>
              <DkBadge v-if="node.commentId === inspectedThread.focusCommentId" tone="primary" size="sm">
                {{ t('video.patrol.focusBadge') }}
              </DkBadge>
              <DkBadge v-if="node.tombstoned" tone="warning" size="sm">
                {{ t('video.patrol.tombstonedBadge') }}
              </DkBadge>
              <DkText v-if="node.createdAt" variant="caption" tone="muted">{{ formatDateTime(node.createdAt) }}</DkText>
            </DkStack>
            <DkText as="p" variant="body" class="dk-comment-row__text">{{ node.text || '—' }}</DkText>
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
      </DkStack>
    </DkDrawer>

    <!-- Comment Delete Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deleteCommentDialogOpen"
      :title="t('video.patrol.deleteCommentConfirmTitle')"
      :impact-summary="t('video.patrol.deleteCommentConfirmImpact', { preview: pendingDeleteCommentPreview, id: pendingDeleteCommentId })"
      :require-reason="false"
      :confirm-label="t('video.patrol.deleteCommentAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingComment"
      @confirm="confirmDeleteComment"
    />

    <!-- Batch Delete Comments Confirm -->
    <DkConfirmDangerDialog
      v-model:open="batchDeleteCommentsOpen"
      :title="t('video.patrol.batchDeleteCommentsTitle')"
      :impact-summary="t('video.patrol.batchDeleteCommentsImpact', { count: selectedCommentIds.length })"
      :require-reason="false"
      :confirm-label="t('video.common.delete')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingComment"
      @confirm="confirmBatchDeleteComments"
    />

    <!-- Danmaku Delete Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deleteDanmakuDialogOpen"
      :title="t('video.patrol.deleteDanmakuConfirmTitle')"
      :impact-summary="t('video.patrol.deleteDanmakuConfirmImpact', { preview: pendingDeleteDanmakuPreview, id: pendingDeleteDanmakuId })"
      :require-reason="false"
      :confirm-label="t('video.patrol.deleteDanmakuAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingDanmaku"
      @confirm="confirmDeleteDanmaku"
    />

    <!-- Batch Delete Danmaku Confirm -->
    <DkConfirmDangerDialog
      v-model:open="batchDeleteDanmakuOpen"
      :title="t('video.patrol.batchDeleteDanmakuTitle')"
      :impact-summary="t('video.patrol.batchDeleteDanmakuImpact', { count: selectedDanmakuIds.length })"
      :require-reason="false"
      :confirm-label="t('video.common.delete')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingDanmaku"
      @confirm="confirmBatchDeleteDanmaku"
    />

    <!-- Collection Delete Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deleteCollectionOpen"
      :title="t('video.patrol.deleteCollectionTitle')"
      :impact-summary="deleteCollectionTarget ? t('video.patrol.deleteCollectionImpact', { title: deleteCollectionTarget.title }) : ''"
      :require-reason="false"
      :confirm-label="t('video.common.delete')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingCollection"
      @confirm="confirmDeleteCollection"
    />

    <!-- Subtitle Delete Confirm -->
    <DkConfirmDangerDialog
      v-model:open="deleteSubtitleOpen"
      :title="t('video.patrol.deleteSubtitleTitle')"
      :impact-summary="deleteSubtitleTarget ? t('video.patrol.deleteSubtitleImpact', { label: deleteSubtitleTarget.label, lang: deleteSubtitleTarget.language }) : ''"
      :require-reason="false"
      :confirm-label="t('video.common.delete')"
      :cancel-label="t('video.common.cancel')"
      :loading="deletingSubtitle"
      @confirm="confirmDeleteSubtitle"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-comment-row__body {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
  flex: 1 1 12rem;
}

.dk-comment-row__text {
  white-space: pre-wrap;
  word-break: break-word;
}

.dk-row--focus {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 50%, var(--dk-surface-card));
}

.dk-color-dot {
  width: 11px;
  height: 11px;
  border-radius: 50%;
  flex-shrink: 0;
}
</style>
