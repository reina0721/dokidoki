<script setup lang="ts">
import { useId } from 'vue'
import DkRadio from './DkRadio.vue'

export interface DkSegmentOption {
  readonly value: string
  readonly label: string
  readonly icon?: string
  readonly disabled?: boolean
}

withDefaults(
  defineProps<{
    modelValue: string
    options: readonly DkSegmentOption[]
    label?: string
    hideLabel?: boolean
    name?: string
    disabled?: boolean
  }>(),
  {
    label: undefined,
    hideLabel: false,
    name: undefined,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const groupId = useId()
const labelId = `${groupId}-label`
</script>

<template>
  <div class="dk-segmented" :class="{ 'dk-segmented--disabled': disabled }">
    <span v-if="label && !hideLabel" :id="labelId" class="dk-segmented__label">{{ label }}</span>
    <div
      class="dk-segmented__track"
      role="radiogroup"
      :aria-labelledby="label && !hideLabel ? labelId : undefined"
      :aria-label="label && hideLabel ? label : undefined"
    >
      <DkRadio
        v-for="opt in options"
        :key="opt.value"
        variant="segment"
        :name="name ?? groupId"
        :value="opt.value"
        :icon="opt.icon"
        :label="opt.label"
        :disabled="disabled || opt.disabled"
        :model-value="modelValue"
        @update:model-value="val => emit('update:modelValue', val)"
      />
    </div>
  </div>
</template>

<style scoped>
.dk-segmented {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-inline-size: 0;
}

.dk-segmented--disabled {
  opacity: 0.56;
}

.dk-segmented__label {
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-segmented__track {
  display: flex;
  align-items: center;
  gap: 3px;
  padding: 3px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-inset);
  min-inline-size: 0;
}
</style>
