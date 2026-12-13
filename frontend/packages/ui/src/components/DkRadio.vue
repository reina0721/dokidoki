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
    variant?: 'standard' | 'segment' | 'nav'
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
    v-ripple="(variant === 'segment' || variant === 'nav') && !disabled"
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

    <template v-else-if="variant === 'nav'">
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
      <DkIcon v-if="icon" :name="icon" :size="15" class="dk-radio__nav-icon" />
      <span :id="labelId" class="dk-radio__nav-content"><slot>{{ label }}</slot></span>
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

.dk-radio--nav {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border-radius: var(--dk-radius-md);
  background: transparent;
  color: var(--md-sys-color-on-surface);
  transition:
    background-color var(--dk-duration-fast) var(--dk-ease-out-smooth),
    color var(--dk-duration-fast) var(--dk-ease-out-smooth);
}

@media (hover: hover) {
  .dk-radio--nav:not(.dk-radio--disabled, .dk-radio--checked):hover {
    background: var(--dk-surface-subtle);
  }
}

.dk-radio--nav.dk-radio--checked {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 78%, var(--dk-surface-card));
  color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
}

.dk-radio--nav::before {
  content: '';
  position: absolute;
  inset-inline-start: 3px;
  inset-block: 8px;
  width: 3px;
  border-radius: 999px;
  background: var(--md-sys-color-primary);
  opacity: 0;
  transform: scaleY(0.35);
  pointer-events: none;
  transition:
    opacity var(--dk-duration-fast) var(--dk-ease-out-smooth),
    transform var(--dk-duration-fast) var(--dk-ease-out-back);
}

.dk-radio--nav.dk-radio--checked::before {
  opacity: 1;
  transform: scaleY(1);
}

.dk-radio__nav-icon {
  flex-shrink: 0;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-radio--nav.dk-radio--checked .dk-radio__nav-icon {
  color: var(--md-sys-color-primary);
}

.dk-radio__nav-content {
  flex: 1 1 auto;
  min-inline-size: 0;
}

.dk-radio--nav:has(.dk-radio__segment-input:focus-visible) {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: -2px;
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
