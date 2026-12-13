<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkDialog,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkLinearProgress,
  DkSkeleton,
  DkTonalRow,
  useToast,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import type { QAAnswer, QAQuestionSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.qa.moderate'] }))

// Direct Answer Moderation by ID
const directAnswerId = ref('')
const directCollapseReason = ref('')
const directAnswer = ref<QAAnswer | null>(null)
const directLoading = ref(false)

async function lookupAnswer() {
  const id = directAnswerId.value.trim()
  if (!id) return
  directLoading.value = true
  try {
    directAnswer.value = await api.getAnswerDetail(id)
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.lookupFailed'))
  } finally {
    directLoading.value = false
  }
}

function requestDirectCollapse() {
  const id = directAnswerId.value.trim()
  if (!id || !canModerate.value) return
  collapseTargetId.value = id
  collapseReasonInput.value = directCollapseReason.value
  collapseDialogOpen.value = true
}

async function runDirectUncollapse() {
  const id = directAnswerId.value.trim()
  if (!id) return
  directLoading.value = true
  try {
    directAnswer.value = await api.uncollapseAnswer(id)
    toast.success(t('community.qa.uncollapseSuccess'))
    if (selectedQuestion.value) void answersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.uncollapseFailed'))
  } finally {
    directLoading.value = false
  }
}

// Question Browser + Answers Queue
const qPage = ref(1)
const qPageSize = ref(10)
const questionsQ = useQuery({
  queryKey: ['community', 'qa', 'questions', qPage, qPageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listQuestions({ sort: 'latest', page: qPage.value, pageSize: qPageSize.value }, signal),
})

const selectedQuestion = ref<QAQuestionSummary | null>(null)
const aPage = ref(1)
const aPageSize = ref(20)

const answersQ = useQuery<Awaited<ReturnType<typeof api.listQuestionAnswers>>>({
  queryKey: computed(() => ['community', 'qa', 'answers', selectedQuestion.value?.questionId ?? '', aPage.value, aPageSize.value]),
  enabled: () => Boolean(selectedQuestion.value?.questionId),
  placeholderData: (previousData, previousQuery) =>
    previousQuery?.queryKey[3] === selectedQuestion.value?.questionId ? previousData : undefined,
  queryFn: ({ signal }) =>
    api.listQuestionAnswers(
      selectedQuestion.value!.questionId,
      { includeCollapsed: true, page: aPage.value, pageSize: aPageSize.value },
      signal,
    ),
})

const questionColumns = computed<DkTableColumn<QAQuestionSummary>[]>(() => [
  { key: 'title', label: t('community.qa.colQuestion'), minWidth: '220px' },
  { key: 'status', label: t('community.common.status'), width: '105px' },
  { key: 'answerCount', label: t('community.qa.colAnswers'), width: '90px', align: 'right' },
  { key: 'bountyCoins', label: t('community.qa.colBounty'), width: '96px', align: 'right' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
])

const answerColumns = computed<DkTableColumn<QAAnswer>[]>(() => [
  { key: 'authorUid', label: t('community.common.author'), width: '100px' },
  { key: 'body', label: t('community.qa.colAnswerBody'), minWidth: '260px' },
  { key: 'netVotes', label: t('community.qa.colVotes'), width: '90px', align: 'right' },
  { key: 'collapsed', label: t('community.qa.colCollapseState'), width: '130px' },
  { key: 'actions', label: t('community.common.actions'), width: '150px', align: 'right' },
])

// Collapse Dialog
const collapseDialogOpen = ref(false)
const collapseTargetId = ref('')
const collapseReasonInput = ref('')
const actionPending = ref(false)

function openCollapseDialog(ans: QAAnswer) {
  collapseTargetId.value = ans.answerId
  collapseReasonInput.value = ans.collapseReason ?? ''
  collapseDialogOpen.value = true
}

async function submitCollapse() {
  if (!collapseTargetId.value || !canModerate.value || actionPending.value) return
  actionPending.value = true
  try {
    const answer = await api.collapseAnswer(collapseTargetId.value, {
      reason: collapseReasonInput.value.trim() || undefined,
    })
    toast.success(t('community.qa.collapseSuccess'))
    collapseDialogOpen.value = false
    if (directAnswerId.value.trim() === answer.answerId) directAnswer.value = answer
    if (selectedQuestion.value) await answersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.collapseFailed'))
  } finally {
    actionPending.value = false
  }
}

async function uncollapseRow(ans: QAAnswer) {
  actionPending.value = true
  try {
    await api.uncollapseAnswer(ans.answerId)
    toast.success(t('community.qa.uncollapseSuccess'))
    await answersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.uncollapseFailed'))
  } finally {
    actionPending.value = false
  }
}
</script>

<template>
  <div class="dk-tab-pane">
    <DkElevatedCard class="dk-progress-card" padding="md" :aria-busy="directLoading || undefined">
      <DkLinearProgress v-if="directLoading && Boolean(directAnswer)" attached="top" />
      <h3 class="dk-card-heading">{{ t('community.qa.directCardTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.qa.directCardDesc') }}</p>
      <div class="dk-direct-grid">
        <DkField
          v-model="directAnswerId"
          :label="t('community.qa.answerIdLabel')"
          :placeholder="t('community.qa.answerIdPlaceholder')"
          @enter="lookupAnswer"
        />
        <DkField
          v-model="directCollapseReason"
          :label="t('community.qa.collapseReasonLabel')"
          :placeholder="t('community.qa.collapseReasonPlaceholder')"
          :maxlength="200"
        />
      </div>
      <div class="dk-direct-actions">
        <DkButton variant="tonal" size="sm" icon="search" :loading="directLoading" :disabled="!directAnswerId.trim()" @click="lookupAnswer">
          {{ t('community.qa.inspectAnswer') }}
        </DkButton>
        <DkButton
          v-if="canModerate"
          variant="danger"
          size="sm"
          icon="eye-off"
          :loading="directLoading"
          :disabled="!directAnswerId.trim()"
          @click="requestDirectCollapse"
        >
          {{ t('community.qa.collapseAction') }}
        </DkButton>
        <DkButton
          v-if="canModerate"
          variant="filled"
          size="sm"
          icon="eye"
          :loading="directLoading"
          :disabled="!directAnswerId.trim()"
          @click="runDirectUncollapse"
        >
          {{ t('community.qa.uncollapseAction') }}
        </DkButton>
      </div>

      <DkSkeleton v-if="directLoading && !directAnswer" class="dk-inspected-box" variant="detail" :lines="3" />
      <div v-else-if="directAnswer" class="dk-inspected-box">
        <DkTonalRow>
          <span>{{ directAnswer.answerId }} (UID #{{ directAnswer.authorUid }})</span>
          <DkBadge :tone="directAnswer.collapsed ? 'danger' : 'success'" size="sm">
            {{ directAnswer.collapsed ? t('community.qa.stateCollapsed') : t('community.qa.stateVisible') }}
          </DkBadge>
        </DkTonalRow>
        <p class="dk-pre-wrap">{{ directAnswer.bodyMarkdown }}</p>
      </div>
    </DkElevatedCard>

    <DkDataTable
      :rows="[...(questionsQ.data.value?.items ?? [])]"
      :columns="questionColumns"
      row-key="questionId"
      :failed="questionsQ.isError.value"
      @retry="questionsQ.refetch()"
      :loading="questionsQ.isFetching.value"
      :stale="questionsQ.isPlaceholderData.value"
      :active-key="selectedQuestion?.questionId ?? null"
      :page="qPage"
      :page-size="qPageSize"
      :max-height="280"
      :page-meta="
        questionsQ.data.value
          ? {
            page: questionsQ.data.value.page,
            pageSize: questionsQ.data.value.pageSize,
            total: questionsQ.data.value.total,
            hasMore: questionsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.qa.emptyQuestionsTitle')"
      :row-action-label="t('community.common.review')"
      @row-click="q => { selectedQuestion = q; aPage = 1 }"
      @update:page="p => { qPage = p }"
      @update:page-size="s => { qPageSize = s; qPage = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          :show-search="false"
          :loading="questionsQ.isFetching.value"
          :refresh-label="t('community.common.refresh')"
          @refresh="questionsQ.refetch()"
        >
          <span class="dk-section-label">{{ t('community.qa.browseQuestionsHint') }}</span>
        </DkFilterBar>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'resolved' ? 'success' : 'info'" size="sm">{{ row.status }}</DkBadge>
      </template>
      <template #cell-createdAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
      </template>
    </DkDataTable>

    <template v-if="selectedQuestion">
      <div class="dk-answers-header">
        <h3 class="dk-card-heading">{{ t('community.qa.answersForQuestion', { title: selectedQuestion.title }) }}</h3>
        <DkButton variant="text" size="sm" icon="refresh" :loading="answersQ.isFetching.value" @click="answersQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
      </div>

      <DkDataTable
        :rows="[...(answersQ.data.value?.items ?? [])]"
        :columns="answerColumns"
        row-key="answerId"
        :failed="answersQ.isError.value"
        @retry="answersQ.refetch()"
        :loading="answersQ.isFetching.value"
        :stale="answersQ.isPlaceholderData.value"
        :page="aPage"
        :page-size="aPageSize"
        :page-meta="
          answersQ.data.value
            ? {
              page: answersQ.data.value.page,
              pageSize: answersQ.data.value.pageSize,
              total: answersQ.data.value.total,
              hasMore: answersQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.qa.emptyAnswersTitle')"
        @update:page="p => { aPage = p }"
        @update:page-size="s => { aPageSize = s; aPage = 1 }"
      >
        <template #cell-authorUid="{ row }">
          <DkButton
            variant="text"
            size="sm"
            @click.stop="navigateToEntity({ kind: 'account', uid: row.authorUid })"
          >
            #{{ row.authorUid }}
          </DkButton>
        </template>

        <template #cell-body="{ row }">
          <span class="dk-truncate">{{ row.bodyMarkdown }}</span>
        </template>

        <template #cell-netVotes="{ row }">
          <span class="dk-tabular">{{ row.netVotes }}</span>
        </template>

        <template #cell-collapsed="{ row }">
          <DkBadge :tone="row.collapsed ? 'danger' : 'success'" size="sm">
            {{ row.collapsed ? t('community.qa.stateCollapsed') : t('community.qa.stateVisible') }}
          </DkBadge>
        </template>

        <template #cell-actions="{ row }">
          <div v-if="canModerate" class="dk-row-actions" @click.stop>
            <DkButton
              v-if="!row.collapsed"
              variant="danger"
              size="sm"
              icon="eye-off"
              :loading="actionPending"
              @click="openCollapseDialog(row)"
            >
              {{ t('community.qa.collapseAction') }}
            </DkButton>
            <DkButton
              v-else
              variant="tonal"
              size="sm"
              icon="eye"
              :loading="actionPending"
              @click="uncollapseRow(row)"
            >
              {{ t('community.qa.uncollapseAction') }}
            </DkButton>
          </div>
        </template>
      </DkDataTable>
    </template>

    <DkDialog v-model:open="collapseDialogOpen" :title="t('community.qa.collapseDialogTitle')" :description="collapseTargetId" size="sm">
      <DkField
        v-model="collapseReasonInput"
        type="textarea"
        :rows="3"
        :label="t('community.qa.collapseReasonLabel')"
        :placeholder="t('community.qa.collapseReasonPlaceholder')"
        :maxlength="200"
      />
      <template #footer>
        <DkButton variant="text" @click="collapseDialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="danger" icon="eye-off" :loading="actionPending" @click="submitCollapse">
          {{ t('community.qa.collapseAction') }}
        </DkButton>
      </template>
    </DkDialog>
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-progress-card {
  position: relative;
  overflow: hidden;
}

.dk-card-heading {
  margin: 0 0 6px;
  font-size: 14px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 12px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-section-label {
  font-size: 13px;
  font-weight: 500;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-direct-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 10px;
}

.dk-direct-actions {
  margin-top: 12px;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-inspected-box {
  margin-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-pre-wrap {
  margin: 0;
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
  font-size: 13px;
  line-height: 1.55;
  white-space: pre-wrap;
}

.dk-answers-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-truncate {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
