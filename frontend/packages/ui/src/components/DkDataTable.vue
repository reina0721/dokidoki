<script setup lang="ts" generic="T extends Record<string, unknown>">
import { DEFAULT_MAX_OFFSET_WINDOW, type PageMeta } from '@dokidoki/contracts'
import { computed, ref, watch } from 'vue'
import {
  FlexRender,
  getCoreRowModel,
  useVirtualizer,
  useVueTable,
  type ColumnDef,
} from '../overlays-adapter/index.ts'
import DkButton from './DkButton.vue'
import DkCheckbox from './DkCheckbox.vue'
import DkEmptyState from './DkEmptyState.vue'
import DkIcon from './DkIcon.vue'

export interface DkTableColumn<TRow = Record<string, unknown>> {
  key: string
  label: string
  width?: string
  minWidth?: string
  align?: 'left' | 'right' | 'center'
  sortable?: boolean
  accessor?: (row: TRow) => unknown
}

const props = withDefaults(
  defineProps<{
    rows: T[]
    columns: DkTableColumn<T>[]
    rowKey?: string | ((row: T) => string)
    loading?: boolean
    selectable?: boolean
    selectedKeys?: string[]
    activeKey?: string | null
    sortKey?: string
    sortDir?: 'asc' | 'desc'
    pageMeta?: PageMeta | null
    page?: number
    pageSize?: number
    pageSizeOptions?: number[]
    maxHeight?: number
    rowHeight?: number
    emptyTitle?: string
    emptyDescription?: string
    offsetLimitHint?: string
  }>(),
  {
    rowKey: 'id',
    loading: false,
    selectable: false,
    selectedKeys: () => [],
    activeKey: null,
    sortDir: 'desc',
    page: 1,
    pageSize: 20,
    pageSizeOptions: () => [20, 50, 100],
    maxHeight: 560,
    rowHeight: 42,
    emptyTitle: 'No records found',
    offsetLimitHint: 'Deep offset window (>10,000) reached; refine filters or use cursor navigation.',
  },
)

const emit = defineEmits<{
  'update:selectedKeys': [keys: string[]]
  'update:page': [page: number]
  'update:pageSize': [pageSize: number]
  'row-click': [row: T]
  'sort-change': [payload: { key: string; dir: 'asc' | 'desc' }]
  'next-cursor': [cursor: string]
}>()

function resolveRowId(row: T, index: number): string {
  if (typeof props.rowKey === 'function') return props.rowKey(row)
  const val = row[props.rowKey]
  return val !== undefined && val !== null ? String(val) : String(index)
}

const selectedSet = computed(() => new Set(props.selectedKeys))

const allSelected = computed(
  () => props.rows.length > 0 && props.rows.every((r, i) => selectedSet.value.has(resolveRowId(r, i))),
)

const someSelected = computed(
  () => !allSelected.value && props.rows.some((r, i) => selectedSet.value.has(resolveRowId(r, i))),
)

function toggleAll(checked: boolean) {
  if (checked) {
    emit('update:selectedKeys', props.rows.map((r, i) => resolveRowId(r, i)))
  } else {
    emit('update:selectedKeys', [])
  }
}

function toggleRow(id: string, checked: boolean) {
  const next = new Set(props.selectedKeys)
  if (checked) next.add(id)
  else next.delete(id)
  emit('update:selectedKeys', Array.from(next))
}

function toggleSort(col: DkTableColumn<T>) {
  if (!col.sortable) return
  const nextDir = props.sortKey === col.key && props.sortDir === 'desc' ? 'asc' : 'desc'
  emit('sort-change', { key: col.key, dir: nextDir })
}

const tanstackColumns = computed<ColumnDef<T>[]>(() =>
  props.columns.map(col => ({
    id: col.key,
    header: col.label,
    accessorFn: row => (col.accessor ? col.accessor(row) : row[col.key]),
  })),
)

const table = useVueTable({
  get data() {
    return props.rows
  },
  get columns() {
    return tanstackColumns.value
  },
  getCoreRowModel: getCoreRowModel(),
  manualPagination: true,
  manualSorting: true,
})

const scrollContainerRef = ref<HTMLElement | null>(null)
const virtualizer = useVirtualizer(
  computed(() => ({
    count: table.getRowModel().rows.length,
    getScrollElement: () => scrollContainerRef.value,
    estimateSize: () => props.rowHeight,
    overscan: 8,
  })),
)

watch(
  () => props.rows.length,
  () => {
    virtualizer.value.measure()
  },
)

const virtualRows = computed(() => virtualizer.value.getVirtualItems())
const totalSize = computed(() => virtualizer.value.getTotalSize())
const modelRows = computed(() => table.getRowModel().rows)

const nextOffsetExceedsLimit = computed(() => {
  if (props.pageMeta?.nextCursor) return false
  return (props.page + 1) * props.pageSize > DEFAULT_MAX_OFFSET_WINDOW
})

const canGoPrev = computed(() => props.page > 1)
const canGoNext = computed(() => {
  if (props.pageMeta?.nextCursor) return Boolean(props.pageMeta.hasMore)
  if (props.pageMeta) {
    if (!props.pageMeta.hasMore) return false
    return !nextOffsetExceedsLimit.value
  }
  return false
})

function onNextPage() {
  if (props.pageMeta?.nextCursor) {
    emit('next-cursor', props.pageMeta.nextCursor)
    return
  }
  if (!nextOffsetExceedsLimit.value) {
    emit('update:page', props.page + 1)
  }
}

function formatCellValue(val: unknown): string {
  if (val === null || val === undefined || val === '') return '—'
  if (typeof val === 'boolean') return val ? 'true' : 'false'
  if (typeof val === 'object') return JSON.stringify(val)
  return String(val)
}
</script>

<template>
  <div class="dk-table">
    <div
      ref="scrollContainerRef"
      class="dk-table__viewport"
      :style="{ maxHeight: `${maxHeight}px` }"
    >
      <div class="dk-table__header" role="row">
        <div v-if="selectable" class="dk-table__th dk-table__th--check">
          <DkCheckbox
            :model-value="allSelected"
            :indeterminate="someSelected"
            @update:model-value="toggleAll"
          />
        </div>
        <div
          v-for="col in columns"
          :key="col.key"
          class="dk-table__th"
          :class="[
            `dk-table__align-${col.align ?? 'left'}`,
            { 'dk-table__th--sortable': col.sortable },
          ]"
          :style="{
            width: col.width,
            minWidth: col.minWidth ?? '110px',
            flex: col.width ? '0 0 auto' : '1 1 0',
          }"
          @click="toggleSort(col)"
        >
          <span>{{ col.label }}</span>
          <DkIcon
            v-if="col.sortable && sortKey === col.key"
            :name="sortDir === 'asc' ? 'chevron-down' : 'chevron-down'"
            :size="13"
            class="dk-table__sort-icon"
            :class="{ 'dk-table__sort-icon--asc': sortDir === 'asc' }"
          />
        </div>
      </div>

      <div v-if="loading && rows.length === 0" class="dk-table__skeletons">
        <div v-for="n in 6" :key="n" class="dk-table__skeleton-row" />
      </div>

      <DkEmptyState
        v-else-if="rows.length === 0"
        :title="emptyTitle"
        :description="emptyDescription"
      />

      <div
        v-else
        class="dk-table__body"
        :style="{ height: `${totalSize}px` }"
        role="rowgroup"
      >
        <div
          v-for="vRow in virtualRows"
          :key="resolveRowId(modelRows[vRow.index]!.original, vRow.index)"
          class="dk-table__row"
          :class="{
            'dk-table__row--selected': selectedSet.has(
              resolveRowId(modelRows[vRow.index]!.original, vRow.index),
            ),
            'dk-table__row--active':
              activeKey !== null &&
              activeKey === resolveRowId(modelRows[vRow.index]!.original, vRow.index),
          }"
          :style="{
            height: `${vRow.size}px`,
            transform: `translateY(${vRow.start}px)`,
          }"
          role="row"
          @click="emit('row-click', modelRows[vRow.index]!.original)"
        >
          <div
            v-if="selectable"
            class="dk-table__td dk-table__td--check"
            @click.stop
          >
            <DkCheckbox
              :model-value="selectedSet.has(resolveRowId(modelRows[vRow.index]!.original, vRow.index))"
              @update:model-value="
                checked => toggleRow(resolveRowId(modelRows[vRow.index]!.original, vRow.index), checked)
              "
            />
          </div>

          <div
            v-for="(col, colIdx) in columns"
            :key="col.key"
            class="dk-table__td"
            :class="`dk-table__align-${col.align ?? 'left'}`"
            :style="{
              width: col.width,
              minWidth: col.minWidth ?? '110px',
              flex: col.width ? '0 0 auto' : '1 1 0',
            }"
          >
            <slot
              :name="`cell-${col.key}`"
              :row="modelRows[vRow.index]!.original"
              :value="modelRows[vRow.index]!.getVisibleCells()[colIdx]?.getValue()"
              :index="vRow.index"
            >
              <span class="dk-table__cell-text">
                <FlexRender
                  v-if="false"
                  :render="modelRows[vRow.index]!.getVisibleCells()[colIdx]!.column.columnDef.cell"
                  :props="modelRows[vRow.index]!.getVisibleCells()[colIdx]!.getContext()"
                />
                {{ formatCellValue(modelRows[vRow.index]!.getVisibleCells()[colIdx]?.getValue()) }}
              </span>
            </slot>
          </div>
        </div>
      </div>
    </div>

    <footer v-if="pageMeta" class="dk-table__footer">
      <div class="dk-table__footer-meta dk-tabular">
        <span v-if="pageMeta.total !== undefined">
          Total: {{ pageMeta.total.toLocaleString() }}
        </span>
        <span v-else>
          Rows: {{ rows.length }}
        </span>
        <span v-if="nextOffsetExceedsLimit" class="dk-table__offset-warn">
          {{ offsetLimitHint }}
        </span>
      </div>

      <div class="dk-table__footer-controls">
        <select
          class="dk-table__page-size"
          :value="pageSize"
          @change="e => emit('update:pageSize', Number((e.target as HTMLSelectElement).value))"
        >
          <option v-for="opt in pageSizeOptions" :key="opt" :value="opt">
            {{ opt }} / page
          </option>
        </select>

        <DkButton
          variant="tonal"
          size="sm"
          icon="chevron-left"
          :disabled="!canGoPrev || loading"
          @click="emit('update:page', Math.max(1, page - 1))"
        />
        <span class="dk-table__page-num dk-tabular">#{{ page }}</span>
        <DkButton
          variant="tonal"
          size="sm"
          icon="chevron-right"
          :disabled="!canGoNext || loading"
          @click="onNextPage"
        />
      </div>
    </footer>
  </div>
</template>

<style scoped>
.dk-table {
  display: flex;
  flex-direction: column;
  border-radius: var(--dk-radius-lg);
  background: var(--md-sys-color-surface-container-lowest);
  box-shadow: var(--dk-shadow-card);
  overflow: hidden;
}

.dk-table__viewport {
  overflow: auto;
  position: relative;
}

.dk-table__header {
  position: sticky;
  top: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  min-width: max-content;
  width: 100%;
  height: 38px;
  padding: 0 12px;
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface-variant);
  font-size: 12px;
  font-weight: 600;
}

.dk-table__th {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  user-select: none;
  white-space: nowrap;
}

.dk-table__th--check,
.dk-table__td--check {
  flex: 0 0 38px !important;
  min-width: 38px !important;
  justify-content: center;
}

.dk-table__th--sortable {
  cursor: pointer;
}

.dk-table__sort-icon {
  transition: transform 160ms var(--dk-ease-out-smooth);
}

.dk-table__sort-icon--asc {
  transform: rotate(180deg);
}

.dk-table__body {
  position: relative;
  width: 100%;
  min-width: max-content;
}

.dk-table__row {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  display: flex;
  align-items: center;
  padding: 0 12px;
  cursor: pointer;
  border-radius: var(--dk-radius-sm);
  transition: background-color 140ms var(--dk-ease-out-smooth);
}

.dk-table__row:hover {
  background: var(--md-sys-color-surface-container-low);
}

.dk-table__row--selected {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 36%, transparent);
}

.dk-table__row--active {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 56%, transparent);
}

.dk-table__td {
  display: flex;
  align-items: center;
  padding: 0 8px;
  min-width: 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
}

.dk-table__cell-text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-table__align-right {
  justify-content: flex-end;
  text-align: right;
}

.dk-table__align-center {
  justify-content: center;
  text-align: center;
}

.dk-table__skeletons {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 14px;
}

.dk-table__skeleton-row {
  height: 36px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  animation: dk-pulse 1.2s ease-in-out infinite;
}

.dk-table__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 16px;
  background: var(--md-sys-color-surface-container-low);
}

.dk-table__footer-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-table__offset-warn {
  color: var(--dk-color-warning);
  font-weight: 500;
}

.dk-table__footer-controls {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-table__page-size {
  height: 30px;
  padding: 0 10px;
  border: none;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-lowest);
  color: var(--md-sys-color-on-surface);
  font-size: 12px;
  font-family: inherit;
}

.dk-table__page-num {
  min-width: 28px;
  text-align: center;
  font-size: 12.5px;
  font-weight: 600;
}

@keyframes dk-pulse {
  0%, 100% { opacity: 0.55; }
  50% { opacity: 0.9; }
}
</style>
