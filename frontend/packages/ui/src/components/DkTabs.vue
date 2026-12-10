<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdTabs } from '../material-adapter/registry.ts'
import DkIcon from './DkIcon.vue'

export interface DkTabItem {
  id: string
  label: string
  icon?: string
  badge?: string | number
}

const props = defineProps<{
  modelValue: string
  items: readonly DkTabItem[]
}>()

const emit = defineEmits<{ 'update:modelValue': [id: string] }>()
const activeIndex = computed(() => props.items.findIndex(item => item.id === props.modelValue))

onMounted(() => { void ensureMdTabs() })

function onChange(ev: Event) {
  const { activeTab } = ev.currentTarget as HTMLElement & { activeTab: HTMLElement | null }
  const id = activeTab?.dataset.id
  if (id !== undefined && id !== props.modelValue) emit('update:modelValue', id)
}

function selectWhenModelIsMissing(event: MouseEvent, id: string) {
  // Material does not emit a change for the first activation without a current tab.
  if (activeIndex.value >= 0 || event.defaultPrevented) return
  event.preventDefault()
  emit('update:modelValue', id)
}
</script>

<template>
  <md-tabs class="dk-tabs" role="tablist" :active-tab-index="activeIndex" @change="onChange">
    <md-secondary-tab
      v-material-motion
      v-for="(item, index) in items"
      :key="item.id"
      :data-id="item.id"
      role="tab"
      :aria-selected="index === activeIndex"
      :active.attr="index === activeIndex ? '' : undefined"
      :tabindex="index === Math.max(0, activeIndex) ? 0 : -1"
      @click="selectWhenModelIsMissing($event, item.id)"
    >
      <DkIcon v-if="item.icon" slot="icon" :name="item.icon" :size="15" />
      {{ item.label }}
      <span v-if="item.badge !== undefined" class="dk-tabs__badge dk-tabular">{{ item.badge }}</span>
    </md-secondary-tab>
  </md-tabs>
</template>

<style scoped>
.dk-tabs {
  max-width: 100%;
  --md-secondary-tab-container-color: var(--md-sys-color-surface-container-low);
  --md-secondary-tab-container-height: 40px;
}

.dk-tabs:not(:defined),
.dk-tabs:has(> md-secondary-tab:not(:defined)) {
  display: block;
  min-block-size: var(--md-secondary-tab-container-height);
  visibility: hidden;
}

.dk-tabs__badge {
  margin-inline-start: 5px;
  padding: 1px 6px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  font-size: 11px;
}
</style>
