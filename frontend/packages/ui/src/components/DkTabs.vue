<script setup lang="ts">
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'

export interface DkTabItem {
  id: string
  label: string
  icon?: string
  badge?: string | number
}

defineProps<{
  modelValue: string
  items: readonly DkTabItem[]
}>()

defineEmits<{
  'update:modelValue': [id: string]
}>()
</script>

<template>
  <div class="dk-tabs" role="tablist">
    <button
      v-for="item in items"
      :key="item.id"
      v-ripple
      type="button"
      role="tab"
      :aria-selected="modelValue === item.id"
      class="dk-tabs__item"
      :class="{ 'dk-tabs__item--active': modelValue === item.id }"
      @click="$emit('update:modelValue', item.id)"
    >
      <DkIcon v-if="item.icon" :name="item.icon" :size="15" />
      <span>{{ item.label }}</span>
      <span v-if="item.badge !== undefined" class="dk-tabs__badge dk-tabular">{{ item.badge }}</span>
    </button>
  </div>
</template>

<style scoped>
.dk-tabs {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  padding: 4px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-tabs__item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 30px;
  padding: 0 12px;
  border: none;
  border-radius: var(--dk-radius-sm);
  background: transparent;
  color: var(--md-sys-color-on-surface-variant);
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition:
    background-color 180ms var(--dk-ease-out-smooth),
    color 180ms var(--dk-ease-out-smooth),
    box-shadow 180ms var(--dk-ease-out-smooth);
}

.dk-tabs__item:hover {
  color: var(--md-sys-color-on-surface);
  background: var(--md-sys-color-surface-container);
}

.dk-tabs__item--active {
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-card);
}

.dk-tabs__badge {
  padding: 1px 6px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  font-size: 11px;
}
</style>
