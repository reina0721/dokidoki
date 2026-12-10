<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { vFilledFieldShape } from '../material-adapter/filled-field-shape.ts'
import { ensureMdSelect } from '../material-adapter/registry.ts'

export interface SelectOption {
  label: string
  value: string
  disabled?: boolean
}

const props = withDefaults(
  defineProps<{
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
  <md-filled-select
    v-filled-field-shape
    v-material-motion
    ref="select"
    class="dk-select"
    :class="{ 'dk-select--labeled': label }"
    :label="label"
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
  --md-filled-select-text-field-container-color: var(--md-sys-color-surface-container-low);
  --md-filled-select-text-field-container-shape: var(--dk-radius-md);
  --md-filled-select-text-field-input-text-size: 13px;
  --md-filled-select-text-field-input-text-line-height: 18px;
  --md-filled-select-text-field-label-text-size: 13px;
  --md-filled-select-text-field-label-text-line-height: 18px;
  --md-filled-select-text-field-label-text-populated-size: 11px;
  --md-filled-select-text-field-label-text-populated-line-height: 14px;
  --md-filled-select-text-field-trailing-icon-size: 18px;
}

.dk-select::part(field) {
  --md-filled-field-top-space: 8px;
  --md-filled-field-bottom-space: 8px;
  --md-filled-field-with-label-top-space: 5px;
  --md-filled-field-with-label-bottom-space: 5px;
}

.dk-select:not(:defined) {
  height: 34px;
  visibility: hidden;
}

.dk-select--labeled:not(:defined) {
  height: 42px;
}

.dk-select:not(:defined) > md-select-option {
  display: none;
}
</style>
