<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { ensureMdTextField } from '../material-adapter/registry.ts'

const props = withDefaults(
  defineProps<{
    modelValue?: string | number | null
    label?: string
    placeholder?: string
    type?: 'text' | 'password' | 'email' | 'number' | 'search' | 'url' | 'textarea' | 'datetime-local'
    rows?: number
    disabled?: boolean
    readonly?: boolean
    required?: boolean
    error?: string
    supportingText?: string
    maxlength?: number
    autocomplete?: string
    variant?: 'filled' | 'outlined'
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

onMounted(() => {
  if (props.type !== 'datetime-local') {
    void ensureMdTextField(props.variant)
  }
})

function onMdInput(ev: Event) {
  const target = ev.target as HTMLInputElement & { value?: string }
  emit('update:modelValue', target.value ?? '')
}

function onKeyDown(ev: KeyboardEvent) {
  if (ev.key === 'Enter' && props.type !== 'textarea') {
    emit('enter')
  }
}
</script>

<template>
  <div class="dk-field">
    <template v-if="type === 'datetime-local'">
      <label v-if="label" class="dk-field__native-label">{{ label }}</label>
      <input
        type="datetime-local"
        class="dk-field__native-input"
        :value="modelValue ?? ''"
        :disabled="disabled"
        :readonly="readonly"
        :required="required"
        @input="onMdInput"
      />
      <p v-if="error || supportingText" class="dk-field__hint" :class="{ 'dk-field__hint--err': Boolean(error) }">
        {{ error || supportingText }}
      </p>
    </template>
    <component
      :is="mdTag"
      v-else
      class="dk-field__md"
      :label="label"
      :placeholder="placeholder"
      :type="type"
      :rows="type === 'textarea' ? rows : undefined"
      :value="modelValue ?? ''"
      :disabled="disabled"
      :read-only="readonly"
      :required="required"
      :error="Boolean(error)"
      :error-text="error"
      :supporting-text="supportingText"
      :max-length="maxlength"
      :autocomplete="autocomplete"
      @input="onMdInput"
      @keydown="onKeyDown"
    />
  </div>
</template>

<style scoped>
.dk-field {
  display: flex;
  flex-direction: column;
  width: 100%;
  gap: 4px;
}

.dk-field__md {
  width: 100%;
  --md-filled-text-field-container-color: var(--md-sys-color-surface-container-low);
  --md-filled-text-field-hover-state-layer-color: var(--md-sys-color-on-surface);
  --md-filled-text-field-input-text-size: 13.5px;
  --md-filled-text-field-label-text-size: 12.5px;
  --md-filled-text-field-top-space: 10px;
  --md-filled-text-field-bottom-space: 10px;
  --md-outlined-text-field-input-text-size: 13.5px;
  --md-outlined-text-field-outline-color: transparent;
}

.dk-field__native-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-field__native-input {
  height: 38px;
  padding: 0 12px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: inherit;
  font-size: 13px;
}

.dk-field__native-input:focus-visible {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: 1px;
}

.dk-field__hint {
  margin: 0;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-field__hint--err {
  color: var(--md-sys-color-error);
}
</style>
