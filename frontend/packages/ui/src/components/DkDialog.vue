<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { vMaterialMotion } from '../motion-ripple/material-motion.ts'
import { ensureMdDialog } from '../material-adapter/registry.ts'
import { useControlLabels } from '../overlays-adapter/control-labels.ts'
import DkIconButton from './DkIconButton.vue'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    description?: string
    size?: 'sm' | 'md' | 'lg' | 'xl'
    dismissible?: boolean
    alert?: boolean
  }>(),
  { size: 'md', dismissible: true },
)

const emit = defineEmits<{
  'update:open': [value: boolean]
  close: []
}>()

const labels = useControlLabels()
const mountedDialog = ref(false)
const generation = ref(0)
const dialog = ref<(HTMLElement & { close(): Promise<void> }) | null>(null)
const portal = ref<Element | string>('body')
let opener: HTMLElement | null = null

function restoreFocus() {
  if (opener?.isConnected) opener.focus({ preventScroll: true })
  opener = null
}

watch(() => props.open, async open => {
  if (typeof document === 'undefined') return
  if (open) {
    if (!mountedDialog.value) {
      opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
      portal.value = opener?.closest('[role="dialog"][data-state="open"]') ?? 'body'
      while (opener?.shadowRoot?.activeElement instanceof HTMLElement) {
        opener = opener.shadowRoot.activeElement
      }
    }
    generation.value++
    mountedDialog.value = true
    void ensureMdDialog()
  } else if (mountedDialog.value) {
    const current = generation.value
    await dialog.value?.close?.()
    if (props.open || generation.value !== current) return
    mountedDialog.value = false
    await nextTick()
    if (!props.open) restoreFocus()
  }
}, { immediate: true })

onBeforeUnmount(() => { if (opener) void nextTick(restoreFocus) })

function onMaterialClose(event: Event) {
  if (!props.open) return
  event.preventDefault()
  requestClose()
}

function requestClose() {
  if (!props.open || !props.dismissible) return
  emit('update:open', false)
  emit('close')
}
</script>

<template>
  <Teleport v-if="mountedDialog" :to="portal">
    <md-dialog
      :key="generation"
      ref="dialog"
      v-material-motion
      open
      :type="alert ? 'alert' : undefined"
      class="dk-dialog"
      :class="`dk-dialog--${size}`"
      :aria-label="title"
      @keydown.esc.stop
      @cancel.self.prevent="requestClose"
      @close.self="onMaterialClose"
    >
      <span slot="headline">{{ title }}</span>
      <div slot="content">
        <p v-if="description" class="dk-dialog__description">{{ description }}</p>
        <slot />
      </div>
      <div v-if="dismissible || $slots.footer" slot="actions" class="dk-dialog__actions">
        <DkIconButton v-if="dismissible" icon="x" :label="labels.close" @click="requestClose" />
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
  --md-dialog-container-color: var(--dk-surface-overlay);
  --md-dialog-headline-size: 20px;
  --md-dialog-headline-weight: 620;
}
.dk-dialog--sm { max-width: 420px; }
.dk-dialog--md { max-width: 560px; }
.dk-dialog--lg { max-width: 740px; }
.dk-dialog--xl { max-width: 960px; }
.dk-dialog__description { margin: 0 0 12px; }
.dk-dialog__actions { display: flex; flex-wrap: wrap; gap: 8px; }
</style>
