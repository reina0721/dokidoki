<script setup lang="ts">
import DkIcon from './DkIcon.vue'
import { useId } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'

withDefaults(defineProps<{
  label?: string
  description?: string
  icon?: string
  interactive?: boolean
  actionLabel?: string
  href?: string
  pressed?: boolean
}>(), { pressed: undefined })

const emit = defineEmits<{ click: [event: MouseEvent] }>()
const rowId = useId()
</script>

<template>
  <div :id="rowId" class="dk-tonal-row">
    <component
      :is="href ? 'a' : 'button'"
      v-if="href || interactive"
      v-ripple
      class="dk-tonal-row__action dk-action-surface"
      :type="href ? undefined : 'button'"
      :href="href"
      :aria-label="actionLabel"
      :aria-labelledby="actionLabel ? undefined : rowId"
      :aria-pressed="pressed"
      @click="emit('click', $event)"
    />
    <DkIcon v-if="icon" :name="icon" :size="16" />
    <div v-if="label || description" class="dk-tonal-row__copy">
      <strong v-if="label">{{ label }}</strong>
      <small v-if="description">{{ description }}</small>
    </div>
    <slot />
    <div v-if="$slots.actions" class="dk-tonal-row__actions">
      <slot name="actions" />
    </div>
  </div>
</template>

<style scoped>
.dk-tonal-row {
  position: relative;
  isolation: isolate;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-tonal-row__copy {
  display: grid;
  min-width: 0;
  flex: 1 1 auto;
  gap: 2px;
  overflow-wrap: anywhere;
}
.dk-tonal-row__copy strong { font-weight: 600; }
.dk-tonal-row__copy small { color: var(--md-sys-color-on-surface-variant); }
.dk-tonal-row__action {
  position: absolute;
  z-index: -1;
  inset: 0;
  width: 100%;
  height: 100%;
  padding: 0;
  border: 0;
  border-radius: inherit;
  background: transparent;
  color: inherit;
  cursor: pointer;
}

.dk-tonal-row:has(> .dk-tonal-row__action) > :not(.dk-tonal-row__action):not(.dk-tonal-row__actions) {
  pointer-events: none;
}

.dk-tonal-row:has(> .dk-tonal-row__action) :deep(:is(a[href], :enabled, :disabled, label, summary, [tabindex], [contenteditable="true"], [role="button"], [role="link"], .dk-action-surface, .dk-btn, .dk-icon-btn)) {
  pointer-events: auto;
}

.dk-tonal-row__actions {
  position: relative;
  z-index: 2;
  flex-shrink: 0;
}

.dk-tonal-row:has(> .dk-tonal-row__action) {
  transition: translate 150ms var(--dk-ease-out-smooth), scale 100ms var(--dk-ease-out-max);
}
@media (hover: hover) {
  .dk-tonal-row:has(> .dk-tonal-row__action:hover:not([data-dk-pressed])) {
    translate: 0 var(--dk-action-hover-offset);
  }
}
.dk-tonal-row:has(> .dk-tonal-row__action[data-dk-pressed]) {
  scale: var(--dk-action-pressed-scale);
}
.dk-tonal-row__action[data-dk-pressed] { scale: none; }
</style>
