<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import DkIcon from './DkIcon.vue'
import { useUiPreferences } from './preference-context.ts'

const props = withDefaults(
  defineProps<{
    src?: string | null
    alt?: string
    width?: number
    height?: number
    rounded?: 'sm' | 'md' | 'full'
    dataSaver?: boolean
  }>(),
  {
    alt: '',
    width: 48,
    height: 36,
    rounded: 'sm',
    dataSaver: undefined,
  },
)

const uiPrefs = useUiPreferences()
const effectiveDataSaver = computed(() => props.dataSaver ?? uiPrefs.dataSaver.value)
const failed = ref(false)
watch(() => props.src, () => { failed.value = false })
</script>

<template>
  <div
    class="dk-thumb"
    :class="`dk-thumb--${rounded}`"
    :style="{ width: `${width}px`, height: `${height}px` }"
  >
    <img
      v-if="src && !failed && !effectiveDataSaver"
      :src="src"
      :alt="alt"
      loading="lazy"
      decoding="async"
      class="dk-thumb__img"
      @error="failed = true"
    />
    <DkIcon v-else name="image" :size="16" class="dk-thumb__fallback" />
  </div>
</template>

<style scoped>
.dk-thumb {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  flex-shrink: 0;
  background: var(--md-sys-color-surface-container);
}

.dk-thumb--sm {
  border-radius: var(--dk-radius-sm);
}

.dk-thumb--md {
  border-radius: var(--dk-radius-md);
}

.dk-thumb--full {
  border-radius: 50%;
}

.dk-thumb__img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.dk-thumb__fallback {
  color: var(--md-sys-color-on-surface-variant);
  opacity: 0.65;
}
</style>
