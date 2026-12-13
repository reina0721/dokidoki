<script setup lang="ts">
import DkCheckbox from '../components/DkCheckbox.vue'
import { vRipple } from '../motion-ripple/directive.ts'
import { isNestedAction } from '../motion-ripple/press.ts'

const props = withDefaults(
  defineProps<{
    title: string
    subtitle?: string
    active?: boolean
    selectable?: boolean
    selected?: boolean
    selectLabel?: string
    actionLabel?: string
  }>(),
  {
    subtitle: undefined,
    active: false,
    selectable: false,
    selected: false,
    selectLabel: undefined,
    actionLabel: undefined,
  },
)

const emit = defineEmits<{
  select: []
  'update:selected': [checked: boolean]
}>()

function onRowClick(ev: MouseEvent) {
  if (isNestedAction(ev, ev.currentTarget as HTMLElement)) return
  emit('select')
}
</script>

<template>
  <div
    class="dk-queue-item"
    :class="{ 'dk-queue-item--active': active }"
    @click="onRowClick"
  >
    <div v-if="selectable" class="dk-queue-item__check" @click.stop>
      <DkCheckbox
        :aria-label="selectLabel ?? title"
        :model-value="selected"
        @update:model-value="val => emit('update:selected', val)"
      />
    </div>

    <button
      v-ripple
      type="button"
      class="dk-queue-item__trigger dk-action-surface"
      :aria-pressed="active"
      :aria-label="actionLabel ?? title"
      @click.stop="emit('select')"
    >
      <span v-if="$slots.media" class="dk-queue-item__media">
        <slot name="media" />
      </span>

      <span class="dk-queue-item__body">
        <span v-if="$slots.badges" class="dk-queue-item__badges">
          <slot name="badges" />
        </span>
        <span class="dk-queue-item__title">{{ title }}</span>
        <span v-if="subtitle || $slots.meta" class="dk-queue-item__meta">
          <slot name="meta">{{ subtitle }}</slot>
        </span>
      </span>
    </button>
  </div>
</template>

<style scoped>
.dk-queue-item {
  position: relative;
  display: flex;
  align-items: stretch;
  gap: 6px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  transition: background-color var(--dk-duration-fast, 155ms) var(--dk-ease-out-smooth);
}

@media (hover: hover) {
  .dk-queue-item:hover {
    background: var(--md-sys-color-surface-container);
  }
}

.dk-queue-item--active {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 62%, var(--dk-surface-card));
}

.dk-queue-item__check {
  display: flex;
  align-items: center;
  padding-inline-start: 10px;
}

.dk-queue-item__trigger {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  flex: 1 1 auto;
  min-inline-size: 0;
  padding: 10px 12px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: start;
  cursor: pointer;
}

.dk-queue-item__media {
  flex-shrink: 0;
}

.dk-queue-item__body {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 1 1 auto;
  min-inline-size: 0;
}

.dk-queue-item__badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}

.dk-queue-item__title {
  font-size: var(--dk-text-body);
  font-weight: var(--dk-weight-semibold);
  line-height: var(--dk-leading-snug);
  color: var(--md-sys-color-on-surface);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-queue-item__meta {
  font-size: var(--dk-text-xs);
  line-height: var(--dk-leading-normal);
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
