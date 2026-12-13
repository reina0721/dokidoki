<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    active?: boolean
    value?: number
    attached?: 'top' | 'bottom' | 'inline'
  }>(),
  {
    active: true,
    value: undefined,
    attached: 'inline',
  },
)

const determinateScale = computed(() => {
  if (props.value === undefined || !Number.isFinite(props.value)) return undefined
  return Math.max(0, Math.min(1, props.value / 100))
})
</script>

<template>
  <div
    v-if="active"
    class="dk-linear-progress"
    :class="[
      `dk-linear-progress--${attached}`,
      { 'dk-linear-progress--indeterminate': determinateScale === undefined },
    ]"
    aria-hidden="true"
  >
    <span
      class="dk-linear-progress__bar"
      :style="determinateScale !== undefined ? { transform: `scaleX(${determinateScale})` } : undefined"
    />
  </div>
</template>

<style scoped>
.dk-linear-progress {
  position: relative;
  width: 100%;
  height: 2px;
  overflow: hidden;
  pointer-events: none;
  background: color-mix(in srgb, var(--md-sys-color-primary) 14%, transparent);
}

.dk-linear-progress--inline {
  border-radius: var(--dk-radius-pill);
}

.dk-linear-progress--top {
  position: absolute;
  inset: 0 0 auto;
  z-index: 3;
}

.dk-linear-progress--bottom {
  position: absolute;
  inset: auto 0 0;
  z-index: 3;
}

.dk-linear-progress__bar {
  display: block;
  width: 100%;
  height: 100%;
  transform-origin: left center;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-primary);
  transition: transform var(--dk-duration-base, 185ms) var(--dk-ease-out-smooth);
}

.dk-linear-progress--indeterminate .dk-linear-progress__bar {
  width: 44%;
  animation: dk-linear-indeterminate 1.25s var(--dk-ease-in-out-smooth) infinite;
}

:root[data-reduced-motion='true'] .dk-linear-progress--indeterminate .dk-linear-progress__bar {
  transform: translateX(0) scaleX(1);
}

@media (prefers-reduced-motion: reduce) {
  .dk-linear-progress--indeterminate .dk-linear-progress__bar {
    transform: translateX(0) scaleX(1);
  }
}

@keyframes dk-linear-indeterminate {
  0% {
    transform: translateX(-100%) scaleX(0.45);
  }
  50% {
    transform: translateX(65%) scaleX(0.95);
  }
  100% {
    transform: translateX(240%) scaleX(0.5);
  }
}
</style>
