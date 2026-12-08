<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'
import {
  DialogContent,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from '../overlays-adapter/index.ts'
import DkBadge from './DkBadge.vue'
import DkIcon from './DkIcon.vue'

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
    emptyText?: string
  }>(),
  {
    placeholder: 'Search commands, uid:1001, DK12345...',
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
const inputRef = ref<HTMLInputElement | null>(null)

watch(
  () => props.open,
  async opened => {
    if (opened) {
      query.value = ''
      activeIdx.value = 0
      await nextTick()
      inputRef.value?.focus()
    }
  },
)

const isEntityQuickJump = computed(() => {
  const q = query.value.trim()
  return /^(uid:\d+|DK\d+|case:[a-zA-Z0-9_-]+)$/i.test(q)
})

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

function handleKeydown(ev: KeyboardEvent) {
  if (ev.key === 'ArrowDown') {
    ev.preventDefault()
    if (filtered.value.length > 0) {
      activeIdx.value = (activeIdx.value + 1) % filtered.value.length
    }
  } else if (ev.key === 'ArrowUp') {
    ev.preventDefault()
    if (filtered.value.length > 0) {
      activeIdx.value = (activeIdx.value - 1 + filtered.value.length) % filtered.value.length
    }
  } else if (ev.key === 'Enter') {
    ev.preventDefault()
    if (isEntityQuickJump.value) {
      emit('quick-jump', query.value.trim())
      emit('update:open', false)
      return
    }
    const target = filtered.value[activeIdx.value]
    if (target) {
      choose(target)
    }
  }
}

function choose(cmd: DkPaletteCommand) {
  emit('select', cmd)
  emit('update:open', false)
}
</script>

<template>
  <DialogRoot :open="open" @update:open="v => emit('update:open', v)">
    <DialogPortal>
      <DialogOverlay class="dk-palette__overlay" />
      <DialogContent class="dk-palette__content" @keydown="handleKeydown">
        <DialogTitle class="sr-only">Command Palette</DialogTitle>
        <div class="dk-palette__input-wrap">
          <DkIcon name="search" :size="16" class="dk-palette__search-icon" />
          <input
            ref="inputRef"
            v-model="query"
            type="text"
            class="dk-palette__input"
            :placeholder="placeholder"
          />
          <kbd class="dk-palette__kbd">ESC</kbd>
        </div>

        <div class="dk-palette__list" role="listbox">
          <button
            v-if="isEntityQuickJump"
            v-ripple
            type="button"
            class="dk-palette__item dk-palette__item--active"
            @click="() => { emit('quick-jump', query.trim()); emit('update:open', false) }"
          >
            <DkIcon name="zap" :size="16" />
            <span class="dk-palette__item-label">Jump directly to {{ query.trim() }}</span>
            <DkBadge tone="primary">Enter</DkBadge>
          </button>

          <button
            v-for="(cmd, idx) in filtered"
            :key="cmd.id"
            v-ripple
            type="button"
            class="dk-palette__item"
            :class="{ 'dk-palette__item--active': idx === activeIdx && !isEntityQuickJump }"
            role="option"
            :aria-selected="idx === activeIdx"
            @mouseenter="activeIdx = idx"
            @click="choose(cmd)"
          >
            <DkIcon :name="cmd.icon ?? 'command'" :size="16" class="dk-palette__item-icon" />
            <div class="dk-palette__item-main">
              <span class="dk-palette__item-label">{{ cmd.label }}</span>
              <span v-if="cmd.group" class="dk-palette__item-group">{{ cmd.group }}</span>
            </div>
            <DkBadge v-if="cmd.highSec" tone="warning" icon="lock">High-Sec</DkBadge>
            <kbd v-if="cmd.shortcut" class="dk-palette__kbd">{{ cmd.shortcut }}</kbd>
          </button>

          <div v-if="filtered.length === 0 && !isEntityQuickJump" class="dk-palette__empty">
            {{ emptyText }}
          </div>
        </div>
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
  top: 14vh;
  left: 50%;
  z-index: 950;
  transform: translateX(-50%);
  width: min(620px, calc(100vw - 28px));
  border-radius: var(--dk-radius-xl);
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-overlay);
  overflow: hidden;
}

.dk-palette__input-wrap {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 18px;
  background: var(--md-sys-color-surface-container-low);
}

.dk-palette__search-icon {
  color: var(--md-sys-color-on-surface-variant);
}

.dk-palette__input {
  flex: 1 1 auto;
  border: none;
  outline: none;
  background: transparent;
  color: var(--md-sys-color-on-surface);
  font-size: 14.5px;
  font-family: inherit;
}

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
  overflow-y: auto;
  padding: 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.dk-palette__item {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 10px 12px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: transparent;
  color: var(--md-sys-color-on-surface);
  text-align: left;
  cursor: pointer;
  font-family: inherit;
  transition: background-color 140ms var(--dk-ease-out-smooth);
}

.dk-palette__item--active {
  background: var(--md-sys-color-surface-container);
}

.dk-palette__item-icon {
  color: var(--md-sys-color-on-surface-variant);
}

.dk-palette__item-main {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.dk-palette__item-label {
  font-size: 13.5px;
  font-weight: 500;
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
