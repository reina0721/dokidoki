<script setup lang="ts">
import DkLinearProgress from '../feedback/DkLinearProgress.vue'
import DkElevatedCard from './DkElevatedCard.vue'

defineProps<{ busy?: boolean }>()
</script>

<template>
  <DkElevatedCard padding="none" class="dk-review-panel">
    <header class="dk-review-panel__heading"><slot name="heading" /></header>
    <div class="dk-review-panel__tools"><slot name="tools" /></div>
    <div class="dk-review-panel__results" :aria-busy="busy || undefined">
      <DkLinearProgress :active="Boolean(busy)" attached="top" />
      <slot />
    </div>
  </DkElevatedCard>
</template>

<style scoped>
.dk-review-panel {
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: clamp(14px, 1.6vw, 22px);
  gap: 14px;
}
.dk-review-panel__heading, .dk-review-panel__tools { min-width: 0; }
.dk-review-panel__tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  --dk-button-height: var(--dk-control-height);
}
.dk-review-panel__tools :slotted(.dk-field) { flex: 1 1 12rem; min-width: 0; }
.dk-review-panel__results {
  position: relative;
  overflow: hidden;
  flex: 1 0 auto;
  min-width: 0;
  min-height: 10rem;
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-inset);
}
.dk-review-panel__results :slotted(.dk-empty) { flex: 1; }
</style>
