<script setup lang="ts">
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
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

function select(value: unknown) {
  if (typeof value === 'string') emit('update:modelValue', value)
}
</script>

<template>
  <DropdownMenuRoot :modal="false">
    <DropdownMenuTrigger
      v-bind="$attrs" v-ripple class="dk-select-tool dk-action-surface" type="button" :disabled="disabled"
      :aria-label="[label, selectedLabel].filter(Boolean).join(' · ')" :title="label"
    >
      <DkIcon :name="icon || 'sliders'" :size="17" />
      <span class="dk-select-tool__text">{{ selectedLabel }}</span>
      <DkIcon class="dk-select-tool__chevron" name="chevron-down" :size="13" />
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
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
.dk-select-tool:hover, .dk-select-tool[data-state='open'] { background: var(--dk-surface-field); color: var(--md-sys-color-on-surface); }
.dk-select-tool:disabled { opacity: .5; cursor: default; }
.dk-select-tool__text { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dk-select-tool__chevron { transition: rotate 160ms var(--dk-ease-out-smooth); }
.dk-select-tool[data-state='open'] .dk-select-tool__chevron { rotate: 180deg; }
.dk-select-menu {
  z-index: 900;
  min-inline-size: max(160px, var(--reka-dropdown-menu-trigger-width));
  max-block-size: var(--reka-dropdown-menu-content-available-height);
  overflow-y: auto;
  padding: 6px;
  border-radius: var(--dk-radius-lg);
  background: var(--dk-surface-overlay);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-overlay);
  transform-origin: var(--reka-dropdown-menu-content-transform-origin);
}
.dk-select-menu[data-state='open'] { animation: dk-menu-enter 160ms cubic-bezier(.2,.85,.22,1.08); }
.dk-select-menu[data-state='closed'] { animation: dk-menu-exit 100ms var(--dk-ease-exit); }
.dk-select-menu__option {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  min-block-size: 36px; padding-inline: 12px; border-radius: var(--dk-radius-md); cursor: pointer;
}
.dk-select-menu__option[data-state='checked'] { color: var(--md-sys-color-primary); font-weight: 650; }
.dk-select-menu__option[data-highlighted] { background: var(--md-sys-color-secondary-container); color: var(--md-sys-color-on-secondary-container); outline: none; }
.dk-select-menu__option[data-disabled] { opacity: .5; cursor: default; }
@keyframes dk-menu-enter { from { opacity: 0; scale: .96; translate: 0 -3px; } }
@keyframes dk-menu-exit { to { opacity: 0; scale: .98; } }
@media (max-width: 700px) {
  .dk-select-tool { inline-size: var(--dk-control-height); padding: 0; }
  .dk-select-tool__text, .dk-select-tool__chevron { display: none; }
}
</style>
