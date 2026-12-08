<script setup lang="ts">
import { onMounted } from 'vue'
import { ensureMdCheckbox } from '../material-adapter/registry.ts'

withDefaults(
  defineProps<{
    modelValue: boolean
    indeterminate?: boolean
    label?: string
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

function onChange(ev: Event) {
  const target = ev.target as HTMLElement & { checked?: boolean }
  emit('update:modelValue', Boolean(target.checked))
}
</script>

<template>
  <label class="dk-checkbox" @click.stop>
    <md-checkbox
      :checked="modelValue"
      :indeterminate="indeterminate"
      :disabled="disabled"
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
