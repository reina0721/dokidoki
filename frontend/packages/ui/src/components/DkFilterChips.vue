<script setup lang="ts" generic="T extends string">
import { useId } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'

const props = defineProps<{
  label: string
  options: readonly T[]
  modelValue: readonly T[]
  disabled?: boolean
  disabledOptions?: readonly T[]
}>()
const emit = defineEmits<{ 'update:modelValue': [values: T[]] }>()
const labelId = useId()

function isOptionDisabled(option: T): boolean {
  return Boolean(props.disabled || props.disabledOptions?.includes(option))
}

function toggleOption(option: T) {
  if (isOptionDisabled(option)) return
  const values = props.modelValue.includes(option)
    ? props.modelValue.filter(value => value !== option)
    : [...props.modelValue, option]
  emit('update:modelValue', values)
}
</script>

<template>
  <div class="dk-filter-chips">
    <span :id="labelId" class="dk-filter-chips__label">{{ label }}</span>
    <div role="group" :aria-labelledby="labelId" class="dk-filter-chips__set">
      <button
        v-for="option in options"
        :key="option"
        v-ripple="!isOptionDisabled(option)"
        type="button"
        class="dk-filter-chip dk-action-surface"
        :class="{ 'dk-filter-chip--selected': modelValue.includes(option) }"
        :aria-pressed="modelValue.includes(option)"
        :disabled="isOptionDisabled(option)"
        @click="toggleOption(option)"
      >
        <DkIcon v-if="modelValue.includes(option)" name="check" :size="14" />
        <span>{{ option }}</span>
      </button>
    </div>
  </div>
</template>

<style scoped>
.dk-filter-chips {
  display: grid;
  gap: 6px;
}

.dk-filter-chips__label {
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-filter-chips__set {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-filter-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-block-size: 32px;
  padding: 0 12px;
  border: 1px solid var(--md-sys-color-outline-variant);
  border-radius: var(--dk-radius-sm);
  background-color: var(--dk-surface-card);
  color: var(--md-sys-color-on-surface-variant);
  font-family: inherit;
  font-size: var(--dk-text-sm);
  font-weight: var(--dk-weight-medium);
  cursor: pointer;
  transition:
    background-color var(--dk-duration-fast) var(--dk-ease-out-smooth),
    color var(--dk-duration-fast) var(--dk-ease-out-smooth),
    border-color var(--dk-duration-fast) var(--dk-ease-out-smooth);
}

.dk-filter-chip--selected {
  border-color: color-mix(in srgb, var(--md-sys-color-primary) 26%, transparent);
  background-color: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
}

.dk-filter-chip--selected :deep(.dk-icon) {
  color: var(--md-sys-color-primary);
}

@media (hover: hover) {
  .dk-filter-chip:not(:disabled):hover {
    border-color: color-mix(in srgb, var(--md-sys-color-primary) 34%, var(--md-sys-color-outline-variant));
    color: var(--md-sys-color-on-surface);
  }
  .dk-filter-chip--selected:not(:disabled):hover {
    background-color: color-mix(in srgb, var(--md-sys-color-primary) 10%, var(--md-sys-color-primary-container));
    color: var(--md-sys-color-on-primary-container);
  }
}

.dk-filter-chip:disabled {
  opacity: 0.48;
  cursor: default;
}
</style>
