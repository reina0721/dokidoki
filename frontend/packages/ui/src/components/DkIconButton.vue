<script setup lang="ts">
import { onMounted } from 'vue'
import { ensureMdIconButton } from '../material-adapter/registry.ts'
import DkIcon from './DkIcon.vue'

const props = withDefaults(
  defineProps<{
    icon: string
    label: string
    disabled?: boolean
    size?: number
  }>(),
  {
    disabled: false,
    size: 18,
  },
)

defineEmits<{
  click: [event: MouseEvent]
}>()

onMounted(() => {
  void ensureMdIconButton()
})
</script>

<template>
  <md-icon-button
    :aria-label="props.label"
    :title="props.label"
    :disabled="props.disabled"
    class="dk-icon-btn"
    @click="$emit('click', $event)"
  >
    <DkIcon :name="props.icon" :size="props.size" />
  </md-icon-button>
</template>

<style scoped>
.dk-icon-btn {
  --md-icon-button-state-layer-width: 34px;
  --md-icon-button-state-layer-height: 34px;
  --md-icon-button-icon-color: var(--md-sys-color-on-surface-variant);
}
</style>
