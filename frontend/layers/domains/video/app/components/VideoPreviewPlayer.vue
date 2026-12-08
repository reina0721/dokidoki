<script setup lang="ts">
import {
  DkBadge,
  DkButton,
  DkIcon,
  DkMediaThumb,
  disposeMediaElement,
  vRipple,
} from '@dokidoki/ui'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  formatVideoDuration,
  isPlayableMediaUrl,
  type VideoItem,
  type VideoPart,
} from '../api/videoApi.ts'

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

const videoElRef = ref<HTMLVideoElement | null>(null)
const activePartIndex = ref(0)
const playbackError = ref(false)
const posterOnly = ref(false)

const parts = computed<VideoPart[]>(() => props.video.parts ?? [])

const currentPart = computed<VideoPart | null>(() => {
  if (parts.value.length === 0) return null
  return parts.value[activePartIndex.value] ?? parts.value[0] ?? null
})

const currentPartUrl = computed<string>(() => {
  const link = currentPart.value?.link?.trim() ?? ''
  return isPlayableMediaUrl(link) ? link : ''
})

function teardownDecoder() {
  disposeMediaElement(videoElRef.value)
}

// Synchronously tear down hardware video decoder buffer BEFORE Vue patches a new stream source
// when switching active pending video items or multi-part episodes.
watch(
  () => [props.video.videoUuid, activePartIndex.value, currentPartUrl.value] as const,
  ([nextUuid], [prevUuid]) => {
    teardownDecoder()
    playbackError.value = false
    if (nextUuid !== prevUuid && activePartIndex.value !== 0) {
      activePartIndex.value = 0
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
        preload="metadata"
        playsinline
        @error="playbackError = true"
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
        <code v-if="currentPart?.link" class="dk-video-player__raw-link">
          {{ labels.rawLinkLabel ? `${labels.rawLinkLabel}: ` : '' }}{{ currentPart.link }}
        </code>
      </div>
    </div>

    <div class="dk-video-player__toolbar">
      <div class="dk-video-player__badges">
        <DkBadge tone="neutral" icon="clock" size="sm" class="dk-tabular">
          {{ formatVideoDuration(currentPart?.duration ?? video.duration) }}
        </DkBadge>
        <DkBadge v-if="video.format" tone="info" icon="film" size="sm">
          {{ video.format }}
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
        <a
          v-if="currentPartUrl"
          :href="currentPartUrl"
          target="_blank"
          rel="noopener noreferrer"
          class="dk-video-player__ext-link"
        >
          <DkIcon name="external-link" :size="13" />
          <span>{{ labels.openExternal || 'Open Stream' }}</span>
        </a>
      </div>
    </div>

    <div v-if="parts.length > 1" class="dk-video-player__parts">
      <button
        v-for="(part, idx) in parts"
        :key="part.partId ?? idx"
        v-ripple
        type="button"
        class="dk-video-player__part-pill"
        :class="{ 'dk-video-player__part-pill--active': idx === activePartIndex }"
        @click="selectPart(idx)"
      >
        <span class="dk-tabular">{{ labels.partPrefix || 'P' }}{{ part.partId ?? idx + 1 }}</span>
        <span class="dk-video-player__part-title">{{ part.title }}</span>
        <span v-if="part.duration" class="dk-video-player__part-dur dk-tabular">
          {{ formatVideoDuration(part.duration) }}
        </span>
      </button>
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
  background: #0d1017;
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
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-video-player__raw-link {
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 4px 10px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
  font-size: 11.5px;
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

.dk-video-player__ext-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-primary);
  font-size: 12px;
  font-weight: 500;
  text-decoration: none;
  transition: background-color 160ms var(--dk-ease-out-smooth);
}

.dk-video-player__ext-link:hover {
  background: var(--md-sys-color-surface-container);
}

.dk-video-player__parts {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dk-video-player__part-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 240px;
  padding: 6px 11px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
  font-family: inherit;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  transition:
    background-color 160ms var(--dk-ease-out-smooth),
    color 160ms var(--dk-ease-out-smooth);
}

.dk-video-player__part-pill:hover {
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface);
}

.dk-video-player__part-pill--active {
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
}

.dk-video-player__part-title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-video-player__part-dur {
  font-size: 11px;
  opacity: 0.78;
}
</style>
