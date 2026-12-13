<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  markOverlayFocusRestorationWindow,
} from '../overlays-adapter/index.ts'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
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

watch(() => props.open, (isOpen, wasOpen) => {
  if (!isOpen && wasOpen) markOverlayFocusRestorationWindow()
})

function onUpdateOpen(next: boolean) {
  if (!next) markOverlayFocusRestorationWindow()
  emit('update:open', next)
  if (!next) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" @update:open="onUpdateOpen">
    <DialogPortal>
      <DialogOverlay class="dk-drawer__overlay" />
      <DialogContent
        ref="panel"
        class="dk-drawer__panel"
        :class="`dk-drawer__panel--${width}`"
        @open-auto-focus="onOpenAutoFocus"
        @close-auto-focus="markOverlayFocusRestorationWindow()"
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

.dk-drawer__panel[data-state='closed'] { animation: dk-drawer-slide 140ms var(--dk-ease-exit) reverse; }
.dk-drawer__overlay[data-state='closed'] { animation: dk-drawer-fade 140ms var(--dk-ease-exit) reverse; }

.dk-drawer__panel--md { max-width: 520px; }
.dk-drawer__panel--lg { max-width: 720px; }
.dk-drawer__panel--xl { max-width: 960px; }

.dk-drawer__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 22px 14px;
  background: var(--md-sys-color-surface-container-low);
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
  padding: 18px 22px;
}

.dk-drawer__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 22px;
  background: var(--md-sys-color-surface-container-low);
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
