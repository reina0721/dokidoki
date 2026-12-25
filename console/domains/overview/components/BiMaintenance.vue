<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useApiClient } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { DkButton, DkDialog, DkDrawer, DkField, DkGrid, DkSegmentedControl, DkSelect, useToast, type DkSegmentOption, type DkSelectOption } from '~/ui'
import { useQueryClient } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { biManage } from '../access.ts'
import { policyLimit, validRange } from '../composables/biReportState.ts'
import { type EventItem, type IngestResult, type RollupResult } from '../composables/useOverviewQueries.ts'

const props = defineProps<{ from: string; to: string; maxDays: number }>()
const emit = defineEmits<{ 'range-limit': [days: number] }>()
const { t, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const api = useApiClient()
const cache = useQueryClient()
const toast = useToast()
const open = ref(false)
const confirm = ref(false)
const ingestMode = ref<'form' | 'json'>('form')
const batch = ref('')
const exampleBatch = '[{ "category": "activity", "metric": "active" }]'
const busy = ref<'rollup' | 'events' | null>(null)

const ingestModeOptions = computed<DkSegmentOption[]>(() => [
  { value: 'form', label: t('overview.bi.modeForm') },
  { value: 'json', label: t('overview.bi.modeJson') },
])

const eventForm = reactive({
  category: 'activity' as EventItem['category'],
  metric: 'active',
  dimension: '',
  value: '1',
})

const categoryOptions = computed<DkSelectOption[]>(() => [
  { value: 'activity', label: 'activity' },
  { value: 'content_created', label: 'content_created' },
  { value: 'content_consumed', label: 'content_consumed' },
  { value: 'interaction', label: 'interaction' },
  { value: 'moderation', label: 'moderation' },
  { value: 'revenue', label: 'revenue' },
])

const formEventValid = computed(() => {
  const v = Number.parseInt(eventForm.value || '1', 10)
  return eventForm.metric.trim().length > 0 && Number.isSafeInteger(v) && v >= 0
})
const categories = new Set(['activity', 'content_created', 'content_consumed', 'interaction', 'moderation', 'revenue'])
const eventList = computed<EventItem[] | null>(() => {
  try {
    const events: unknown = JSON.parse(batch.value)
    if (!Array.isArray(events) || events.length < 1 || events.length > 500) return null
    for (const e of events) {
      if (!e || !categories.has(e.category) || typeof e.metric !== 'string' || !e.metric.trim()) return null
      for (const field of ['dimension', 'actorId', 'actorHash']) {
        if (field in e && typeof e[field] !== 'string') return null
      }
      for (const field of ['isCreator', 'isNewUser']) {
        if (field in e && typeof e[field] !== 'boolean') return null
      }
      if ('occurredAt' in e && (typeof e.occurredAt !== 'string'
        || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/.test(e.occurredAt)
        || !Number.isFinite(Date.parse(e.occurredAt)))) return null
      for (const field of ['value', 'durationSeconds']) {
        if (field in e && (!Number.isSafeInteger(e[field]) || e[field] < 0)) return null
      }
    }
    return events
  } catch { return null }
})
async function recompute() {
  if (busy.value || !can(biManage) || !validRange(props.from, props.to, props.maxDays)) return
  busy.value = 'rollup'
  try {
    const result = await api.requestData<RollupResult>('/api/v1/admin/bi/rollup', { method: 'POST', body: { from: props.from, to: props.to } })
    confirm.value = false
    toast.success(t('overview.bi.rollupSuccess'), t('overview.report.computedDays', { count: formatNumber(result.daysComputed) }))
    await cache.invalidateQueries({ queryKey: ['overview', 'bi'] })
  } catch (err) {
    const limit = policyLimit(err)
    if (limit) { emit('range-limit', limit); confirm.value = false }
    reportApiErrorToast(err, t('overview.bi.rollupFailed'))
  }
  finally { busy.value = null }
}

async function ingest() {
  const payloadEvents: EventItem[] | null =
    ingestMode.value === 'form'
      ? (formEventValid.value
        ? [{
          category: eventForm.category,
          metric: eventForm.metric.trim(),
          dimension: eventForm.dimension.trim() || undefined,
          value: Number.parseInt(eventForm.value || '1', 10),
        }]
        : null)
      : eventList.value
  if (busy.value || !can(biManage) || !payloadEvents) return
  busy.value = 'events'
  try {
    const result = await api.requestData<IngestResult>('/api/v1/admin/bi/events', { method: 'POST', body: { events: payloadEvents } })
    batch.value = ''
    toast.success(t('overview.bi.ingestSuccess'), t('overview.report.acceptedCount', { count: formatNumber(result.accepted) }))
  } catch (err) { reportApiErrorToast(err, t('overview.bi.ingestFailed')) }
  finally { busy.value = null }
}
</script>

<template>
  <DkButton v-if="can(biManage)" variant="maintenance" size="sm" icon="settings" @click="open = true">{{ t('overview.report.maintenance') }}</DkButton>
  <DkDrawer v-if="can(biManage)" v-model:open="open" :title="t('overview.report.maintenance')" :subtitle="t('overview.report.toolsInfo')" width="md">
    <div class="bi-maintenance">
      <section>
        <h3>{{ t('overview.bi.triggerRollup') }}</h3>
        <p>{{ t('overview.report.rollupInfo') }}</p>
        <p class="bi-range">{{ from }} — {{ to }} · UTC</p>
        <DkButton variant="maintenance" icon="refresh" :disabled="!!busy || !validRange(from, to, maxDays)" @click="confirm = true">{{ t('overview.bi.triggerRollup') }}</DkButton>
      </section>
      <section>
        <h3>{{ t('overview.bi.ingestEvents') }}</h3><p>{{ t('overview.report.ingestInfo') }}</p>
        <DkSegmentedControl v-model="ingestMode" :options="ingestModeOptions" />
        <template v-if="ingestMode === 'form'">
          <DkGrid :cols="2" gap="sm">
            <DkSelect v-model="eventForm.category" :label="t('overview.bi.fieldCategory')" :options="categoryOptions" />
            <DkField v-model="eventForm.metric" :label="t('overview.bi.fieldMetric')" placeholder="active" :required="true" />
          </DkGrid>
          <DkGrid :cols="2" gap="sm">
            <DkField v-model="eventForm.dimension" :label="t('overview.bi.fieldDimension')" placeholder="optional" />
            <DkField v-model="eventForm.value" type="number" :label="t('overview.bi.fieldValue')" placeholder="1" />
          </DkGrid>
        </template>
        <DkField v-else v-model="batch" type="textarea" :rows="5" :placeholder="exampleBatch" :label="t('overview.bi.eventsJsonLabel')" :error="batch.trim() && !eventList ? t('overview.report.batchError') : undefined" />
        <DkButton
          variant="maintenance"
          icon="upload"
          :loading="busy === 'events'"
          :disabled="(ingestMode === 'form' ? !formEventValid : !eventList) || !!busy"
          @click="ingest"
        >
          {{ t('overview.bi.submitEvents') }}
        </DkButton>
      </section>
    </div>
    <DkDialog v-model:open="confirm" :title="t('overview.bi.triggerRollup')" :description="t('overview.report.rollupInfo')" size="sm" :dismissible="!busy">
      <p class="bi-range">{{ from }} — {{ to }} · UTC</p>
      <template #footer>
        <DkButton variant="text" :disabled="!!busy" @click="confirm = false">{{ t('overview.common.cancel') }}</DkButton>
        <DkButton variant="maintenance" :loading="busy === 'rollup'" @click="recompute">{{ t('overview.bi.runRollup') }}</DkButton>
      </template>
    </DkDialog>
  </DkDrawer>
</template>

<style scoped>
.bi-maintenance { display: grid; gap: 1.5rem; }
.bi-maintenance section { display: grid; gap: .75rem; padding: 1rem; border-radius: var(--dk-radius-lg); background: var(--dk-surface-subtle); }
.bi-maintenance section > :last-child { justify-self: start; }
h3, p { margin: 0; }
h3 { font-size: var(--dk-text-md); }
p { line-height: 1.5; font-size: var(--dk-text-base); color: var(--md-sys-color-on-surface-variant); }
.bi-range { font-variant-numeric: tabular-nums; }
</style>
