<script setup lang="ts">
import DkLinearProgress from '../feedback/DkLinearProgress.vue'
import DkSkeleton from '../feedback/DkSkeleton.vue'
import DkStateTransition from '../motion/DkStateTransition.vue'
import DkElevatedCard from './DkElevatedCard.vue'
import DkIcon from './DkIcon.vue'

defineProps<{
  label: string
  value: string | number
  icon?: string
  hint?: string
  href?: string
  interactive?: boolean
  loading?: boolean
  refreshing?: boolean
  tone?: 'default' | 'primary' | 'warning' | 'danger' | 'success'
}>()

defineEmits<{
  click: [event: MouseEvent]
}>()
</script>

<template>
  <DkElevatedCard
    :interactive="interactive"
    :href="href"
    padding="md"
    class="dk-stat-card"
    :class="tone ? `dk-stat-card--${tone}` : ''"
    :aria-busy="loading || refreshing || undefined"
    @click="$emit('click', $event)"
  >
    <DkLinearProgress :active="Boolean(refreshing && !loading)" attached="top" />
    <div class="dk-stat-card__top">
      <span class="dk-stat-card__label">{{ label }}</span>
      <span v-if="icon" class="dk-stat-card__icon">
        <DkIcon :name="icon" :size="17" />
      </span>
    </div>
    <div class="dk-stat-card__value dk-tabular">
      <DkStateTransition>
        <DkSkeleton v-if="loading" key="sk" variant="heading" width="56%" height="26px" />
        <span v-else key="val" class="dk-stat-card__num">{{ value }}</span>
      </DkStateTransition>
    </div>
    <div v-if="hint || loading" class="dk-stat-card__hint">
      <DkStateTransition>
        <DkSkeleton v-if="loading" key="sk-hint" variant="line" width="68%" height="12px" />
        <span v-else key="hint-val">{{ hint }}</span>
      </DkStateTransition>
    </div>
  </DkElevatedCard>
</template>

<style scoped>
.dk-stat-card {
  display: grid;
  overflow: hidden;
  grid-row: var(--dk-stat-grid-row, auto);
  grid-template-rows: var(--dk-stat-grid-tracks, auto auto auto);
  align-content: start;
  min-height: 108px;
  min-width: 0;
  row-gap: 7px;
}

.dk-stat-card__num {
  display: inline-block;
}

.dk-stat-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-stat-card__label {
  font-size: var(--dk-text-body);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-stat-card__icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--md-sys-color-on-surface-variant);
  width: 30px;
  height: 30px;
  background: var(--dk-surface-subtle);
  border-radius: var(--dk-radius-md);
}

.dk-stat-card--primary .dk-stat-card__icon {
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-primary);
}

.dk-stat-card__value {
  font-size: var(--dk-text-stat);
  font-weight: var(--dk-weight-bold);
  line-height: 1.15;
  letter-spacing: var(--dk-tracking-tight);
  color: var(--md-sys-color-on-surface);
}

.dk-stat-card--danger .dk-stat-card__value {
  color: var(--md-sys-color-error);
}

.dk-stat-card--warning .dk-stat-card__value {
  color: var(--dk-color-warning);
}

.dk-stat-card--success .dk-stat-card__value {
  color: var(--dk-color-success);
}

.dk-stat-card--primary .dk-stat-card__value {
  color: var(--md-sys-color-primary);
}

.dk-stat-card__hint {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}
</style>
