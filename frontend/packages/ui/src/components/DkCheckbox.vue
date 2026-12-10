<script setup lang="ts">
import { nextTick, onMounted } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdCheckbox } from '../material-adapter/registry.ts'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    indeterminate?: boolean
    label?: string
    ariaLabel?: string
    disabled?: boolean
  }>(),
  {
    indeterminate: false,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
}>()

onMounted(() => {
  void ensureMdCheckbox()
})

async function onChange(event: Event) {
  const target = event.currentTarget as HTMLElement & { checked: boolean; indeterminate: boolean }
  emit('update:modelValue', target.checked)
  await nextTick()
  target.checked = props.modelValue
  target.indeterminate = props.indeterminate
}
</script>

<template>
  <label class="dk-checkbox" @click.stop>
    <md-checkbox
      v-material-motion
      :aria-label="ariaLabel ?? label"
      :checked.attr="modelValue ? '' : undefined"
      :indeterminate.attr="indeterminate ? '' : undefined"
      :disabled.attr="disabled ? '' : undefined"
      @change="onChange"
    />
    <span v-if="label" class="dk-checkbox__label">{{ label }}</span>
  </label>
</template>

<style scoped>
.dk-checkbox {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  user-select: none;
}

.dk-checkbox__label {
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
}
</style>
