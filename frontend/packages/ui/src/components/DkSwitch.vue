<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdSwitch } from '../material-adapter/registry.ts'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    label?: string
    ariaLabel?: string
    disabled?: boolean
  }>(),
  {
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
}>()

type SwitchElement = HTMLElement & { selected: boolean; updateComplete: Promise<boolean> }
const control = ref<SwitchElement | null>(null)

async function syncSelection() {
  const host = control.value
  if (!host) return
  await ensureMdSwitch()
  if (control.value !== host) return
  host.selected = props.modelValue
  await host.updateComplete
  // Material 2.5 binds the input's checked attribute. After a user click,
  // browsers require the checked property to apply a reset or rejected save.
  const input = host.shadowRoot?.querySelector<HTMLInputElement>('input[type="checkbox"]')
  if (input && input.checked !== props.modelValue) input.checked = props.modelValue
}

watch([control, () => props.modelValue], syncSelection, { flush: 'post' })

function onChange(event: Event) {
  emit('update:modelValue', (event.currentTarget as SwitchElement).selected)
  void nextTick(syncSelection)
}
</script>

<template>
  <label class="dk-switch">
    <md-switch
      ref="control"
      v-material-motion
      :aria-label="ariaLabel ?? label"
      :selected.attr="modelValue ? '' : undefined"
      :disabled.attr="disabled ? '' : undefined"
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
