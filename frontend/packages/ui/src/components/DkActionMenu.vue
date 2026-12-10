<script setup lang="ts">
import { ref } from 'vue'
import { DropdownMenuRoot, DropdownMenuTrigger, DropdownMenuPortal, DropdownMenuContent, DropdownMenuItem } from '../overlays-adapter/index.ts'
import { vRipple } from '../motion-ripple/directive.ts'
import DkIcon from './DkIcon.vue'

defineProps<{ label: string; items: readonly { id: string; label: string; icon: string }[] }>()
const emit = defineEmits<{ select: [id: string] }>()
const trigger = ref<HTMLButtonElement | null>(null)
let selected: string | undefined
function finishSelection(event: Event) {
  if (selected === undefined) return
  event.preventDefault()
  const id = selected
  selected = undefined
  trigger.value?.focus({ preventScroll: true })
  emit('select', id)
}
</script>

<template>
  <DropdownMenuRoot :modal="false">
    <DropdownMenuTrigger as-child>
      <button ref="trigger" v-ripple type="button" class="dk-action-menu-trigger dk-action-surface" :aria-label="label" :title="label">
        <DkIcon name="more" :size="20" />
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuPortal>
      <DropdownMenuContent class="dk-action-menu" align="end" :side-offset="6" :collision-padding="8" :aria-label="label" @close-auto-focus="finishSelection">
        <DropdownMenuItem
          v-for="item in items" :key="item.id" v-ripple class="dk-action-menu-item dk-action-surface"
          :text-value="item.label" @select="selected = item.id"
        >
          <DkIcon :name="item.icon" :size="16" />{{ item.label }}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuPortal>
  </DropdownMenuRoot>
</template>

<style scoped>
.dk-action-menu-trigger { display: inline-grid; place-items: center; inline-size: var(--dk-control-height); block-size: var(--dk-control-height); border: 0; background: transparent; color: var(--md-sys-color-on-surface-variant); border-radius: var(--dk-radius-pill); cursor: pointer; }
.dk-action-menu-trigger:is(:hover,[data-state='open']) { background: var(--dk-surface-field); }
</style>
