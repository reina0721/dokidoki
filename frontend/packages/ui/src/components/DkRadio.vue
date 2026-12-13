<script setup lang="ts">
import { nextTick, ref, useId, watchPostEffect } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    name: string
    value: string
    modelValue: string
    label?: string
    icon?: string
    variant?: 'standard' | 'segment'
    disabled?: boolean
  }>(),
  {
    variant: 'standard',
    disabled: false,
  },
)

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const labelId = useId()
const inputEl = ref<HTMLInputElement | null>(null)

watchPostEffect(() => {
  if (inputEl.value) {
    inputEl.value.checked = props.modelValue === props.value
  }
})

async function onChange() {
  if (props.disabled) return
  emit('update:modelValue', props.value)
  await nextTick()
  if (inputEl.value) {
    inputEl.value.checked = props.modelValue === props.value
  }
}
</script>

<template>
  <label
    v-ripple="variant === 'segment' && !disabled"
    class="dk-radio"
    :class="[
      `dk-radio--${variant}`,
      {
        'dk-radio--checked': modelValue === value,
        'dk-radio--disabled': disabled,
      },
    ]"
  >
    <template v-if="variant === 'segment'">
      <input
        ref="inputEl"
        type="radio"
        class="dk-radio__segment-input"
        :name="name"
        :value="value"
        :checked="modelValue === value"
        :disabled="disabled || undefined"
        :aria-labelledby="labelId"
        @change="onChange"
      />
      <DkIcon v-if="icon" :name="icon" :size="14" class="dk-radio__segment-icon" />
      <span :id="labelId" class="dk-radio__segment-label"><slot>{{ label }}</slot></span>
    </template>

    <template v-else>
      <span class="dk-radio__box">
        <input
          ref="inputEl"
          type="radio"
          class="dk-radio__input"
          :name="name"
          :value="value"
          :checked="modelValue === value"
          :disabled="disabled || undefined"
          :aria-labelledby="labelId"
          @change="onChange"
        />
        <span class="dk-radio__visual" :data-checked="modelValue === value ? 'true' : undefined" aria-hidden="true">
          <span class="dk-radio__dot" />
        </span>
      </span>
      <span :id="labelId" class="dk-radio__label"><slot>{{ label }}</slot></span>
    </template>
  </label>
</template>

<style scoped>
.dk-radio {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  min-height: 34px;
  padding-inline: 8px;
  border-radius: var(--dk-radius-md);
  cursor: pointer;
  user-select: none;
}

.dk-radio--disabled {
  opacity: 0.48;
  cursor: default;
}

.dk-radio__box {
  position: relative;
  display: inline-grid;
  place-items: center;
  width: 18px;
  height: 18px;
  flex-shrink: 0;
}

.dk-radio__input {
  position: absolute;
  inset: -4px;
  margin: 0;
  opacity: 0;
  cursor: inherit;
}

/* Radio circularity is an inherent control identifier preserved even in sharp mode. */
.dk-radio__visual {
  display: inline-grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 999px;
  background: var(--dk-surface-field);
  box-shadow: inset 0 0 0 1.5px var(--md-sys-color-outline);
  pointer-events: none;
  transition:
    box-shadow 140ms var(--dk-ease-out-smooth),
    background-color 140ms var(--dk-ease-out-smooth);
}

.dk-radio__visual[data-checked='true'] {
  background: color-mix(in srgb, var(--md-sys-color-primary) 10%, var(--dk-surface-card));
  box-shadow: inset 0 0 0 1.75px var(--md-sys-color-primary);
}

.dk-radio__dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: var(--md-sys-color-primary);
  scale: 0;
  transition: scale 140ms var(--dk-ease-out-back);
}

.dk-radio__visual[data-checked='true'] .dk-radio__dot {
  scale: 1;
}

@media (hover: hover) {
  .dk-radio--standard:not(.dk-radio--disabled):hover .dk-radio__visual:not([data-checked='true']) {
    box-shadow: inset 0 0 0 1.5px var(--md-sys-color-primary);
  }
}

.dk-radio__input:focus-visible + .dk-radio__visual {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: 2px;
}

.dk-radio__label {
  display: contents;
}

/* Desktop Segmented Radio Pill Variant */
.dk-radio--segment {
  position: relative;
  flex: 1 1 0;
  justify-content: center;
  gap: 6px;
  min-height: 30px;
  padding: 5px 10px;
  border-radius: calc(var(--dk-radius-md) - 2px);
  background: transparent;
  color: var(--md-sys-color-on-surface-variant);
  font-size: var(--dk-text-sm);
  font-weight: var(--dk-weight-medium);
  line-height: var(--dk-leading-tight);
  text-align: center;
  transition:
    background-color var(--dk-duration-fast) var(--dk-ease-out-smooth),
    color var(--dk-duration-fast) var(--dk-ease-out-smooth),
    box-shadow var(--dk-duration-fast) var(--dk-ease-out-smooth);
}

.dk-radio__segment-input {
  position: absolute;
  inset: 0;
  margin: 0;
  opacity: 0;
  cursor: inherit;
}

.dk-radio--segment.dk-radio--checked {
  background: var(--dk-tab-indicator-bg);
  color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
  box-shadow: var(--dk-tab-indicator-shadow);
  font-weight: 640;
}

.dk-radio--segment.dk-radio--checked .dk-radio__segment-icon {
  color: var(--md-sys-color-primary);
}

@media (hover: hover) {
  .dk-radio--segment:not(.dk-radio--disabled, .dk-radio--checked):hover {
    color: var(--md-sys-color-on-surface);
  }
}

.dk-radio--segment:has(.dk-radio__segment-input:focus-visible) {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: -2px;
}

.dk-radio__segment-label {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (forced-colors: active) {
  .dk-radio__visual {
    border: 1px solid CanvasText;
  }
  .dk-radio__dot {
    background: Highlight;
  }
  .dk-radio--segment.dk-radio--checked {
    outline: 2px solid Highlight;
    outline-offset: -2px;
  }
}
</style>
