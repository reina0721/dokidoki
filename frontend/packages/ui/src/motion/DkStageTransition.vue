<script setup lang="ts">
import { ref, watch } from 'vue'

const props = withDefaults(
  defineProps<{
    stageKey: string | number
    order?: readonly (string | number)[]
    tag?: string
    layout?: 'stack' | 'block'
    appear?: boolean
  }>(),
  {
    tag: 'div',
    layout: 'stack',
    appear: false,
  },
)

const direction = ref<'initial' | 'forward' | 'backward' | 'neutral'>(
  props.appear ? 'neutral' : 'initial',
)

watch(
  () => props.stageKey,
  (next, prev) => {
    if (next === prev) return
    if (props.order && props.order.length > 1) {
      const prevIdx = props.order.indexOf(prev)
      const nextIdx = props.order.indexOf(next)
      if (prevIdx !== -1 && nextIdx !== -1 && prevIdx !== nextIdx) {
        direction.value = nextIdx > prevIdx ? 'forward' : 'backward'
        return
      }
    }
    direction.value = 'neutral'
  },
  { flush: 'sync' },
)
</script>

<template>
  <component
    :is="tag"
    :key="stageKey"
    class="dk-stage"
    :class="`dk-stage--${layout}`"
    :data-dk-stage-dir="direction"
  >
    <slot />
  </component>
</template>

<style scoped>
.dk-stage {
  min-inline-size: 0;
}

.dk-stage--stack {
  display: flex;
  flex-direction: column;
  flex: 1 0 auto;
  gap: var(--dk-stage-gap, var(--dk-layout-gap, 18px));
}

.dk-stage[data-dk-stage-dir='forward'] {
  animation: dk-stage-forward var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth);
}

.dk-stage[data-dk-stage-dir='backward'] {
  animation: dk-stage-backward var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth);
}

.dk-stage[data-dk-stage-dir='neutral'] {
  animation: dk-stage-neutral var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth);
}
</style>
