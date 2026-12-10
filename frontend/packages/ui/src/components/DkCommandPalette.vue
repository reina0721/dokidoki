<script setup lang="ts">
import { parseEntityQuickJump } from '@dokidoki/contracts'
import { computed, nextTick, ref, watch } from 'vue'
import {
  DialogContent,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from '../overlays-adapter/index.ts'
import DkBadge from './DkBadge.vue'
import DkButton from './DkButton.vue'
import DkField from './DkField.vue'
import DkIconButton from './DkIconButton.vue'

export interface DkPaletteCommand {
  id: string
  label: string
  group?: string
  icon?: string
  keywords?: string[]
  shortcut?: string
  highSec?: boolean
}

const props = withDefaults(
  defineProps<{
    open: boolean
    commands: DkPaletteCommand[]
    placeholder?: string
    label?: string
    executeLabel?: string
    clearLabel?: string
    syntaxLabel?: string
    syntaxExamples?: readonly { query: string; label: string }[]
    jumpLabel?: (query: string) => string
    highSecLabel?: string
    emptyText?: string
  }>(),
  {
    label: 'Search commands',
    executeLabel: 'Run selected result',
    clearLabel: 'Clear search',
    syntaxLabel: 'Search syntax',
    highSecLabel: 'High-Sec',
    emptyText: 'No matching commands',
  },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  select: [command: DkPaletteCommand]
  'quick-jump': [rawQuery: string]
}>()

const query = ref('')
const activeIdx = ref(0)
const inputRef = ref<InstanceType<typeof DkField> | null>(null)
const list = ref<HTMLElement | null>(null)
const portal = ref<HTMLElement | string>('body')
let composing = false
let compositionEndedAt = -Infinity

watch(() => props.open, opened => {
  if (!opened || typeof document === 'undefined') return
  query.value = ''
  activeIdx.value = 0
  composing = false
  compositionEndedAt = -Infinity
  const dialog = document.activeElement?.closest('md-dialog[open]')
  portal.value = dialog?.querySelector<HTMLElement>(':scope > [slot="content"]')
    ?? document.activeElement?.closest<HTMLElement>('[role="dialog"][data-state="open"]') ?? 'body'
}, { immediate: true })

function focusSearch() {
  void inputRef.value?.focus()
}

const isEntityQuickJump = computed(() => Boolean(parseEntityQuickJump(query.value)))

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.commands.slice(0, 30)
  return props.commands
    .filter(cmd => {
      if (cmd.label.toLowerCase().includes(q)) return true
      if (cmd.group?.toLowerCase().includes(q)) return true
      return cmd.keywords?.some(k => k.toLowerCase().includes(q)) ?? false
    })
    .slice(0, 30)
})

watch(filtered, () => {
  activeIdx.value = 0
})

const optionCount = computed(() => filtered.value.length + Number(isEntityQuickJump.value))

function isComposing(ev: KeyboardEvent) {
  // Some IMEs finish composition immediately before dispatching the confirming Enter.
  return composing || ev.isComposing || ev.keyCode === 229 || ev.timeStamp - compositionEndedAt < 16
}

function finishComposition(event: CompositionEvent) {
  composing = false
  compositionEndedAt = event.timeStamp
}

function moveSelection(ev: KeyboardEvent, delta: number) {
  if (!optionCount.value || isComposing(ev)) return
  ev.preventDefault()
  activeIdx.value = (activeIdx.value + delta + optionCount.value) % optionCount.value
  const item = list.value?.children[activeIdx.value]
  item?.scrollIntoView({ block: 'nearest' })
  if (list.value?.contains(ev.target as Node)) item?.querySelector<HTMLElement>('.dk-palette__item')?.focus()
}

function jump() {
  emit('quick-jump', query.value.trim())
  emit('update:open', false)
}

function chooseActive() {
  if (!optionCount.value || composing) return
  if (isEntityQuickJump.value && activeIdx.value === 0) {
    jump()
    return
  }
  const command = filtered.value[activeIdx.value - Number(isEntityQuickJump.value)]
  if (command) choose(command)
}

function onEnter(event: KeyboardEvent) {
  if (isComposing(event) || !event.composedPath().some(node => node instanceof HTMLInputElement)) return
  event.preventDefault()
  chooseActive()
}

function onEscape(event: KeyboardEvent) {
  event.stopPropagation()
  if (isComposing(event)) return
  event.preventDefault()
  emit('update:open', false)
}

function choose(cmd: DkPaletteCommand) {
  emit('select', cmd)
  emit('update:open', false)
}
</script>

<template>
  <DialogRoot :open="open" @update:open="v => emit('update:open', v)">
    <DialogPortal :to="portal">
      <DialogOverlay class="dk-palette__overlay" />
      <DialogContent
        class="dk-palette__content"
        :aria-describedby="undefined"
        @keydown.esc="onEscape"
        @open-auto-focus="event => { event.preventDefault(); nextTick(focusSearch) }"
      >
        <DialogTitle class="sr-only">{{ label }}</DialogTitle>
        <div class="dk-palette__input-wrap">
          <DkField
            ref="inputRef"
            v-model="query"
            type="search"
            appearance="search"
            class="dk-palette__input"
            :label="label"
            :placeholder="placeholder"
            :clear-label="clearLabel"
            @keydown.down="moveSelection($event, 1)"
            @keydown.up="moveSelection($event, -1)"
            @compositionstart="composing = true"
            @compositionend="finishComposition"
            @keydown.enter="onEnter"
          >
            <template #trailing>
              <DkIconButton
                class="dk-palette__execute" icon="search" :label="executeLabel"
                :disabled="optionCount === 0" @click="chooseActive"
              />
            </template>
          </DkField>
        </div>

        <div
          ref="list" class="dk-palette__list" role="list"
          @keydown.down="moveSelection($event, 1)" @keydown.up="moveSelection($event, -1)"
        >
          <div v-if="isEntityQuickJump" role="listitem">
            <DkButton
              variant="text"
              icon="zap"
              class="dk-palette__item"
              :class="{ 'dk-palette__item--active': activeIdx === 0 }"
              @mouseenter="activeIdx = 0"
              @focusin="activeIdx = 0"
              @click="jump"
            >
              {{ jumpLabel ? jumpLabel(query.trim()) : 'Go to ' + query.trim() }}
            </DkButton>
          </div>
          <div v-for="(cmd, idx) in filtered" :key="cmd.id" role="listitem">
            <DkButton
              variant="text"
              :icon="cmd.icon ?? 'command'"
              class="dk-palette__item"
              :class="{ 'dk-palette__item--active': activeIdx === idx + Number(isEntityQuickJump) }"
              @mouseenter="activeIdx = idx + Number(isEntityQuickJump)"
              @focusin="activeIdx = idx + Number(isEntityQuickJump)"
              @click="choose(cmd)"
            >
              {{ cmd.label }}
              <span v-if="cmd.group" class="dk-palette__item-group">{{ cmd.group }}</span>
              <DkBadge v-if="cmd.highSec" tone="warning" icon="lock">{{ highSecLabel }}</DkBadge>
              <kbd v-if="cmd.shortcut" class="dk-palette__kbd">{{ cmd.shortcut }}</kbd>
            </DkButton>
          </div>
        </div>
        <div v-if="optionCount === 0" role="status" class="dk-palette__empty">{{ emptyText }}</div>
        <footer class="dk-palette__footer">
          <details v-if="syntaxExamples?.length" class="dk-palette__syntax">
            <summary>{{ syntaxLabel }}</summary>
            <dl>
              <template v-for="example in syntaxExamples" :key="example.query">
                <dt><code>{{ example.query }}</code></dt>
                <dd>{{ example.label }}</dd>
              </template>
            </dl>
          </details>
          <kbd aria-hidden="true" class="dk-palette__kbd">Esc</kbd>
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
}

.dk-palette__overlay {
  position: fixed;
  inset: 0;
  z-index: 940;
  background: rgba(15, 23, 42, 0.36);
  backdrop-filter: blur(4px);
}

.dk-palette__content {
  position: fixed;
  top: clamp(14px, 11dvh, 104px);
  left: 50%;
  z-index: 950;
  transform: translateX(-50%);
  display: flex;
  flex-direction: column;
  width: min(600px, calc(100vw - 24px));
  max-height: calc(100dvh - clamp(14px, 11dvh, 104px) - 12px);
  border-radius: var(--dk-radius-xl);
  background: var(--dk-surface-overlay);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-overlay);
  overflow: hidden;
}

.dk-palette__content[data-state='open'] { animation: dk-palette-appear 180ms var(--dk-ease-out-smooth); }
.dk-palette__content[data-state='closed'] { animation: dk-palette-appear 100ms var(--dk-ease-exit) reverse; }
@keyframes dk-palette-appear { from { opacity: 0; } }

.dk-palette__input-wrap {
  display: flex;
  justify-content: center;
  padding: 16px min(3vw, 20px) 8px;
}

.dk-palette__input { width: 100%; max-width: 560px; min-width: 0; }
.dk-palette__execute { --md-icon-button-state-layer-width: 44px; --md-icon-button-state-layer-height: 44px; }

.dk-palette__kbd {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-high);
  color: var(--md-sys-color-on-surface-variant);
  font-size: 11px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}

.dk-palette__list {
  max-height: 380px;
  min-height: 0;
  overflow-y: auto;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.dk-palette__list:empty { display: none; }
.dk-palette__footer {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 6px min(3vw, 20px) 12px;
  color: var(--md-sys-color-on-surface-variant);
}
.dk-palette__syntax { font-size: 12px; }
.dk-palette__syntax summary { cursor: pointer; }
.dk-palette__syntax summary:focus-visible { outline: 2px solid var(--md-sys-color-primary); outline-offset: 3px; }
.dk-palette__syntax dl { display: grid; grid-template-columns: max-content 1fr; gap: 4px 12px; margin: 10px 0 0; }
.dk-palette__syntax dd { margin: 0; overflow-wrap: anywhere; }
.dk-palette__footer > kbd { margin-inline-start: auto; flex: none; }

.dk-palette__item { width: 100%; }
.dk-palette__item--active {
  background: var(--md-sys-color-surface-container);
  border-radius: var(--dk-radius-pill);
}

.dk-palette__item-group {
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-palette__empty {
  padding: 26px 16px;
  text-align: center;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
