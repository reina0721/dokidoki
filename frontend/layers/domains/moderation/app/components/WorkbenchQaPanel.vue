<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkSelect,
  DkStatCard,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, reactive, ref } from 'vue'
import type {
  ModerationQASample,
  ModerationQASampleStatus,
  ModerationQAVerdict,
} from '../composables/moderationTypes.ts'
import {
  useDrawQASamplesMutation,
  useQASamplesQuery,
  useReviewQASampleMutation,
} from '../composables/useModerationApi.ts'

const props = defineProps<{
  active: boolean
}>()

const emit = defineEmits<{
  'inspect-case': [caseId: string]
}>()

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const toast = useToast()

const queryState = reactive({
  status: '',
  verdict: '',
  reviewerAccountId: '',
  page: 1,
  pageSize: 20,
})

const qaQ = useQASamplesQuery(
  () => ({
    status: queryState.status as ModerationQASampleStatus | '',
    verdict: queryState.verdict as ModerationQAVerdict | '',
    reviewerAccountId: queryState.reviewerAccountId,
    page: queryState.page,
    pageSize: queryState.pageSize,
  }),
  () => props.active,
)

const drawMut = useDrawQASamplesMutation()
const reviewMut = useReviewQASampleMutation()

// Draw dialog
const drawOpen = ref(false)
const drawForm = reactive({
  reviewerAccountId: '',
  rate: '0.1',
  limit: '10',
})

// Review dialog
const reviewOpen = ref(false)
const reviewTarget = ref<ModerationQASample | null>(null)
const reviewForm = reactive({
  verdict: 'accurate',
  note: '',
})

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('moderation.common.allStatuses') },
  { value: 'pending', label: t('moderation.qa.statusPending') },
  { value: 'reviewed', label: t('moderation.qa.statusReviewed') },
])

const verdictOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('moderation.qa.allVerdicts') },
  { value: 'accurate', label: t('moderation.qa.verdictAccurate') },
  { value: 'overturned', label: t('moderation.qa.verdictOverturned') },
])

const reviewVerdictOptions = computed<DkSelectOption[]>(() => [
  { value: 'accurate', label: t('moderation.qa.verdictAccurate') },
  { value: 'overturned', label: t('moderation.qa.verdictOverturned') },
])

const columns = computed<DkTableColumn<ModerationQASample>[]>(() => [
  { key: 'sampleId', label: t('moderation.qa.colSampleId'), width: '150px' },
  { key: 'caseId', label: t('moderation.qa.colCaseId'), width: '150px' },
  { key: 'target', label: t('moderation.qa.colTarget'), minWidth: '150px' },
  { key: 'originalReviewer', label: t('moderation.qa.colReviewer'), width: '140px' },
  { key: 'originalDecision', label: t('moderation.qa.colDecision'), width: '140px' },
  { key: 'status', label: t('moderation.qa.colStatus'), width: '110px' },
  { key: 'verdict', label: t('moderation.qa.colVerdict'), width: '120px' },
  { key: 'drawnAt', label: t('moderation.qa.colDrawnAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '170px', align: 'right' },
])

const stats = computed(() =>
  qaQ.data.value?.stats ?? {
    totalSamples: 0,
    reviewedCount: 0,
    accurateCount: 0,
    overturnedCount: 0,
    accuracyRate: 0,
  },
)

const accuracyDisplay = computed(() => `${(stats.value.accuracyRate * 100).toFixed(1)}%`)

const hasFilters = computed(
  () => Boolean(queryState.status || queryState.verdict || queryState.reviewerAccountId.trim()),
)

function resetFilters() {
  queryState.status = ''
  queryState.verdict = ''
  queryState.reviewerAccountId = ''
  queryState.page = 1
}

async function submitDraw() {
  const rate = Number.parseFloat(drawForm.rate)
  const limit = Number.parseInt(drawForm.limit, 10)
  try {
    const drawn = await drawMut.mutateAsync({
      reviewerAccountId: drawForm.reviewerAccountId.trim() || undefined,
      rate: Number.isFinite(rate) && rate >= 0.01 && rate <= 1 ? rate : undefined,
      limit: Number.isFinite(limit) && limit >= 1 && limit <= 100 ? limit : undefined,
    })
    toast.success(t('moderation.qa.drawSuccess', { count: drawn.length }))
    drawOpen.value = false
  } catch (err) {
    reportApiErrorToast(err, t('moderation.qa.drawFailed'))
  }
}

function openReview(sample: ModerationQASample) {
  reviewTarget.value = sample
  reviewForm.verdict = 'accurate'
  reviewForm.note = ''
  reviewOpen.value = true
}

async function submitReview() {
  if (!reviewTarget.value) return
  try {
    await reviewMut.mutateAsync({
      sampleId: reviewTarget.value.sampleId,
      payload: {
        verdict: reviewForm.verdict as ModerationQAVerdict,
        note: reviewForm.note.trim() || undefined,
      },
    })
    toast.success(t('moderation.qa.reviewSuccess'))
    reviewOpen.value = false
    reviewTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.qa.reviewFailed'))
  }
}
</script>

<template>
  <div class="dk-qa-panel">
    <div class="dk-qa-kpis">
      <DkStatCard
        :label="t('moderation.qa.statTotal')"
        :value="formatNumber(stats.totalSamples)"
        icon="list-checks"
      />
      <DkStatCard
        :label="t('moderation.qa.statReviewed')"
        :value="formatNumber(stats.reviewedCount)"
        icon="check-circle"
        tone="primary"
      />
      <DkStatCard
        :label="t('moderation.qa.statOverturned')"
        :value="formatNumber(stats.overturnedCount)"
        icon="alert-triangle"
        :tone="stats.overturnedCount > 0 ? 'warning' : 'default'"
      />
      <DkStatCard
        :label="t('moderation.qa.statAccuracy')"
        :value="accuracyDisplay"
        icon="award"
        tone="success"
      />
    </div>

    <DkDataTable
      :rows="qaQ.data.value?.items ?? []"
      :columns="columns"
      row-key="sampleId"
      :loading="qaQ.isFetching.value"
      :page-meta="qaQ.data.value?.pageMeta"
      :page="queryState.page"
      :page-size="queryState.pageSize"
      :empty-title="t('moderation.qa.emptyTitle')"
      :empty-description="t('moderation.qa.emptyDesc')"
      @update:page="p => { queryState.page = p }"
      @update:page-size="s => { queryState.pageSize = s; queryState.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="queryState.reviewerAccountId"
          :search-placeholder="t('moderation.qa.searchReviewerPlaceholder')"
          :show-reset="hasFilters"
          :loading="qaQ.isFetching.value"
          :reset-label="t('moderation.common.reset')"
          :refresh-label="t('moderation.common.refresh')"
          @reset="resetFilters"
          @refresh="qaQ.refetch()"
        >
          <DkSelect
            v-model="queryState.status"
            :options="statusOptions"
            @update:model-value="queryState.page = 1"
          />
          <DkSelect
            v-model="queryState.verdict"
            :options="verdictOptions"
            @update:model-value="queryState.page = 1"
          />
          <template #actions>
            <DkButton variant="filled" size="sm" icon="sparkles" @click="drawOpen = true">
              {{ t('moderation.qa.drawButton') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>
      <template #cell-target="{ row }">
        <span class="dk-qa-mono">{{ row.targetType }}:{{ row.targetId }}</span>
      </template>
      <template #cell-originalDecision="{ row }">
        <DkBadge tone="neutral" size="sm">{{ row.originalDecision }}</DkBadge>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'reviewed' ? 'success' : 'warning'" size="sm">
          {{ row.status === 'reviewed' ? t('moderation.qa.statusReviewed') : t('moderation.qa.statusPending') }}
        </DkBadge>
      </template>
      <template #cell-verdict="{ row }">
        <DkBadge
          v-if="row.verdict"
          :tone="row.verdict === 'accurate' ? 'success' : 'danger'"
          size="sm"
        >
          {{ row.verdict === 'accurate' ? t('moderation.qa.verdictAccurate') : t('moderation.qa.verdictOverturned') }}
        </DkBadge>
        <span v-else>—</span>
      </template>
      <template #cell-drawnAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.drawnAt) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div class="dk-qa-actions">
          <DkButton
            variant="text"
            size="sm"
            icon="eye"
            @click.stop="emit('inspect-case', row.caseId)"
          >
            {{ t('moderation.qa.openCase') }}
          </DkButton>
          <DkButton
            v-if="row.status === 'pending'"
            variant="tonal"
            size="sm"
            icon="check"
            @click.stop="openReview(row)"
          >
            {{ t('moderation.qa.review') }}
          </DkButton>
        </div>
      </template>
    </DkDataTable>

    <!-- Draw QA Samples Dialog -->
    <DkDialog
      v-model:open="drawOpen"
      :title="t('moderation.qa.drawDialogTitle')"
      :description="t('moderation.qa.drawDialogDesc')"
      size="sm"
    >
      <div class="dk-qa-form">
        <DkField
          v-model="drawForm.reviewerAccountId"
          :label="t('moderation.qa.reviewerAccountLabel')"
          :placeholder="t('moderation.qa.reviewerOptionalPlaceholder')"
        />
        <DkField
          v-model="drawForm.rate"
          type="number"
          :label="t('moderation.qa.rateLabel')"
          placeholder="0.1"
        />
        <DkField
          v-model="drawForm.limit"
          type="number"
          :label="t('moderation.qa.limitLabel')"
          placeholder="10"
        />
      </div>
      <template #footer>
        <DkButton variant="text" @click="drawOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="drawMut.isPending.value" @click="submitDraw">
          {{ t('moderation.qa.drawConfirm') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Review QA Sample Dialog -->
    <DkDialog
      v-model:open="reviewOpen"
      :title="t('moderation.qa.reviewDialogTitle')"
      :description="reviewTarget ? `${reviewTarget.sampleId} · ${reviewTarget.caseId}` : undefined"
      size="sm"
    >
      <div class="dk-qa-form">
        <DkSelect
          v-model="reviewForm.verdict"
          :label="t('moderation.qa.verdictLabel')"
          :options="reviewVerdictOptions"
        />
        <DkField
          v-model="reviewForm.note"
          type="textarea"
          :rows="3"
          :label="t('moderation.qa.noteLabel')"
          :placeholder="t('moderation.qa.notePlaceholder')"
        />
      </div>
      <template #footer>
        <DkButton variant="text" @click="reviewOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="reviewMut.isPending.value" @click="submitReview">
          {{ t('moderation.qa.reviewConfirm') }}
        </DkButton>
      </template>
    </DkDialog>
  </div>
</template>

<style scoped>
.dk-qa-panel {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-qa-kpis {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.dk-qa-mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-qa-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 4px;
}

.dk-qa-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

@media (max-width: 1020px) {
  .dk-qa-kpis {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
