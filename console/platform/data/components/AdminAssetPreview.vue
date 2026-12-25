<script setup lang="ts">
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkDialog,
  DkElevatedCard,
  DkIcon,
  DkMediaThumb,
  DkStack,
  DkText,
} from '~/ui'
import { computed, ref } from 'vue'
import { isLikelyImageAsset, isLikelyVideoAsset, resolveAdminMediaUrl } from '../utils/mediaUrl.ts'

export interface AdminPreviewItem {
  key: string
  label?: string
  caption?: string
}

const props = withDefaults(
  defineProps<{
    assets: readonly (string | AdminPreviewItem)[]
    thumbWidth?: number
    thumbHeight?: number
    emptyText?: string
  }>(),
  {
    thumbWidth: 112,
    thumbHeight: 84,
    emptyText: undefined,
  },
)

const { t } = useConsoleI18n()

const normalized = computed<AdminPreviewItem[]>(() =>
  props.assets
    .map(item => (typeof item === 'string' ? { key: item.trim() } : { ...item, key: item.key.trim() }))
    .filter(item => item.key.length > 0),
)

const lightboxOpen = ref(false)
const activeItem = ref<AdminPreviewItem | null>(null)

const activeRawUrl = computed(() => (activeItem.value ? resolveAdminMediaUrl(activeItem.value.key, 'original') : null))
const activeMediumUrl = computed(() => (activeItem.value ? resolveAdminMediaUrl(activeItem.value.key, 'medium') : null))
const activeIsVideo = computed(() => (activeItem.value ? isLikelyVideoAsset(activeItem.value.key) : false))
const activeIsImage = computed(() => (activeItem.value ? isLikelyImageAsset(activeItem.value.key) : false))

function inspect(item: AdminPreviewItem) {
  activeItem.value = item
  lightboxOpen.value = true
}
</script>

<template>
  <div v-if="normalized.length" class="dk-asset-preview-grid">
    <DkElevatedCard
      v-for="(item, idx) in normalized"
      :key="`${item.key}-${idx}`"
      interactive
      padding="sm"
      class="dk-asset-preview-card"
      @click="inspect(item)"
    >
      <DkStack gap="xs" align="start">
        <DkMediaThumb
          v-if="isLikelyImageAsset(item.key)"
          :src="item.key"
          :alt="item.label || item.key"
          :width="thumbWidth"
          :height="thumbHeight"
          rounded="md"
        />
        <div
          v-else
          class="dk-asset-preview-placeholder"
          :style="{ width: `${thumbWidth}px`, height: `${thumbHeight}px` }"
        >
          <DkIcon :name="isLikelyVideoAsset(item.key) ? 'video' : 'file-text'" :size="24" />
          <DkBadge size="sm" tone="neutral">
            {{ isLikelyVideoAsset(item.key) ? 'VIDEO' : 'FILE' }}
          </DkBadge>
        </div>
        <DkText v-if="item.label" variant="caption" truncate class="dk-asset-preview-label">
          {{ item.label }}
        </DkText>
        <DkText as="code" variant="mono" tone="muted" truncate class="dk-asset-preview-key">
          {{ item.key }}
        </DkText>
      </DkStack>
    </DkElevatedCard>
  </div>
  <DkText v-else variant="caption" tone="muted">
    {{ emptyText ?? t('data.mediaEmpty') }}
  </DkText>

  <DkDialog
    v-model:open="lightboxOpen"
    :title="activeItem?.label || t('data.mediaPreviewTitle')"
    :description="activeItem?.caption || activeItem?.key"
    size="lg"
  >
    <div v-if="activeItem && activeRawUrl" class="dk-asset-lightbox">
      <video
        v-if="activeIsVideo"
        :src="activeRawUrl"
        controls
        preload="metadata"
        class="dk-asset-lightbox__media"
      />
      <img
        v-else-if="activeIsImage"
        :src="activeMediumUrl || activeRawUrl"
        :alt="activeItem.label || activeItem.key"
        class="dk-asset-lightbox__media"
      />
      <DkStack v-else gap="sm" align="center" class="dk-asset-lightbox__file">
        <DkIcon name="file-text" :size="36" />
        <DkText as="code" variant="mono">{{ activeItem.key }}</DkText>
      </DkStack>
    </div>
    <template #footer>
      <DkButton
        v-if="activeRawUrl"
        variant="tonal"
        icon="external-link"
        :href="activeRawUrl"
        target="_blank"
        rel="noopener noreferrer"
      >
        {{ t('data.mediaOpenRaw') }}
      </DkButton>
    </template>
  </DkDialog>
</template>

<style scoped>
.dk-asset-preview-grid {
  display: flex;
  flex-wrap: wrap;
  gap: var(--dk-space-2);
}

.dk-asset-preview-card {
  max-width: 152px;
}

.dk-asset-preview-placeholder {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-asset-preview-label,
.dk-asset-preview-key {
  max-width: 128px;
}

.dk-asset-lightbox {
  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 220px;
  padding: var(--dk-space-2);
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.dk-asset-lightbox__media {
  max-width: 100%;
  max-height: 68dvh;
  border-radius: var(--dk-radius-sm);
  object-fit: contain;
}

.dk-asset-lightbox__file {
  padding: var(--dk-space-6);
}
</style>
