<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { ensureMdButton } from '../material-adapter/registry.ts'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    variant?: 'filled' | 'tonal' | 'elevated' | 'outlined' | 'text' | 'danger'
    type?: 'button' | 'submit' | 'reset'
    disabled?: boolean
    loading?: boolean
    icon?: string
    size?: 'sm' | 'md'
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

const mdVariant = computed<'filled' | 'tonal' | 'elevated' | 'outlined' | 'text'>(() =>
  props.variant === 'danger' ? 'filled' : props.variant,
)

const mdTag = computed(() => {
  switch (mdVariant.value) {
    case 'filled':
      return 'md-filled-button'
    case 'elevated':
      return 'md-elevated-button'
    case 'outlined':
      return 'md-outlined-button'
    case 'text':
      return 'md-text-button'
    default:
      return 'md-filled-tonal-button'
  }
})

onMounted(() => {
  void ensureMdButton(mdVariant.value)
})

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
    :is="mdTag"
    :type="type"
    :disabled="disabled || loading"
    class="dk-btn"
    :class="[`dk-btn--${variant}`, `dk-btn--${size}`]"
    @click="onClick"
  >
    <DkIcon v-if="loading" name="refresh" :size="14" class="dk-btn__spin" slot="icon" />
    <DkIcon v-else-if="icon" :name="icon" :size="15" slot="icon" />
    <slot />
  </component>
</template>

<style scoped>
.dk-btn {
  --md-filled-tonal-button-container-color: var(--md-sys-color-surface-container);
  --md-filled-tonal-button-label-text-color: var(--md-sys-color-on-surface);
  --md-filled-tonal-button-hover-label-text-color: var(--md-sys-color-on-surface);
  --md-filled-tonal-button-focus-label-text-color: var(--md-sys-color-on-surface);
  --md-filled-tonal-button-pressed-label-text-color: var(--md-sys-color-on-surface);
  --md-filled-tonal-button-icon-color: var(--md-sys-color-on-surface-variant);
  font-size: 13px;
  font-weight: 500;
}

.dk-btn--sm {
  --md-filled-button-container-height: 30px;
  --md-filled-tonal-button-container-height: 30px;
  --md-elevated-button-container-height: 30px;
  --md-outlined-button-container-height: 30px;
  --md-text-button-container-height: 30px;
  font-size: 12.5px;
}

.dk-btn--danger {
  --md-filled-button-container-color: var(--md-sys-color-error);
  --md-filled-button-label-text-color: var(--md-sys-color-on-error);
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
