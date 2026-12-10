<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { computed } from 'vue'
import type { ReportView } from '../composables/useBiPresentation.ts'

const props = defineProps<{ trend: NonNullable<ReportView['trend']>; range: NonNullable<ReportView['range']> }>()
const { formatNumber } = useConsoleI18n()
const chart = computed(() => {
  const start = Date.parse(props.range.from)
  const end = Date.parse(props.range.to)
  const max = Math.max(1, ...props.trend.points.map(p => p.value))
  const x = (date: number) => start === end ? 300 : 5 + 590 * (date - start) / (end - start)
  const points = props.trend.points.map(p => ({ ...p, date: Date.parse(p.day), x: x(Date.parse(p.day)), y: 98 - 90 * p.value / max }))
  const path = points.map((p, i) => (i && p.date - points[i - 1]!.date === 86_400_000 ? 'L' : 'M') + p.x + ' ' + p.y).join(' ')
  return { max, path, points }
})
</script>

<template>
  <figure class="bi-trend" role="img" :aria-label="trend.label">
    <figcaption>{{ trend.label }}</figcaption>
    <div class="bi-chart" aria-hidden="true">
      <div class="bi-scale"><span>{{ formatNumber(chart.max) }}</span><span>0</span></div>
      <svg viewBox="0 0 600 104" preserveAspectRatio="none">
        <path class="grid" d="M0 8H600 M0 53H600 M0 98H600" />
        <path class="line" :d="chart.path" />
        <path v-for="point in chart.points" :key="point.day" class="point" :d="`M${point.x} ${point.y}h0.01`">
          <title>{{ point.day }} · {{ formatNumber(point.value) }}</title>
        </path>
      </svg>
    </div>
    <div class="bi-dates" aria-hidden="true"><span>{{ range.from }}</span><span>{{ range.to }}</span></div>
  </figure>
</template>

<style scoped>
.bi-trend { margin: 0; min-width: 0; font-variant-numeric: tabular-nums; }
figcaption { margin: 0 0 .65rem; font-weight: 650; font-size: .92rem; }
.bi-chart { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: .6rem; }
.bi-chart svg { width: 100%; height: clamp(6rem, 12vw, 9rem); overflow: visible; }
.bi-chart path { vector-effect: non-scaling-stroke; fill: none; }
.grid { stroke: var(--md-sys-color-outline-variant); stroke-dasharray: 3 5; stroke-opacity: .7; }
.line, .point { stroke: var(--md-sys-color-primary); stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
.point { stroke-width: 5; }
.bi-scale, .bi-dates { font-size: .72rem; color: var(--md-sys-color-on-surface-variant); display: flex; justify-content: space-between; }
.bi-scale { flex-direction: column; text-align: end; padding-block: .22rem; }
.bi-dates { margin-block-start: .25rem; gap: .5rem; }
</style>
