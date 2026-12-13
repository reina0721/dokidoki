<script setup lang="ts">
withDefaults(
  defineProps<{
    listWidth?: string
    minHeight?: string
    sticky?: boolean
  }>(),
  {
    listWidth: '380px',
    minHeight: '28rem',
    sticky: true,
  },
)
</script>

<template>
  <div
    class="dk-split-pane"
    :class="{ 'dk-split-pane--sticky': sticky }"
    :style="{ '--dk-split-left': listWidth, '--dk-split-height': minHeight }"
  >
    <section class="dk-split-pane__left">
      <slot name="list" />
    </section>
    <section class="dk-split-pane__right">
      <slot name="detail" />
    </section>
  </div>
</template>

<style scoped>
.dk-split-pane {
  display: grid;
  grid-template-columns: minmax(0, min(40%, var(--dk-split-left))) minmax(0, 1fr);
  gap: var(--dk-layout-gap, 16px);
  align-items: start;
  min-height: min(60dvh, var(--dk-split-height));
}

.dk-split-pane__left,
.dk-split-pane__right {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.dk-split-pane--sticky .dk-split-pane__left {
  position: sticky;
  top: calc(var(--dk-topbar-height, 56px) + var(--dk-layout-gap, 16px));
  max-block-size: calc(100dvh - var(--dk-topbar-height, 56px) - 2 * var(--dk-layout-gap, 16px));
  overflow-y: auto;
  overscroll-behavior: contain;
}

.dk-split-pane__left > :slotted(:only-child),
.dk-split-pane__right > :slotted(:only-child) {
  flex: 1;
}

.dk-split-pane :deep(.dk-elevated-card:has(> .dk-empty:only-of-type)) {
  display: flex;
  flex-direction: column;
}

.dk-split-pane :deep(.dk-elevated-card > .dk-empty) {
  flex: 1;
}

@media (max-width: 980px) {
  .dk-split-pane {
    grid-template-columns: minmax(0, 1fr);
    min-height: 0;
  }

  .dk-split-pane--sticky .dk-split-pane__left {
    position: static;
    max-block-size: none;
    overflow-y: visible;
  }
}
</style>
