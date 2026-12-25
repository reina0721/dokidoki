<script setup lang="ts">
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkRadio,
  DkBadge,
  DkButton,
  DkMediaThumb,
  disposeMediaElement,
  useUiPreferences,
} from '~/ui'
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import {
  formatVideoDuration,
  isPlayableMediaUrl,
  type VideoItem,
  type VideoPart,
} from '../api/videoApi.ts'
import { useAdminVideoPlaybackQuery } from '../composables/useVideoQueries.ts'

export interface VideoPreviewLabels {
  noStreamSource?: string
  playbackError?: string
  posterModeOn?: string
  posterModeOff?: string
  partPrefix?: string
  openExternal?: string
  rawLinkLabel?: string
}

const props = withDefaults(
  defineProps<{
    video: VideoItem
    labels?: VideoPreviewLabels
  }>(),
  {
    labels: () => ({}),
  },
)

const { te } = useConsoleI18n()
const uiPrefs = useUiPreferences()
const videoElRef = ref<HTMLVideoElement | null>(null)
const partGroupName = useId()
const activePartIndex = ref(0)
const playbackError = ref(false)
const isDisposing = ref(false)
const posterOnly = ref(uiPrefs.dataSaver.value)

watch(uiPrefs.dataSaver, (enabled) => {
  posterOnly.value = enabled
})

const parts = computed<VideoPart[]>(() => props.video.parts ?? [])

const currentPart = computed<VideoPart | null>(() => {
  if (parts.value.length === 0) return null
  return parts.value[activePartIndex.value] ?? parts.value[0] ?? null
})

const activePartId = computed(() => String(currentPart.value?.partId ?? activePartIndex.value + 1))

const adminPlaybackQ = useAdminVideoPlaybackQuery(
  () => props.video.videoUuid || String(props.video.videoId ?? ''),
  activePartId,
  () => Boolean(props.video.videoUuid || props.video.videoId),
)

const supportsNativeHls = computed(() => {
  if (typeof document === 'undefined') return false
  const probe = document.createElement('video')
  return Boolean(probe.canPlayType('application/vnd.apple.mpegurl'))
})

const currentPartUrl = computed<string>(() => {
  const pb = adminPlaybackQ.data.value
  if (pb) {
    if (supportsNativeHls.value && pb.hlsMasterUrl && isPlayableMediaUrl(pb.hlsMasterUrl)) {
      return pb.hlsMasterUrl
    }
    if (pb.fallbackPreviewUrl && isPlayableMediaUrl(pb.fallbackPreviewUrl)) {
      return pb.fallbackPreviewUrl
    }
    if (pb.hlsMasterUrl && isPlayableMediaUrl(pb.hlsMasterUrl)) {
      return pb.hlsMasterUrl
    }
  }
  const link = currentPart.value?.link?.trim() ?? ''
  return isPlayableMediaUrl(link) ? link : ''
})

const renditionSummary = computed<string>(() => {
  const renditions = adminPlaybackQ.data.value?.renditions ?? []
  if (renditions.length === 0) return ''
  const maxHeight = Math.max(...renditions.map(r => r.height || 0))
  const hasHdr = renditions.some(r => r.hdr)
  return maxHeight > 0 ? `${maxHeight}p${hasHdr ? ' HDR' : ''}` : ''
})

function teardownDecoder() {
  isDisposing.value = true
  disposeMediaElement(videoElRef.value)
  void nextTick(() => {
    isDisposing.value = false
  })
}

function onVideoError(event: Event) {
  if (isDisposing.value || posterOnly.value || !currentPartUrl.value) return
  const el = (event.currentTarget as HTMLVideoElement | null) ?? videoElRef.value
  const activeSrc = el?.getAttribute('src')?.trim() ?? ''
  if (!activeSrc) return
  playbackError.value = true
}

// Synchronously tear down hardware video decoder buffer BEFORE Vue patches a new stream source
// when switching active video items or multi-part episodes.
watch(
  () => [props.video.videoUuid, activePartIndex.value, currentPartUrl.value] as const,
  ([nextUuid], [prevUuid]) => {
    teardownDecoder()
    playbackError.value = false
    if (nextUuid !== prevUuid && activePartIndex.value !== 0) {
      activePartIndex.value = 0
    }
    if (nextUuid !== prevUuid && uiPrefs.dataSaver.value) {
      posterOnly.value = true
    }
    void nextTick(() => {
      if (videoElRef.value && currentPartUrl.value && !posterOnly.value) {
        if (videoElRef.value.getAttribute('src') !== currentPartUrl.value) {
          videoElRef.value.setAttribute('src', currentPartUrl.value)
        }
      }
    })
  },
  { flush: 'sync' },
)

watch(
  posterOnly,
  (isPoster) => {
    if (isPoster) {
      teardownDecoder()
    }
  },
  { flush: 'sync' },
)

onBeforeUnmount(() => {
  teardownDecoder()
})

function selectPart(index: number) {
  if (index === activePartIndex.value) return
  teardownDecoder()
  playbackError.value = false
  activePartIndex.value = index
}

function togglePosterMode() {
  if (!posterOnly.value) {
    teardownDecoder()
  }
  playbackError.value = false
  posterOnly.value = !posterOnly.value
}

defineExpose({
  videoElRef,
  teardownDecoder,
})
</script>

<template>
  <div class="dk-video-player">
    <div class="dk-video-player__stage">
      <video
        v-if="currentPartUrl && !posterOnly && !playbackError"
        ref="videoElRef"
        class="dk-video-player__video"
        :src="currentPartUrl"
        :poster="video.cover || undefined"
        controls
        :preload="uiPrefs.dataSaver.value ? 'none' : 'metadata'"
        playsinline
        @error="onVideoError"
      />

      <div v-else class="dk-video-player__fallback">
        <DkMediaThumb
          :src="video.cover"
          :alt="video.title"
          :width="240"
          :height="135"
          rounded="md"
        />
        <p class="dk-video-player__fallback-text">
          <template v-if="playbackError">
            {{ labels.playbackError || 'Stream cannot be decoded in browser; verify transcode or source URL.' }}
          </template>
          <template v-else-if="posterOnly">
            {{ labels.posterModeOn || 'Poster preview mode enabled (decoder released).' }}
          </template>
          <template v-else>
            {{ labels.noStreamSource || 'No directly playable stream URL attached to this part.' }}
          </template>
        </p>
        <code v-if="currentPart?.link || adminPlaybackQ.data.value?.sourceLink" class="dk-video-player__raw-link">
          {{ labels.rawLinkLabel ? `${labels.rawLinkLabel}: ` : '' }}{{ adminPlaybackQ.data.value?.sourceLink || currentPart?.link }}
        </code>
      </div>
    </div>

    <div class="dk-video-player__toolbar">
      <div class="dk-video-player__badges">
        <DkBadge tone="neutral" icon="clock" size="sm" class="dk-tabular">
          {{ formatVideoDuration(currentPart?.duration ?? adminPlaybackQ.data.value?.durationSeconds ?? video.duration) }}
        </DkBadge>
        <DkBadge v-if="video.format" tone="info" icon="film" size="sm">
          {{ te(null, video.format) }}
        </DkBadge>
        <DkBadge v-if="renditionSummary" tone="success" size="sm" class="dk-tabular">
          {{ renditionSummary }}
        </DkBadge>
        <DkBadge v-if="video.aspectWidth && video.aspectHeight" tone="neutral" size="sm" class="dk-tabular">
          {{ video.aspectWidth }}×{{ video.aspectHeight }}
        </DkBadge>
        <DkBadge v-if="parts.length > 1" tone="primary" icon="layers" size="sm" class="dk-tabular">
          P{{ activePartIndex + 1 }} / {{ parts.length }}
        </DkBadge>
      </div>

      <div class="dk-video-player__controls">
        <DkButton
          v-if="currentPartUrl"
          variant="text"
          size="sm"
          :icon="posterOnly ? 'play' : 'eye-off'"
          @click="togglePosterMode"
        >
          {{ posterOnly ? (labels.posterModeOff || 'Load Stream') : (labels.posterModeOn || 'Poster Only') }}
        </DkButton>
        <DkButton
          v-if="currentPartUrl"
          variant="tonal"
          size="sm"
          icon="external-link"
          :href="currentPartUrl"
          target="_blank"
          rel="noopener noreferrer"
        >
          {{ labels.openExternal || 'Open Stream' }}
        </DkButton>
      </div>
    </div>

    <div v-if="parts.length > 1" class="dk-video-player__parts">
      <DkRadio
        v-for="(part, idx) in parts"
        :key="part.partId ?? idx"
        :name="partGroupName"
        :value="String(idx)"
        :model-value="String(activePartIndex)"
        @update:model-value="selectPart(idx)"
      >
        <span class="dk-tabular">{{ labels.partPrefix || 'P' }}{{ part.partId ?? idx + 1 }}</span>
        <span class="dk-video-player__part-title">{{ part.title }}</span>
        <span v-if="part.duration" class="dk-video-player__part-dur dk-tabular">
          {{ formatVideoDuration(part.duration) }}
        </span>
      </DkRadio>
    </div>
  </div>
</template>

<style scoped>
.dk-video-player {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-video-player__stage {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 9;
  max-height: 400px;
  border-radius: var(--dk-radius-lg);
  overflow: hidden;
  background: var(--md-sys-color-surface-container-highest);
  display: flex;
  align-items: center;
  justify-content: center;
}

.dk-video-player__video {
  width: 100%;
  height: 100%;
  object-fit: contain;
  background: var(--dk-surface-inset);
  display: block;
}

.dk-video-player__fallback {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  padding: 20px;
  text-align: center;
  max-width: 100%;
}

.dk-video-player__fallback-text {
  margin: 0;
  font-size: var(--dk-text-sm);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-video-player__raw-link {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 4px 10px;
  border-radius: var(--dk-radius-sm);
  background: var(--dk-surface-subtle);
  color: var(--md-sys-color-on-surface-variant);
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-2xs);
}

.dk-video-player__toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-video-player__badges,
.dk-video-player__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-video-player__parts {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dk-video-player__part-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-video-player__part-dur {
  font-size: var(--dk-text-2xs);
  opacity: 0.78;
}
</style>
