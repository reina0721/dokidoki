<script setup lang="ts">
import { overlayPortalTarget } from '../overlays-adapter/portal-target.ts'
import { ref } from 'vue'
import {
  DropdownMenuContent, DropdownMenuItemIndicator, DropdownMenuPortal, DropdownMenuRadioGroup,
  DropdownMenuRadioItem, DropdownMenuRoot, DropdownMenuTrigger,
} from '../overlays-adapter/index.ts'
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'
import type { SelectOption } from './select-option.ts'

defineOptions({ inheritAttrs: false })
defineProps<{
  modelValue: string
  options: readonly SelectOption[]
  label?: string
  selectedLabel: string
  icon?: string
  showLabel?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const trigger = ref<{ $el: HTMLElement }>()
const portal = ref<HTMLElement | string>('body')
function opening(open: boolean) {
  if (open) portal.value = overlayPortalTarget(trigger.value?.$el)
}

function select(value: unknown) {
  if (typeof value === 'string') emit('update:modelValue', value)
}
</script>

<template>
  <DropdownMenuRoot :modal="false" @update:open="opening">
    <DropdownMenuTrigger
      ref="trigger" v-bind="$attrs" v-ripple class="dk-select-tool dk-action-surface" type="button" :disabled="disabled"
      :class="{ 'dk-select-tool--section': showLabel }"
      :aria-label="[label, selectedLabel].filter(Boolean).join(' · ')" :title="label"
    >
      <DkIcon :name="icon || 'sliders'" :size="17" />
      <span v-if="showLabel" class="dk-select-tool__text dk-select-tool__section-label">
        <span>{{ selectedLabel }}</span>
        <span v-for="option in options" :key="option.value" class="dk-select-tool__measure" :data-label="option.label" aria-hidden="true" />
      </span>
      <span v-else class="dk-select-tool__text">{{ selectedLabel }}</span>
      <DkIcon class="dk-select-tool__chevron" name="chevron-down" :size="13" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal :to="portal">
      <DropdownMenuContent
        class="dk-select-menu" align="end" :side-offset="6" :collision-padding="8" :aria-label="label"
      >
        <DropdownMenuRadioGroup :model-value="modelValue" @update:model-value="select">
          <DropdownMenuRadioItem
            v-for="option in options" :key="option.value" v-ripple class="dk-select-menu__option dk-action-surface"
            :value="option.value" :disabled="option.disabled" :text-value="option.label"
          >
            {{ option.label }}
            <DropdownMenuItemIndicator><DkIcon name="check" :size="16" /></DropdownMenuItemIndicator>
          </DropdownMenuRadioItem>
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>

<style scoped>
.dk-select-tool {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  block-size: var(--dk-control-height);
  max-inline-size: 100%;
  padding-inline: 12px;
  border: 0;
  border-radius: var(--dk-radius-pill);
  font: inherit;
  font-weight: 580;
  color: var(--md-sys-color-on-surface-variant);
  background: transparent;
  cursor: pointer;
}
.dk-select-tool--section { background: var(--md-sys-color-secondary-container); color: var(--md-sys-color-on-secondary-container); min-height: 36px; block-size: auto; padding-block: 5px; }
.dk-select-tool__section-label { display: grid; min-inline-size: 0; text-align: start; }
.dk-select-tool--section .dk-select-tool__section-label { white-space: normal; overflow-wrap: anywhere; }
.dk-select-tool__section-label > span { grid-area: 1 / 1; }
.dk-select-tool__measure { visibility: hidden; }
.dk-select-tool__measure::before { content: attr(data-label); }
.dk-select-tool:hover, .dk-select-tool[data-state='open'] { background: var(--dk-surface-field); color: var(--md-sys-color-on-surface); }
.dk-select-tool:disabled { opacity: .5; cursor: default; }
.dk-select-tool__text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dk-select-tool__chevron { transition: rotate 160ms var(--dk-ease-out-smooth); }
.dk-select-tool[data-state='open'] .dk-select-tool__chevron { rotate: 180deg; }
@media (max-width: 700px) {
  .dk-select-tool:not(.dk-select-tool--section) { inline-size: var(--dk-control-height); padding: 0; }
  .dk-select-tool:not(.dk-select-tool--section) :is(.dk-select-tool__text, .dk-select-tool__chevron) { display: none; }
}
</style>
