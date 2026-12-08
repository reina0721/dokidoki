<script setup lang="ts">
import { onMounted } from 'vue'
import { ensureMdSwitch } from '../material-adapter/registry.ts'

withDefaults(
  defineProps<{
    modelValue: boolean
    label?: string
    disabled?: boolean
  }>(),
  {
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
}>()

onMounted(() => {
  void ensureMdSwitch()
})

function onChange(ev: Event) {
  const target = ev.target as HTMLElement & { selected?: boolean }
  emit('update:modelValue', Boolean(target.selected))
}
</script>

<template>
  <label class="dk-switch">
    <md-switch
      :selected="modelValue"
      :disabled="disabled"
      @change="onChange"
    />
    <span v-if="label" class="dk-switch__label">{{ label }}</span>
  </label>
</template>

<style scoped>
.dk-switch {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
  user-select: none;
}

.dk-switch__label {
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
}
</style>
