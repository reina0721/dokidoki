<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkElevatedCard, DkMeter, DkSimpleTable } from '@dokidoki/ui'
import type { ReportView } from '../composables/useBiPresentation.ts'
import BiTrend from './BiTrend.vue'

defineProps<{ view: ReportView; cohort?: boolean }>()
const { t, formatNumber } = useConsoleI18n()

function maxGroupValue(items: readonly { value: number }[]): number {
  return Math.max(1, ...items.map(r => r.value))
}
</script>

<template>
  <DkElevatedCard padding="lg" class="bi-detail">
    <BiTrend v-if="view.trend && view.range" :trend="view.trend" :range="view.range" />

    <div v-if="view.breakdowns" class="bi-distributions">
      <section v-for="group in view.breakdowns" :key="group.label" class="bi-distribution-group">
        <h3>{{ group.label }}</h3>
        <p v-if="!group.items.length">{{ t('overview.report.noBreakdown') }}</p>
        <div v-else class="bi-bars">
          <DkMeter
            v-for="item in group.items"
            :key="item.label"
            :label="item.label"
            :value="item.value"
            :max="maxGroupValue(group.items)"
            :value-text="formatNumber(item.value)"
          />
        </div>
      </section>
    </div>

    <div class="bi-detail-heading">
      <h2>{{ t(cohort ? 'overview.report.cohortTable' : 'overview.report.dailyTable') }}</h2>
      <p v-if="view.note">{{ view.note }}</p>
    </div>

    <DkSimpleTable
      :label="t(cohort ? 'overview.report.cohortTable' : 'overview.report.dailyTable')"
      max-height="27rem"
    >
      <thead>
        <tr>
          <th scope="col">{{ t('overview.report.date') }}</th>
          <th v-for="heading in view.headers" :key="heading" scope="col" class="dk-cell-num">
            {{ heading }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in view.rows" :key="row.day">
          <th scope="row" class="bi-row-day">{{ row.day }}</th>
          <td v-for="(cell, i) in row.cells" :key="i" class="dk-cell-num">
            <span
              class="bi-heat-pill"
              :style="
                cell.intensity === undefined
                  ? undefined
                  : {
                      backgroundColor:
                        'color-mix(in srgb, var(--md-sys-color-primary) '
                        + (5 + cell.intensity * 18)
                        + '%, transparent)',
                    }
              "
            >
              {{ cell.text }}
            </span>
            <small v-if="cell.note" class="bi-cell-note">{{ cell.note }}</small>
          </td>
        </tr>
      </tbody>
    </DkSimpleTable>
  </DkElevatedCard>
</template>

<style scoped>
.bi-detail {
  display: grid;
  align-content: start;
  min-width: 0;
  gap: 18px;
}

h2,
h3,
p {
  margin: 0;
}

h2,
h3 {
  font-size: var(--dk-text-md);
  font-weight: var(--dk-weight-semibold);
}

.bi-detail-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px 16px;
}

.bi-detail p {
  font-size: var(--dk-text-xs);
  line-height: var(--dk-leading-normal);
  color: var(--md-sys-color-on-surface-variant);
}

.bi-distributions {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
  gap: 20px;
}

.bi-distribution-group {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-inline-size: 0;
}

.bi-bars {
  display: flex;
  flex-direction: column;
  gap: 9px;
  max-height: 14rem;
  overflow: auto;
}

.bi-row-day {
  font-weight: var(--dk-weight-medium);
  white-space: nowrap;
}

.bi-heat-pill {
  padding: 3px 6px;
  border-radius: var(--dk-radius-sm);
}

.bi-cell-note {
  display: block;
  font-size: var(--dk-text-2xs);
  color: var(--md-sys-color-on-surface-variant);
  white-space: nowrap;
}
</style>
