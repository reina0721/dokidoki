<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { TabsList, TabsRoot, TabsTrigger } from '../overlays-adapter/index.ts'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
import DkCompactSelect from './DkCompactSelect.vue'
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
const strip = ref<{ $el?: HTMLElement } | HTMLElement>()
const track = ref<HTMLElement>()
const indicator = ref<HTMLElement>()
const folded = ref(false)
const labels = useControlLabels()
const options = computed(() => props.items.map(item => ({ value: item.id, label: item.label })))
const current = computed(() => props.items[activeIndex.value] ?? props.items[0])

let observer: ResizeObserver | undefined
let mounted = false
let last: { id: string; x: number; y: number; width: number; height: number } | undefined
const observedTabs = new Set<HTMLElement>()

function resolveStripEl(): HTMLElement | null {
  const raw = strip.value
  if (raw instanceof HTMLElement) return raw
  return raw?.$el instanceof HTMLElement ? raw.$el : null
}

function measure() {
  const container = shell.value
  const tabs = resolveStripEl()
  const rail = track.value
  const pill = indicator.value
  if (!mounted || !container || !tabs || !rail || !pill) return

  const items = [...tabs.querySelectorAll<HTMLElement>('[role="tab"]')]
  for (const item of observedTabs) {
    if (!items.includes(item)) {
      observer?.unobserve(item)
      observedTabs.delete(item)
    }
  }
  for (const item of items) {
    if (!observedTabs.has(item)) {
      observer?.observe(item)
      observedTabs.add(item)
    }
  }

  const box = rail.getBoundingClientRect()
  const narrow = box.width > container.getBoundingClientRect().width + 1
  if (narrow !== folded.value) {
    const doc = container.ownerDocument
    const menuId = container.querySelector('[aria-expanded="true"][aria-controls]')?.getAttribute('aria-controls')
    const hadFocus =
      container.contains(doc.activeElement)
      || Boolean(menuId && doc.getElementById(menuId)?.contains(doc.activeElement))
    folded.value = narrow
    if (hadFocus) {
      void nextTick(() => {
        const target = narrow
          ? container.querySelector<HTMLElement>('.dk-select-tool')
          : (container.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]')
            ?? container.querySelector<HTMLElement>('[role="tab"]'))
        target?.focus()
      })
    }
  }

  const item = items[activeIndex.value]
  if (narrow || !item || !box.width || !box.height) {
    pill.style.visibility = 'hidden'
    last = undefined
    return
  }

  const rect = item.getBoundingClientRect()
  const sx = rail.offsetWidth / box.width
  const sy = rail.offsetHeight / box.height
  const next = {
    id: props.modelValue,
    x: (rect.left - box.left) * sx,
    y: (rect.top - box.top) * sy,
    width: rect.width * sx,
    height: rect.height * sy,
  }
  if (
    last
    && last.id === next.id
    && last.x === next.x
    && last.y === next.y
    && last.width === next.width
    && last.height === next.height
  ) {
    return
  }

  const sliding = typeof pill.getAnimations === 'function' && pill.getAnimations().some(a => a.playState === 'running')
  pill.toggleAttribute('data-moving', Boolean(last && (last.id !== next.id || sliding)))
  pill.style.transform = `translate(${next.x}px, ${next.y}px)`
  pill.style.width = `${next.width}px`
  pill.style.height = `${next.height}px`
  pill.style.visibility = 'visible'
  last = next
}

onMounted(() => {
  const container = shell.value
  const tabs = resolveStripEl()
  if (!container || !tabs) return
  mounted = true
  if (typeof ResizeObserver !== 'undefined') {
    observer = new ResizeObserver(measure)
    observer.observe(container)
    observer.observe(tabs)
  }
  measure()
})

watch([() => props.modelValue, () => props.items], measure, { flush: 'post', deep: true })

onBeforeUnmount(() => {
  mounted = false
  observer?.disconnect()
  observedTabs.clear()
})

function onValueChange(next: string | number) {
  const id = String(next)
  if (id !== props.modelValue) {
    emit('update:modelValue', id)
  }
}
</script>

<template>
  <div ref="shell" class="dk-tabs-shell">
    <div class="dk-tabs-viewport" :class="{ 'dk-tabs-viewport--folded': folded }" :inert="folded">
      <div ref="track" class="dk-tabs-track">
        <span ref="indicator" class="dk-tabs__indicator" aria-hidden="true" />
        <TabsRoot :model-value="modelValue" activation-mode="manual" @update:model-value="onValueChange">
          <TabsList ref="strip" class="dk-tabs" :aria-label="label || labels.sections">
            <TabsTrigger
              v-for="item in items"
              :key="item.id"
              :value="item.id"
              :data-id="item.id"
              class="dk-tabs__trigger"
              @click="!$event.defaultPrevented && onValueChange(item.id)"
            >
              <DkIcon v-if="item.icon" :name="item.icon" :size="15" class="dk-tabs__icon" />
              <span class="dk-tabs__label" :data-label="item.label"><span>{{ item.label }}</span></span>
              <span v-if="item.badge !== undefined" class="dk-tabs__badge dk-tabular">{{ item.badge }}</span>
            </TabsTrigger>
          </TabsList>
        </TabsRoot>
      </div>
    </div>
    <DkCompactSelect
      v-if="folded && current"
      show-label
      :model-value="modelValue"
      :selected-label="current.label"
      :label="label || labels.sections"
      :options="options"
      :icon="current.icon || 'list-checks'"
      @update:model-value="emit('update:modelValue', $event)"
    />
  </div>
</template>

<style scoped>
.dk-tabs-shell {
  min-inline-size: 0;
  inline-size: fit-content;
  max-inline-size: 100%;
}
.dk-tabs-viewport {
  overflow: clip;
}
.dk-tabs-viewport--folded {
  block-size: 0;
  visibility: hidden;
}
.dk-tabs-track {
  display: inline-grid;
  vertical-align: top;
  width: max-content;
  position: relative;
  isolation: isolate;
  border-radius: var(--dk-radius-pill);
  background: var(--dk-surface-inset);
}
.dk-tabs__indicator {
  position: absolute;
  top: 0;
  left: 0;
  z-index: 0;
  pointer-events: none;
  visibility: hidden;
  background: var(--dk-tab-indicator-bg);
  box-shadow: var(--dk-tab-indicator-shadow);
  border-radius: var(--dk-radius-pill);
}
.dk-tabs__indicator[data-moving] {
  transition:
    transform 180ms var(--dk-ease-out-smooth),
    width 180ms var(--dk-ease-out-smooth);
}
:root[data-reduced-motion='true'] .dk-tabs__indicator {
  transition: none;
}
@media (prefers-reduced-motion: reduce) {
  .dk-tabs__indicator[data-moving] {
    transition: none;
  }
}
.dk-tabs {
  position: relative;
  z-index: 1;
  display: inline-flex;
  align-items: center;
  width: max-content;
  min-width: 0;
  padding: 4px;
  border-radius: var(--dk-radius-pill);
  background: transparent;
}
.dk-tabs__trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 1 0 auto;
  gap: 6px;
  min-block-size: 30px;
  padding-inline: clamp(10px, 1.2vw, 15px);
  border: 0;
  border-radius: var(--dk-radius-pill);
  background: transparent;
  color: var(--md-sys-color-on-surface-variant);
  font: inherit;
  font-size: var(--dk-text-body);
  font-weight: 540;
  line-height: 1.25;
  white-space: nowrap;
  cursor: pointer;
  user-select: none;
  transition: color var(--dk-duration-fast) var(--dk-ease-out-smooth);
}
@media (hover: hover) {
  .dk-tabs__trigger:hover {
    color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
  }
}
.dk-tabs__trigger[aria-selected='true'] {
  color: var(--dk-color-primary-strong, var(--md-sys-color-primary));
  font-weight: 650;
}
.dk-tabs__trigger[aria-selected='true'] .dk-tabs__icon {
  color: var(--md-sys-color-primary);
}
.dk-tabs__trigger:focus-visible:not([data-dk-pointer-restored]) {
  outline: 2px solid var(--md-sys-color-primary);
  outline-offset: -2px;
}
.dk-tabs__label {
  display: inline-grid;
}
.dk-tabs__label > span,
.dk-tabs__label::before {
  grid-area: 1 / 1;
}
/* Reserve the selected label width so adjacent pointer targets stay still. */
.dk-tabs__label::before {
  content: attr(data-label);
  visibility: hidden;
  font-weight: 650;
}
@media (forced-colors: active) {
  .dk-tabs__trigger[aria-selected='true'] {
    outline: 2px solid Highlight;
    outline-offset: -3px;
  }
  .dk-tabs__indicator {
    border: 1px solid Highlight;
  }
}
.dk-tabs__badge {
  display: inline-grid;
  place-items: center;
  min-inline-size: calc(2em + 12px);
  margin-inline-start: 2px;
  padding: 1px 6px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  font-size: var(--dk-text-2xs);
  font-weight: var(--dk-weight-semibold);
}
</style>
