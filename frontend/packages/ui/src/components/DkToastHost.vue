<script setup lang="ts">
import DkIcon from './DkIcon.vue'
import DkIconButton from './DkIconButton.vue'
import { dismissToast, useToast } from './toast.ts'

const toast = useToast()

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
  <div class="dk-toast-host" aria-live="polite" aria-atomic="false">
    <TransitionGroup name="dk-toast">
      <div
        v-for="item in toast.items"
        :key="item.id"
        class="dk-toast"
        :class="`dk-toast--${item.tone}`"
        role="status"
      >
        <DkIcon :name="iconFor(item.tone)" :size="18" class="dk-toast__icon" />
        <div class="dk-toast__content">
          <div class="dk-toast__title">{{ item.title }}</div>
          <div v-if="item.detail" class="dk-toast__detail">{{ item.detail }}</div>
          <button
            v-if="item.requestId"
            type="button"
            class="dk-toast__req"
            @click="copyRequestId(item.requestId)"
          >
            <DkIcon name="copy" :size="12" />
            <span class="dk-tabular">requestId: {{ item.requestId }}</span>
          </button>
        </div>
        <DkIconButton icon="x" label="Dismiss notification" @click="dismissToast(item.id)" />
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.dk-toast-host {
  position: fixed;
  top: 18px;
  right: 18px;
  z-index: 980;
  display: flex;
  flex-direction: column;
  gap: 10px;
  width: min(390px, calc(100vw - 32px));
  pointer-events: none;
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
  font-size: 13.5px;
  font-weight: 600;
}

.dk-toast__detail {
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-word;
}

.dk-toast__req {
  align-self: flex-start;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-top: 4px;
  padding: 2px 8px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
  font-size: 11px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  cursor: pointer;
}

.dk-toast-enter-active,
.dk-toast-leave-active {
  transition: all 200ms var(--dk-ease-out-smooth);
}

.dk-toast-enter-from {
  opacity: 0;
  transform: translateY(-8px) scale(0.98);
}

.dk-toast-leave-to {
  opacity: 0;
  transform: translateX(16px);
}
</style>
