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
  DkFilterBar,
  DkIcon,
  DkMediaThumb,
  DkSelect,
  DkSplitReviewPane,
  DkTabs,
  DkTonalRow,
  disposeMediaElement,
  useToast,
  vRipple,
  type DkSelectOption,
  type DkTabItem,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  formatVideoDuration,
  isValidUuid,
  type VideoItem,
} from '../../api/videoApi.ts'
import VideoPreviewPlayer, { type VideoPreviewLabels } from '../../components/VideoPreviewPlayer.vue'
import {
  usePendingVideosPagedQuery,
  usePublishedVideosPagedQuery,
  useVideoApi,
} from '../../composables/useVideoQueries.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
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

const activeTab = computed<'queue' | 'archive'>({
  get: () => (table.state.filters.tab === 'archive' ? 'archive' : 'queue'),
  set: (v) => {
    table.state.filters.tab = v
  },
})

const pendingQuery = usePendingVideosPagedQuery({
  page: () => table.state.page,
  pageSize: () => table.state.pageSize,
  enabled: canModerateVideos,
})

const totalPending = computed(() => pendingQuery.data.value?.total ?? pendingQuery.data.value?.items.length ?? 0)
const hasMorePending = computed(() => Boolean(pendingQuery.data.value?.hasMore))

const headerTabs = computed<DkTabItem[]>(() => [
  { id: 'queue', label: t('video.pending.tabQueue'), icon: 'video', badge: totalPending.value },
  { id: 'archive', label: t('video.pending.tabArchive'), icon: 'search' },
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

const pageSizeOptions = [20, 50, 100]

const filteredItems = computed<VideoItem[]>(() => {
  const items = pendingQuery.data.value?.items ?? []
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

// --- Active Item Selection & Hardware Video Decoder Teardown ---
const selectedVideoUuid = ref<string | null>(null)
const playerRef = ref<InstanceType<typeof VideoPreviewPlayer> | null>(null)

const activeVideo = computed<VideoItem | null>(() => {
  if (filteredItems.value.length === 0) return null
  if (selectedVideoUuid.value) {
    const found = filteredItems.value.find(v => v.videoUuid === selectedVideoUuid.value)
    if (found) return found
  }
  return filteredItems.value[0] ?? null
})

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
  if (!video || !canModerateVideos.value) return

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
    await pendingQuery.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.approveFailed'))
  } finally {
    approving.value = false
  }
}

async function handleReject() {
  const video = activeVideo.value
  if (!video || !canModerateVideos.value) return
  if (rejectReasonRunes.value > 500) {
    toast.warning(t('video.pending.rejectReasonTooLong'))
    return
  }

  rejecting.value = true
  try {
    disposeMediaElement(playerRef.value?.videoElRef)
    await api.rejectVideo(video.videoUuid, { reason: rejectReason.value.trim() || undefined })
    toast.success(t('video.pending.rejectSuccess'))
    rejectReason.value = ''
    await pendingQuery.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.rejectFailed'))
  } finally {
    rejecting.value = false
  }
}

// --- Delete Confirmation Dialog (Shared for Queue & Archive) ---
const deleteDialogOpen = ref(false)
const deleteTargetUuid = ref('')
const deleteTargetTitle = ref('')
const deleting = ref(false)

function openDeleteDialog(videoUuid: string, title?: string) {
  deleteTargetUuid.value = videoUuid.trim()
  deleteTargetTitle.value = title || videoUuid.trim()
  deleteDialogOpen.value = true
}

async function confirmDeleteVideo() {
  const uuid = deleteTargetUuid.value.trim()
  if (!uuid) return
  deleting.value = true
  try {
    disposeMediaElement(playerRef.value?.videoElRef)
    await api.deleteVideo(uuid)
    toast.success(t('video.pending.deleteSuccess', { uuid }))
    deleteDialogOpen.value = false
    if (inspectedArchiveVideo.value?.videoUuid === uuid) {
      inspectedArchiveVideo.value = null
    }
    if (directDeleteUuidInput.value.trim() === uuid) {
      directDeleteUuidInput.value = ''
    }
    await pendingQuery.refetch()
    if (activeTab.value === 'archive') {
      void archiveCatalogQuery.refetch()
    }
  } catch (err) {
    reportApiErrorToast(err, t('video.pending.deleteFailed'))
  } finally {
    deleting.value = false
  }
}

// --- Archive Lookup & Direct UUID Governance ---
const archiveLookupInput = ref('')
const archiveLookingUp = ref(false)
const inspectedArchiveVideo = ref<VideoItem | null>(null)
const archiveLookupError = ref('')
const directDeleteUuidInput = ref('')

const archiveSearchQuery = ref('')
const archiveCatalogPage = ref(1)
const archiveCatalogQuery = usePublishedVideosPagedQuery({
  query: archiveSearchQuery,
  page: archiveCatalogPage,
  pageSize: 12,
  sortBy: 'uploadedAt',
  sortOrder: 'desc',
  enabled: () => activeTab.value === 'archive',
})

async function runArchiveLookup(customRef?: string) {
  const target = (customRef ?? archiveLookupInput.value).trim()
  if (!target) return
  archiveLookupInput.value = target
  archiveLookingUp.value = true
  archiveLookupError.value = ''
  try {
    const detail = await api.getVideoDetail(target)
    inspectedArchiveVideo.value = detail
  } catch (err) {
    inspectedArchiveVideo.value = null
    archiveLookupError.value = t('video.archive.lookupNotFound', { ref: target })
    reportApiErrorToast(err, t('video.archive.lookupFailed'))
  } finally {
    archiveLookingUp.value = false
  }
}

function jumpQueryToArchive() {
  const q = table.state.q.trim()
  activeTab.value = 'archive'
  if (q) {
    archiveLookupInput.value = q
    if (isValidUuid(q)) {
      directDeleteUuidInput.value = q
    }
    void runArchiveLookup(q)
  }
}

function requestDirectUuidDelete() {
  const uuid = directDeleteUuidInput.value.trim()
  if (!isValidUuid(uuid)) {
    toast.warning(t('video.archive.invalidUuid'))
    return
  }
  openDeleteDialog(uuid, uuid)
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
  void router.push({ path: '/video/patrol', query: { videoRef: refToken } })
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
function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  const tag = target.tagName.toUpperCase()
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (tag.startsWith('MD-')) return true
  return target.isContentEditable
}

function onWindowKeydown(ev: KeyboardEvent) {
  if (activeTab.value !== 'queue' || deleteDialogOpen.value) return
  if (ev.metaKey || ev.ctrlKey || ev.altKey) return
  if (isEditableTarget(ev.target)) return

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
})
</script>

<template>
  <div class="dk-video-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('video.pending.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('video.pending.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkTabs v-model="activeTab" :items="headerTabs" />
      </div>
    </header>

    <DkElevatedCard v-if="!canModerateVideos" padding="lg">
      <DkEmptyState
        icon="lock"
        :title="t('video.common.noPermission')"
        :description="t('video.pending.noPermissionDesc')"
      />
    </DkElevatedCard>

    <!-- TAB 1: Pending Review Split Workspace -->
    <template v-else-if="activeTab === 'queue'">
      <DkFilterBar
        v-model:search="table.state.q"
        :search-placeholder="t('video.pending.searchPlaceholder')"
        :show-reset="table.hasActiveFilters.value"
        :loading="pendingQuery.isFetching.value"
        :reset-label="t('video.common.reset')"
        :refresh-label="t('video.common.refresh')"
        @reset="table.reset()"
        @refresh="pendingQuery.refetch()"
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
          <DkBadge tone="neutral" icon="command" size="sm">
            {{ t('video.pending.keyboardHint') }}
          </DkBadge>
        </template>
      </DkFilterBar>

      <DkSplitReviewPane list-width="400px" min-height="600px">
        <template #list>
          <DkElevatedCard padding="sm" class="dk-queue-panel">
            <div class="dk-queue-panel__head">
              <span class="dk-queue-panel__count dk-tabular">
                {{ t('video.pending.queueCount', { shown: filteredItems.length, total: totalPending }) }}
              </span>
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

            <div v-if="pendingQuery.isLoading.value && filteredItems.length === 0" class="dk-queue-skeletons">
              <div v-for="n in 5" :key="n" class="dk-queue-skeleton" />
            </div>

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
                  @click="jumpQueryToArchive"
                >
                  {{ t('video.pending.inspectInArchive', { q: table.state.q.trim() }) }}
                </DkButton>
              </div>
            </div>

            <div v-else class="dk-queue-list">
              <DkTonalRow
                v-for="item in filteredItems"
                :key="item.videoUuid"
                interactive
                class="dk-queue-row"
                :class="{ 'dk-queue-row--active': activeVideo?.videoUuid === item.videoUuid }"
                @click="selectVideo(item)"
              >
                <div class="dk-queue-row__inner">
                  <DkMediaThumb
                    :src="item.cover"
                    :alt="item.title"
                    :width="84"
                    :height="48"
                    rounded="sm"
                  />
                  <div class="dk-queue-row__body">
                    <span class="dk-queue-row__title">{{ item.title }}</span>
                    <span class="dk-queue-row__author">
                      {{ item.author.nickname || item.author.username || `UID ${item.author.uid}` }}
                      · {{ formatVideoDuration(item.duration) }}
                    </span>
                    <div class="dk-queue-row__tags">
                      <DkBadge v-if="item.format && item.format !== 'standard'" tone="info" size="sm">
                        {{ item.format }}
                      </DkBadge>
                      <DkBadge v-if="item.ageRating && item.ageRating !== 'all'" tone="warning" size="sm">
                        {{ item.ageRating }}
                      </DkBadge>
                      <span v-if="item.uploadedAt" class="dk-queue-row__time">
                        {{ formatDateTime(item.uploadedAt) }}
                      </span>
                    </div>
                  </div>
                </div>
              </DkTonalRow>
            </div>

            <footer class="dk-queue-pager">
              <select
                class="dk-pager-select"
                :value="table.state.pageSize"
                @change="e => { table.state.pageSize = Number((e.target as HTMLSelectElement).value); table.state.page = 1 }"
              >
                <option v-for="opt in pageSizeOptions" :key="opt" :value="opt">
                  {{ opt }} / {{ t('video.common.perPage') }}
                </option>
              </select>
              <div class="dk-queue-pager__btns">
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="chevron-left"
                  :disabled="table.state.page <= 1 || pendingQuery.isFetching.value"
                  @click="table.state.page = Math.max(1, table.state.page - 1)"
                />
                <span class="dk-pager-num dk-tabular">#{{ table.state.page }}</span>
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="chevron-right"
                  :disabled="!hasMorePending || pendingQuery.isFetching.value"
                  @click="table.state.page = table.state.page + 1"
                />
              </div>
            </footer>
          </DkElevatedCard>
        </template>

        <template #detail>
          <DkElevatedCard v-if="!activeVideo" padding="lg">
            <DkEmptyState
              icon="video"
              :title="t('video.pending.selectPromptTitle')"
              :description="t('video.pending.selectPromptDesc')"
            />
          </DkElevatedCard>

          <div v-else class="dk-review-detail">
            <!-- Preview & Metadata Card -->
            <DkElevatedCard padding="md" class="dk-detail-card">
              <div class="dk-detail-head">
                <div class="dk-detail-head__left">
                  <div class="dk-detail-head__badges">
                    <DkBadge tone="warning" icon="clock" size="sm">{{ activeVideo.status }}</DkBadge>
                    <DkBadge v-if="activeVideo.visibility" tone="neutral" size="sm">
                      {{ activeVideo.visibility }}
                    </DkBadge>
                    <DkBadge v-if="activeVideo.ageRating" tone="info" size="sm">
                      {{ activeVideo.ageRating }}
                    </DkBadge>
                    <DkBadge v-if="activeVideo.commercialDisclosure?.containsCommercialPromotion" tone="warning" icon="flag" size="sm">
                      {{ activeVideo.commercialDisclosure.disclosureLabel || t('video.pending.commercialBadge') }}
                    </DkBadge>
                  </div>
                  <h2 class="dk-detail-title">{{ activeVideo.title }}</h2>
                </div>

                <div class="dk-detail-head__actions">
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
                </div>
              </div>

              <VideoPreviewPlayer
                ref="playerRef"
                :video="activeVideo"
                :labels="playerLabels"
              />

              <div v-if="activeVideo.description" class="dk-description-box">
                <span class="dk-meta-label">{{ t('video.pending.descriptionLabel') }}</span>
                <p class="dk-description-text">{{ activeVideo.description }}</p>
              </div>

              <div class="dk-meta-grid">
                <DkTonalRow>
                  <span class="dk-meta-label">UUID</span>
                  <code class="dk-mono-code">{{ activeVideo.videoUuid }}</code>
                </DkTonalRow>
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.pending.authorLabel') }}</span>
                  <button
                    type="button"
                    class="dk-inline-link"
                    @click="openAuthorProfile(activeVideo.author.uid)"
                  >
                    {{ activeVideo.author.nickname || activeVideo.author.username || `UID ${activeVideo.author.uid}` }}
                    (UID {{ activeVideo.author.uid }})
                  </button>
                </DkTonalRow>
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.pending.categoryLabel') }}</span>
                  <span>
                    {{ [activeVideo.partition, activeVideo.subPartition, activeVideo.category].filter(Boolean).join(' / ') || '—' }}
                  </span>
                </DkTonalRow>
                <DkTonalRow>
                  <span class="dk-meta-label">{{ t('video.pending.copyrightLabel') }}</span>
                  <span>
                    {{ activeVideo.copyright || '—' }}
                    <template v-if="activeVideo.originalAuthor"> · {{ activeVideo.originalAuthor }}</template>
                  </span>
                </DkTonalRow>
                <DkTonalRow v-if="activeVideo.scheduledPublishAt">
                  <span class="dk-meta-label">{{ t('video.pending.scheduledAt') }}</span>
                  <span>{{ formatDateTime(activeVideo.scheduledPublishAt) }}</span>
                </DkTonalRow>
                <DkTonalRow v-if="activeVideo.commentPolicy">
                  <span class="dk-meta-label">{{ t('video.pending.commentPolicy') }}</span>
                  <DkBadge tone="neutral" size="sm">{{ activeVideo.commentPolicy.mode }}</DkBadge>
                </DkTonalRow>
              </div>

              <div v-if="activeVideo.tagIds.length > 0" class="dk-tag-strip">
                <span class="dk-meta-label">{{ t('video.pending.tagsLabel') }}</span>
                <div class="dk-chip-list">
                  <button
                    v-for="tagId in activeVideo.tagIds"
                    :key="tagId"
                    v-ripple
                    type="button"
                    class="dk-tag-pill"
                    @click="openTagDetail(tagId)"
                  >
                    <DkIcon name="tag" :size="12" />
                    <span class="dk-tabular">#{{ tagId }}</span>
                  </button>
                </div>
              </div>
            </DkElevatedCard>

            <!-- Review Decision Card -->
            <DkElevatedCard padding="md" class="dk-decision-card">
              <div class="dk-section-head">
                <div class="dk-section-head__title">
                  <DkIcon name="shield-check" :size="17" />
                  <h3 class="dk-section-title">{{ t('video.pending.decisionTitle') }}</h3>
                </div>
                <DkButton
                  variant="danger"
                  size="sm"
                  icon="trash"
                  @click="openDeleteDialog(activeVideo.videoUuid, activeVideo.title)"
                >
                  {{ t('video.pending.forceDeleteAction') }}
                </DkButton>
              </div>

              <!-- Approve block -->
              <div class="dk-decision-block">
                <div class="dk-approve-row">
                  <DkField
                    v-model="assignVideoIdInput"
                    type="number"
                    :label="t('video.pending.assignVideoIdLabel')"
                    :placeholder="t('video.pending.assignVideoIdPlaceholder')"
                    :supporting-text="t('video.pending.assignVideoIdHint')"
                  />
                  <DkButton
                    variant="filled"
                    icon="check-circle"
                    :loading="approving"
                    class="dk-approve-btn"
                    @click="handleApprove"
                  >
                    {{ t('video.pending.approveAction') }}
                  </DkButton>
                </div>
              </div>

              <!-- Reject block -->
              <div class="dk-decision-block">
                <span class="dk-meta-label">{{ t('video.pending.rejectTemplatesLabel') }}</span>
                <div class="dk-chip-list">
                  <button
                    v-for="tpl in rejectTemplates"
                    :key="tpl"
                    v-ripple
                    type="button"
                    class="dk-template-chip"
                    @click="applyRejectTemplate(tpl)"
                  >
                    <DkIcon name="plus" :size="12" />
                    <span>{{ tpl }}</span>
                  </button>
                </div>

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

                <div class="dk-decision-footer">
                  <DkButton
                    variant="tonal"
                    icon="x"
                    :loading="rejecting"
                    :disabled="rejectReasonRunes > 500"
                    @click="handleReject"
                  >
                    {{ t('video.pending.rejectAction') }}
                  </DkButton>
                </div>
              </div>
            </DkElevatedCard>
          </div>
        </template>
      </DkSplitReviewPane>
    </template>

    <!-- TAB 2: Archive Lookup & Force Deletion -->
    <template v-else>
      <div class="dk-archive-grid">
        <DkElevatedCard padding="md" class="dk-archive-card">
          <div class="dk-section-head">
            <div class="dk-section-head__title">
              <DkIcon name="search" :size="17" />
              <h2 class="dk-section-title">{{ t('video.archive.lookupTitle') }}</h2>
            </div>
          </div>
          <p class="dk-muted-copy">{{ t('video.archive.lookupDesc') }}</p>

          <div class="dk-inline-form">
            <DkField
              v-model="archiveLookupInput"
              :label="t('video.archive.refLabel')"
              :placeholder="t('video.archive.refPlaceholder')"
              @enter="runArchiveLookup()"
            />
            <DkButton
              variant="filled"
              icon="search"
              :loading="archiveLookingUp"
              @click="runArchiveLookup()"
            >
              {{ t('video.archive.lookupAction') }}
            </DkButton>
          </div>

          <p v-if="archiveLookupError" class="dk-error-note">{{ archiveLookupError }}</p>

          <div v-if="inspectedArchiveVideo" class="dk-inspected-box">
            <div class="dk-inspected-box__top">
              <DkMediaThumb
                :src="inspectedArchiveVideo.cover"
                :alt="inspectedArchiveVideo.title"
                :width="112"
                :height="64"
                rounded="sm"
              />
              <div class="dk-inspected-box__meta">
                <h3 class="dk-inspected-box__title">{{ inspectedArchiveVideo.title }}</h3>
                <div class="dk-chip-list">
                  <DkBadge tone="primary" size="sm">{{ inspectedArchiveVideo.status }}</DkBadge>
                  <DkBadge v-if="inspectedArchiveVideo.shortCode" tone="neutral" size="sm" class="dk-tabular">
                    {{ inspectedArchiveVideo.shortCode }}
                  </DkBadge>
                  <DkBadge v-if="inspectedArchiveVideo.videoId" tone="neutral" size="sm" class="dk-tabular">
                    #{{ inspectedArchiveVideo.videoId }}
                  </DkBadge>
                  <DkBadge tone="neutral" icon="clock" size="sm" class="dk-tabular">
                    {{ formatVideoDuration(inspectedArchiveVideo.duration) }}
                  </DkBadge>
                </div>
                <span class="dk-muted-line">
                  UUID: {{ inspectedArchiveVideo.videoUuid }} · UID {{ inspectedArchiveVideo.author.uid }}
                  · {{ formatNumber(inspectedArchiveVideo.watchedCount) }}
                </span>
              </div>
            </div>

            <div class="dk-decision-footer">
              <DkButton
                variant="tonal"
                size="sm"
                icon="user"
                @click="openAuthorProfile(inspectedArchiveVideo.author.uid)"
              >
                UID {{ inspectedArchiveVideo.author.uid }}
              </DkButton>
              <DkButton
                variant="tonal"
                size="sm"
                icon="message-square"
                @click="openInPatrol(inspectedArchiveVideo)"
              >
                {{ t('video.pending.openPatrol') }}
              </DkButton>
              <DkButton
                variant="danger"
                size="sm"
                icon="trash"
                @click="openDeleteDialog(inspectedArchiveVideo.videoUuid, inspectedArchiveVideo.title)"
              >
                {{ t('video.pending.forceDeleteAction') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>

        <DkElevatedCard padding="md" class="dk-archive-card">
          <div class="dk-section-head">
            <div class="dk-section-head__title">
              <DkIcon name="trash" :size="17" />
              <h2 class="dk-section-title">{{ t('video.archive.directDeleteTitle') }}</h2>
            </div>
            <DkBadge tone="danger" size="sm">DELETE</DkBadge>
          </div>
          <p class="dk-muted-copy">{{ t('video.archive.directDeleteDesc') }}</p>

          <div class="dk-inline-form">
            <DkField
              v-model="directDeleteUuidInput"
              :label="t('video.archive.uuidLabel')"
              :placeholder="t('video.archive.uuidPlaceholder')"
              @enter="requestDirectUuidDelete"
            />
            <DkButton
              variant="danger"
              icon="trash"
              :disabled="!directDeleteUuidInput.trim()"
              @click="requestDirectUuidDelete"
            >
              {{ t('video.pending.forceDeleteAction') }}
            </DkButton>
          </div>
        </DkElevatedCard>
      </div>

      <!-- Published Archive Catalog Search -->
      <DkElevatedCard padding="md" class="dk-catalog-card">
        <div class="dk-section-head">
          <div class="dk-section-head__title">
            <DkIcon name="film" :size="17" />
            <h2 class="dk-section-title">{{ t('video.archive.catalogTitle') }}</h2>
          </div>
          <DkBadge tone="neutral" size="sm" class="dk-tabular">
            {{ formatNumber(archiveCatalogQuery.data.value?.total ?? 0) }}
          </DkBadge>
        </div>

        <DkFilterBar
          v-model:search="archiveSearchQuery"
          :search-placeholder="t('video.archive.catalogSearchPlaceholder')"
          :show-reset="Boolean(archiveSearchQuery.trim())"
          :loading="archiveCatalogQuery.isFetching.value"
          :reset-label="t('video.common.reset')"
          :refresh-label="t('video.common.refresh')"
          @reset="archiveSearchQuery = ''; archiveCatalogPage = 1"
          @refresh="archiveCatalogQuery.refetch()"
        />

        <div class="dk-catalog-list">
          <DkEmptyState
            v-if="(archiveCatalogQuery.data.value?.items ?? []).length === 0 && !archiveCatalogQuery.isLoading.value"
            icon="film"
            :title="t('video.archive.catalogEmpty')"
          />
          <DkTonalRow
            v-for="vid in (archiveCatalogQuery.data.value?.items ?? [])"
            :key="vid.videoUuid"
          >
            <div class="dk-catalog-row__left">
              <DkMediaThumb
                :src="vid.cover"
                :alt="vid.title"
                :width="76"
                :height="44"
                rounded="sm"
              />
              <div class="dk-catalog-row__meta">
                <span class="dk-catalog-row__title">{{ vid.title }}</span>
                <span class="dk-muted-line">
                  {{ vid.shortCode || vid.videoUuid }} · UID {{ vid.author.uid }}
                  · {{ formatVideoDuration(vid.duration) }}
                  <template v-if="vid.uploadedAt"> · {{ formatDateTime(vid.uploadedAt) }}</template>
                </span>
              </div>
            </div>
            <div class="dk-catalog-row__actions">
              <DkButton
                variant="text"
                size="sm"
                icon="eye"
                @click="runArchiveLookup(vid.shortCode || vid.videoUuid)"
              >
                {{ t('video.archive.inspectAction') }}
              </DkButton>
              <DkButton
                variant="danger"
                size="sm"
                icon="trash"
                @click="openDeleteDialog(vid.videoUuid, vid.title)"
              >
                {{ t('video.common.delete') }}
              </DkButton>
            </div>
          </DkTonalRow>
        </div>

        <div v-if="archiveCatalogPage > 1 || archiveCatalogQuery.data.value?.hasMore" class="dk-queue-pager">
          <div class="dk-queue-pager__btns">
            <DkButton
              variant="tonal"
              size="sm"
              icon="chevron-left"
              :disabled="archiveCatalogPage <= 1 || archiveCatalogQuery.isFetching.value"
              @click="archiveCatalogPage = Math.max(1, archiveCatalogPage - 1)"
            />
            <span class="dk-pager-num dk-tabular">#{{ archiveCatalogPage }}</span>
            <DkButton
              variant="tonal"
              size="sm"
              icon="chevron-right"
              :disabled="!archiveCatalogQuery.data.value?.hasMore || archiveCatalogQuery.isFetching.value"
              @click="archiveCatalogPage = archiveCatalogPage + 1"
            />
          </div>
        </div>
      </DkElevatedCard>
    </template>

    <!-- Force Delete Video Danger Confirmation Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteDialogOpen"
      :title="t('video.pending.deleteConfirmTitle')"
      :impact-summary="t('video.pending.deleteConfirmImpact', { title: deleteTargetTitle, uuid: deleteTargetUuid })"
      confirm-keyword="DELETE"
      :require-reason="true"
      :reason-label="t('video.common.auditReason')"
      :reason-placeholder="t('video.pending.deleteReasonPlaceholder')"
      :keyword-label="t('video.common.confirmKeywordLabel')"
      :confirm-label="t('video.pending.forceDeleteAction')"
      :cancel-label="t('video.common.cancel')"
      :loading="deleting"
      @confirm="confirmDeleteVideo"
    />
  </div>
</template>

<style scoped>
.dk-video-page {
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

.dk-queue-panel {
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
  font-size: 12px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-queue-panel__nav {
  display: flex;
  align-items: center;
  gap: 2px;
}

.dk-queue-skeletons {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-queue-skeleton {
  height: 68px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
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

.dk-queue-row {
  padding: 9px 10px;
}

.dk-queue-row--active {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 62%, var(--md-sys-color-surface-container-low));
}

.dk-queue-row__inner {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  min-width: 0;
}

.dk-queue-row__body {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-queue-row__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-queue-row__author {
  font-size: 11.5px;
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
}

.dk-queue-row__time {
  font-size: 11px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-queue-pager {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-top: 4px;
}

.dk-queue-pager__btns {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}

.dk-pager-select {
  height: 30px;
  padding: 0 10px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 12px;
}

.dk-pager-num {
  min-width: 28px;
  text-align: center;
  font-size: 12px;
  font-weight: 600;
}

.dk-review-detail {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-detail-card,
.dk-decision-card,
.dk-archive-card,
.dk-catalog-card {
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

.dk-detail-head__badges,
.dk-detail-head__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-detail-title {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
  line-height: 1.3;
}

.dk-description-box {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-description-text {
  margin: 0;
  font-size: 13px;
  line-height: 1.55;
  white-space: pre-wrap;
  word-break: break-word;
}

.dk-meta-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.dk-meta-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-mono-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface);
  word-break: break-all;
}

.dk-inline-link {
  border: none;
  background: transparent;
  padding: 0;
  color: var(--md-sys-color-primary);
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.dk-inline-link:hover {
  text-decoration: underline;
}

.dk-tag-strip {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dk-chip-list {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-tag-pill,
.dk-template-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 160ms var(--dk-ease-out-smooth);
}

.dk-tag-pill:hover,
.dk-template-chip:hover {
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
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

.dk-decision-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-approve-row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 12px;
}

.dk-approve-row > :first-child {
  flex: 1 1 240px;
}

.dk-approve-btn {
  margin-top: 4px;
}

.dk-decision-footer {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.dk-archive-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.dk-muted-copy {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.5;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-inline-form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 10px;
}

.dk-inline-form > :first-child {
  flex: 1 1 220px;
}

.dk-error-note {
  margin: 0;
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-error-container);
  color: var(--md-sys-color-on-error-container);
  font-size: 12.5px;
}

.dk-inspected-box {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-inspected-box__top {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.dk-inspected-box__meta {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-inspected-box__title {
  margin: 0;
  font-size: 14.5px;
  font-weight: 600;
}

.dk-muted-line {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-all;
}

.dk-catalog-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-catalog-row__left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-catalog-row__meta {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.dk-catalog-row__title {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-catalog-row__actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

@media (max-width: 960px) {
  .dk-meta-grid,
  .dk-archive-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
