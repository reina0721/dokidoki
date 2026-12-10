<script setup lang="ts">
import DkCompactSelect from './DkCompactSelect.vue'
import { computed, ref, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { vFilledFieldShape } from '../material-adapter/filled-field-shape.ts'
import { ensureMdSelect } from '../material-adapter/registry.ts'

import type { SelectOption } from './select-option.ts'
export type { SelectOption } from './select-option.ts'

const props = withDefaults(
  defineProps<{
    appearance?: 'compact'
    icon?: string
    modelValue?: string
    label?: string
    options: readonly SelectOption[]
    placeholder?: string
    disabled?: boolean
  }>(),
  { modelValue: '', disabled: false },
)

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const options = computed(() => {
  if (props.placeholder && !props.options.some(option => option.value === '')) {
    return [{ value: '', label: props.placeholder }, ...props.options]
  }
  return props.options
})
const selectedIndex = computed(() => options.value.findIndex(option => option.value === props.modelValue))
const selectedLabel = computed(() => options.value[selectedIndex.value]?.label ?? '')

const select = ref<(HTMLElement & {
  value: string
  updateComplete: Promise<boolean>
  selectIndex(index: number): void
  reset(): void
}) | null>(null)

watch([select, selectedIndex, selectedLabel], async ([host, index], _, onCleanup) => {
  if (!host) return
  let current = true
  onCleanup(() => { current = false })
  await ensureMdSelect()
  await host.updateComplete
  if (!current) return
  // Material resolves its value against the slotted options after they render.
  if (index >= 0) host.selectIndex(index)
  else if (host.value) host.reset()
}, { flush: 'post' })

function onChange(ev: Event) {
  emit('update:modelValue', (ev.currentTarget as HTMLElement & { value: string }).value)
}
</script>

<template>
  <DkCompactSelect
    v-if="appearance === 'compact'" :model-value="modelValue" :options="options"
    :label="label" :icon="icon" :selected-label="selectedLabel" :disabled="disabled"
    @update:model-value="emit('update:modelValue', $event)"
  />
  <md-filled-select
    v-else
    v-filled-field-shape
    v-material-motion
    ref="select"
    class="dk-select"
    :class="{ 'dk-select--labeled': label }"
    :label="label"
    :aria-label="label || placeholder || selectedLabel || undefined"
    :disabled.attr="disabled ? '' : undefined"
    :display-text="selectedLabel"
    @change="onChange"
  >
    <md-select-option
      v-material-motion
      v-for="(opt, index) in options"
      :key="opt.value"
      :value="opt.value"
      :display-text="opt.label"
      :selected.attr="index === selectedIndex ? '' : undefined"
      :disabled.attr="opt.disabled ? '' : undefined"
    >
      <span slot="headline">{{ opt.label }}</span>
    </md-select-option>
  </md-filled-select>
</template>

<style scoped>
.dk-select {
  display: inline-flex;
  min-width: 132px;
  max-width: 100%;
  --md-filled-select-text-field-container-color: var(--dk-surface-field);
  --md-filled-select-text-field-container-shape: var(--dk-radius-md);
  --md-filled-select-text-field-input-text-size: 13px;
  --md-filled-select-text-field-input-text-line-height: 18px;
  --md-filled-select-text-field-label-text-size: 13px;
  --md-filled-select-text-field-label-text-line-height: 18px;
  --md-filled-select-text-field-label-text-populated-size: 10px;
  --md-filled-select-text-field-label-text-populated-line-height: 12px;
  --md-filled-select-text-field-trailing-icon-size: 18px;
  --md-menu-container-color: var(--dk-surface-overlay);
  --md-menu-container-shape: var(--dk-radius-lg);
  --md-menu-top-space: 6px;
  --md-menu-bottom-space: 6px;
  --md-menu-item-one-line-container-height: 36px;
  --md-menu-item-label-text-size: 13px;
}

.dk-select::part(field) {
  --md-filled-field-top-space: calc((var(--dk-control-height) - 18px) / 2);
  --md-filled-field-bottom-space: var(--md-filled-field-top-space);
  --md-filled-field-with-label-top-space: calc((var(--dk-control-height) - 30px) / 2);
  --md-filled-field-with-label-bottom-space: var(--md-filled-field-with-label-top-space);
}

.dk-select md-select-option {
  margin-inline: 5px;
  border-radius: var(--dk-radius-sm);
  --md-menu-item-container-color: transparent;
}
.dk-select md-select-option[selected] {
  --md-menu-item-container-color: var(--md-sys-color-secondary-container);
  --md-menu-item-label-text-color: var(--md-sys-color-on-secondary-container);
}
.dk-select:not(:defined) {
  height: var(--dk-control-height);
  visibility: hidden;
}

.dk-select:not(:defined) > md-select-option {
  display: none;
}
</style>
