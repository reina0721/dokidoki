<script setup lang="ts">
import { onMounted, useId } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdRadio } from '../material-adapter/registry.ts'

defineProps<{
  name: string
  value: string
  modelValue: string
  label?: string
  disabled?: boolean
}>()

defineEmits<{ 'update:modelValue': [value: string] }>()

const labelId = useId()
onMounted(ensureMdRadio)
</script>

<template>
  <label class="dk-radio">
    <md-radio
      v-material-motion
      role="radio"
      :aria-labelledby="labelId"
      :aria-checked="modelValue === value"
      :aria-disabled="disabled || undefined"
      :name="name"
      :value="value"
      :checked.prop="modelValue === value"
      :disabled.attr="disabled ? '' : null"
      @change="$emit('update:modelValue', value)"
    />
    <span :id="labelId" class="dk-radio__label"><slot>{{ label }}</slot></span>
  </label>
</template>

<style scoped>
.dk-radio__label { display: contents; }

.dk-radio {
  display: inline-flex;
  align-items: center;
  gap: 16px;
  min-height: 48px;
  padding-inline: 14px;
}
</style>
