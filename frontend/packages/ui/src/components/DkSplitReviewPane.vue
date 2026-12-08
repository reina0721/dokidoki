<script setup lang="ts">
withDefaults(
  defineProps<{
    listWidth?: string
    minHeight?: string
  }>(),
  {
    listWidth: '380px',
    minHeight: '560px',
  },
)
</script>

<template>
  <div class="dk-split-pane" :style="{ '--dk-split-left': listWidth, minHeight }">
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
  grid-template-columns: minmax(280px, var(--dk-split-left)) minmax(0, 1fr);
  gap: 16px;
  align-items: start;
}

.dk-split-pane__left,
.dk-split-pane__right {
  min-width: 0;
}

@media (max-width: 1080px) {
  .dk-split-pane {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
