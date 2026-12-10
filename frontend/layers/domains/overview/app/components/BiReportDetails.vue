<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkElevatedCard } from '@dokidoki/ui'
import BiTrend from './BiTrend.vue'
import type { ReportView } from '../composables/useBiPresentation.ts'

defineProps<{ view: ReportView; cohort?: boolean }>()
const { t, formatNumber } = useConsoleI18n()
</script>

<template>
  <DkElevatedCard padding="lg" class="bi-detail">
    <BiTrend v-if="view.trend && view.range" :trend="view.trend" :range="view.range" />
    <div v-if="view.breakdowns" class="bi-distributions">
      <section v-for="group in view.breakdowns" :key="group.label">
        <h3>{{ group.label }}</h3>
        <p v-if="!group.items.length">{{ t('overview.report.noBreakdown') }}</p>
        <dl v-else class="bi-bars">
          <div v-for="item in group.items" :key="item.label">
            <dt>{{ item.label }}</dt><dd>{{ formatNumber(item.value) }}</dd>
            <span aria-hidden="true" class="bi-track"><i :style="{ width: 100 * item.value / Math.max(1, ...group.items.map(r => r.value)) + '%' }" /></span>
          </div>
        </dl>
      </section>
    </div>
    <div class="bi-detail-heading">
      <h2>{{ t(cohort ? 'overview.report.cohortTable' : 'overview.report.dailyTable') }}</h2>
      <p v-if="view.note">{{ view.note }}</p>
    </div>
    <div class="bi-table-viewport" role="region" tabindex="0" :aria-label="t(cohort ? 'overview.report.cohortTable' : 'overview.report.dailyTable')">
      <table>
        <thead><tr><th scope="col">{{ t('overview.report.date') }}</th><th v-for="heading in view.headers" :key="heading" scope="col">{{ heading }}</th></tr></thead>
        <tbody>
          <tr v-for="row in view.rows" :key="row.day">
            <th scope="row">{{ row.day }}</th>
            <td v-for="(cell, i) in row.cells" :key="i">
              <span :style="cell.intensity === undefined ? undefined : { backgroundColor: 'color-mix(in srgb, var(--md-sys-color-primary) ' + (5 + cell.intensity * 18) + '%, transparent)' }">
                {{ cell.text }}
              </span><small v-if="cell.note">{{ cell.note }}</small>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </DkElevatedCard>
</template>

<style scoped>
.bi-detail { display: grid; align-content: start; min-width: 0; gap: 1.15rem; }
h2, h3, p, dl, dd { margin: 0; }
h2, h3 { font-size: .95rem; font-weight: 650; }
.bi-detail-heading { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: .5rem 1rem; }
.bi-detail p { font-size: .8rem; line-height: 1.5; color: var(--md-sys-color-on-surface-variant); }
.bi-table-viewport { overflow: auto; max-height: 27rem; scrollbar-width: thin; border-radius: var(--dk-radius-md); }
table { width: 100%; border-spacing: 0; font-size: .83rem; font-variant-numeric: tabular-nums; }
th, td { padding: .64rem .7rem; text-align: end; overflow-wrap: normal; }
th:first-child { text-align: start; white-space: nowrap; }
thead th { position: sticky; top: 0; z-index: 1; background: var(--md-sys-color-surface-container); color: var(--md-sys-color-on-surface-variant); font-weight: 600; font-size: .76rem; }
tbody th { font-weight: 550; }
tbody tr:nth-child(even) { background: var(--md-sys-color-surface-container-low); }
td span { padding: .17rem .35rem; border-radius: var(--dk-radius-sm); }
small { display: block; color: var(--md-sys-color-on-surface-variant); white-space: nowrap; }
.bi-distributions { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr)); gap: 1.5rem; }
.bi-bars { display: grid; gap: .55rem; margin-top: .7rem; max-height: 14rem; overflow: auto; }
.bi-bars div { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: .26rem; font-variant-numeric: tabular-nums; font-size: .8rem; }
.bi-bars dt { overflow-wrap: anywhere; }
.bi-track { height: .35rem; grid-column: 1 / -1; background: var(--md-sys-color-surface-container-high); border-radius: var(--dk-radius-pill); overflow: hidden; }
.bi-track i { display: block; height: 100%; background: var(--md-sys-color-primary); opacity: .75; }
</style>
