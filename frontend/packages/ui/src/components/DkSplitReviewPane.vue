<script setup lang="ts">
withDefaults(
  defineProps<{
    listWidth?: string
    minHeight?: string
  }>(),
  {
    listWidth: '380px',
    minHeight: '28rem',
  },
)
</script>

<template>
  <div class="dk-split-pane" :style="{ '--dk-split-left': listWidth, '--dk-split-height': minHeight }">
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
  gap: 16px;
  align-items: stretch;
  min-height: min(60dvh, var(--dk-split-height));
}

.dk-split-pane__left,
.dk-split-pane__right {
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.dk-split-pane__left > :slotted(:only-child),
.dk-split-pane__right > :slotted(:only-child) { flex: 1; }
.dk-split-pane :deep(.dk-elevated-card:has(> .dk-empty:only-of-type)) {
  display: flex;
  flex-direction: column;
}
.dk-split-pane :deep(.dk-elevated-card > .dk-empty) { flex: 1; }
@media (max-width: 980px) {
  .dk-split-pane {
    grid-template-columns: minmax(0, 1fr);
    min-height: 0;
  }
}
</style>
