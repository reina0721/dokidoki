<script setup lang="ts" generic="T extends Record<string, unknown>">
import { DEFAULT_MAX_OFFSET_WINDOW, type PageMeta } from '@dokidoki/contracts'
import { computed, nextTick, onBeforeUnmount, ref, watch, type ComponentPublicInstance } from 'vue'
import { vRipple } from '../motion-ripple/directive.ts'
import { isNestedAction } from '../motion-ripple/press.ts'
import DkStateTransition from '../motion/DkStateTransition.vue'
import { useAsyncVisualState } from '../motion/useAsyncVisualState.ts'
import {
  defaultRangeExtractor,
  getCoreRowModel,
  useVirtualizer,
  useVueTable,
  type ColumnDef,
} from '../overlays-adapter/index.ts'
import DkButton from './DkButton.vue'
import DkCheckbox from './DkCheckbox.vue'
import DkEmptyState from './DkEmptyState.vue'
import DkIcon from './DkIcon.vue'
import DkIconButton from './DkIconButton.vue'
import DkQueryError from './DkQueryError.vue'
import { useTableLabels } from './table-labels.ts'
import DkSelect from './DkSelect.vue'
import DkLinearProgress from '../feedback/DkLinearProgress.vue'
import DkSkeleton from '../feedback/DkSkeleton.vue'
import DkSkeletonCell, { type DkColumnSkeletonKind } from '../skeleton/DkSkeletonCell.vue'

export interface DkTableColumn<TRow = Record<string, unknown>> {
  key: string
  label: string
  width?: string
  minWidth?: string
  align?: 'left' | 'right' | 'center'
  sortable?: boolean
  skeleton?: DkColumnSkeletonKind
  accessor?: (row: TRow) => unknown
}

function inferColumnSkeleton<TRow>(col: DkTableColumn<TRow>): DkColumnSkeletonKind {
  if (col.skeleton) return col.skeleton
  const k = col.key.toLowerCase()
  if (k === 'actions' || k === 'ops' || k.endsWith('actions')) return 'actions'
  if (k === 'roles' || k === 'tags' || k === 'permissions') return 'badges'
  if (k === 'status' || k === 'state' || k === 'locked' || k === 'visibility' || k === 'tier') return 'badge'
  if (k === 'uid' || k === 'id' || k === 'slug' || k === 'code' || k.endsWith('id') || k.endsWith('uuid') || k === 'version') return 'mono'
  if (k === 'user' || k === 'author' || k === 'account' || k === 'creator' || k === 'operator' || k === 'member') return 'avatar-meta'
  if (k === 'title' || k === 'entry' || k === 'subject' || k === 'target') return 'meta'
  return 'text'
}

const props = withDefaults(
  defineProps<{
    rows: T[]
    columns: DkTableColumn<T>[]
    rowKey?: string | ((row: T) => string)
    failed?: boolean
    loading?: boolean
    stale?: boolean
    rowActionLabel?: string
    selectable?: boolean
    selectAllLabel?: string
    selectRowLabel?: string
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
    stale: false,
    selectable: false,
    selectedKeys: () => [],
    activeKey: null,
    sortDir: 'desc',
    page: 1,
    pageSize: 20,
    pageSizeOptions: () => [20, 50, 100],
    maxHeight: 560,
    rowHeight: 46,
    emptyTitle: 'No records found',
  },
)

const emit = defineEmits<{
  'update:selectedKeys': [keys: string[]]
  'update:page': [page: number]
  'update:pageSize': [pageSize: number]
  'row-click': [row: T]
  'sort-change': [payload: { key: string; dir: 'asc' | 'desc' }]
  retry: []
  'next-cursor': [cursor: string]
}>()

const labels = useTableLabels()
const asyncState = useAsyncVisualState({
  loading: () => props.loading,
  failed: () => Boolean(props.failed),
  hasData: () => props.rows.length > 0,
  resolvedHint: () => props.pageMeta !== undefined && props.pageMeta !== null,
})
const isColdLoading = asyncState.isColdLoading
const isWarmRefreshing = asyncState.isWarmRefreshing
const showSkeleton = asyncState.showSkeleton
const isVeiled = asyncState.isVeiled
const showRefreshBar = computed(
  () => isWarmRefreshing.value && asyncState.effectiveStyle.value !== 'skeleton',
)
const showColumns = computed(() => showSkeleton.value || (!props.failed && props.rows.length > 0))
const refreshSettling = ref(false)
let settleTimer: ReturnType<typeof setTimeout> | undefined

watch(asyncState.settleCount, () => {
  if (asyncState.effectiveStyle.value === 'minimal') return
  if (settleTimer) clearTimeout(settleTimer)
  refreshSettling.value = true
  settleTimer = setTimeout(() => {
    refreshSettling.value = false
    settleTimer = undefined
  }, 280)
})

onBeforeUnmount(() => {
  if (settleTimer) clearTimeout(settleTimer)
})

function resolveRowId(row: T, index: number): string {
  if (typeof props.rowKey === 'function') return props.rowKey(row)
  const val = row[props.rowKey]
  return val !== undefined && val !== null ? String(val) : String(index)
}

const tableMinWidth = computed(() => 'calc(' + [
  (24 + (props.selectable ? 38 : 0) + (props.rowActionLabel ? 38 : 0)) + 'px',
  ...props.columns.map(col => col.minWidth ?? col.width ?? '110px'),
].join(' + ') + ')')
const selectedSet = computed(() => new Set(props.selectedKeys))

const allSelected = computed(
  () => props.rows.length > 0 && props.rows.every((r, i) => selectedSet.value.has(resolveRowId(r, i))),
)

const someSelected = computed(
  () => !allSelected.value && props.rows.some((r, i) => selectedSet.value.has(resolveRowId(r, i))),
)

function toggleAll(checked: boolean) {
  const next = new Set(props.selectedKeys)
  props.rows.forEach((row, index) => {
    const id = resolveRowId(row, index)
    if (checked) next.add(id)
    else next.delete(id)
  })
  emit('update:selectedKeys', [...next])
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
  getRowId: resolveRowId,
  getCoreRowModel: getCoreRowModel(),
  manualPagination: true,
  manualSorting: true,
})

const scrollContainerRef = ref<HTMLElement | null>(null)
const focusedRowId = ref<string | null>(null)
const focusedIndex = computed(() => focusedRowId.value === null
  ? undefined
  : table.getRowModel().rowsById[focusedRowId.value]?.index)
const virtualizer = useVirtualizer(
  computed(() => {
    const retained = focusedIndex.value
    return {
      count: table.getRowModel().rows.length,
      getScrollElement: () => scrollContainerRef.value,
      estimateSize: () => props.rowHeight,
      getItemKey: index => table.getRowModel().rows[index]!.id,
      overscan: 8,
      // Preserve the actual focused DOM node when it would leave the rendered range.
      rangeExtractor(range) {
        const visible = defaultRangeExtractor(range)
        if (retained === undefined) return visible
        if (visible.length === 0 || retained < visible[0]!) return [retained, ...visible]
        if (retained > visible[visible.length - 1]!) return [...visible, retained]
        return visible
      },
    }
  }),
)

function measureRow(element: Element | ComponentPublicInstance | null) {
  virtualizer.value.measureElement(element instanceof HTMLElement ? element : null)
}

watch(focusedIndex, async (index) => {
  if (index !== undefined || focusedRowId.value === null) return
  const viewport = scrollContainerRef.value
  const hadFocus = viewport?.contains(document.activeElement)
  focusedRowId.value = null
  if (hadFocus) {
    await nextTick()
    viewport?.focus({ preventScroll: true })
  }
})

function clickRow(event: MouseEvent, row: T) {
  if (!props.rowActionLabel || isNestedAction(event, event.currentTarget as HTMLElement)) return
  const action = (event.currentTarget as HTMLElement).querySelector<HTMLElement>('.dk-table__primary-action')
  action?.focus({ preventScroll: true })
  emit('row-click', row)
}

watch(
  () => props.rows.length,
  () => {
    virtualizer.value.measure()
  },
)

watch([() => props.page, () => props.pageSize], () => {
  if (scrollContainerRef.value) scrollContainerRef.value.scrollTop = 0
})

const virtualRows = computed(() => virtualizer.value.getVirtualItems())
const totalSize = computed(() => virtualizer.value.getTotalSize())
watch(totalSize, (size, previous) => {
  const viewport = scrollContainerRef.value
  if (!viewport || size <= previous || viewport.scrollTop <= 0 ||
      viewport.scrollHeight - viewport.clientHeight - viewport.scrollTop > 1) return
  const bottom = viewport.scrollTop
  // Estimated rows can grow as they enter the range after an End key or scrollbar jump.
  void nextTick(() => {
    if (viewport === scrollContainerRef.value && viewport.scrollTop >= bottom - 1) viewport.scrollTop = viewport.scrollHeight
  })
})
const modelRows = computed(() => table.getRowModel().rows)

const nextOffsetExceedsLimit = computed(() => {
  if (props.pageMeta?.nextCursor) return false
  return (props.page + 1) * props.pageSize > DEFAULT_MAX_OFFSET_WINDOW
})

const pageSizes = computed(() =>
  props.pageSizeOptions.map(size => ({ value: String(size), label: String(size) })),
)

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
  if (Array.isArray(val)) return val.filter(item => ['number', 'string'].includes(typeof item)).join(', ') || '—'
  if (typeof val === 'object') return '—'
  return String(val)
}
</script>

<template>
  <div class="dk-table" :style="{ '--dk-table-min': tableMinWidth }" :aria-busy="loading || undefined">
    <div v-if="$slots.toolbar" class="dk-table__tools"><slot name="toolbar" /></div>
    <div
      ref="scrollContainerRef"
      class="dk-table__viewport"
      :role="showColumns ? 'table' : 'region'"
      :aria-label="showColumns ? undefined : failed ? labels.error : emptyTitle"
      tabindex="-1"
      :aria-rowcount="showColumns ? rows.length + 1 : undefined"
      :style="{ maxHeight: `${maxHeight}px` }"
    >
      <DkLinearProgress :active="showRefreshBar && !showColumns" attached="top" />

      <div v-if="showColumns" class="dk-table__header" role="row" aria-rowindex="1">
        <div v-if="rowActionLabel" class="dk-table__th dk-table__action-cell" role="columnheader" :aria-label="rowActionLabel" />
        <div v-if="selectable" class="dk-table__th dk-table__th--check" role="columnheader">
          <DkCheckbox
            :disabled="!rows.length || failed"
            :aria-label="selectAllLabel ?? labels.selectAll"
            :model-value="allSelected"
            :indeterminate="someSelected"
            @update:model-value="toggleAll"
          />
        </div>
        <div
          v-for="col in columns"
          :key="col.key"
          class="dk-table__th"
          :class="`dk-table__align-${col.align ?? 'left'}`"
          :style="{
            width: col.width,
            minWidth: col.minWidth ?? col.width ?? '110px',
            flex: col.width ? '0 0 auto' : '1 1 0',
          }"
          role="columnheader"
          :aria-sort="col.sortable && sortKey === col.key ? (sortDir === 'asc' ? 'ascending' : 'descending') : undefined"
        >
          <DkButton
            v-if="col.sortable"
            variant="text"
            size="sm"
            @click="toggleSort(col)"
          >
            {{ col.label }}
            <DkIcon
              v-if="sortKey === col.key"
              name="chevron-down"
              :size="13"
              :style="{ transform: sortDir === 'asc' ? 'rotate(180deg)' : undefined }"
            />
          </DkButton>
          <span v-else>{{ col.label }}</span>
        </div>
        <DkLinearProgress :active="showRefreshBar" attached="bottom" />
      </div>

      <DkStateTransition @after-enter="() => virtualizer.measure()">
        <DkQueryError v-if="failed && !loading && rows.length === 0 && !showSkeleton" key="error" @retry="emit('retry')" />
        <div v-else-if="showSkeleton" key="skeleton" class="dk-table__skeletons" aria-hidden="true">
          <div
            v-for="rowIdx in 6"
            :key="rowIdx"
            class="dk-table__skeleton-row"
            :style="{ minHeight: `${rowHeight}px` }"
          >
            <div v-if="rowActionLabel" class="dk-table__td dk-table__action-cell">
              <DkSkeleton variant="circle" width="20px" height="20px" />
            </div>
            <div v-if="selectable" class="dk-table__td dk-table__td--check">
              <DkSkeleton variant="rect" width="16px" height="16px" />
            </div>
            <div
              v-for="(col, colIdx) in columns"
              :key="col.key"
              class="dk-table__td"
              :class="`dk-table__align-${col.align ?? 'left'}`"
              :style="{
                width: col.width,
                minWidth: col.minWidth ?? col.width ?? '110px',
                flex: col.width ? '0 0 auto' : '1 1 0',
              }"
            >
              <slot name="column-skeleton" :column="col" :row-index="rowIdx - 1" :col-index="colIdx">
                <DkSkeletonCell
                  :kind="inferColumnSkeleton(col)"
                  :row-index="rowIdx - 1"
                  :col-index="colIdx"
                  :align="col.align ?? 'left'"
                />
              </slot>
            </div>
          </div>
        </div>

        <div
          v-else-if="rows.length === 0"
          key="empty"
          class="dk-table__empty-stage"
          :class="{ 'dk-table__body--veiled': isVeiled, 'dk-table__body--settled': refreshSettling }"
        >
          <DkEmptyState
            :title="emptyTitle"
            :description="emptyDescription"
          />
        </div>

        <div
          v-else
          key="rows"
          class="dk-table__body"
          :class="{
            'dk-table__body--stale': stale && loading,
            'dk-table__body--veiled': isVeiled && !(stale && loading),
            'dk-table__body--settled': refreshSettling,
          }"
          :inert="(stale && loading) || undefined"
          :style="{ height: `${totalSize}px` }"
          role="rowgroup"
        >
          <div
            v-for="vRow in virtualRows"
            :key="modelRows[vRow.index]!.id"
            :ref="measureRow"
            :data-index="vRow.index"
            v-ripple="Boolean(rowActionLabel)"
            class="dk-table__row"
            :class="{
              'dk-action-surface': rowActionLabel,
              'dk-table__row--selected': selectedSet.has(modelRows[vRow.index]!.id),
              'dk-table__row--active': activeKey === modelRows[vRow.index]!.id,
            }"
            :style="{
              minHeight: `${rowHeight}px`,
              transform: `translateY(${vRow.start}px)`,
            }"
            role="row"
            :aria-rowindex="vRow.index + 2"
            @focusin="focusedRowId = modelRows[vRow.index]!.id"
            @click="clickRow($event, modelRows[vRow.index]!.original)"
          >
            <div v-if="rowActionLabel" class="dk-table__td dk-table__action-cell" role="cell">
              <DkIconButton
                class="dk-table__primary-action"
                icon="chevron-right"
                :label="rowActionLabel + ' ' + modelRows[vRow.index]!.id"
                @click.stop="emit('row-click', modelRows[vRow.index]!.original)"
              />
            </div>
            <div
              v-if="selectable"
              class="dk-table__td dk-table__td--check"
              role="cell"
              @click.stop
            >
              <DkCheckbox
                :aria-label="(selectRowLabel ?? labels.selectRow) + ' ' + modelRows[vRow.index]!.id"
                :model-value="selectedSet.has(modelRows[vRow.index]!.id)"
                @update:model-value="checked => toggleRow(modelRows[vRow.index]!.id, checked)"
              />
            </div>

            <div
              v-for="(col, colIdx) in columns"
              :key="col.key"
              class="dk-table__td"
              role="cell"
              :class="`dk-table__align-${col.align ?? 'left'}`"
              :style="{
                width: col.width,
                minWidth: col.minWidth ?? col.width ?? '110px',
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
                  {{ formatCellValue(modelRows[vRow.index]!.getVisibleCells()[colIdx]?.getValue()) }}
                </span>
              </slot>
            </div>
          </div>
        </div>
      </DkStateTransition>
    </div>

    <footer v-if="pageMeta" class="dk-table__footer">
      <div class="dk-table__footer-meta dk-tabular">
        <span v-if="pageMeta.total !== undefined">
          {{ labels.total }} · {{ pageMeta.total.toLocaleString() }}
        </span>
        <span v-else>
          {{ labels.rows }} · {{ rows.length }}
        </span>
        <span v-if="nextOffsetExceedsLimit" class="dk-table__offset-warn">
          {{ offsetLimitHint ?? labels.offsetHint }}
        </span>
      </div>

      <div class="dk-table__footer-controls">
        <DkSelect
          inline
          :aria-label="labels.perPage" :disabled="loading"
          :model-value="String(pageSize)"
          :options="pageSizes"
          @update:model-value="value => emit('update:pageSize', Number(value))"
        />

        <DkIconButton
          :label="labels.previous"
          icon="chevron-left"
          :disabled="!canGoPrev || loading"
          @click="emit('update:page', Math.max(1, page - 1))"
        />
        <span class="dk-table__page-num dk-tabular">#{{ page }}</span>
        <DkIconButton
          :label="labels.next"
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
  background: var(--dk-surface-card);
  box-shadow: var(--dk-shadow-card);
  overflow: hidden;
}

.dk-table__tools { padding: 4px; }
.dk-table__tools :deep(.dk-filter-bar) { background: transparent; }
.dk-table__viewport {
  overflow: auto;
  position: relative;
  min-height: 11rem;
  scrollbar-width: thin;
}

.dk-table__header {
  position: sticky;
  top: 0;
  z-index: 2;
  overflow: hidden;
  display: flex;
  align-items: center;
  min-width: var(--dk-table-min);
  width: 100%;
  height: 38px;
  padding: 0 12px;
  background: var(--dk-surface-inset);
  color: var(--md-sys-color-on-surface-variant);
  font-size: var(--dk-text-xs, 12px);
  font-weight: var(--dk-weight-semibold, 630);
}

.dk-table__th {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  user-select: none;
  white-space: nowrap;
}

.dk-table__action-cell,
.dk-table__th--check,
.dk-table__td--check {
  flex: 0 0 38px !important;
  min-width: 38px !important;
  justify-content: center;
}

.dk-table__body,
.dk-table__empty-stage {
  position: relative;
  width: 100%;
  min-width: var(--dk-table-min);
  transition:
    opacity var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth),
    filter var(--dk-duration-fast, 150ms) var(--dk-ease-out-smooth);
}

.dk-table__empty-stage {
  min-width: 0;
}

.dk-table__body--stale {
  opacity: 0.54;
  pointer-events: none;
}

.dk-table__body--veiled {
  opacity: 0.62;
  filter: saturate(0.92);
}

.dk-table__body--settled {
  animation: dk-refresh-crystallize 240ms var(--dk-ease-out-smooth);
}

.dk-table__row {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  display: flex;
  align-items: center;
  padding: var(--dk-table-cell-py, 6px) 12px;
  border-radius: var(--dk-radius-sm);
  transition: background-color var(--dk-duration-fast) var(--dk-ease-out-smooth);
}

.dk-table__row--selected {
  background: color-mix(in srgb, var(--md-sys-color-primary) 8%, transparent);
}

.dk-table__row--active {
  background: color-mix(in srgb, var(--md-sys-color-primary) 13%, transparent);
}

.dk-table__td {
  display: flex;
  align-items: center;
  padding: 0 8px;
  min-width: 0;
  font-size: var(--dk-text-body);
  color: var(--md-sys-color-on-surface);
}

.dk-table__header span { overflow-wrap: anywhere; white-space: normal; line-height: 1.15; }
.dk-table__row:hover { background-color: var(--dk-surface-subtle); }
.dk-table__td { font-variant-numeric: tabular-nums; }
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
  width: 100%;
  min-width: var(--dk-table-min);
}

.dk-table__skeleton-row {
  display: flex;
  align-items: center;
  width: 100%;
  padding: var(--dk-table-cell-py, 6px) 12px;
}

.dk-table__footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 16px;
  background: var(--dk-surface-inset);
}

.dk-table__footer-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: var(--dk-text-xs);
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

.dk-table__page-num {
  min-width: 28px;
  text-align: center;
  font-size: var(--dk-text-sm, 12.5px);
  font-weight: var(--dk-weight-semibold, 630);
}
</style>
