<script setup lang="ts">
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from '../overlays-adapter/index.ts'
import DkIconButton from './DkIconButton.vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    description?: string
    size?: 'sm' | 'md' | 'lg' | 'xl'
    dismissible?: boolean
  }>(),
  {
    size: 'md',
    dismissible: true,
  },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  close: []
}>()

function onUpdateOpen(next: boolean) {
  if (!next && !props.dismissible) return
  emit('update:open', next)
  if (!next) emit('close')
}
</script>

<template>
  <DialogRoot :open="open" @update:open="onUpdateOpen">
    <DialogPortal>
      <DialogOverlay class="dk-dialog__overlay" />
      <DialogContent
        class="dk-dialog__content"
        :class="`dk-dialog__content--${size}`"
        @escape-key-down="e => { if (!dismissible) e.preventDefault() }"
        @pointer-down-outside="e => { if (!dismissible) e.preventDefault() }"
      >
        <header class="dk-dialog__header">
          <div class="dk-dialog__heading">
            <DialogTitle class="dk-dialog__title">{{ title }}</DialogTitle>
            <DialogDescription v-if="description" class="dk-dialog__desc">
              {{ description }}
            </DialogDescription>
          </div>
          <DkIconButton
            v-if="dismissible"
            icon="x"
            label="Close dialog"
            @click="onUpdateOpen(false)"
          />
        </header>

        <div class="dk-dialog__body">
          <slot />
        </div>

        <footer v-if="$slots.footer" class="dk-dialog__footer">
          <slot name="footer" />
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.dk-dialog__overlay {
  position: fixed;
  inset: 0;
  z-index: 900;
  background: rgba(15, 23, 42, 0.36);
  backdrop-filter: blur(4px);
  animation: dk-fade-in 180ms var(--dk-ease-out-smooth);
}

.dk-dialog__content {
  position: fixed;
  top: 50%;
  left: 50%;
  z-index: 910;
  transform: translate(-50%, -50%);
  width: calc(100vw - 32px);
  max-height: calc(100vh - 48px);
  display: flex;
  flex-direction: column;
  border-radius: var(--dk-radius-xl);
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  box-shadow: var(--dk-shadow-overlay);
  overflow: hidden;
  animation: dk-dialog-pop 220ms var(--dk-ease-out-smooth);
}

.dk-dialog__content--sm { max-width: 420px; }
.dk-dialog__content--md { max-width: 560px; }
.dk-dialog__content--lg { max-width: 740px; }
.dk-dialog__content--xl { max-width: 960px; }

.dk-dialog__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 22px 12px;
}

.dk-dialog__heading {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.dk-dialog__title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
}

.dk-dialog__desc {
  margin: 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-dialog__body {
  padding: 8px 22px 18px;
  overflow-y: auto;
  flex: 1 1 auto;
}

.dk-dialog__footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 22px 18px;
  background: var(--md-sys-color-surface-container-low);
}

@keyframes dk-fade-in {
  from { opacity: 0; }
  to { opacity: 1; }
}

@keyframes dk-dialog-pop {
  from {
    opacity: 0;
    transform: translate(-50%, -48%) scale(0.97);
  }
  to {
    opacity: 1;
    transform: translate(-50%, -50%) scale(1);
  }
}
</style>
