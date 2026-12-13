<script setup lang="ts">
import { computed, useId } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'
import DkBadge from './DkBadge.vue'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    name: string
    value: string
    modelValue: string
    title: string
    description?: string
    icon?: string
    badge?: string
    variant?: 'row' | 'media'
    disabled?: boolean
  }>(),
  {
    description: undefined,
    icon: undefined,
    badge: undefined,
    variant: 'row',
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()

const titleId = useId()
const descId = useId()
const checked = computed(() => props.modelValue === props.value)

function onChange() {
  if (props.disabled) return
  emit('update:modelValue', props.value)
}
</script>

<template>
  <label
    v-ripple="!disabled"
    class="dk-option-card dk-action-surface"
    :class="[
      `dk-option-card--${variant}`,
      {
        'dk-option-card--checked': checked,
        'dk-option-card--disabled': disabled,
      },
    ]"
  >
    <input
      type="radio"
      class="dk-option-card__input"
      :name="name"
      :value="value"
      :checked="checked"
      :disabled="disabled || undefined"
      :aria-labelledby="titleId"
      :aria-describedby="description ? descId : undefined"
      @change="onChange"
    />

    <template v-if="variant === 'media'">
      <span class="dk-option-card__media">
        <slot name="media" />
      </span>
      <span class="dk-option-card__caption">
        <span :id="titleId" class="dk-option-card__caption-title">
          <DkIcon v-if="checked" name="check-circle" :size="15" class="dk-option-card__check" />
          <DkIcon v-else-if="icon" :name="icon" :size="15" class="dk-option-card__icon" />
          <span>{{ title }}</span>
        </span>
        <DkBadge v-if="badge" :tone="checked ? 'primary' : 'neutral'" size="sm">
          {{ badge }}
        </DkBadge>
      </span>
      <span v-if="description" :id="descId" class="dk-option-card__caption-desc">
        {{ description }}
      </span>
    </template>

    <template v-else>
      <span class="dk-option-card__indicator" aria-hidden="true">
        <span class="dk-option-card__dot" />
      </span>

      <span class="dk-option-card__content">
        <span class="dk-option-card__head">
          <span :id="titleId" class="dk-option-card__title">
            <DkIcon v-if="icon" :name="icon" :size="16" class="dk-option-card__icon" />
            <strong>{{ title }}</strong>
          </span>
          <DkBadge v-if="badge" :tone="checked ? 'primary' : 'neutral'" size="sm">
            {{ badge }}
          </DkBadge>
        </span>
        <span v-if="description" :id="descId" class="dk-option-card__desc">
          {{ description }}
        </span>
      </span>
    </template>
  </label>
</template>

<style scoped>
.dk-option-card {
  position: relative;
  cursor: pointer;
  user-select: none;
  min-inline-size: 0;
}

.dk-option-card--row {
  display: flex;
  align-items: flex-start;
  gap: 11px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  transition:
    background-color var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth),
    box-shadow var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth);
}

@media (hover: hover) {
  .dk-option-card--row:not(.dk-option-card--disabled, .dk-option-card--checked):hover {
    background: var(--md-sys-color-surface-container);
  }
}

.dk-option-card--row.dk-option-card--checked {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 54%, var(--dk-surface-card));
  box-shadow: inset 0 0 0 1.5px color-mix(in srgb, var(--md-sys-color-primary) 42%, transparent);
}

.dk-option-card--media {
  display: flex;
  flex-direction: column;
  gap: 7px;
  padding: 4px;
  border-radius: var(--dk-radius-lg);
  background: transparent;
}

.dk-option-card__media {
  position: relative;
  display: block;
  overflow: hidden;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  box-shadow: var(--dk-shadow-card);
  transition:
    box-shadow var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth),
    transform var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth);
}

@media (hover: hover) {
  .dk-option-card--media:not(.dk-option-card--disabled):hover .dk-option-card__media {
    box-shadow: var(--dk-shadow-card-hover);
  }
}

.dk-option-card--media.dk-option-card--checked .dk-option-card__media {
  box-shadow:
    0 0 0 2px var(--md-sys-color-primary),
    var(--dk-shadow-primary);
}

.dk-option-card__caption {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  padding-inline: 2px;
}

.dk-option-card__caption-title {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-option-card--checked .dk-option-card__caption-title {
  color: var(--md-sys-color-primary);
  font-weight: var(--dk-weight-semibold);
}

.dk-option-card__check {
  color: var(--md-sys-color-primary);
  flex-shrink: 0;
}

.dk-option-card__caption-desc {
  padding-inline: 2px;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
  line-height: var(--dk-leading-snug);
}

.dk-option-card--disabled {
  opacity: 0.48;
  cursor: default;
}

.dk-option-card__input {
  position: absolute;
  inset: 0;
  margin: 0;
  opacity: 0;
  cursor: inherit;
  z-index: 1;
}

.dk-option-card:has(.dk-option-card__input:focus-visible) {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: 2px;
}

.dk-option-card__indicator {
  display: inline-grid;
  place-items: center;
  flex-shrink: 0;
  inline-size: 18px;
  block-size: 18px;
  margin-block-start: 2px;
  border-radius: 999px;
  background: var(--dk-surface-field);
  box-shadow: inset 0 0 0 1.5px var(--md-sys-color-outline);
  transition: box-shadow var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth);
}

.dk-option-card--checked .dk-option-card__indicator {
  box-shadow: inset 0 0 0 1.75px var(--md-sys-color-primary);
}

.dk-option-card__dot {
  inline-size: 8px;
  block-size: 8px;
  border-radius: 999px;
  background: var(--md-sys-color-primary);
  scale: 0;
  transition: scale 140ms var(--dk-ease-out-back);
}

.dk-option-card--checked .dk-option-card__dot {
  scale: 1;
}

.dk-option-card__content {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1 1 auto;
  min-inline-size: 0;
}

.dk-option-card__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
}

.dk-option-card__title {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: var(--dk-text-body);
  color: var(--md-sys-color-on-surface);
}

.dk-option-card__title strong {
  font-weight: var(--dk-weight-semibold);
}

.dk-option-card__icon {
  color: var(--md-sys-color-primary);
}

.dk-option-card__desc {
  font-size: var(--dk-text-xs);
  line-height: var(--dk-leading-normal);
  color: var(--md-sys-color-on-surface-variant);
}

@media (forced-colors: active) {
  .dk-option-card {
    border: 1px solid CanvasText;
  }
  .dk-option-card--checked {
    outline: 2px solid Highlight;
  }
}
</style>
