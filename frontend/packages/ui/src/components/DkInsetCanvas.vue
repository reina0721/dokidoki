<script setup lang="ts">
</script>

<template>
  <div class="dk-inset-canvas">
    <slot />
  </div>
</template>

<style scoped>
.dk-inset-canvas {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  min-height: 0;
  background: var(--md-sys-color-surface-container-lowest);
  border-radius: var(--dk-radius-xl);
  box-shadow: var(--dk-shadow-canvas);
  overflow: hidden;
  border: none;
}
</style>
