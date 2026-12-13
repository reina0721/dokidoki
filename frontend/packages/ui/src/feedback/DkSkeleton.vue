<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    variant?: 'line' | 'heading' | 'pill' | 'rect' | 'circle' | 'card' | 'stat' | 'detail' | 'queue'
    lines?: number
    width?: string
    height?: string
  }>(),
  {
    variant: 'line',
    lines: undefined,
    width: undefined,
    height: undefined,
  },
)

const LINE_WIDTHS = ['92%', '76%', '84%', '64%', '88%'] as const

const resolvedCount = computed(() => {
  if (props.lines !== undefined && props.lines > 0) return props.lines
  if (props.variant === 'detail') return 3
  if (props.variant === 'queue') return 4
  return 1
})

function lineWidth(index: number): string {
  if (props.width) return props.width
  if (resolvedCount.value === 1) return '100%'
  return LINE_WIDTHS[index % LINE_WIDTHS.length]!
}
</script>

<template>
  <div v-if="variant === 'queue'" class="dk-skeleton-queue" aria-hidden="true">
    <div v-for="n in resolvedCount" :key="n" class="dk-skeleton-queue__item">
      <div class="dk-skeleton-queue__badges">
        <span class="dk-skeleton dk-skeleton--pill" style="width: 54px; height: 18px" />
        <span class="dk-skeleton dk-skeleton--pill" style="width: 38px; height: 18px" />
      </div>
      <span class="dk-skeleton dk-skeleton--line" :style="{ width: n % 2 === 0 ? '78%' : '90%', height: '15px' }" />
      <span class="dk-skeleton dk-skeleton--line" style="width: 52%; height: 12px" />
    </div>
  </div>

  <div v-else-if="variant === 'detail'" class="dk-skeleton-detail" aria-hidden="true">
    <div class="dk-skeleton-detail__head">
      <span class="dk-skeleton dk-skeleton--heading" style="width: 44%; height: 20px" />
      <span class="dk-skeleton dk-skeleton--pill" style="width: 72px; height: 22px" />
    </div>
    <span
      v-for="idx in resolvedCount"
      :key="idx"
      class="dk-skeleton dk-skeleton--line"
      :style="{ width: lineWidth(idx - 1), height: '14px' }"
    />
  </div>

  <div v-else-if="variant === 'stat'" class="dk-skeleton-stat" aria-hidden="true">
    <div class="dk-skeleton-stat__top">
      <span class="dk-skeleton dk-skeleton--line" style="width: 48%; height: 13px" />
      <span class="dk-skeleton dk-skeleton--rect" style="width: 30px; height: 30px" />
    </div>
    <span class="dk-skeleton dk-skeleton--heading" style="width: 58%; height: 28px" />
    <span class="dk-skeleton dk-skeleton--line" style="width: 72%; height: 12px" />
  </div>

  <div v-else-if="variant === 'card'" class="dk-skeleton-card" :style="{ width, minHeight: height }" aria-hidden="true">
    <span class="dk-skeleton dk-skeleton--heading" style="width: 38%; height: 18px" />
    <span class="dk-skeleton dk-skeleton--line" style="width: 88%; height: 13px" />
    <span class="dk-skeleton dk-skeleton--line" style="width: 66%; height: 13px" />
  </div>

  <div v-else-if="resolvedCount > 1" class="dk-skeleton-stack" aria-hidden="true">
    <span
      v-for="idx in resolvedCount"
      :key="idx"
      class="dk-skeleton"
      :class="`dk-skeleton--${variant}`"
      :style="{ width: lineWidth(idx - 1), height }"
    />
  </div>

  <span
    v-else
    class="dk-skeleton"
    :class="`dk-skeleton--${variant}`"
    :style="{ width, height }"
    aria-hidden="true"
  />
</template>

<style scoped>
.dk-skeleton {
  display: block;
  min-inline-size: 0;
  background-color: var(--dk-skeleton-base, var(--md-sys-color-surface-container));
  background-image: linear-gradient(
    90deg,
    transparent 0%,
    color-mix(in srgb, var(--dk-skeleton-highlight, #ffffff) 58%, transparent) 50%,
    transparent 100%
  );
  background-size: 220% 100%;
  animation: dk-shimmer-wave var(--dk-duration-shimmer, 1450ms) var(--dk-ease-in-out-smooth) infinite;
}

:root[data-reduced-motion='true'] .dk-skeleton {
  background-image: none;
}

@media (prefers-reduced-motion: reduce) {
  .dk-skeleton {
    background-image: none;
  }
}

.dk-skeleton--line {
  inline-size: 100%;
  block-size: 13px;
  border-radius: var(--dk-radius-sm);
}

.dk-skeleton--heading {
  inline-size: 56%;
  block-size: 22px;
  border-radius: var(--dk-radius-sm);
}

.dk-skeleton--pill {
  inline-size: 64px;
  block-size: 20px;
  border-radius: var(--dk-radius-pill);
}

.dk-skeleton--rect {
  inline-size: 100%;
  block-size: 40px;
  border-radius: var(--dk-radius-md);
}

.dk-skeleton--circle {
  inline-size: 34px;
  block-size: 34px;
  border-radius: 50%;
}

.dk-skeleton-stack {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-inline-size: 0;
}

.dk-skeleton-card,
.dk-skeleton-detail {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 16px 18px;
  border-radius: var(--dk-radius-lg);
  background: var(--dk-surface-card);
  box-shadow: var(--dk-shadow-card);
  min-inline-size: 0;
}

.dk-skeleton-detail__head,
.dk-skeleton-stat__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-skeleton-stat {
  display: grid;
  align-content: start;
  row-gap: 8px;
  min-height: 108px;
  padding: 16px 18px;
  border-radius: var(--dk-radius-lg);
  background: var(--dk-surface-card);
  box-shadow: var(--dk-shadow-card);
}

.dk-skeleton-queue {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 6px 2px;
}

.dk-skeleton-queue__item {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 11px 13px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.dk-skeleton-queue__badges {
  display: flex;
  align-items: center;
  gap: 6px;
}
</style>
