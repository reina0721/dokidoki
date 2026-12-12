<script setup lang="ts">
import type { NavContribution } from '@dokidoki/contracts'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkIcon, DkTooltip, vRipple } from '@dokidoki/ui'

defineProps<{ item: NavContribution; current: boolean; compact?: boolean }>()
const { t } = useConsoleI18n()
</script>

<template>
  <DkTooltip :label="t(item.labelKey)" :disabled="!compact" side="right">
    <NuxtLink
      v-ripple
      :to="item.to"
      class="dk-nav-item dk-action-surface dk-nav-surface"
      :class="{ 'dk-nav-item--compact': compact }"
      :aria-current="current ? 'page' : undefined"
      :aria-label="t(item.labelKey)"
    >
      <DkIcon :name="item.icon" :size="16" class="dk-nav-item__icon" />
      <span v-if="!compact" class="dk-nav-item__label">{{ t(item.labelKey) }}</span>
      <DkIcon v-if="!compact && item.permissions?.requiresHighSec" name="lock" :size="12" class="dk-nav-item__lock" />
    </NuxtLink>
  </DkTooltip>
</template>

<style scoped>
.dk-nav-item {
  display: flex; align-items: center; gap: 9px; min-inline-size: 0; min-block-size: 36px;
  padding: 6px 10px; border-radius: var(--dk-radius-pill);
  text-decoration: none; font-size: 13px; font-weight: 500; line-height: 1.3;
}
.dk-nav-item__icon, .dk-nav-item__lock { flex: none; }
.dk-nav-item__label { min-inline-size: 0; flex: 1; overflow-wrap: anywhere; }
.dk-nav-item__lock { color: currentColor; opacity: 0.52; }
.dk-nav-item--compact { justify-content: center; padding-inline: 0; min-block-size: 38px; }
</style>
