<script lang="ts">
let activeDrawerScrollLocks = 0
let savedBodyOverflow = ''

function lockDrawerBodyScroll() {
  if (typeof document === 'undefined') return
  if (activeDrawerScrollLocks === 0) {
    savedBodyOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
  }
  activeDrawerScrollLocks += 1
}

function unlockDrawerBodyScroll() {
  if (typeof document === 'undefined' || activeDrawerScrollLocks <= 0) return
  activeDrawerScrollLocks -= 1
  if (activeDrawerScrollLocks === 0) {
    document.body.style.overflow = savedBodyOverflow
    savedBodyOverflow = ''
  }
}
</script>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  captureActiveElement,
  markOverlayFocusRestorationWindow,
  restoreOverlayFocus,
} from '../overlays-adapter/index.ts'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
import { notifyOverlayPortalChanged } from '../overlays-adapter/portal-target.ts'
import DkIconButton from './DkIconButton.vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    subtitle?: string
    width?: 'md' | 'lg' | 'xl'
  }>(),
  {
    width: 'lg',
  },
)

const labels = useControlLabels()
const emit = defineEmits<{
  'update:open': [value: boolean]
  close: []
}>()

const panel = ref<{ $el?: HTMLElement } | HTMLElement | null>(null)
let opener: HTMLElement | null = null
let hasBodyScrollLock = false

function setBodyLock(locked: boolean) {
  if (locked && !hasBodyScrollLock) {
    hasBodyScrollLock = true
    lockDrawerBodyScroll()
  } else if (!locked && hasBodyScrollLock) {
    hasBodyScrollLock = false
    unlockDrawerBodyScroll()
  }
}

function flushFocusRestore() {
  const target = opener
  opener = null
  if (target) {
    restoreOverlayFocus(target)
  } else {
    markOverlayFocusRestorationWindow()
  }
}

function onOpenAutoFocus(event: Event) {
  const raw = panel.value
  const host = raw instanceof HTMLElement ? raw : raw?.$el
  if (!host) return
  const target = host.querySelector<HTMLElement>('[autofocus]') ?? host.querySelector<HTMLElement>('.dk-drawer__title')
  if (target) {
    event.preventDefault()
    target.focus({ preventScroll: true })
  }
}

function onCloseAutoFocus(event: Event) {
  event.preventDefault()
  flushFocusRestore()
}

watch(
  () => props.open,
  (isOpen, wasOpen) => {
    notifyOverlayPortalChanged()
    if (typeof document === 'undefined') return
    if (isOpen && !wasOpen) {
      opener = captureActiveElement(document)
      setBodyLock(true)
    } else if (!isOpen && wasOpen) {
      setBodyLock(false)
      markOverlayFocusRestorationWindow()
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  notifyOverlayPortalChanged()
  setBodyLock(false)
  if (opener) {
    const target = opener
    opener = null
    void nextTick(() => restoreOverlayFocus(target))
  }
})

function onUpdateOpen(next: boolean) {
  if (!next) markOverlayFocusRestorationWindow()
  emit('update:open', next)
  if (!next) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" :modal="true" @update:open="onUpdateOpen">
    <DialogPortal>
      <DialogOverlay class="dk-drawer__overlay" />
      <DialogContent
        ref="panel"
        class="dk-drawer__panel"
        :class="`dk-drawer__panel--${width}`"
        v-bind="subtitle ? {} : { 'aria-describedby': undefined }"
        @open-auto-focus="onOpenAutoFocus"
        @close-auto-focus="onCloseAutoFocus"
      >
        <header class="dk-drawer__header">
          <div class="dk-drawer__heading">
            <DialogTitle class="dk-drawer__title" tabindex="-1">{{ title }}</DialogTitle>
            <DialogDescription v-if="subtitle" class="dk-drawer__subtitle">
              {{ subtitle }}
            </DialogDescription>
          </div>
          <div class="dk-drawer__header-actions">
            <slot name="header-actions" />
            <DkIconButton icon="x" :label="labels.close" @click="onUpdateOpen(false)" />
          </div>
        </header>

        <div class="dk-drawer__body">
          <slot />
        </div>

        <footer v-if="$slots.footer" class="dk-drawer__footer">
          <slot name="footer" />
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
:global(html:has(.dk-drawer__overlay[data-state='open'])) {
  overflow: hidden;
}

.dk-drawer__overlay {
  position: fixed;
  inset: 0;
  z-index: var(--dk-z-drawer-backdrop, 860);
  background: color-mix(in srgb, var(--md-sys-color-scrim, black) 28%, transparent);
  backdrop-filter: blur(2px);
  animation: dk-drawer-fade var(--dk-duration-base, 185ms) var(--dk-ease-out-smooth);
}

.dk-drawer__panel {
  position: fixed;
  top: 12px;
  right: 12px;
  bottom: 12px;
  z-index: var(--dk-z-drawer, 870);
  display: flex;
  flex-direction: column;
  width: calc(100vw - 24px);
  border-radius: var(--dk-radius-xl);
  background: var(--dk-surface-overlay);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-overlay);
  overflow: hidden;
  animation: dk-drawer-slide var(--dk-duration-spatial, 230ms) var(--dk-ease-out-smooth);
}

.dk-drawer__panel[data-state='closed'] { animation: dk-drawer-slide var(--dk-duration-exit, 140ms) var(--dk-ease-exit) reverse; }
.dk-drawer__overlay[data-state='closed'] { animation: dk-drawer-fade var(--dk-duration-exit, 140ms) var(--dk-ease-exit) reverse; }

.dk-drawer__panel--md { max-width: 520px; }
.dk-drawer__panel--lg { max-width: 720px; }
.dk-drawer__panel--xl { max-width: 960px; }

.dk-drawer__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 22px 14px;
  background: var(--dk-surface-subtle);
}

.dk-drawer__heading {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.dk-drawer__title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-semibold);
}
.dk-drawer__title:focus {
  outline: none;
}

.dk-drawer__subtitle {
  margin: 0;
  font-size: var(--dk-text-sm);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-drawer__header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-drawer__body {
  flex: 1 1 auto;
  overflow-y: auto;
  overscroll-behavior: contain;
  padding: 18px 22px;
}

.dk-drawer__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 22px;
  background: var(--dk-surface-subtle);
}

@keyframes dk-drawer-fade {
  from { opacity: 0; }
  to { opacity: 1; }
}

@keyframes dk-drawer-slide {
  from {
    opacity: 0;
    transform: translateX(28px);
  }
  to {
    opacity: 1;
    transform: translateX(0);
  }
}
</style>
