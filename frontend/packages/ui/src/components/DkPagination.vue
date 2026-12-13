<script setup lang="ts">
import { computed } from 'vue'
import DkIconButton from './DkIconButton.vue'
import DkSelect from './DkSelect.vue'

const props = withDefaults(
  defineProps<{
    page: number
    pageSize?: number
    pageSizeOptions?: readonly number[]
    hasMore?: boolean
    totalPages?: number
    busy?: boolean
    compact?: boolean
    perPageLabel?: string
    previousLabel?: string
    nextLabel?: string
  }>(),
  {
    pageSize: 20,
    pageSizeOptions: () => [20, 50, 100],
    hasMore: false,
    totalPages: undefined,
    busy: false,
    compact: false,
    perPageLabel: 'Per page',
    previousLabel: 'Previous page',
    nextLabel: 'Next page',
  },
)

const emit = defineEmits<{
  'update:page': [page: number]
  'update:pageSize': [pageSize: number]
}>()

const selectOptions = computed(() =>
  props.pageSizeOptions.map(size => ({ value: String(size), label: String(size) })),
)

const canPrev = computed(() => props.page > 1 && !props.busy)
const canNext = computed(() => {
  if (props.busy) return false
  if (props.totalPages !== undefined) return props.page < props.totalPages
  return props.hasMore
})

function onSizeChange(val: string) {
  const parsed = Number(val)
  if (Number.isFinite(parsed) && parsed > 0) {
    emit('update:pageSize', parsed)
    emit('update:page', 1)
  }
}
</script>

<template>
  <footer class="dk-pagination" :class="{ 'dk-pagination--compact': compact }">
    <div v-if="!compact && pageSizeOptions.length > 0" class="dk-pagination__size">
      <DkSelect
        :model-value="String(pageSize)"
        :label="perPageLabel"
        :options="selectOptions"
        @update:model-value="onSizeChange"
      />
    </div>
    <slot name="leading" />

    <div class="dk-pagination__nav">
      <DkIconButton
        variant="tonal"
        icon="chevron-left"
        :label="previousLabel"
        :disabled="!canPrev"
        @click="emit('update:page', Math.max(1, page - 1))"
      />
      <span class="dk-pagination__num dk-tabular">
        #{{ page }}<template v-if="totalPages !== undefined && totalPages > 0"> / {{ totalPages }}</template>
      </span>
      <DkIconButton
        variant="tonal"
        icon="chevron-right"
        :label="nextLabel"
        :disabled="!canNext"
        @click="emit('update:page', page + 1)"
      />
    </div>
  </footer>
</template>

<style scoped>
.dk-pagination {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  padding-block-start: 6px;
  min-inline-size: 0;
}

.dk-pagination--compact {
  justify-content: flex-end;
}

.dk-pagination__size {
  min-inline-size: 72px;
}

.dk-pagination__nav {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-pagination__num {
  min-inline-size: 28px;
  text-align: center;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-semibold);
  color: var(--md-sys-color-on-surface-variant);
}
</style>
