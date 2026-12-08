<script setup lang="ts">
export interface SelectOption {
  label: string
  value: string
  disabled?: boolean
}

withDefaults(
  defineProps<{
    modelValue?: string
    label?: string
    options: readonly SelectOption[]
    placeholder?: string
    disabled?: boolean
  }>(),
  {
    modelValue: '',
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

function onChange(ev: Event) {
  emit('update:modelValue', (ev.target as HTMLSelectElement).value)
}
</script>

<template>
  <label class="dk-select">
    <span v-if="label" class="dk-select__label">{{ label }}</span>
    <select
      class="dk-select__control"
      :value="modelValue"
      :disabled="disabled"
      @change="onChange"
    >
      <option v-if="placeholder" value="">{{ placeholder }}</option>
      <option
        v-for="opt in options"
        :key="opt.value"
        :value="opt.value"
        :disabled="opt.disabled"
      >
        {{ opt.label }}
      </option>
    </select>
  </label>
</template>

<style scoped>
.dk-select {
  display: inline-flex;
  flex-direction: column;
  gap: 4px;
  min-width: 132px;
}

.dk-select__label {
  font-size: 11.5px;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-select__control {
  height: var(--dk-control-height);
  padding: 0 12px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 13px;
  cursor: pointer;
  transition: background-color 160ms var(--dk-ease-out-smooth);
}

.dk-select__control:hover:not(:disabled) {
  background: var(--md-sys-color-surface-container);
}

.dk-select__control:focus-visible {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: 1px;
}
</style>
