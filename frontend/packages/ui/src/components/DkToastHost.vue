<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, shallowRef, watch } from 'vue'
import { overlayPortalTarget } from '../overlays-adapter/portal-target.ts'
import DkButton from './DkButton.vue'
import DkIcon from './DkIcon.vue'
import { ToastProvider, ToastRoot, ToastViewport, ToastTitle, ToastDescription, ToastClose } from '../overlays-adapter/index.ts'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
import { vRipple } from '../motion-ripple/directive.ts'
import { dismissToast, useToast } from './toast.ts'

const labels = useControlLabels()

const toast = useToast()
const viewportTarget = shallowRef<HTMLElement | 'body'>('body')

function clearStaleModalHide(hostContainer: HTMLElement) {
  const viewportEl = hostContainer.querySelector<HTMLElement>('.dk-toast-host')
  if (!viewportEl) return
  if (viewportEl.hasAttribute('aria-hidden')) viewportEl.removeAttribute('aria-hidden')
  if (viewportEl.hasAttribute('data-aria-hidden')) viewportEl.removeAttribute('data-aria-hidden')
}

function locate() {
  if (typeof document === 'undefined') return
  const openModal = document.querySelector<HTMLElement>(
    'dialog[open], :is([role="dialog"], [role="alertdialog"])[data-state="open"]',
  )
  const fromActive = overlayPortalTarget(document.activeElement)
  const current = fromActive !== 'body' ? fromActive : (openModal ?? 'body')
  if (
    current !== 'body'
    || viewportTarget.value === 'body'
    || !viewportTarget.value.isConnected
    || overlayPortalTarget(viewportTarget.value) === 'body'
  ) {
    viewportTarget.value = current
  }
  if (viewportTarget.value !== 'body') {
    const container = viewportTarget.value
    clearStaleModalHide(container)
    void nextTick(() => clearStaleModalHide(container))
  }
}

let modalObserver: MutationObserver | undefined
onMounted(() => {
  locate()
  modalObserver = new MutationObserver(locate)
  modalObserver.observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ['open', 'data-state', 'aria-hidden'],
  })
  document.addEventListener('focusin', locate)
})

onBeforeUnmount(() => {
  modalObserver?.disconnect()
  modalObserver = undefined
  document.removeEventListener('focusin', locate)
  viewportTarget.value = 'body'
})

watch(
  () => toast.items.length,
  () => {
    locate()
    void nextTick(locate)
  },
  { flush: 'post' },
)

function iconFor(tone: string): string {
  switch (tone) {
    case 'success':
      return 'check-circle'
    case 'warning':
      return 'alert-triangle'
    case 'error':
      return 'shield-alert'
    default:
      return 'info'
  }
}

async function copyRequestId(requestId: string) {
  try {
    await navigator.clipboard?.writeText(requestId)
  } catch {
    // Ignore clipboard rejection in restricted contexts
  }
}
</script>

<template>
  <ToastProvider :label="labels.notifications">
    <ToastRoot
      v-for="item in toast.items"
      :key="item.id"
      class="dk-toast"
      :class="`dk-toast--${item.tone}`"
      :duration="item.durationMs"
      :type="item.tone === 'error' ? 'foreground' : 'background'"
    >
      <DkIcon :name="iconFor(item.tone)" :size="18" class="dk-toast__icon" />
      <div class="dk-toast__content">
        <ToastTitle class="dk-toast__title" @vue:unmounted="dismissToast(item.id)">{{ item.title }}</ToastTitle>
        <ToastDescription v-if="item.detail" class="dk-toast__detail">{{ item.detail }}</ToastDescription>
        <DkButton
          v-if="item.requestId"
          variant="text"
          size="sm"
          icon="copy"
          class="dk-toast__req"
          @click="copyRequestId(item.requestId)"
        >
          <span class="dk-tabular">requestId: {{ item.requestId }}</span>
        </DkButton>
      </div>
      <ToastClose as-child>
        <button v-ripple type="button" class="dk-toast__close dk-action-surface" :aria-label="labels.close">
          <DkIcon name="x" :size="16" />
        </button>
      </ToastClose>
    </ToastRoot>
    <Teleport :to="viewportTarget">
      <ToastViewport class="dk-toast-host" :label="labels.notifications + ' · {hotkey}'" />
    </Teleport>
  </ToastProvider>
</template>

<style>
.dk-toast-host {
  position: fixed;
  top: 18px;
  right: 18px;
  z-index: var(--dk-z-toast, 980);
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: min(390px, calc(100vw - 32px));
  pointer-events: none;
  margin: 0; padding: 0; list-style: none;
}

.dk-toast {
  pointer-events: auto;
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-overlay);
}

.dk-toast--success .dk-toast__icon { color: var(--dk-color-success); }
.dk-toast--warning .dk-toast__icon { color: var(--dk-color-warning); }
.dk-toast--error .dk-toast__icon { color: var(--md-sys-color-error); }
.dk-toast--info .dk-toast__icon { color: var(--dk-color-info); }

.dk-toast__icon {
  margin-top: 2px;
  flex-shrink: 0;
}

.dk-toast__content {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.dk-toast__title {
  font-size: var(--dk-text-base);
  font-weight: var(--dk-weight-semibold);
}

.dk-toast__detail {
  font-size: var(--dk-text-sm);
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-word;
}

.dk-toast__req {
  align-self: flex-start;
}

.dk-toast__close {
  flex: none; display: inline-grid; place-items: center; width: 30px; height: 30px; padding: 0; border: 0;
  border-radius: var(--dk-radius-pill); background: transparent; color: var(--md-sys-color-on-surface-variant); cursor: pointer;
}
.dk-toast__close:hover { background: var(--dk-surface-field); }
.dk-toast[data-state='open'] { animation: dk-toast-in 180ms var(--dk-ease-out-smooth); }
.dk-toast[data-state='closed'] { animation: dk-toast-out 120ms var(--dk-ease-exit); }
.dk-toast[data-swipe='move'] { transform: translateX(var(--reka-toast-swipe-move-x)); }
@keyframes dk-toast-in { from { opacity: 0; transform: translateY(-6px); } }
@keyframes dk-toast-out { to { opacity: 0; transform: translateX(12px); } }
</style>
