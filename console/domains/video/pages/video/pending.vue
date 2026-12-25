<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { isWorkspaceShortcut, useEntityNavigator } from '~/platform/shell'
import {
  DkWorkPage,
  DkBadge,
  DkBanner,
  DkButton,
  DkCellMeta,
  DkCheckbox,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkQueryError,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkMasterDetailLayout,
  DkMediaThumb,
  DkMeter,
  DkPagination,
  DkQueueItem,
  DkRefreshVeil,
  DkSection,
  DkSelect,
  DkSkeleton,
  DkSkeletonForm,
  DkSkeletonKeyValue,
  DkSkeletonSplitView,
  DkStack,
  DkStageTransition,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  disposeMediaElement,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  formatVideoDuration,
  type AdminUpdateVideoRequest,
  type TranscodeJobItem,
  type TranscodeJobStatus,
  type VideoAgeRating,
  type VideoCommentPolicyMode,
  type VideoFormat,
  type VideoItem,
  type VideoStatus,
  type VideoVisibility,
} from '../../api/videoApi.ts'
import VideoPreviewPlayer, { type VideoPreviewLabels } from '../../components/VideoPreviewPlayer.vue'
import {
  useAdminTranscodeJobsPagedQuery,
  useAdminVideosPagedQuery,
  usePendingVideosPagedQuery,
  useVideoApi,
} from '../../composables/useVideoQueries.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const router = useRouter()
const toast = useToast()
const api = useVideoApi()

const canModerateVideos = computed(() => can({ allOf: ['admin.videos.moderate'] }))

const table = useUrlTableState({
  pageSize: 20,
  filters: {
    tab: 'queue',
    format: '',
    ageRating: '',
  },
})

const activeTab = computed<'queue' | 'catalog' | 'transcode'>({
  get: () => {
    const raw = table.state.filters.tab
    if (raw === 'catalog' || raw === 'archive') return 'catalog'
    if (raw === 'transcode') return 'transcode'
    return 'queue'
  },
  set: (v) => {
    table.state.filters.tab = v
  },
})

const hasQueueClientFilter = computed(() =>
  Boolean(table.state.q.trim() || table.state.filters.format || table.state.filters.ageRating),
)

const pendingQuery = usePendingVideosPagedQuery({
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: () => canModerateVideos.value && !hasQueueClientFilter.value,
})

const PENDING_SCAN_PAGE_SIZE = 100
const PENDING_SCAN_MAX_PAGES = 5

const pendingFilteredScanQ = useQuery({
  queryKey: ['video', 'pending', 'scan', () => table.state.q.trim(), () => table.state.filters.format, () => table.state.filters.ageRating],
  enabled: () => canModerateVideos.value && hasQueueClientFilter.value,
  queryFn: async ({ signal }) => {
    const collected: VideoItem[] = []
    let total = 0
    for (let p = 1; p <= PENDING_SCAN_MAX_PAGES; p++) {
      const res = await api.listPendingVideos({ page: p, pageSize: PENDING_SCAN_PAGE_SIZE }, signal)
      total = res.total ?? res.items.length
      collected.push(...res.items)
      if (!res.hasMore || collected.length >= total) break
    }
    return {
      items: collected,
      total,
      truncated: total > collected.length,
    }
  },
})

const isPendingLoading = computed(() =>
  hasQueueClientFilter.value
    ? pendingFilteredScanQ.isPending.value && pendingFilteredScanQ.data.value === undefined
    : pendingQuery.isPending.value && pendingQuery.data.value === undefined,
)

const isPendingFetching = computed(() =>
  hasQueueClientFilter.value ? pendingFilteredScanQ.isFetching.value : pendingQuery.isFetching.value,
)

const isPendingError = computed(() =>
  hasQueueClientFilter.value ? pendingFilteredScanQ.isError.value : pendingQuery.isError.value,
)

const hasPendingData = computed(() =>
  hasQueueClientFilter.value
    ? pendingFilteredScanQ.data.value !== undefined
    : pendingQuery.data.value !== undefined,
)

async function refreshPendingQueue() {
  if (hasQueueClientFilter.value) {
    await pendingFilteredScanQ.refetch()
  } else {
    await pendingQuery.refetch()
  }
}

const totalPending = computed(() =>
  hasQueueClientFilter.value
    ? (pendingFilteredScanQ.data.value?.total ?? pendingQuery.data.value?.total ?? 0)
    : (pendingQuery.data.value?.total ?? pendingQuery.data.value?.items.length ?? 0),
)
const hasMorePending = computed(() =>
  hasQueueClientFilter.value ? false : Boolean(pendingQuery.data.value?.hasMore),
)

// --- Catalog Tab State ---
const catalogState = reactive({
  q: '',
  status: 'all' as 'all' | VideoStatus,
  visibility: 'all' as 'all' | VideoVisibility,
  format: '' as VideoFormat | '',
  ageRating: '' as VideoAgeRating | '',
  authorUid: '',
  page: 1,
  pageSize: 20,
})

const parsedCatalogAuthorUid = computed<number | undefined>(() => {
  const raw = catalogState.authorUid.trim()
  if (!/^\d+$/.test(raw)) return undefined
  const n = Number.parseInt(raw, 10)
  return Number.isSafeInteger(n) && n > 0 ? n : undefined
})

const adminCatalogQuery = useAdminVideosPagedQuery(
  () => ({
    q: catalogState.q,
    status: catalogState.status,
    visibility: catalogState.visibility,
    format: catalogState.format,
    ageRating: catalogState.ageRating,
    authorUid: parsedCatalogAuthorUid.value,
    page: catalogState.page,
    pageSize: catalogState.pageSize,
  }),
  () => canModerateVideos.value && activeTab.value === 'catalog',
)

// --- Transcode Tab State ---
const transcodeState = reactive({
  status: 'all' as 'all' | TranscodeJobStatus,
  videoUuid: '',
  page: 1,
  pageSize: 20,
})

const transcodeJobsQuery = useAdminTranscodeJobsPagedQuery(
  () => ({
    status: transcodeState.status,
    videoUuid: transcodeState.videoUuid,
    page: transcodeState.page,
    pageSize: transcodeState.pageSize,
  }),
  () => canModerateVideos.value && activeTab.value === 'transcode',
)

const headerTabs = computed<DkTabItem[]>(() => [
  { id: 'queue', label: t('video.pending.tabQueue'), icon: 'video', badge: totalPending.value },
  { id: 'catalog', label: t('video.pending.tabCatalog'), icon: 'film', badge: adminCatalogQuery.data.value?.total },
  { id: 'transcode', label: t('video.pending.tabTranscode'), icon: 'layers', badge: transcodeJobsQuery.data.value?.total },
])

const formatOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('video.pending.filterFormatAll') },
  { value: 'standard', label: t('video.pending.formatStandard') },
  { value: 'short_vertical', label: t('video.pending.formatShortVertical') },
  { value: 'story', label: t('video.pending.formatStory') },
])

const ageRatingOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('video.pending.filterAgeAll') },
  { value: 'all', label: t('video.pending.ageAll') },
  { value: 'teen', label: t('video.pending.ageTeen') },
  { value: 'mature', label: t('video.pending.ageMature') },
  { value: 'adult', label: t('video.pending.ageAdult') },
])

const editAgeRatingOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('video.pending.ageAll') },
  { value: 'teen', label: t('video.pending.ageTeen') },
  { value: 'mature', label: t('video.pending.ageMature') },
  { value: 'adult', label: t('video.pending.ageAdult') },
])

const catalogStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('video.catalog.filterStatusAll') },
  { value: 'pending', label: te(null, 'pending') },
  { value: 'published', label: te(null, 'published') },
  { value: 'rejected', label: te(null, 'rejected') },
  { value: 'draft', label: te(null, 'draft') },
])

const editStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'published', label: te(null, 'published') },
  { value: 'pending', label: te(null, 'pending') },
  { value: 'rejected', label: te(null, 'rejected') },
  { value: 'draft', label: te(null, 'draft') },
])

const catalogVisibilityOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('video.catalog.filterVisibilityAll') },
  { value: 'public', label: te(null, 'public') },
  { value: 'unlisted', label: te(null, 'unlisted') },
  { value: 'followers_only', label: te(null, 'followers_only') },
  { value: 'password', label: te(null, 'password') },
  { value: 'private', label: te(null, 'private') },
  { value: 'sponsors_only', label: te(null, 'sponsors_only') },
  { value: 'vip_only', label: te(null, 'vip_only') },
  { value: 'paid', label: te(null, 'paid') },
])

const editVisibilityOptions = computed<DkSelectOption[]>(() =>
  catalogVisibilityOptions.value.filter(opt => opt.value !== 'all'),
)

const commentPolicyModeOptions = computed<DkSelectOption[]>(() => [
  { value: 'open', label: te(null, 'open') },
  { value: 'pre_moderation', label: te(null, 'pre_moderation') },
  { value: 'followers_only', label: te(null, 'followers_only') },
  { value: 'followers_min_days', label: te(null, 'followers_min_days') },
  { value: 'closed', label: te(null, 'closed') },
])

const transcodeStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('video.catalog.filterStatusAll') },
  { value: 'queued', label: te(null, 'queued') },
  { value: 'processing', label: te(null, 'processing') },
  { value: 'ready', label: te(null, 'ready') },
  { value: 'failed', label: te(null, 'failed') },
])

const filteredItems = computed<VideoItem[]>(() => {
  const items = hasQueueClientFilter.value
    ? (pendingFilteredScanQ.data.value?.items ?? pendingQuery.data.value?.items ?? [])
    : (pendingQuery.data.value?.items ?? [])
  const q = table.state.q.trim().toLowerCase()
  const fmt = table.state.filters.format
  const age = table.state.filters.ageRating

  return items.filter((item) => {
    if (fmt && (item.format ?? 'standard') !== fmt) return false
    if (age && (item.ageRating ?? 'all') !== age) return false
    if (!q) return true
    return (
      item.title.toLowerCase().includes(q)
      || item.videoUuid.toLowerCase().includes(q)
      || (item.shortCode?.toLowerCase().includes(q) ?? false)
      || (item.videoId !== undefined && String(item.videoId) === q)
      || (item.author.username?.toLowerCase().includes(q) ?? false)
      || (item.author.nickname?.toLowerCase().includes(q) ?? false)
      || String(item.author.uid) === q
      || (item.category?.toLowerCase().includes(q) ?? false)
      || (item.partition?.toLowerCase().includes(q) ?? false)
    )
  })
})

// --- Batch Multi-Select in Pending Queue ---
const selectedQueueUuids = ref<string[]>([])
const selectedQueueSet = computed(() => new Set(selectedQueueUuids.value))
const allQueueSelected = computed(
  () => filteredItems.value.length > 0 && filteredItems.value.every(v => selectedQueueSet.value.has(v.videoUuid)),
)

function toggleQueueSelectAll(checked: boolean) {
  selectedQueueUuids.value = checked ? filteredItems.value.map(v => v.videoUuid) : []
}

function toggleQueueItem(uuid: string, checked: boolean) {
  const next = new Set(selectedQueueUuids.value)
  if (checked) next.add(uuid)
  else next.delete(uuid)
  selectedQueueUuids.value = Array.from(next)
}

const batchBusy = ref(false)
const batchRejectDialogOpen = ref(false)

async function runBatchApprove() {
  if (selectedQueueUuids.value.length === 0 || batchBusy.value) return
  batchBusy.value = true
  try {
    const res = await api.batchModerateVideos({
      action: 'approve',
      videoUuids: [...selectedQueueUuids.value],
    })
    toast.success(t('video.pending.batchResultToast', {
      succeeded: res.succeededCount,
      failed: res.failedCount,
    }))
    selectedQueueUuids.value = res.failures.map(f => f.videoUuid)
    await refreshPendingQueue()
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.approveFailed'))
  } finally {
    batchBusy.value = false
  }
}

async function confirmBatchReject(payload: { reason: string }) {
  if (selectedQueueUuids.value.length === 0 || batchBusy.value) return
  batchBusy.value = true
  try {
    const res = await api.batchModerateVideos({
      action: 'reject',
      videoUuids: [...selectedQueueUuids.value],
      reason: payload.reason.trim() || undefined,
    })
    batchRejectDialogOpen.value = false
    toast.success(t('video.pending.batchResultToast', {
      succeeded: res.succeededCount,
      failed: res.failedCount,
    }))
    selectedQueueUuids.value = res.failures.map(f => f.videoUuid)
    await refreshPendingQueue()
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.rejectFailed'))
  } finally {
    batchBusy.value = false
  }
}

// --- Active Item Selection & Hardware Video Decoder Teardown ---
const selectedVideoUuid = ref<string | null>(null)
const playerRef = ref<InstanceType<typeof VideoPreviewPlayer> | null>(null)
const drawerPlayerRef = ref<InstanceType<typeof VideoPreviewPlayer> | null>(null)

const activeVideo = computed<VideoItem | null>(() => {
  if (filteredItems.value.length === 0) return null
  if (selectedVideoUuid.value) {
    const found = filteredItems.value.find(v => v.videoUuid === selectedVideoUuid.value)
    if (found) return found
  }
  return filteredItems.value[0] ?? null
})

// --- Hydrate Human-Readable Tag Names for Active Video ---
const activeTagIdsCsv = computed(() => {
  const ids = activeVideo.value?.tagIds ?? []
  return ids.length > 0 ? [...new Set(ids)].toSorted((a, b) => a - b).join(',') : ''
})

const hydratedTagsQuery = useQuery({
  queryKey: computed(() => ['video', 'tags', 'hydrate', activeTagIdsCsv.value]),
  enabled: () => Boolean(activeTagIdsCsv.value),
  staleTime: 60_000,
  queryFn: async ({ signal }) => {
    const page = await api.searchTags({ ids: activeTagIdsCsv.value, page: 1, pageSize: 100 }, signal)
    const map: Record<number, string> = {}
    for (const tag of page.items) {
      map[tag.tagId] = tag.displayName
    }
    return map
  },
})

function tagLabel(tagId: number): string {
  const name = hydratedTagsQuery.data.value?.[tagId]
  return name ? `#${tagId} · ${name}` : `#${tagId}`
}

watch(
  filteredItems,
  (list) => {
    if (list.length === 0) {
      disposeMediaElement(playerRef.value?.videoElRef)
      selectedVideoUuid.value = null
      return
    }
    if (!selectedVideoUuid.value || !list.some(item => item.videoUuid === selectedVideoUuid.value)) {
      disposeMediaElement(playerRef.value?.videoElRef)
      selectedVideoUuid.value = list[0]!.videoUuid
    }
  },
  { immediate: true },
)

watch(
  () => activeVideo.value?.videoUuid,
  () => {
    disposeMediaElement(playerRef.value?.videoElRef)
    assignVideoIdInput.value = ''
    showAdvancedAssign.value = false
    rejectReason.value = ''
  },
  { flush: 'sync' },
)

function selectVideo(item: VideoItem) {
  if (selectedVideoUuid.value === item.videoUuid) return
  disposeMediaElement(playerRef.value?.videoElRef)
  selectedVideoUuid.value = item.videoUuid
}

function stepSelection(delta: number) {
  const list = filteredItems.value
  if (list.length === 0) return
  const currentIdx = list.findIndex(v => v.videoUuid === activeVideo.value?.videoUuid)
  const baseIdx = currentIdx < 0 ? 0 : currentIdx
  const nextIdx = Math.min(list.length - 1, Math.max(0, baseIdx + delta))
  const target = list[nextIdx]
  if (target && target.videoUuid !== selectedVideoUuid.value) {
    selectVideo(target)
  }
}

const playerLabels = computed<VideoPreviewLabels>(() => ({
  noStreamSource: t('video.player.noStreamSource'),
  playbackError: t('video.player.playbackError'),
  posterModeOn: t('video.player.posterModeOn'),
  posterModeOff: t('video.player.posterModeOff'),
  partPrefix: t('video.player.partPrefix'),
  openExternal: t('video.player.openExternal'),
  rawLinkLabel: t('video.player.rawLinkLabel'),
}))

// --- Moderation Actions: Approve / Reject / Force Delete ---
const assignVideoIdInput = ref('')
const showAdvancedAssign = ref(false)
const approving = ref(false)

const rejectReason = ref('')
const rejecting = ref(false)
const rejectReasonRunes = computed(() => Array.from(rejectReason.value.trim()).length)

const rejectTemplates = computed(() => [
  t('video.pending.tplCopyright'),
  t('video.pending.tplInappropriate'),
  t('video.pending.tplLowQuality'),
  t('video.pending.tplMisleadingMeta'),
  t('video.pending.tplBrokenStream'),
])

function applyRejectTemplate(template: string) {
  const current = rejectReason.value.trim()
  if (!current) {
    rejectReason.value = template
    return
  }
  if (current.includes(template)) return
  rejectReason.value = `${current}; ${template}`.slice(0, 500)
}

async function handleApprove() {
  const video = activeVideo.value
  if (!video || !canModerateVideos.value || approving.value || rejecting.value || deleting.value) return

  let assignVideoId: number | undefined
  const rawOverride = assignVideoIdInput.value.trim()
  if (rawOverride) {
    const parsed = Number.parseInt(rawOverride, 10)
    if (!/^\d+$/.test(rawOverride) || !Number.isSafeInteger(parsed) || parsed < 1) {
      toast.warning(t('video.pending.invalidAssignId'))
      return
    }
    assignVideoId = parsed
  }

  approving.value = true
  try {
    disposeMediaElement(playerRef.value?.videoElRef)
    const saved = await api.approveVideo(video.videoUuid, assignVideoId ? { assignVideoId } : undefined)
    const codeLabel = saved.shortCode || (saved.videoId ? `#${saved.videoId}` : saved.videoUuid)
    toast.success(t('video.pending.approveSuccess', { ref: codeLabel }))
    assignVideoIdInput.value = ''
    await refreshPendingQueue()
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.approveFailed'))
  } finally {
    approving.value = false
  }
}

const rejectOpen = ref(false)
const rejectTarget = ref<{ uuid: string; title: string; reason: string } | null>(null)

function requestReject() {
  const video = activeVideo.value
  if (!video || !canModerateVideos.value || approving.value || rejecting.value || deleting.value) return
  if (rejectReasonRunes.value > 500) {
    toast.warning(t('video.pending.rejectReasonTooLong'))
    return
  }

  rejectTarget.value = { uuid: video.videoUuid, title: video.title, reason: rejectReason.value.trim() }
  rejectOpen.value = true
}

async function handleReject() {
  if (!rejectOpen.value || !rejectTarget.value || !canModerateVideos.value || approving.value || rejecting.value || deleting.value) return
  const target = rejectTarget.value
  rejecting.value = true
  try {
    disposeMediaElement(playerRef.value?.videoElRef)
    await api.rejectVideo(target.uuid, { reason: target.reason || undefined })
    rejectOpen.value = false
    toast.success(t('video.pending.rejectSuccess'))
    rejectReason.value = ''
    await refreshPendingQueue()
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.rejectFailed'))
  } finally {
    rejecting.value = false
  }
}

// --- Delete Confirmation Dialog (Shared for Queue & Catalog Drawer) ---
const deleteDialogOpen = ref(false)
const deleteTargetUuid = ref('')
const deleteTargetTitle = ref('')
const deleting = ref(false)

function openDeleteDialog(videoUuid: string, title?: string) {
  if (!canModerateVideos.value || approving.value || rejecting.value || deleting.value) return
  deleteTargetUuid.value = videoUuid.trim()
  deleteTargetTitle.value = title || videoUuid.trim()
  deleteDialogOpen.value = true
}

async function confirmDeleteVideo() {
  const uuid = deleteTargetUuid.value.trim()
  if (!uuid || !canModerateVideos.value || deleting.value || approving.value || rejecting.value) return
  deleting.value = true
  try {
    disposeMediaElement(playerRef.value?.videoElRef)
    disposeMediaElement(drawerPlayerRef.value?.videoElRef)
    await api.deleteVideo(uuid)
    toast.success(t('video.pending.deleteSuccess', { uuid }))
    deleteDialogOpen.value = false
    if (governVideo.value?.videoUuid === uuid) {
      governDrawerOpen.value = false
      governVideo.value = null
    }
    await refreshPendingQueue()
    if (activeTab.value === 'catalog') {
      void adminCatalogQuery.refetch()
    }
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.deleteFailed'))
  } finally {
    deleting.value = false
  }
}

// --- Catalog Governance Drawer ---
const governDrawerOpen = ref(false)
const governVideo = ref<VideoItem | null>(null)
const savingGovern = ref(false)
const governForm = reactive({
  status: 'published' as VideoStatus,
  rejectReason: '',
  visibility: 'public' as VideoVisibility,
  partition: '',
  subPartition: '',
  category: '',
  ageRating: 'all' as VideoAgeRating,
  youthPoolApproved: true,
  commentPolicyMode: 'open' as VideoCommentPolicyMode,
})

function openGovernanceDrawer(item: VideoItem) {
  governVideo.value = item
  governForm.status = item.status
  governForm.rejectReason = item.rejectReason ?? ''
  governForm.visibility = item.visibility ?? 'public'
  governForm.partition = item.partition ?? ''
  governForm.subPartition = item.subPartition ?? ''
  governForm.category = item.category ?? ''
  governForm.ageRating = item.ageRating ?? 'all'
  governForm.youthPoolApproved = Boolean(item.youthPoolApproved)
  governForm.commentPolicyMode = item.commentPolicy?.mode ?? 'open'
  governDrawerOpen.value = true
}

async function saveVideoGovernance() {
  const video = governVideo.value
  if (!video || savingGovern.value) return
  savingGovern.value = true
  try {
    const payload: AdminUpdateVideoRequest = {
      status: governForm.status === 'scheduled' ? undefined : governForm.status,
      rejectReason: governForm.status === 'rejected' ? governForm.rejectReason.trim() || undefined : undefined,
      visibility: governForm.visibility,
      partition: governForm.partition.trim() || undefined,
      subPartition: governForm.subPartition.trim() || undefined,
      category: governForm.category.trim() || undefined,
      ageRating: governForm.ageRating,
      youthPoolApproved: governForm.youthPoolApproved,
      commentPolicy: { mode: governForm.commentPolicyMode },
    }
    const updated = await api.updateAdminVideo(video.videoUuid, payload)
    governVideo.value = updated
    toast.success(t('video.catalog.updateSuccess'))
    await Promise.all([adminCatalogQuery.refetch(), refreshPendingQueue()])
  } catch (err) {
    reportApiErrorToast(err, t('video.catalog.updateFailed'))
  } finally {
    savingGovern.value = false
  }
}

const catalogColumns = computed<DkTableColumn<VideoItem>[]>(() => [
  { key: 'title', label: t('video.catalog.colVideo'), minWidth: '260px' },
  { key: 'author', label: t('video.pending.authorLabel'), width: '140px' },
  { key: 'status', label: t('video.catalog.colStatus'), width: '110px' },
  { key: 'visibility', label: t('video.catalog.colVisibility'), width: '120px' },
  { key: 'ageRating', label: t('video.catalog.colAge'), width: '100px' },
  { key: 'uploadedAt', label: t('video.catalog.colUploadedAt'), width: '155px' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '140px', align: 'right' },
])

function videoStatusTone(status: VideoStatus): 'success' | 'warning' | 'danger' | 'neutral' {
  if (status === 'published') return 'success'
  if (status === 'pending') return 'warning'
  if (status === 'rejected') return 'danger'
  return 'neutral'
}

// --- Transcode Monitor Actions ---
const retryingJobKey = ref<string | null>(null)

const transcodeColumns = computed<DkTableColumn<TranscodeJobItem>[]>(() => [
  { key: 'videoUuid', label: t('video.transcode.colTarget'), minWidth: '210px' },
  { key: 'codecs', label: t('video.transcode.colProfile'), width: '140px' },
  { key: 'stage', label: t('video.transcode.colStage'), width: '150px' },
  { key: 'progressPct', label: t('video.transcode.colProgress'), width: '150px' },
  { key: 'status', label: t('video.catalog.colStatus'), width: '110px' },
  { key: 'updatedAt', label: t('video.transcode.colUpdatedAt'), width: '155px' },
  { key: 'actions', label: t('video.catalog.colActions'), width: '130px', align: 'right' },
])

function transcodeStatusTone(status: TranscodeJobStatus): 'success' | 'warning' | 'danger' | 'info' {
  if (status === 'ready') return 'success'
  if (status === 'failed') return 'danger'
  if (status === 'processing') return 'info'
  return 'warning'
}

async function handleRetryTranscode(job: TranscodeJobItem) {
  const key = `${job.videoUuid}:${job.partId}`
  if (retryingJobKey.value) return
  retryingJobKey.value = key
  try {
    await api.retryPartTranscode(job.videoUuid, job.partId, {
      sourceObjectKey: job.sourceObjectKey,
      codecs: job.codecs,
      maxHeight: job.maxHeight,
      preserveHdr: job.preserveHdr,
      normalizeLoudness: job.normalizeLoudness,
      emitAudioOnly: job.emitAudioOnly,
    })
    toast.success(t('video.transcode.retrySuccess', { partId: job.partId }))
    await transcodeJobsQuery.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.transcode.retryFailed'))
  } finally {
    retryingJobKey.value = null
  }
}

function jumpQueryToCatalog() {
  const q = table.state.q.trim()
  activeTab.value = 'catalog'
  if (q) {
    catalogState.q = q
    catalogState.page = 1
  }
}

function resetCatalogFilters() {
  catalogState.q = ''
  catalogState.status = 'all'
  catalogState.visibility = 'all'
  catalogState.format = ''
  catalogState.ageRating = ''
  catalogState.authorUid = ''
  catalogState.page = 1
}

function resetTranscodeFilters() {
  transcodeState.status = 'all'
  transcodeState.videoUuid = ''
  transcodeState.page = 1
}

function openAuthorProfile(uid?: number) {
  if (!uid || uid <= 0) return
  void navigateToEntity({ kind: 'account', uid })
}

function openTagDetail(tagId: number) {
  if (!Number.isInteger(tagId) || tagId <= 0) return
  void navigateToEntity({ kind: 'tag', tagId })
}

function openInPatrol(video: VideoItem) {
  const refToken = video.shortCode || video.videoUuid
  void router.push({ path: '/video/patrol', query: { q: refToken } })
}

async function copyText(val: string) {
  if (!val || typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(val)
    toast.info(t('video.common.copied'))
  } catch {
    // Ignore clipboard restrictions
  }
}

// --- Keyboard J / K Navigation ---
function onWindowKeydown(ev: KeyboardEvent) {
  if (!canModerateVideos.value || activeTab.value !== 'queue' || ev.shiftKey || !isWorkspaceShortcut(ev)) return

  const key = ev.key.toLowerCase()
  if (key === 'j') {
    ev.preventDefault()
    stepSelection(1)
  } else if (key === 'k') {
    ev.preventDefault()
    stepSelection(-1)
  }
}

onMounted(() => {
  window.addEventListener('keydown', onWindowKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onWindowKeydown)
  disposeMediaElement(playerRef.value?.videoElRef)
  disposeMediaElement(drawerPlayerRef.value?.videoElRef)
})
</script>

<template>
  <DkWorkPage class="dk-video-page" :title="t('video.pending.title')" :description="t('video.pending.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="headerTabs" :label="t('video.pending.title')" />
    </template>

    <DkElevatedCard v-if="!canModerateVideos" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('video.common.noPermission')"
        :description="t('video.pending.noPermissionDesc')"
      />
    </DkElevatedCard>

    <DkStageTransition v-else :stage-key="activeTab" :order="headerTabs.map(t => t.id)">
      <!-- TAB 1: Pending Review Split Workspace -->
      <template v-if="activeTab === 'queue'">
        <DkFilterBar
          v-model:search="table.state.q"
          :search-placeholder="t('video.pending.searchPlaceholder')"
          :show-reset="table.hasActiveFilters.value"
          :loading="isPendingFetching"
          :reset-label="t('video.common.reset')"
          :refresh-label="t('video.common.refresh')"
          @reset="table.reset()"
          @refresh="refreshPendingQueue()"
        >
          <DkSelect
            v-model="table.state.filters.format"
            :options="formatOptions"
          />
          <DkSelect
            v-model="table.state.filters.ageRating"
            :options="ageRatingOptions"
          />
          <template #actions>
            <DkStack v-if="selectedQueueUuids.length > 0" direction="row" gap="xs" align="center" wrap>
              <DkButton
                variant="filled"
                size="sm"
                icon="check"
                :loading="batchBusy"
                @click="runBatchApprove"
              >
                {{ t('video.pending.batchApproveBtn', { count: selectedQueueUuids.length }) }}
              </DkButton>
              <DkButton
                variant="danger"
                size="sm"
                icon="x"
                :loading="batchBusy"
                @click="batchRejectDialogOpen = true"
              >
                {{ t('video.pending.batchRejectBtn', { count: selectedQueueUuids.length }) }}
              </DkButton>
            </DkStack>
            <DkBadge v-else tone="neutral" icon="command" size="sm">
              {{ t('video.pending.keyboardHint') }}
            </DkBadge>
          </template>
        </DkFilterBar>

        <DkSkeletonSplitView
          v-if="isPendingLoading"
          with-media
          :queue-rows="5"
          :form-fields="2"
        />

        <DkMasterDetailLayout
          v-else
          rail-sizing="fluid"
          master-variant="plain"
          master-width="400px"
          min-height="600px"
          :master-aria-label="t('video.pending.tabQueue')"
        >
          <template #master>
            <DkElevatedCard padding="sm" class="dk-queue-panel">
              <div class="dk-queue-panel__head">
                <DkStack direction="row" gap="sm" align="center">
                  <DkCheckbox
                    v-if="filteredItems.length > 0"
                    :model-value="allQueueSelected"
                    :indeterminate="selectedQueueUuids.length > 0 && !allQueueSelected"
                    :label="t('video.pending.selectPage')"
                    @update:model-value="toggleQueueSelectAll"
                  />
                  <span class="dk-queue-panel__count dk-tabular">
                    {{ t('video.pending.queueCount', { shown: filteredItems.length, total: totalPending }) }}
                  </span>
                </DkStack>
                <div class="dk-queue-panel__nav">
                  <DkButton
                    variant="text"
                    size="sm"
                    icon="chevron-left"
                    :disabled="filteredItems.length <= 1"
                    @click="stepSelection(-1)"
                  >
                    K
                  </DkButton>
                  <DkButton
                    variant="text"
                    size="sm"
                    icon="chevron-right"
                    :disabled="filteredItems.length <= 1"
                    @click="stepSelection(1)"
                  >
                    J
                  </DkButton>
                </div>
              </div>

              <DkRefreshVeil :active="isPendingFetching && hasPendingData">
                <DkQueryError v-if="isPendingError" @retry="refreshPendingQueue()" />
                <DkSkeleton
                  v-else-if="isPendingLoading"
                  variant="queue"
                  :lines="5"
                />

                <div v-else-if="filteredItems.length === 0" class="dk-queue-empty">
                  <DkEmptyState
                    icon="check-circle"
                    :title="table.state.q.trim() ? t('video.pending.noFilterMatch') : t('video.pending.emptyTitle')"
                    :description="table.state.q.trim() ? t('video.pending.noFilterMatchDesc') : t('video.pending.emptyDesc')"
                  />
                  <div v-if="table.state.q.trim()" class="dk-queue-empty__jump">
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="search"
                      @click="jumpQueryToCatalog"
                    >
                      {{ t('video.pending.inspectInArchive', { q: table.state.q.trim() }) }}
                    </DkButton>
                  </div>
                </div>

                <div v-else class="dk-queue-list">
                  <DkQueueItem
                    v-for="item in filteredItems"
                    :key="item.videoUuid"
                    selectable
                    :selected="selectedQueueSet.has(item.videoUuid)"
                    :select-label="item.title"
                    :active="activeVideo?.videoUuid === item.videoUuid"
                    :title="item.title"
                    :action-label="item.title"
                    class="dk-queue-row"
                    :class="{ 'dk-queue-row--active': activeVideo?.videoUuid === item.videoUuid }"
                    @select="selectVideo(item)"
                    @update:selected="checked => toggleQueueItem(item.videoUuid, checked)"
                  >
                    <template #media>
                      <DkMediaThumb
                        :src="item.cover"
                        :alt="item.title"
                        :width="84"
                        :height="48"
                        rounded="sm"
                      />
                    </template>
                    <template #meta>
                      <span class="dk-queue-row__author">
                        {{ item.author.nickname || item.author.username || `UID ${item.author.uid}` }}
                        · {{ formatVideoDuration(item.duration) }}
                      </span>
                      <span class="dk-queue-row__tags">
                        <DkBadge v-if="item.format && item.format !== 'standard'" tone="info" size="sm">
                          {{ te(null, item.format) }}
                        </DkBadge>
                        <DkBadge v-if="item.ageRating && item.ageRating !== 'all'" tone="warning" size="sm">
                          {{ te(null, item.ageRating) }}
                        </DkBadge>
                        <span v-if="item.uploadedAt" class="dk-queue-row__time">
                          {{ formatDateTime(item.uploadedAt) }}
                        </span>
                      </span>
                    </template>
                  </DkQueueItem>
                </div>
              </DkRefreshVeil>

              <DkPagination
                :page="table.state.page"
                :page-size="table.state.pageSize"
                :has-more="hasMorePending"
                :busy="pendingQuery.isFetching.value"
                :per-page-label="t('video.common.perPage')"
                :previous-label="t('video.common.previousPage')"
                :next-label="t('video.common.nextPage')"
                @update:page="p => { table.state.page = p }"
                @update:page-size="s => { table.state.pageSize = s; table.state.page = 1 }"
              />
            </DkElevatedCard>
          </template>

          <template #detail>
            <DkStack
              v-if="pendingQuery.isPending.value && pendingQuery.data.value === undefined"
              gap="lg"
            >
              <DkSection>
                <DkSkeletonKeyValue :items="4" :columns="2" />
              </DkSection>
              <DkSkeletonForm :fields="2" :show-actions="true" />
            </DkStack>

            <DkElevatedCard v-else-if="!activeVideo" padding="lg">
              <DkEmptyState
                icon="video"
                :title="t('video.pending.selectPromptTitle')"
                :description="t('video.pending.selectPromptDesc')"
              />
            </DkElevatedCard>

            <DkStageTransition v-else :stage-key="activeVideo.videoUuid" layout="block">
              <DkStack gap="lg" class="dk-review-detail">
                <!-- Preview & Metadata Card -->
                <DkElevatedCard padding="md" class="dk-detail-card">
                  <div class="dk-detail-head">
                    <div class="dk-detail-head__left">
                      <DkStack direction="row" gap="xs" align="center" wrap>
                        <DkBadge tone="warning" icon="clock" size="sm">{{ te(null, activeVideo.status) }}</DkBadge>
                        <DkBadge v-if="activeVideo.visibility" tone="neutral" size="sm">
                          {{ te(null, activeVideo.visibility) }}
                        </DkBadge>
                        <DkBadge v-if="activeVideo.ageRating" tone="info" size="sm">
                          {{ te(null, activeVideo.ageRating) }}
                        </DkBadge>
                        <DkBadge v-if="activeVideo.commercialDisclosure?.containsCommercialPromotion" tone="warning" icon="flag" size="sm">
                          {{ activeVideo.commercialDisclosure.disclosureLabel || t('video.pending.commercialBadge') }}
                        </DkBadge>
                      </DkStack>
                      <h2 class="dk-detail-title">{{ activeVideo.title }}</h2>
                    </div>

                    <DkStack direction="row" gap="xs" align="center" wrap>
                      <DkButton
                        variant="text"
                        size="sm"
                        icon="copy"
                        @click="copyText(activeVideo.videoUuid)"
                      >
                        {{ t('video.pending.copyUuid') }}
                      </DkButton>
                      <DkButton
                        variant="tonal"
                        size="sm"
                        icon="user"
                        @click="openAuthorProfile(activeVideo.author.uid)"
                      >
                        UID {{ activeVideo.author.uid }}
                      </DkButton>
                      <DkButton
                        variant="tonal"
                        size="sm"
                        icon="message-square"
                        @click="openInPatrol(activeVideo)"
                      >
                        {{ t('video.pending.openPatrol') }}
                      </DkButton>
                    </DkStack>
                  </div>

                  <VideoPreviewPlayer
                    ref="playerRef"
                    :video="activeVideo"
                    :labels="playerLabels"
                  />

                  <div v-if="activeVideo.description" class="dk-description-box">
                    <DkText variant="label" tone="muted">{{ t('video.pending.descriptionLabel') }}</DkText>
                    <DkText as="p" variant="body" class="dk-description-text">{{ activeVideo.description }}</DkText>
                  </div>

                  <DkGrid :cols="2" gap="sm">
                    <DkTonalRow>
                      <DkText variant="label" tone="muted">UUID</DkText>
                      <DkText as="code" variant="mono" class="dk-break-all">{{ activeVideo.videoUuid }}</DkText>
                    </DkTonalRow>
                    <DkTonalRow>
                      <DkText variant="label" tone="muted">{{ t('video.pending.authorLabel') }}</DkText>
                      <DkButton
                        variant="text" size="sm"
                        @click="openAuthorProfile(activeVideo.author.uid)"
                      >
                        {{ activeVideo.author.nickname || activeVideo.author.username || `UID ${activeVideo.author.uid}` }}
                        (UID {{ activeVideo.author.uid }})
                      </DkButton>
                    </DkTonalRow>
                    <DkTonalRow>
                      <DkText variant="label" tone="muted">{{ t('video.pending.categoryLabel') }}</DkText>
                      <span>
                        {{ [activeVideo.partition, activeVideo.subPartition, activeVideo.category].filter(Boolean).join(' / ') || '—' }}
                      </span>
                    </DkTonalRow>
                    <DkTonalRow>
                      <DkText variant="label" tone="muted">{{ t('video.pending.copyrightLabel') }}</DkText>
                      <span>
                        {{ activeVideo.copyright || '—' }}
                        <template v-if="activeVideo.originalAuthor"> · {{ activeVideo.originalAuthor }}</template>
                      </span>
                    </DkTonalRow>
                    <DkTonalRow v-if="activeVideo.scheduledPublishAt">
                      <DkText variant="label" tone="muted">{{ t('video.pending.scheduledAt') }}</DkText>
                      <span>{{ formatDateTime(activeVideo.scheduledPublishAt) }}</span>
                    </DkTonalRow>
                    <DkTonalRow v-if="activeVideo.commentPolicy">
                      <DkText variant="label" tone="muted">{{ t('video.pending.commentPolicy') }}</DkText>
                      <DkBadge tone="neutral" size="sm">{{ te(null, activeVideo.commentPolicy.mode) }}</DkBadge>
                    </DkTonalRow>
                  </DkGrid>

                  <DkStack v-if="activeVideo.tagIds.length > 0" gap="xs">
                    <DkText variant="label" tone="muted">{{ t('video.pending.tagsLabel') }}</DkText>
                    <DkStack direction="row" gap="xs" align="center" wrap>
                      <DkButton
                        v-for="tagId in activeVideo.tagIds"
                        :key="tagId"
                        variant="tonal" size="sm" icon="tag"
                        @click="openTagDetail(tagId)"
                      >
                        <span class="dk-tabular">{{ tagLabel(tagId) }}</span>
                      </DkButton>
                    </DkStack>
                  </DkStack>
                </DkElevatedCard>

                <!-- Review Decision Card -->
                <DkSection>
                  <template #header>
                    <DkStack direction="row" gap="sm" align="center">
                      <DkIcon name="shield-check" :size="17" />
                      <DkText as="h3" variant="section-title">{{ t('video.pending.decisionTitle') }}</DkText>
                    </DkStack>
                  </template>
                  <template #actions>
                    <DkButton
                      variant="danger"
                      size="sm"
                      icon="trash"
                      @click="openDeleteDialog(activeVideo.videoUuid, activeVideo.title)"
                    >
                      {{ t('video.pending.forceDeleteAction') }}
                    </DkButton>
                  </template>

                  <!-- Approve block with tucked advanced ID override -->
                  <div class="dk-decision-block">
                    <DkStack direction="row" justify="between" align="center" wrap gap="sm">
                      <DkButton
                        variant="text"
                        size="sm"
                        icon="sliders"
                        @click="showAdvancedAssign = !showAdvancedAssign"
                      >
                        {{ t('video.pending.advancedAssignToggle') }}
                      </DkButton>
                      <DkButton
                        variant="filled"
                        icon="check-circle"
                        :loading="approving"
                        @click="handleApprove"
                      >
                        {{ t('video.pending.approveAction') }}
                      </DkButton>
                    </DkStack>

                    <DkField
                      v-if="showAdvancedAssign"
                      v-model="assignVideoIdInput"
                      type="number"
                      :label="t('video.pending.assignVideoIdLabel')"
                      :placeholder="t('video.pending.assignVideoIdPlaceholder')"
                      :supporting-text="t('video.pending.assignVideoIdHint')"
                    />
                  </div>

                  <!-- Reject block -->
                  <div class="dk-decision-block">
                    <DkText variant="label" tone="muted">{{ t('video.pending.rejectTemplatesLabel') }}</DkText>
                    <DkStack direction="row" gap="xs" align="center" wrap>
                      <DkButton
                        v-for="tpl in rejectTemplates"
                        :key="tpl"
                        variant="tonal" size="sm" icon="plus"
                        @click="applyRejectTemplate(tpl)"
                      >
                        <span>{{ tpl }}</span>
                      </DkButton>
                    </DkStack>

                    <DkField
                      v-model="rejectReason"
                      type="textarea"
                      :rows="3"
                      :label="t('video.pending.rejectReasonLabel')"
                      :placeholder="t('video.pending.rejectReasonPlaceholder')"
                      :maxlength="500"
                      :supporting-text="`${rejectReasonRunes} / 500`"
                      :error="rejectReasonRunes > 500 ? `${rejectReasonRunes} / 500` : undefined"
                    />

                    <DkStack direction="row" gap="sm" justify="end" wrap>
                      <DkButton
                        variant="warning"
                        icon="x"
                        :loading="rejecting"
                        :disabled="rejectReasonRunes > 500"
                        @click="requestReject"
                      >
                        {{ t('video.pending.rejectAction') }}
                      </DkButton>
                    </DkStack>
                  </div>
                </DkSection>
              </DkStack>
            </DkStageTransition>
          </template>
        </DkMasterDetailLayout>
      </template>

      <!-- TAB 2: Multi-State Video Catalog & Governance -->
      <template v-else-if="activeTab === 'catalog'">
        <DkDataTable
          :rows="adminCatalogQuery.data.value?.items ?? []"
          :columns="catalogColumns"
          row-key="videoUuid"
          :failed="adminCatalogQuery.isError.value"
          :loading="adminCatalogQuery.isFetching.value"
          :stale="adminCatalogQuery.isPlaceholderData.value"
          :active-key="governVideo?.videoUuid ?? null"
          :page="catalogState.page"
          :page-size="catalogState.pageSize"
          :page-meta="adminCatalogQuery.data.value ? {
            page: adminCatalogQuery.data.value.page,
            pageSize: adminCatalogQuery.data.value.pageSize,
            total: adminCatalogQuery.data.value.total,
            hasMore: adminCatalogQuery.data.value.hasMore,
          } : null"
          :empty-title="t('video.archive.catalogEmpty')"
          :row-action-label="t('video.catalog.governAction')"
          @retry="adminCatalogQuery.refetch()"
          @row-click="openGovernanceDrawer"
          @update:page="p => { catalogState.page = p }"
          @update:page-size="s => { catalogState.pageSize = s; catalogState.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="catalogState.q"
              :search-placeholder="t('video.catalog.searchPlaceholder')"
              :show-reset="Boolean(catalogState.q || catalogState.status !== 'all' || catalogState.visibility !== 'all' || catalogState.format || catalogState.ageRating || catalogState.authorUid)"
              :loading="adminCatalogQuery.isFetching.value"
              :reset-label="t('video.common.reset')"
              :refresh-label="t('video.common.refresh')"
              @reset="resetCatalogFilters"
              @refresh="adminCatalogQuery.refetch()"
            >
              <DkSelect
                v-model="catalogState.status"
                :options="catalogStatusOptions"
                @update:model-value="catalogState.page = 1"
              />
              <DkSelect
                v-model="catalogState.visibility"
                :options="catalogVisibilityOptions"
                @update:model-value="catalogState.page = 1"
              />
              <DkSelect
                v-model="catalogState.format"
                :options="formatOptions"
                @update:model-value="catalogState.page = 1"
              />
              <DkSelect
                v-model="catalogState.ageRating"
                :options="ageRatingOptions"
                @update:model-value="catalogState.page = 1"
              />
              <DkField
                v-model="catalogState.authorUid"
                type="number"
                :placeholder="t('video.catalog.authorUidPlaceholder')"
                @enter="catalogState.page = 1"
              />
            </DkFilterBar>
          </template>

          <template #cell-title="{ row }">
            <DkCellMeta
              :primary="row.title"
              :secondary="`${row.shortCode || row.videoUuid} · ${formatVideoDuration(row.duration)} · ${formatNumber(row.watchedCount)}`"
              tabular
            >
              <template #leading>
                <DkMediaThumb
                  :src="row.cover"
                  :alt="row.title"
                  :width="72"
                  :height="42"
                  rounded="sm"
                />
              </template>
            </DkCellMeta>
          </template>

          <template #cell-author="{ row }">
            <DkButton variant="text" size="sm" @click.stop="openAuthorProfile(row.author.uid)">
              {{ row.author.nickname || row.author.username || `UID ${row.author.uid}` }}
            </DkButton>
          </template>

          <template #cell-status="{ row }">
            <DkBadge :tone="videoStatusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
          </template>

          <template #cell-visibility="{ row }">
            <DkBadge tone="neutral" size="sm">{{ te(null, row.visibility || 'public') }}</DkBadge>
          </template>

          <template #cell-ageRating="{ row }">
            <DkBadge :tone="(row.ageRating || 'all') === 'all' ? 'success' : 'warning'" size="sm">
              {{ te(null, row.ageRating || 'all') }}
            </DkBadge>
          </template>

          <template #cell-uploadedAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.uploadedAt) }}</DkText>
          </template>

          <template #cell-actions="{ row }">
            <DkStack direction="row" gap="xs" justify="end" @click.stop>
              <DkButton variant="tonal" size="sm" icon="sliders" @click="openGovernanceDrawer(row)">
                {{ t('video.catalog.governAction') }}
              </DkButton>
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 3: Global Transcode Jobs Monitor -->
      <template v-else>
        <DkDataTable
          :rows="transcodeJobsQuery.data.value?.items ?? []"
          :columns="transcodeColumns"
          row-key="jobId"
          :failed="transcodeJobsQuery.isError.value"
          :loading="transcodeJobsQuery.isFetching.value"
          :stale="transcodeJobsQuery.isPlaceholderData.value"
          :page="transcodeState.page"
          :page-size="transcodeState.pageSize"
          :page-meta="transcodeJobsQuery.data.value ? {
            page: transcodeJobsQuery.data.value.page,
            pageSize: transcodeJobsQuery.data.value.pageSize,
            total: transcodeJobsQuery.data.value.total,
            hasMore: transcodeJobsQuery.data.value.hasMore,
          } : null"
          :empty-title="t('video.transcode.emptyTitle')"
          :empty-description="t('video.transcode.emptyDesc')"
          @retry="transcodeJobsQuery.refetch()"
          @update:page="p => { transcodeState.page = p }"
          @update:page-size="s => { transcodeState.pageSize = s; transcodeState.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="transcodeState.videoUuid"
              :search-placeholder="t('video.transcode.searchPlaceholder')"
              :show-reset="Boolean(transcodeState.videoUuid || transcodeState.status !== 'all')"
              :loading="transcodeJobsQuery.isFetching.value"
              :reset-label="t('video.common.reset')"
              :refresh-label="t('video.common.refresh')"
              @reset="resetTranscodeFilters"
              @refresh="transcodeJobsQuery.refetch()"
            >
              <DkSelect
                v-model="transcodeState.status"
                :options="transcodeStatusOptions"
                @update:model-value="transcodeState.page = 1"
              />
            </DkFilterBar>
          </template>

          <template #cell-videoUuid="{ row }">
            <DkCellMeta :primary="row.videoUuid" :secondary="`P${row.partId} · ${row.jobId}`" tabular />
          </template>

          <template #cell-codecs="{ row }">
            <DkText variant="mono" tabular>{{ row.codecs.join('+') }} · {{ row.maxHeight }}p</DkText>
          </template>

          <template #cell-stage="{ row }">
            <DkStack gap="xs">
              <DkText variant="body">{{ row.stage || '—' }}</DkText>
              <DkText v-if="row.errorCode" as="code" variant="mono" tone="danger">{{ row.errorCode }}</DkText>
            </DkStack>
          </template>

          <template #cell-progressPct="{ row }">
            <DkMeter :value="row.progressPct" :max="100" :value-text="`${row.progressPct}%`" />
          </template>

          <template #cell-status="{ row }">
            <DkBadge :tone="transcodeStatusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
          </template>

          <template #cell-updatedAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
          </template>

          <template #cell-actions="{ row }">
            <DkButton
              variant="tonal"
              size="sm"
              icon="rotate-ccw"
              :loading="retryingJobKey === `${row.videoUuid}:${row.partId}`"
              @click.stop="handleRetryTranscode(row)"
            >
              {{ t('video.transcode.retryAction') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- Video Governance Edit Drawer -->
    <DkDrawer
      v-model:open="governDrawerOpen"
      :title="governVideo?.title || t('video.catalog.drawerTitle')"
      :subtitle="governVideo ? `${governVideo.shortCode || governVideo.videoUuid} · UID ${governVideo.author.uid}` : undefined"
      width="xl"
    >
      <template v-if="governVideo" #header-actions>
        <DkButton variant="text" size="sm" icon="user" @click="openAuthorProfile(governVideo.author.uid)">
          UID {{ governVideo.author.uid }}
        </DkButton>
        <DkButton variant="tonal" size="sm" icon="message-square" @click="openInPatrol(governVideo)">
          {{ t('video.pending.openPatrol') }}
        </DkButton>
      </template>

      <DkStack v-if="governVideo" gap="md">
        <VideoPreviewPlayer
          ref="drawerPlayerRef"
          :video="governVideo"
          :labels="playerLabels"
        />

        <DkSection :title="t('video.catalog.governanceHeading')">
          <DkStack gap="md">
            <DkGrid :cols="2" gap="md">
              <DkSelect
                v-model="governForm.status"
                :label="t('video.catalog.colStatus')"
                :options="editStatusOptions"
              />
              <DkSelect
                v-model="governForm.visibility"
                :label="t('video.catalog.colVisibility')"
                :options="editVisibilityOptions"
              />
              <DkField
                v-model="governForm.partition"
                :label="t('video.catalog.partitionLabel')"
              />
              <DkField
                v-model="governForm.subPartition"
                :label="t('video.catalog.subPartitionLabel')"
              />
              <DkField
                v-model="governForm.category"
                :label="t('video.catalog.categoryLabel')"
              />
              <DkSelect
                v-model="governForm.ageRating"
                :label="t('video.catalog.colAge')"
                :options="editAgeRatingOptions"
              />
              <DkSelect
                v-model="governForm.commentPolicyMode"
                :label="t('video.pending.commentPolicy')"
                :options="commentPolicyModeOptions"
              />
              <DkSwitch
                v-model="governForm.youthPoolApproved"
                :label="t('video.catalog.youthPoolLabel')"
              />
            </DkGrid>

            <DkField
              v-if="governForm.status === 'rejected'"
              v-model="governForm.rejectReason"
              type="textarea"
              :rows="2"
              :label="t('video.pending.rejectReasonLabel')"
              :placeholder="t('video.pending.rejectReasonPlaceholder')"
              :maxlength="500"
            />
          </DkStack>

          <template #footer>
            <DkButton
              variant="danger"
              icon="trash"
              @click="openDeleteDialog(governVideo.videoUuid, governVideo.title)"
            >
              {{ t('video.pending.forceDeleteAction') }}
            </DkButton>
            <DkButton
              variant="filled"
              icon="check"
              :loading="savingGovern"
              @click="saveVideoGovernance"
            >
              {{ t('video.catalog.saveGovernance') }}
            </DkButton>
          </template>
        </DkSection>
      </DkStack>
    </DkDrawer>

    <!-- Batch Reject Confirmation -->
    <DkConfirmDangerDialog
      v-model:open="batchRejectDialogOpen"
      :title="t('video.pending.batchRejectConfirmTitle')"
      :impact-summary="t('video.pending.batchRejectConfirmImpact', { count: selectedQueueUuids.length })"
      :require-reason="true"
      :reason-label="t('video.pending.rejectReasonLabel')"
      :reason-placeholder="t('video.pending.rejectReasonPlaceholder')"
      :confirm-label="t('video.pending.rejectAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="batchBusy"
      @confirm="confirmBatchReject"
    />

    <DkConfirmDangerDialog
      v-model:open="rejectOpen"
      :title="t('video.pending.rejectAction')"
      :impact-summary="rejectTarget ? t('video.pending.rejectImpact', { title: rejectTarget.title, uuid: rejectTarget.uuid }) : ''"
      :require-reason="false"
      :confirm-label="t('video.pending.rejectAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="rejecting"
      @confirm="handleReject"
    >
      <p v-if="rejectTarget?.reason">{{ rejectTarget.reason }}</p>
    </DkConfirmDangerDialog>

    <!-- Force Delete Video Danger Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteDialogOpen"
      :title="t('video.pending.deleteConfirmTitle')"
      :impact-summary="t('video.pending.deleteConfirmImpact', { title: deleteTargetTitle, uuid: deleteTargetUuid })"
      confirm-keyword="DELETE"
      :require-reason="false"
      :keyword-label="t('video.common.confirmKeywordLabel')"
      :confirm-label="t('video.pending.forceDeleteAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deleting"
      @confirm="confirmDeleteVideo"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-queue-panel {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-queue-panel__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 2px 4px;
}

.dk-queue-panel__count {
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-queue-panel__nav {
  display: flex;
  align-items: center;
  gap: 2px;
}

.dk-queue-empty__jump {
  display: flex;
  justify-content: center;
  padding-bottom: 12px;
}

.dk-queue-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 620px;
  overflow-y: auto;
}

.dk-queue-row__author {
  display: block;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-queue-row__tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  margin-top: 2px;
}

.dk-queue-row__time {
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-detail-card {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-detail-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-detail-head__left {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  flex: 1 1 280px;
}

.dk-detail-title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-bold);
  line-height: var(--dk-leading-snug);
}

.dk-description-box {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.dk-description-text {
  white-space: pre-wrap;
  word-break: break-word;
}

.dk-break-all {
  word-break: break-all;
}

.dk-decision-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}
</style>
