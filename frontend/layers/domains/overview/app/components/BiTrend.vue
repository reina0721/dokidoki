<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { computed, useId } from 'vue'
import type { ReportView } from '../composables/useBiPresentation.ts'

const props = defineProps<{ trend: NonNullable<ReportView['trend']>; range: NonNullable<ReportView['range']> }>()
const { formatNumber } = useConsoleI18n()
const gradientId = useId()

const chart = computed(() => {
  const start = Date.parse(props.range.from)
  const end = Date.parse(props.range.to)
  const max = Math.max(1, ...props.trend.points.map(p => p.value))
  const singlePoint = props.trend.points.length === 1
  const x = (date: number) => {
    if (start === end) return 300
    return 12 + 576 * ((date - start) / (end - start))
  }
  const points = props.trend.points.map(p => {
    const parsed = Date.parse(p.day)
    return {
      ...p,
      date: parsed,
      x: x(parsed),
      y: 96 - 84 * (p.value / max),
    }
  })

  // Build contiguous segments so area fills only span consecutive daily observations
  const segments: Array<typeof points> = []
  for (const pt of points) {
    const prevSeg = segments.at(-1)
    const prevPt = prevSeg?.at(-1)
    if (prevSeg && prevPt && pt.date - prevPt.date === 86_400_000) {
      prevSeg.push(pt)
    } else {
      segments.push([pt])
    }
  }

  const linePath = segments
    .map(seg =>
      seg.length === 1
        ? `M${Math.max(12, seg[0]!.x - 18)} ${seg[0]!.y} L${Math.min(588, seg[0]!.x + 18)} ${seg[0]!.y}`
        : seg.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p.x} ${p.y}`).join(' '),
    )
    .join(' ')

  const areaPath = segments
    .filter(seg => seg.length > 1)
    .map(seg => {
      const first = seg[0]!
      const last = seg.at(-1)!
      const top = seg.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p.x} ${p.y}`).join(' ')
      return `${top} L${last.x} 96 L${first.x} 96 Z`
    })
    .join(' ')

  const latestPoint = points.at(-1)
  return { max, mid: Math.round(max / 2), linePath, areaPath, points, latestPoint, singlePoint }
})
</script>

<template>
  <figure class="bi-trend" role="img" :aria-label="trend.label">
    <div class="bi-trend__header">
      <figcaption>{{ trend.label }}</figcaption>
      <div class="bi-trend__meta">
        <span v-if="chart.latestPoint" class="bi-trend__latest">
          {{ chart.latestPoint.day }} · <strong>{{ formatNumber(chart.latestPoint.value) }}</strong>
        </span>
        <span class="bi-trend__range">{{ range.from }} → {{ range.to }}</span>
      </div>
    </div>

    <div class="bi-chart-surface" aria-hidden="true">
      <div class="bi-chart">
        <div class="bi-scale">
          <span>{{ formatNumber(chart.max) }}</span>
          <span>{{ formatNumber(chart.mid) }}</span>
          <span>0</span>
        </div>
        <svg viewBox="0 0 600 104" preserveAspectRatio="none">
          <defs>
            <linearGradient :id="gradientId" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stop-color="var(--md-sys-color-primary)" stop-opacity="0.18" />
              <stop offset="100%" stop-color="var(--md-sys-color-primary)" stop-opacity="0.0" />
            </linearGradient>
          </defs>
          <path class="grid" d="M0 12H600 M0 54H600 M0 96H600" />
          <path v-if="chart.areaPath" class="area" :d="chart.areaPath" :style="{ fill: `url(#${gradientId})` }" />
          <path class="line" :d="chart.linePath" />
          <path
            v-for="point in chart.points"
            :key="point.day"
            class="point"
            :d="`M${point.x} ${point.y}h0.01`"
          >
            <title>{{ point.day }} · {{ formatNumber(point.value) }}</title>
          </path>
        </svg>
      </div>
      <div class="bi-dates">
        <span>{{ range.from }}</span>
        <span>{{ range.to }}</span>
      </div>
    </div>
  </figure>
</template>

<style scoped>
.bi-trend {
  margin: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
  font-variant-numeric: tabular-nums;
}

.bi-trend__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 14px;
}

figcaption {
  margin: 0;
  font-weight: var(--dk-weight-semibold);
  font-size: var(--dk-text-subhead);
  color: var(--md-sys-color-on-surface);
}

.bi-trend__meta {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.bi-trend__latest strong {
  color: var(--md-sys-color-on-surface);
  font-weight: var(--dk-weight-semibold);
}

.bi-trend__range {
  padding: 2px 8px;
  border-radius: var(--dk-radius-pill);
  background: var(--dk-surface-inset);
  font-size: var(--dk-text-2xs);
}

.bi-chart-surface {
  padding: 12px 14px 10px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.bi-chart {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  gap: 10px;
}

.bi-chart svg {
  width: 100%;
  height: clamp(5.5rem, 10vw, 7.8rem);
  overflow: visible;
}

.bi-chart path.grid,
.bi-chart path.line,
.bi-chart path.point {
  vector-effect: non-scaling-stroke;
  fill: none;
}

.grid {
  stroke: var(--md-sys-color-outline-variant);
  stroke-dasharray: 3 5;
  stroke-opacity: 0.75;
}

.line {
  stroke: var(--md-sys-color-primary);
  stroke-width: 2.2;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.point {
  stroke: var(--md-sys-color-primary);
  stroke-width: 5.5;
  stroke-linecap: round;
}

.bi-scale,
.bi-dates {
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
  display: flex;
  justify-content: space-between;
}

.bi-scale {
  flex-direction: column;
  text-align: end;
  padding-block: 2px;
  min-inline-size: 24px;
}

.bi-dates {
  margin-block-start: 6px;
  padding-inline-start: 34px;
  gap: 8px;
}
</style>
