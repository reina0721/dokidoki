<script setup lang="ts">
import type { RegisteredSlotContribution } from '@dokidoki/kernel'
import { usePermission } from '@dokidoki/platform-auth'
import { DkBadge } from '@dokidoki/ui'
import { computed, defineAsyncComponent, defineComponent, h, onErrorCaptured, ref, type Component } from 'vue'
import { useConsoleKernel } from '../composables/useConsoleKernel.ts'

const props = withDefaults(
  defineProps<{
    pointId: `${string}@${number}`
    context?: Record<string, unknown>
    layout?: 'grid' | 'row' | 'stack' | 'tabs'
  }>(),
  {
    context: () => ({}),
    layout: 'stack',
  },
)

const { host, slotPermissions } = useConsoleKernel()
const { can } = usePermission()

const contributions = computed(() =>
  host.slots.resolveContributions(props.pointId, props.context, (contrib) => {
    const req = slotPermissions.get(contrib.id)
    return can(req)
  }),
)

const asyncComponentCache = new Map<string, Component>()

function resolveAsyncComponent(item: RegisteredSlotContribution): Component {
  const existing = asyncComponentCache.get(item.id)
  if (existing) return existing
  const comp = defineAsyncComponent({
    loader: async () => {
      const mod = await item.component()
      return (mod?.default ?? mod) as Component
    },
    onError: (err, _retry, fail) => {
      host.slots.reportSlotFault(item.pointId, item.id, item.owner, err)
      fail()
    },
  })
  asyncComponentCache.set(item.id, comp)
  return comp
}

const SlotFaultBoundary = defineComponent({
  name: 'SlotFaultBoundary',
  props: {
    contribution: { type: Object as () => RegisteredSlotContribution, required: true },
    context: { type: Object as () => Record<string, unknown>, required: true },
  },
  setup(bProps) {
    const failedMessage = ref<string | null>(null)
    const asyncComp = resolveAsyncComponent(bProps.contribution)

    onErrorCaptured((err) => {
      host.slots.reportSlotFault(
        bProps.contribution.pointId,
        bProps.contribution.id,
        bProps.contribution.owner,
        err,
      )
      failedMessage.value = err instanceof Error ? err.message : String(err)
      return false
    })

    return () => {
      if (failedMessage.value) {
        return h('div', { class: 'dk-slot-degraded' }, [
          h(DkBadge, { tone: 'warning', icon: 'alert-triangle' }, () => `${bProps.contribution.owner} degraded`),
        ])
      }
      return h(asyncComp, { slotContext: bProps.context, contributionId: bProps.contribution.id })
    }
  },
})

defineExpose({
  contributions,
})
</script>

<template>
  <div
    v-if="contributions.length > 0"
    class="dk-extension-slot"
    :class="`dk-extension-slot--${layout}`"
    :data-slot-point="pointId"
  >
    <template v-for="item in contributions" :key="item.id">
      <Suspense>
        <SlotFaultBoundary :contribution="item" :context="context" />
        <template #fallback>
          <div class="dk-slot-skeleton" />
        </template>
      </Suspense>
    </template>
  </div>
  <slot v-else name="empty" />
</template>

<style scoped>
.dk-extension-slot--grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 16px;
}

.dk-extension-slot--row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.dk-extension-slot--stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-slot-skeleton {
  min-height: 88px;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-low);
}

.dk-slot-degraded {
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-color-warning-container);
}

@media (max-width: 1180px) {
  .dk-extension-slot--grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .dk-extension-slot--grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
