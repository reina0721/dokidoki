<script setup lang="ts">
import type { UserDetailSlotContext } from '@dokidoki/contracts'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkElevatedCard,
  DkEmptyState,
  DkIcon,
  DkMediaThumb,
  DkTonalRow,
  useToast,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { formatVideoDuration, type VideoItem } from '../api/videoApi.ts'
import { usePublishedVideosPagedQuery } from '../composables/useVideoQueries.ts'

const props = defineProps<{
  slotContext?: Partial<UserDetailSlotContext> & Record<string, unknown>
  contributionId?: string
}>()

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()

const page = ref(1)
const pageSize = 8

const targetUid = computed<number | undefined>(() => {
  const raw = props.slotContext?.uid
  if (typeof raw === 'number' && Number.isInteger(raw) && raw > 0) {
    return raw
  }
  return undefined
})

watch(targetUid, () => {
  page.value = 1
})

const uploadsQuery = usePublishedVideosPagedQuery({
  authorUid: targetUid,
  page,
  pageSize,
  sortBy: 'uploadedAt',
  sortOrder: 'desc',
  enabled: () => targetUid.value !== undefined,
})

const videos = computed<VideoItem[]>(() => [...(uploadsQuery.data.value?.items ?? [])])
const totalCount = computed(() => uploadsQuery.data.value?.total ?? videos.value.length)
const hasMore = computed(() => Boolean(uploadsQuery.data.value?.hasMore))

function openVideoInConsole(video: VideoItem) {
  void navigateToEntity({
    kind: 'video',
    videoUuid: video.videoUuid,
    videoId: video.videoId,
    shortCode: video.shortCode,
  })
}

async function copyVideoUuid(videoUuid: string) {
  if (typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(videoUuid)
    toast.info(t('video.common.copied'))
  } catch {
    // Ignore clipboard restrictions
  }
}
</script>

<template>
  <DkElevatedCard padding="md" class="dk-user-uploads-card">
    <div class="dk-user-uploads__head">
      <div class="dk-user-uploads__title-group">
        <DkIcon name="video" :size="17" />
        <h3 class="dk-user-uploads__title">{{ t('video.slot.userUploadsTitle') }}</h3>
        <DkBadge tone="neutral" size="sm" class="dk-tabular">
          {{ formatNumber(totalCount) }}
        </DkBadge>
      </div>
      <DkButton
        variant="text"
        size="sm"
        icon="refresh"
        :loading="uploadsQuery.isFetching.value"
        @click="uploadsQuery.refetch()"
      >
        {{ t('video.common.refresh') }}
      </DkButton>
    </div>

    <div v-if="uploadsQuery.isLoading.value && videos.length === 0" class="dk-user-uploads__skeletons">
      <div v-for="n in 3" :key="n" class="dk-user-uploads__skeleton" />
    </div>

    <DkEmptyState
      v-else-if="uploadsQuery.isError.value"
      icon="alert-triangle"
      :title="t('video.slot.userUploadsError')"
      :action-label="t('video.common.refresh')"
      @action="uploadsQuery.refetch()"
    />

    <DkEmptyState
      v-else-if="videos.length === 0"
      icon="film"
      :title="t('video.slot.userUploadsEmpty')"
      :description="t('video.slot.userUploadsEmptyDesc')"
    />

    <div v-else class="dk-user-uploads__list">
      <DkTonalRow
        v-for="item in videos"
        :key="item.videoUuid"
        interactive
        :action-label="item.title"
        @click="openVideoInConsole(item)"
      >
        <div class="dk-user-uploads__row-left">
          <DkMediaThumb
            :src="item.cover"
            :alt="item.title"
            :width="72"
            :height="42"
            rounded="sm"
          />
          <div class="dk-user-uploads__meta">
            <span class="dk-user-uploads__video-title">{{ item.title }}</span>
            <div class="dk-user-uploads__sub">
              <span v-if="item.shortCode" class="dk-tabular">{{ item.shortCode }}</span>
              <span v-else-if="item.videoId" class="dk-tabular">#{{ item.videoId }}</span>
              <span class="dk-tabular">{{ formatVideoDuration(item.duration) }}</span>
              <span class="dk-tabular">
                {{ t('video.slot.viewsCount', { count: formatNumber(item.watchedCount) }) }}
              </span>
              <span v-if="item.uploadedAt">{{ formatDateTime(item.uploadedAt) }}</span>
            </div>
          </div>
        </div>

        <template #actions>
          <div class="dk-user-uploads__row-right">
            <DkBadge
              v-if="item.format && item.format !== 'standard'"
              tone="info"
              size="sm"
            >
              {{ item.format }}
            </DkBadge>
            <DkButton
              variant="text"
              size="sm"
              icon="copy"
              @click="copyVideoUuid(item.videoUuid)"
            >
              UUID
            </DkButton>
            <DkButton
              variant="tonal"
              size="sm"
              icon="external-link"
              @click="openVideoInConsole(item)"
            >
              {{ t('video.slot.inspectVideo') }}
            </DkButton>
          </div>
        </template>
      </DkTonalRow>
    </div>

    <div v-if="page > 1 || hasMore" class="dk-user-uploads__pager">
      <DkIconButton
        variant="tonal"
        icon="chevron-left"
        :label="t('video.common.previousPage')"
        :disabled="page <= 1 || uploadsQuery.isFetching.value"
        @click="page = Math.max(1, page - 1)"
      />
      <span class="dk-user-uploads__page-num dk-tabular">#{{ page }}</span>
      <DkIconButton
        variant="tonal"
        icon="chevron-right"
        :label="t('video.common.nextPage')"
        :disabled="!hasMore || uploadsQuery.isFetching.value"
        @click="page = page + 1"
      />
    </div>
  </DkElevatedCard>
</template>

<style scoped>
.dk-user-uploads__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-user-uploads__title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-user-uploads__title {
  margin: 0;
  font-size: 14.5px;
  font-weight: 600;
}

.dk-user-uploads__skeletons {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-user-uploads__skeleton {
  height: 58px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-user-uploads__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-user-uploads__row-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  flex: 1 1 auto;
}

.dk-user-uploads__meta {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.dk-user-uploads__video-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-user-uploads__sub {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-user-uploads__row-right {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.dk-user-uploads__pager {
  margin-top: 12px;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.dk-user-uploads__page-num {
  min-width: 28px;
  text-align: center;
  font-size: 12px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
