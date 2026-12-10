<script setup lang="ts">
import { computed, getCurrentInstance, ref, useId, watchEffect } from 'vue'
import { vFilledFieldShape } from '../material-adapter/filled-field-shape.ts'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdTextField } from '../material-adapter/registry.ts'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
import DkFieldAction from './DkFieldAction.vue'
import DkDateField from './DkDateField.vue'

const props = withDefaults(
  defineProps<{
    modelValue?: string | number | null
    clearLabel?: string
    label?: string
    ariaLabel?: string
    id?: string
    name?: string
    placeholder?: string
    type?: 'text' | 'password' | 'email' | 'number' | 'search' | 'url' | 'textarea' | 'date' | 'datetime-local'
    rows?: number
    disabled?: boolean
    readonly?: boolean
    required?: boolean
    error?: string
    supportingText?: string
    maxlength?: number
    min?: string | number
    max?: string | number
    step?: string | number
    autocomplete?: string
    variant?: 'filled' | 'outlined'
    appearance?: 'search'
  }>(),
  {
    modelValue: '',
    type: 'text',
    rows: 3,
    disabled: false,
    readonly: false,
    required: false,
    variant: 'filled',
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  enter: []
}>()

const mdTag = computed(() =>
  props.variant === 'outlined' ? 'md-outlined-text-field' : 'md-filled-text-field',
)

const dateType = computed(() => props.type === 'date' || props.type === 'datetime-local' ? props.type : undefined)
const dateField = ref<InstanceType<typeof DkDateField> | null>(null)
const control = ref<(HTMLElement & { updateComplete?: Promise<boolean> }) | null>(null)
const labels = useControlLabels()
const canClear = computed(() => props.type === 'search' && String(props.modelValue ?? '') !== '' && !props.disabled && !props.readonly)
const generatedId = useId()
const controlId = computed(() => props.id ?? generatedId)

watchEffect(() => {
  if (!dateType.value) void ensureMdTextField(props.variant)
})

async function focus() {
  if (dateType.value) {
    dateField.value?.focus()
    return
  }
  const target = control.value
  if (!target) return
  await ensureMdTextField(props.variant)
  await target.updateComplete
  if (control.value === target) target.focus()
}

defineExpose({ focus })

function onMdInput(ev: Event) {
  const target = ev.target as HTMLInputElement & { value?: string }
  emit('update:modelValue', target.value ?? '')
}

function clearSearch() {
  if (!canClear.value) return
  emit('update:modelValue', '')
  void focus()
}

const instance = getCurrentInstance()
function onKeyDown(ev: KeyboardEvent) {
  if (ev.key === 'Enter' && props.type !== 'textarea' && !ev.isComposing && ev.keyCode !== 229
    && ev.composedPath().some(node => node instanceof HTMLInputElement)) {
    // An action can move focus before the browser performs its implicit Enter click.
    const listeners = instance?.vnode.props
    if (listeners?.onEnter || listeners?.onEnterOnce) ev.preventDefault()
    emit('enter')
  }
}
</script>

<template>
  <div class="dk-field">
    <DkDateField
      v-if="dateType" :key="dateType" ref="dateField" :id="controlId" :type="dateType" :variant="variant"
      :model-value="modelValue" :name="name" :label="label" :aria-label="ariaLabel"
      :disabled="disabled" :readonly="readonly" :required="required"
      :error="error" :supporting-text="supportingText" :min="min" :max="max" :step="step"
      @update:model-value="emit('update:modelValue', $event)" @enter="emit('enter')"
    />
    <component
      v-material-motion
      v-filled-field-shape
      :is="mdTag"
      v-else
      :id="controlId"
      ref="control"
      :name="name"
      :aria-label="ariaLabel || (!label ? placeholder : undefined)"
      class="dk-field__md"
      :class="{ 'dk-field__md--search': appearance === 'search' && variant === 'filled' }"
      :data-dk-search="type === 'search' ? '' : undefined"
      :data-populated="appearance === 'search' && String(modelValue ?? '') ? '' : undefined"
      :label="label"
      :placeholder="placeholder"
      :type="type"
      :rows="type === 'textarea' ? rows : undefined"
      :value="String(modelValue ?? '')"
      :disabled.attr="disabled ? '' : undefined"
      :readonly.attr="readonly ? '' : undefined"
      :required.attr="required ? '' : undefined"
      :error.attr="error ? '' : undefined"
      :error-text="error || undefined"
      :supporting-text="supportingText || undefined"
      :maxlength.attr="maxlength"
      :min.attr="min"
      :max.attr="max"
      :step.attr="step"
      :no-spinner.attr="type === 'number' ? '' : undefined"
      :autocomplete="autocomplete"
      @input="onMdInput"
      @keydown="onKeyDown"
    >
      <span v-if="canClear || $slots.trailing" slot="trailing-icon" class="dk-field__trailing">
        <DkFieldAction
          v-if="canClear" class="dk-field__clear" icon="x"
          :label="clearLabel || [labels.clear, ariaLabel || label || placeholder].filter(Boolean).join(' · ')" @click="clearSearch"
        />
        <slot name="trailing" />
      </span>
    </component>
  </div>
</template>

<style scoped>
.dk-field {
  display: flex;
  flex-direction: column;
  width: 100%;
  min-width: 0;
  gap: 4px;
}

.dk-field__md {
  width: 100%;
  --md-filled-text-field-container-color: var(--dk-surface-field);
  --md-filled-text-field-hover-state-layer-color: var(--md-sys-color-on-surface);
  --md-filled-text-field-input-text-size: 13.5px;
  --md-filled-text-field-label-text-size: 12.5px;
  --md-filled-text-field-input-text-line-height: 20px;
  --md-filled-text-field-label-text-line-height: 20px;
  --md-filled-text-field-label-text-populated-size: 10px;
  --md-filled-text-field-label-text-populated-line-height: 12px;
  --md-filled-text-field-top-space: calc((var(--dk-control-height) - 20px) / 2);
  --md-filled-text-field-bottom-space: var(--md-filled-text-field-top-space);
  --md-filled-text-field-with-label-top-space: calc((var(--dk-control-height) - 32px) / 2);
  --md-filled-text-field-with-label-bottom-space: var(--md-filled-text-field-with-label-top-space);
  --md-filled-text-field-disabled-container-color: var(--md-sys-color-secondary-container);
  --md-filled-text-field-disabled-container-opacity: .58;
  --md-filled-text-field-trailing-icon-size: var(--dk-control-height);
  --md-filled-text-field-with-trailing-icon-trailing-space: 0px;
  --md-outlined-text-field-input-text-size: 13.5px;
  --md-outlined-text-field-outline-color: var(--md-sys-color-outline);
}

.dk-field__md--search {
  --dk-field-action-size: 44px;
  --md-filled-text-field-container-shape: var(--dk-search-field-radius, calc(6px * var(--dk-radius-scale)));
  --md-filled-text-field-container-color: light-dark(rgb(0 0 0 / 2%), rgb(255 255 255 / 5%));
  --dk-filled-surface-inset-shadow: inset 0 4px 4px rgb(0 0 0 / 4%);
  --md-filled-text-field-active-indicator-height: 2px;
  --md-filled-text-field-hover-active-indicator-height: 2px;
  --md-filled-text-field-active-indicator-color: color-mix(in srgb, var(--md-sys-color-on-surface-variant) 40%, transparent);
  --md-filled-text-field-hover-active-indicator-color: var(--md-filled-text-field-active-indicator-color);
  --md-filled-text-field-hover-state-layer-opacity: 0;
  --md-filled-text-field-focus-label-text-color: var(--md-sys-color-primary);
  --md-filled-text-field-input-text-size: 14px;
  --md-filled-text-field-input-text-line-height: 20px;
  --md-filled-text-field-label-text-size: 14px;
  --md-filled-text-field-label-text-line-height: 20px;
  --md-filled-text-field-label-text-populated-size: 10px;
  --md-filled-text-field-label-text-populated-line-height: 14px;
  --md-filled-text-field-leading-space: 12px;
  --md-filled-text-field-top-space: 12px;
  --md-filled-text-field-bottom-space: 12px;
  --md-filled-text-field-with-label-top-space: 5px;
  --md-filled-text-field-with-label-bottom-space: 5px;
  --md-filled-text-field-with-trailing-icon-trailing-space: 0px;
  --md-filled-text-field-trailing-icon-size: 44px;
  --md-filled-text-field-icon-input-space: 4px;
}

.dk-field__trailing {
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.dk-field__md--search[data-populated] {
  --md-filled-text-field-label-text-color: var(--md-sys-color-primary);
  --md-filled-text-field-hover-label-text-color: var(--md-sys-color-primary);
}

</style>
