<script setup lang="ts">
import { computed, nextTick, onMounted, onBeforeUnmount, ref, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdTabs } from '../material-adapter/registry.ts'
import DkCompactSelect from './DkCompactSelect.vue'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
import DkIcon from './DkIcon.vue'

export interface DkTabItem {
  id: string
  label: string
  icon?: string
  badge?: string | number
}

const props = defineProps<{
  label?: string
  modelValue: string
  items: readonly DkTabItem[]
}>()

const emit = defineEmits<{ 'update:modelValue': [id: string] }>()
const activeIndex = computed(() => props.items.findIndex(item => item.id === props.modelValue))

const shell = ref<HTMLElement>()
const strip = ref<HTMLElement>()
const track = ref<HTMLElement>()
const indicator = ref<HTMLElement>()
const folded = ref(false)
const labels = useControlLabels()
const options = computed(() => props.items.map(item => ({ value: item.id, label: item.label })))
const current = computed(() => props.items[activeIndex.value] ?? props.items[0])
let observer: ResizeObserver | undefined
let disposed = false
let mounted = false
let last: { id: string; x: number; y: number; width: number; height: number } | undefined
const observedTabs = new Set<HTMLElement>()

function measure() {
  const container = shell.value, tabs = strip.value, rail = track.value, pill = indicator.value
  if (!mounted || !container || !tabs || !rail || !pill) return
  const items = [...tabs.querySelectorAll<HTMLElement>('[role="tab"]')]
  for (const item of observedTabs) {
    if (!items.includes(item)) { observer?.unobserve(item); observedTabs.delete(item) }
  }
  for (const item of items) {
    if (!observedTabs.has(item)) { observer?.observe(item); observedTabs.add(item) }
  }
  const box = rail.getBoundingClientRect()
  const narrow = box.width > container.getBoundingClientRect().width + 1
  if (narrow !== folded.value) {
    const doc = container.ownerDocument
    const menuId = container.querySelector('[aria-expanded="true"][aria-controls]')?.getAttribute('aria-controls')
    const hadFocus = container.contains(doc.activeElement) || (menuId && doc.getElementById(menuId)?.contains(doc.activeElement))
    folded.value = narrow
    if (hadFocus) void nextTick(() => container.querySelector<HTMLElement>(
      narrow ? '.dk-select-tool' : '[role="tab"][tabindex="0"]',
    )?.focus())
  }
  const item = items[activeIndex.value]
  if (narrow || !item || !box.width || !box.height) {
    pill.style.visibility = 'hidden'
    last = undefined
    return
  }
  const rect = item.getBoundingClientRect()
  // Convert viewport geometry back to this track's CSS pixels, including ancestor zoom.
  const sx = rail.offsetWidth / box.width, sy = rail.offsetHeight / box.height
  const next = { id: props.modelValue, x: (rect.left - box.left) * sx, y: (rect.top - box.top) * sy,
    width: rect.width * sx, height: rect.height * sy }
  if (last && last.id === next.id && last.x === next.x && last.y === next.y && last.width === next.width && last.height === next.height) return
  // A badge may arrive mid-flight. Retarget an ongoing slide from its painted position.
  const sliding = pill.getAnimations().some(animation => animation.playState === 'running')
  pill.toggleAttribute('data-moving', Boolean(last && (last.id !== next.id || sliding)))
  pill.style.transform = `translate(${next.x}px, ${next.y}px)`
  pill.style.width = next.width + 'px'
  pill.style.height = next.height + 'px'
  pill.style.visibility = 'visible'
  last = next
}

onMounted(async () => {
  await ensureMdTabs()
  if (disposed || !shell.value || !strip.value) return
  await shell.value.ownerDocument.defaultView?.customElements.whenDefined('md-secondary-tab')
  await nextTick()
  if (disposed || !shell.value || !strip.value) return
  mounted = true
  observer = new ResizeObserver(measure)
  observer.observe(shell.value)
  observer.observe(strip.value)
  measure()
})
watch([() => props.modelValue, () => props.items], measure, { flush: 'post', deep: true })
onBeforeUnmount(() => { disposed = true; mounted = false; observer?.disconnect(); observedTabs.clear() })

function onChange(ev: Event) {
  const { activeTab } = ev.currentTarget as HTMLElement & { activeTab: HTMLElement | null }
  const id = activeTab?.dataset.id
  if (id !== undefined && id !== props.modelValue) {
    // The parent controls selection, including permission-filtered and URL-backed models.
    ev.preventDefault()
    emit('update:modelValue', id)
  }
}

function selectWhenModelIsMissing(event: MouseEvent, id: string) {
  // Material does not emit a change for the first activation without a current tab.
  if (activeIndex.value >= 0 || event.defaultPrevented) return
  event.preventDefault()
  emit('update:modelValue', id)
}
</script>

<template>
  <div ref="shell" class="dk-tabs-shell">
    <div class="dk-tabs-viewport" :class="{ 'dk-tabs-viewport--folded': folded }" :inert="folded">
      <div ref="track" class="dk-tabs-track">
        <span ref="indicator" class="dk-tabs__indicator" aria-hidden="true" />
        <md-tabs ref="strip" class="dk-tabs" role="tablist" :aria-label="label || labels.sections" :active-tab-index="activeIndex" @change="onChange">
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
            <span class="dk-tabs__label" :data-label="item.label"><span>{{ item.label }}</span></span>
            <span v-if="item.badge !== undefined" class="dk-tabs__badge dk-tabular">{{ item.badge }}</span>
          </md-secondary-tab>
        </md-tabs>
      </div>
    </div>
    <DkCompactSelect
      v-if="folded && current" show-label :model-value="modelValue" :selected-label="current.label"
      :label="label || labels.sections" :options="options" :icon="current.icon || 'list-checks'"
      @update:model-value="emit('update:modelValue', $event)"
    />
  </div>
</template>

<style scoped>
.dk-tabs-shell { min-inline-size: 0; inline-size: fit-content; max-inline-size: 100%; }
.dk-tabs-viewport { overflow: clip; }
.dk-tabs-viewport--folded { block-size: 0; visibility: hidden; }
.dk-tabs-track {
  display: inline-grid; vertical-align: top; width: max-content; position: relative; isolation: isolate;
  border-radius: var(--dk-radius-pill); background: var(--dk-surface-inset);
}
.dk-tabs__indicator {
  position: absolute; top: 0; left: 0; pointer-events: none; visibility: hidden;
  background: var(--dk-tab-indicator-bg);
  box-shadow: var(--dk-tab-indicator-shadow);
  border-radius: var(--dk-radius-pill);
}
.dk-tabs__indicator[data-moving] {
  transition: transform 180ms var(--dk-ease-out-smooth), width 180ms var(--dk-ease-out-smooth);
}
:root[data-reduced-motion='true'] .dk-tabs__indicator { transition: none; }
@media (prefers-reduced-motion: reduce) { .dk-tabs__indicator[data-moving] { transition: none; } }
.dk-tabs {
  position: relative;
  width: max-content;
  min-width: 0;
  align-self: start;
  padding: 4px;
  border-radius: var(--dk-radius-pill);
  background: transparent;
  --md-tabs-container-color: transparent;
  --md-secondary-tab-container-color: transparent;
  --md-secondary-tab-container-shape: var(--dk-radius-pill);
  --md-secondary-tab-container-height: 32px;
  --md-secondary-tab-active-indicator-height: 0px;
  --md-secondary-tab-active-indicator-shape: var(--dk-radius-pill);
  --md-secondary-tab-active-indicator-color: transparent;
  --md-secondary-tab-hover-state-layer-opacity: 0;
  --md-secondary-tab-pressed-state-layer-opacity: 0;
  --md-secondary-tab-active-hover-state-layer-opacity: 0;
  --md-secondary-tab-active-pressed-state-layer-opacity: 0;
  --md-secondary-tab-hover-label-text-color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
  --md-secondary-tab-hover-icon-color: var(--md-sys-color-primary);
  --md-secondary-tab-active-label-text-color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
  --md-secondary-tab-active-icon-color: var(--md-sys-color-primary);
  --md-secondary-tab-label-text-size: 13px;
  --md-secondary-tab-label-text-weight: 540;
  --md-secondary-tab-icon-size: 15px;
}

.dk-tabs::part(divider) { display: none; }
.dk-tabs > md-secondary-tab {
  flex: 1 0 auto;
  padding-inline: clamp(10px, 1.2vw, 16px);
}
.dk-tabs > md-secondary-tab[active] { --md-secondary-tab-label-text-weight: 650; }
.dk-tabs__label { display: inline-grid; }
.dk-tabs__label > span, .dk-tabs__label::before { grid-area: 1 / 1; }
/* Reserve the selected label width so adjacent pointer targets stay still. */
.dk-tabs__label::before {
  content: attr(data-label);
  visibility: hidden;
  font-weight: 650;
}
.dk-tabs > md-secondary-tab::part(focus-ring) {
  border-radius: var(--dk-radius-pill);
  margin: 0;
}
@media (forced-colors: active) {
  .dk-tabs > md-secondary-tab[active] { outline: 2px solid Highlight; outline-offset: -3px; }
  .dk-tabs__indicator { border: 1px solid Highlight; }
}

.dk-tabs:not(:defined),
.dk-tabs:has(> md-secondary-tab:not(:defined)) {
  display: block;
  min-block-size: calc(var(--md-secondary-tab-container-height) + 8px);
  visibility: hidden;
}

.dk-tabs__badge {
  display: inline-grid;
  place-items: center;
  min-inline-size: calc(2em + 12px);
  margin-inline-start: 5px;
  padding: 1px 6px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  font-size: 11px;
  font-weight: 600;
}
</style>
