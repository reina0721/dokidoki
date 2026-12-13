<script setup lang="ts">
import DkRefreshVeil from '../motion/DkRefreshVeil.vue'

withDefaults(
  defineProps<{
    masterWidth?: string
    stickyTop?: string
    masterAriaLabel?: string
    masterBusy?: boolean
    masterVariant?: 'card' | 'plain'
  }>(),
  {
    masterWidth: '296px',
    stickyTop: 'calc(var(--dk-topbar-height, 56px) + var(--dk-layout-gap, 18px))',
    masterBusy: false,
    masterVariant: 'card',
  },
)
</script>

<template>
  <div
    class="dk-master-detail"
    :style="{
      '--dk-md-width': masterWidth,
      '--dk-md-sticky-top': stickyTop,
    }"
  >
    <aside
      class="dk-master-detail__rail"
      :class="`dk-master-detail__rail--${masterVariant}`"
      :aria-label="masterAriaLabel"
    >
      <DkRefreshVeil :active="masterBusy" class="dk-master-detail__rail-veil">
        <div v-if="$slots['master-header']" class="dk-master-detail__rail-header">
          <slot name="master-header" />
        </div>
        <div class="dk-master-detail__rail-scroll">
          <slot name="master" />
        </div>
        <div v-if="$slots['master-footer']" class="dk-master-detail__rail-footer">
          <slot name="master-footer" />
        </div>
      </DkRefreshVeil>
    </aside>

    <div class="dk-master-detail__detail">
      <slot name="detail">
        <slot />
      </slot>
    </div>
  </div>
</template>

<style scoped>
.dk-master-detail {
  display: grid;
  grid-template-columns: minmax(248px, var(--dk-md-width, 296px)) minmax(0, 1fr);
  gap: var(--dk-layout-gap, 18px);
  align-items: start;
  min-inline-size: 0;
}

.dk-master-detail__rail {
  position: sticky;
  top: var(--dk-md-sticky-top);
  max-block-size: calc(100dvh - var(--dk-md-sticky-top) - var(--dk-layout-gap, 18px));
  min-inline-size: 0;
  display: flex;
  flex-direction: column;
  z-index: 2;
}

.dk-master-detail__rail--card {
  background: var(--dk-surface-card);
  border-radius: var(--dk-radius-xl);
  box-shadow: var(--dk-shadow-card);
}

.dk-master-detail__rail-veil {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-block-size: 0;
  max-block-size: inherit;
  border-radius: inherit;
}

.dk-master-detail__rail--card .dk-master-detail__rail-header {
  padding: 16px 16px 12px;
}

.dk-master-detail__rail-header {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-master-detail__rail-scroll {
  flex: 1 1 auto;
  min-block-size: 0;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

.dk-master-detail__rail--card .dk-master-detail__rail-scroll {
  padding: 2px 10px 14px 14px;
}

.dk-master-detail__rail-footer {
  flex-shrink: 0;
  padding: 10px 16px 14px;
  border-block-start: 1px solid color-mix(in srgb, var(--md-sys-color-outline-variant) 55%, transparent);
}

.dk-master-detail__detail {
  min-inline-size: 0;
  display: flex;
  flex-direction: column;
  gap: var(--dk-layout-gap, 18px);
}

@media (max-width: 960px) {
  .dk-master-detail {
    grid-template-columns: minmax(0, 1fr);
  }

  .dk-master-detail__rail {
    position: static;
    max-block-size: 320px;
  }
}
</style>
