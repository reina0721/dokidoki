<script setup lang="ts">
import type { UserDetailSlotContext } from '~/sdk'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkEmptyState,
  DkIcon,
  DkIconButton,
  DkMediaThumb,
  DkSection,
  DkSkeleton,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
} from '~/ui'
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { formatVideoDuration, type VideoItem } from '../api/videoApi.ts'
import { usePublishedVideosPagedQuery } from '../composables/useVideoQueries.ts'

const props = defineProps<{
  slotContext?: Partial<UserDetailSlotContext> & Record<string, unknown>
  contributionId?: string
}>()

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { navigateToEntity } = useEntityNavigator()
const router = useRouter()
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

const videos = computed<readonly VideoItem[]>(() => uploadsQuery.data.value?.items ?? [])
const totalCount = computed(() => uploadsQuery.data.value?.total ?? videos.value.length)
const hasMore = computed(() => Boolean(uploadsQuery.data.value?.hasMore))

async function openVideoInConsole(video: VideoItem) {
  const navigated = await navigateToEntity({
    kind: 'video',
    videoUuid: video.videoUuid,
    videoId: video.videoId,
    shortCode: video.shortCode,
  })
  if (!navigated) {
    const token = (
      video.shortCode
      || video.videoUuid
      || (video.videoId && video.videoId > 0 ? String(video.videoId) : '')
    ).trim()
    if (token) {
      await router.push(`/video/patrol?q=${encodeURIComponent(token)}`)
    }
  }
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
  <DkSection
    class="dk-user-uploads-card"
    :busy="uploadsQuery.isFetching.value && uploadsQuery.data.value !== undefined"
  >
    <template #header>
      <DkStack direction="row" gap="sm" align="center">
        <DkIcon name="video" :size="17" />
        <DkText as="h3" variant="card-title">{{ t('video.slot.userUploadsTitle') }}</DkText>
        <DkBadge tone="neutral" size="sm" class="dk-tabular">
          {{ formatNumber(totalCount) }}
        </DkBadge>
      </DkStack>
    </template>
    <template #actions>
      <DkButton
        variant="text"
        size="sm"
        icon="refresh"
        :loading="uploadsQuery.isFetching.value"
        @click="uploadsQuery.refetch()"
      >
        {{ t('video.common.refresh') }}
      </DkButton>
    </template>

    <DkSkeleton
      v-if="uploadsQuery.isPending.value && uploadsQuery.data.value === undefined"
      variant="queue"
      :lines="3"
    />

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

    <DkStack v-else gap="sm" class="dk-user-uploads__list">
      <DkTonalRow
        v-for="item in videos"
        :key="item.videoUuid"
        interactive
        :action-label="item.title"
        @click="openVideoInConsole(item)"
      >
        <DkCellMeta :primary="item.title">
          <template #leading>
            <DkMediaThumb
              :src="item.cover"
              :alt="item.title"
              :width="72"
              :height="42"
              rounded="sm"
            />
          </template>
          <template #secondary>
            <DkStack direction="row" gap="sm" align="center" wrap>
              <span v-if="item.shortCode" class="dk-tabular">{{ item.shortCode }}</span>
              <span v-else-if="item.videoId" class="dk-tabular">#{{ item.videoId }}</span>
              <span class="dk-tabular">{{ formatVideoDuration(item.duration) }}</span>
              <span class="dk-tabular">
                {{ t('video.slot.viewsCount', { count: formatNumber(item.watchedCount) }) }}
              </span>
              <span v-if="item.uploadedAt">{{ formatDateTime(item.uploadedAt) }}</span>
            </DkStack>
          </template>
        </DkCellMeta>

        <template #actions>
          <DkStack direction="row" gap="xs" align="center">
            <DkBadge
              v-if="item.format && item.format !== 'standard'"
              tone="info"
              size="sm"
            >
              {{ te(null, item.format) }}
            </DkBadge>
            <DkButton
              variant="text"
              size="sm"
              icon="copy"
              @click.stop="copyVideoUuid(item.videoUuid)"
            >
              UUID
            </DkButton>
            <DkButton
              variant="tonal"
              size="sm"
              icon="external-link"
              @click.stop="openVideoInConsole(item)"
            >
              {{ t('video.slot.inspectVideo') }}
            </DkButton>
          </DkStack>
        </template>
      </DkTonalRow>
    </DkStack>

    <template v-if="page > 1 || hasMore" #footer>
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
    </template>
  </DkSection>
</template>

<style scoped>
.dk-user-uploads__page-num {
  min-width: 28px;
  text-align: center;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-on-surface-variant);
}
</style>
