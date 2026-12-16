<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { useConsoleI18n } from '~/platform/i18n'
import { DkBadge, DkSkeleton, DkTabs, type DkTabItem } from '~/ui'
import { computed, defineAsyncComponent, defineComponent, h, onErrorCaptured, ref, type Component } from 'vue'
import { useConsoleKernel, type RegisteredSlotContribution } from '../registry.ts'

const props = withDefaults(
  defineProps<{
    pointId: `${string}@${number}`
    context?: Record<string, unknown>
    layout?: 'grid' | 'row' | 'inline' | 'stack' | 'tabs'
  }>(),
  {
    context: () => ({}),
    layout: 'stack',
  },
)

const { resolveSlotContributions, reportSlotFault, slotPermissions } = useConsoleKernel()
const { can } = usePermission()
const { t, humanize } = useConsoleI18n()

const contributions = computed(() =>
  resolveSlotContributions(props.pointId, props.context, (contrib) => {
    const req = slotPermissions.get(contrib.id)
    return can(req)
  }),
)

const selectedTabId = ref('')

const tabItems = computed<DkTabItem[]>(() =>
  contributions.value.map(item => ({
    id: item.id,
    label: item.titleKey ? t(item.titleKey) : humanize(item.id),
  })),
)

const activeTabContribution = computed<RegisteredSlotContribution | null>(() => {
  if (props.layout !== 'tabs' || contributions.value.length === 0) return null
  return contributions.value.find(item => item.id === selectedTabId.value) ?? contributions.value[0] ?? null
})

const effectiveTabId = computed(() => activeTabContribution.value?.id ?? '')

const gridStyle = computed(() => {
  if (props.layout !== 'grid') return undefined
  const count = Math.max(1, contributions.value.length)
  const columns = (limit: number) => Math.ceil(count / Math.ceil(count / limit))
  return { '--dk-cols-wide': columns(6), '--dk-cols-medium': columns(4), '--dk-cols-small': columns(2) }
})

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
      reportSlotFault(item.pointId, item.id, item.owner, err)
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
      reportSlotFault(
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
  activeTabId: effectiveTabId,
})
</script>

<template>
  <div
    v-if="contributions.length > 0"
    class="dk-extension-slot"
    :class="`dk-extension-slot--${layout}`"
    :data-slot-point="pointId"
    :style="gridStyle"
  >
    <template v-if="layout === 'tabs'">
      <DkTabs
        :model-value="effectiveTabId"
        :items="tabItems"
        @update:model-value="selectedTabId = $event"
      />
      <div
        v-if="activeTabContribution"
        class="dk-extension-slot__tab-panel"
        role="tabpanel"
        :data-active-tab="activeTabContribution.id"
      >
        <Suspense>
          <SlotFaultBoundary
            :key="activeTabContribution.id"
            :contribution="activeTabContribution"
            :context="context"
          />
          <template #fallback>
            <DkSkeleton variant="card" />
          </template>
        </Suspense>
      </div>
    </template>

    <template v-else>
      <template v-for="item in contributions" :key="item.id">
        <Suspense>
          <SlotFaultBoundary :contribution="item" :context="context" />
          <template #fallback>
            <DkSkeleton :variant="layout === 'grid' ? 'stat' : 'card'" />
          </template>
        </Suspense>
      </template>
    </template>
  </div>
  <slot v-else name="empty" />
</template>

<style scoped>
.dk-extension-slot--grid {
  display: grid;
  grid-template-columns: repeat(var(--dk-cols-wide), minmax(0, 1fr));
  gap: 16px;
  --dk-stat-grid-row: span 3;
  --dk-stat-grid-tracks: subgrid;
}

.dk-extension-slot--row,
.dk-extension-slot--inline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.dk-extension-slot--stack,
.dk-extension-slot--tabs {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-extension-slot__tab-panel {
  min-inline-size: 0;
}

.dk-slot-degraded {
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-color-warning-container);
}

@container workspace (max-width: 1050px) {
  .dk-extension-slot--grid { grid-template-columns: repeat(var(--dk-cols-medium), minmax(0, 1fr)); }
}
@container workspace (max-width: 700px) {
  .dk-extension-slot--grid { grid-template-columns: repeat(var(--dk-cols-small), minmax(0, 1fr)); }
}
@container workspace (max-width: 360px) {
  .dk-extension-slot--grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
