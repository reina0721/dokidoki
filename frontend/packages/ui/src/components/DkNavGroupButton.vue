<script setup lang="ts">
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'

defineProps<{ label: string; icon: string; current?: boolean; compact?: boolean }>()
</script>

<template>
  <button
    v-ripple
    type="button"
    class="dk-nav-group__toggle dk-action-surface dk-nav-surface"
    :class="{ 'dk-nav-group__toggle--rail': compact }"
    :data-current-group="current ? 'true' : undefined"
    :aria-label="compact ? label : undefined"
  >
    <DkIcon :name="icon" :size="compact ? 19 : 18" />
    <template v-if="!compact">
      <span>{{ label }}</span>
      <DkIcon class="dk-nav-group__chevron" name="chevron-right" :size="14" />
    </template>
  </button>
</template>

<style scoped>
.dk-nav-group__toggle {
  display: flex; align-items: center; inline-size: 100%; min-block-size: 38px; gap: 10px;
  padding: 6px 10px; border: 0; border-radius: var(--dk-radius-md); background: transparent;
  text-align: start; font: inherit; font-size: var(--dk-text-body); font-weight: var(--dk-weight-semibold); line-height: var(--dk-leading-snug); cursor: pointer;
}
.dk-nav-group__toggle > .dk-icon { flex: none; }
.dk-nav-group__toggle > span { flex: 1; overflow-wrap: anywhere; }
.dk-nav-group__toggle[data-current-group] { color: var(--dk-sidebar-selected-icon); }
.dk-nav-group__toggle--rail { justify-content: center; padding-inline: 0; }
.dk-nav-group__toggle--rail[data-current-group], .dk-nav-group__toggle--rail[aria-expanded=true] { background: var(--dk-sidebar-selected); }
.dk-nav-group__chevron { color: var(--dk-sidebar-muted); transition: rotate 150ms var(--dk-ease-out-smooth); }
.dk-nav-group__toggle[aria-expanded=true] .dk-nav-group__chevron { rotate: 90deg; }
:root[data-reduced-motion=true] .dk-nav-group__chevron { transition: none; }
@media (prefers-reduced-motion: reduce) { .dk-nav-group__chevron { transition: none; } }
</style>
