<script setup lang="ts">
withDefaults(
  defineProps<{
    spacing?: 'none' | 'sm' | 'md'
  }>(),
  {
    spacing: 'sm',
  },
)
</script>

<template>
  <div
    class="dk-divider"
    :class="`dk-divider--${spacing}`"
    role="separator"
    aria-orientation="horizontal"
  />
</template>

<style scoped>
.dk-divider {
  inline-size: 100%;
  block-size: 1px;
  flex-shrink: 0;
  background: color-mix(in srgb, var(--md-sys-color-outline-variant) 68%, transparent);
}

.dk-divider--none {
  margin-block: 0;
}

.dk-divider--sm {
  margin-block: var(--dk-space-1, 4px);
}

.dk-divider--md {
  margin-block: var(--dk-space-2, 8px);
}

@media (forced-colors: active) {
  .dk-divider {
    background: CanvasText;
  }
}
</style>
