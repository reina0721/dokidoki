<script setup lang="ts">
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    variant?: 'filled' | 'tonal' | 'elevated' | 'outlined' | 'text' | 'danger' | 'success' | 'security' | 'maintenance' | 'warning'
    type?: 'button' | 'submit' | 'reset'
    disabled?: boolean
    loading?: boolean
    icon?: string
    size?: 'sm' | 'md'
    href?: string
  }>(),
  {
    variant: 'tonal',
    type: 'button',
    disabled: false,
    loading: false,
    size: 'md',
  },
)

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()

function onClick(ev: MouseEvent) {
  if (props.disabled || props.loading) {
    ev.preventDefault()
    ev.stopPropagation()
    return
  }
  emit('click', ev)
}
</script>

<template>
  <component
    :is="href ? 'a' : 'button'"
    v-ripple="!(disabled || loading)"
    :type="href ? undefined : type"
    :href="href"
    :disabled="href ? undefined : (disabled || loading)"
    :aria-disabled="href && (disabled || loading) ? 'true' : undefined"
    :aria-busy="loading || undefined"
    class="dk-btn dk-action-surface"
    :class="[`dk-btn--${variant}`, `dk-btn--${size}`]"
    @click="onClick"
  >
    <DkIcon v-if="loading" name="refresh" :size="14" class="dk-btn__icon dk-btn__spin" />
    <DkIcon v-else-if="icon" :name="icon" :size="15" class="dk-btn__icon" />
    <slot />
  </component>
</template>

<style scoped>
.dk-btn {
  --dk-btn-bg: var(--dk-surface-inset);
  --dk-btn-fg: var(--md-sys-color-on-secondary-container);
  --dk-btn-border: transparent;
  --dk-btn-shadow: none;
  --dk-btn-hover-shadow: var(--dk-btn-shadow);
  --dk-btn-shape: var(--dk-radius-md);
  --dk-btn-px: 16px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  min-block-size: var(--dk-control-height);
  padding-inline: var(--dk-btn-px);
  padding-block: 0;
  border: 1px solid var(--dk-btn-border);
  border-radius: var(--dk-btn-shape);
  background-color: var(--dk-btn-bg);
  color: var(--dk-btn-fg);
  box-shadow: var(--dk-btn-shadow);
  font-family: inherit;
  font-size: 13px;
  font-weight: 600;
  line-height: 1.2;
  white-space: nowrap;
  text-decoration: none;
  cursor: pointer;
  user-select: none;
  transition:
    background-color 150ms var(--dk-ease-out-smooth),
    color 150ms var(--dk-ease-out-smooth),
    border-color 150ms var(--dk-ease-out-smooth),
    box-shadow 150ms var(--dk-ease-out-smooth),
    scale 120ms var(--dk-ease-out-smooth);
}

.dk-btn--sm {
  --dk-btn-px: 12px;
  min-block-size: var(--dk-button-height, var(--dk-compact-height, 34px));
  gap: 6px;
  font-size: 12.5px;
}

.dk-btn--filled {
  --dk-btn-bg: var(--md-sys-color-primary);
  --dk-btn-fg: var(--md-sys-color-on-primary);
  --dk-btn-shadow: var(--dk-shadow-primary);
  --dk-btn-hover-shadow: var(--dk-shadow-primary-hover);
  font-weight: 620;
}

.dk-btn--elevated {
  --dk-btn-bg: var(--dk-surface-card);
  --dk-btn-fg: var(--md-sys-color-primary);
  --dk-btn-shadow: var(--dk-shadow-card);
  --dk-btn-hover-shadow: var(--dk-shadow-card-hover);
}

.dk-btn--outlined {
  --dk-btn-bg: transparent;
  --dk-btn-fg: var(--md-sys-color-primary);
  --dk-btn-border: var(--md-sys-color-outline-variant);
}

.dk-btn--text {
  --dk-btn-bg: transparent;
  --dk-btn-fg: var(--md-sys-color-primary);
  --dk-btn-px: 12px;
}

.dk-btn--danger {
  --dk-btn-bg: var(--md-sys-color-error);
  --dk-btn-fg: var(--md-sys-color-on-error);
  font-weight: 620;
}

.dk-btn--success {
  --dk-btn-bg: var(--dk-color-success);
  --dk-btn-fg: var(--dk-color-on-success);
  font-weight: 620;
}

.dk-btn--security {
  --dk-btn-bg: var(--dk-security-container);
  --dk-btn-fg: var(--dk-on-security-container);
}

.dk-btn--maintenance {
  --dk-btn-bg: var(--dk-maintenance-container);
  --dk-btn-fg: var(--dk-on-maintenance-container);
}

.dk-btn--warning {
  --dk-btn-bg: var(--dk-color-warning-container);
  --dk-btn-fg: var(--dk-color-warning);
}

.dk-btn:is(.dk-btn--filled, .dk-btn--danger, .dk-btn--success):focus-visible:not([data-dk-pointer-restored]) {
  outline-offset: 2px;
}

@media (hover: hover) {
  .dk-btn:not(:disabled, [aria-disabled="true"]):hover {
    background-color: color-mix(in srgb, var(--dk-btn-fg) 7%, var(--dk-btn-bg));
    box-shadow: var(--dk-btn-hover-shadow);
  }
  .dk-btn--filled:not(:disabled, [aria-disabled="true"]):hover {
    background-color: var(--dk-color-primary-hover, color-mix(in srgb, white 12%, var(--dk-btn-bg)));
  }
}

.dk-btn--filled[data-dk-pressed]:not(:disabled, [aria-disabled="true"]) {
  background-color: var(--dk-color-primary-pressed, var(--dk-btn-bg));
  box-shadow: none;
}

.dk-btn:is(:disabled, [aria-disabled="true"]) {
  opacity: 0.58;
  box-shadow: none;
  cursor: default;
}

.dk-btn__icon {
  flex-shrink: 0;
}

.dk-btn__spin {
  animation: dk-spin 0.9s linear infinite;
}

@keyframes dk-spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
