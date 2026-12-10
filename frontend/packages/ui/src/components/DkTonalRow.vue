<script setup lang="ts">
import { useId } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'

withDefaults(defineProps<{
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
    <slot />
    <div v-if="$slots.actions" class="dk-tonal-row__actions">
      <slot name="actions" />
    </div>
  </div>
</template>

<style scoped>
.dk-tonal-row {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 11px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-tonal-row__action {
  position: absolute;
  z-index: 1;
  inset: 0;
  width: 100%;
  height: 100%;
  padding: 0;
  border: 0;
  border-radius: inherit;
  background: transparent;
  color: inherit;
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
