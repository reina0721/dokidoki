<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdDialog } from '../material-adapter/registry.ts'
import DkIconButton from './DkIconButton.vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    description?: string
    size?: 'sm' | 'md' | 'lg' | 'xl'
    dismissible?: boolean
  }>(),
  { size: 'md', dismissible: true },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  close: []
}>()

const portal = ref<Element | string>('body')
let opener: HTMLElement | null = null

function restoreFocus() {
  if (opener?.isConnected) opener.focus({ preventScroll: true })
  opener = null
}

watch(() => props.open, async open => {
  if (typeof document === 'undefined') return
  if (open) {
    opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
    // Keep a nested prompt inside the drawer's focus scope and pointer boundary.
    portal.value = opener?.closest('[role="dialog"][data-state="open"]') ?? 'body'
    while (opener?.shadowRoot?.activeElement instanceof HTMLElement) {
      opener = opener.shadowRoot.activeElement
    }
    await ensureMdDialog()
  } else {
    await nextTick()
    if (!props.open) restoreFocus()
  }
}, { immediate: true })

onBeforeUnmount(() => { if (opener) void nextTick(restoreFocus) })

function requestClose() {
  if (!props.open || !props.dismissible) return
  emit('update:open', false)
  emit('close')
}
</script>

<template>
  <Teleport v-if="open" :to="portal">
    <md-dialog
      v-material-motion
      open
      class="dk-dialog"
      :class="`dk-dialog--${size}`"
      :aria-label="title"
      @keydown.esc.stop
      @cancel.self.prevent="requestClose"
      @close.self.prevent="requestClose"
    >
      <span slot="headline">{{ title }}</span>
      <div slot="content">
        <p v-if="description" class="dk-dialog__description">{{ description }}</p>
        <slot />
      </div>
      <div v-if="dismissible || $slots.footer" slot="actions" class="dk-dialog__actions">
        <DkIconButton v-if="dismissible" icon="x" label="Close dialog" @click="requestClose" />
        <slot name="footer" />
      </div>
    </md-dialog>
  </Teleport>
</template>

<style scoped>
.dk-dialog {
  width: calc(100vw - 32px);
  max-height: calc(100dvh - 48px);
  min-width: min(280px, calc(100vw - 32px));
  --md-dialog-container-color: var(--md-sys-color-surface-container-lowest);
}
.dk-dialog--sm { max-width: 420px; }
.dk-dialog--md { max-width: 560px; }
.dk-dialog--lg { max-width: 740px; }
.dk-dialog--xl { max-width: 960px; }
.dk-dialog__description { margin: 0 0 12px; }
.dk-dialog__actions { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
