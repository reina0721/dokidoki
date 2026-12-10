<script setup lang="ts" generic="T extends string">
import { onMounted, useId } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdChip } from '../material-adapter/registry.ts'

const props = defineProps<{
  label: string
  options: readonly T[]
  modelValue: readonly T[]
  disabled?: boolean
  disabledOptions?: readonly T[]
}>()
const emit = defineEmits<{ 'update:modelValue': [values: T[]] }>()
const labelId = useId()

onMounted(ensureMdChip)

function updateSelection(option: T, event: MouseEvent) {
  const chip = event.currentTarget as HTMLElement & { selected: boolean; disabled: boolean }
  if (chip.disabled || typeof chip.selected !== 'boolean' || props.modelValue.includes(option) === chip.selected) return
  const values = chip.selected
    ? [...props.modelValue, option]
    : props.modelValue.filter(value => value !== option)
  emit('update:modelValue', values)
}
</script>

<template>
  <div class="dk-filter-chips">
    <span :id="labelId" class="dk-filter-chips__label">{{ label }}</span>
    <md-chip-set :aria-labelledby="labelId">
      <md-filter-chip
        v-material-motion
        v-for="option in options"
        :key="option"
        :selected.prop="modelValue.includes(option)"
        :disabled.attr="disabled || disabledOptions?.includes(option) ? '' : null"
        @click="updateSelection(option, $event)"
      >
        {{ option }}
      </md-filter-chip>
    </md-chip-set>
  </div>
</template>

<style scoped>
.dk-filter-chips {
  display: grid;
  gap: 6px;
}

.dk-filter-chips__label {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
