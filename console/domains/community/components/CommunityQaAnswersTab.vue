<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkIconButton,
  DkSelect,
  DkStack,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, ref, toRef } from 'vue'
import type { QAAnswer, QAQuestionSummary } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.qa.moderate'] }))

// Question Governance Queue (Server-side search + status filter)
const { state: qTableState } = useUrlTableState({
  pageSize: 15,
  filters: {
    status: 'all' as 'all' | 'open' | 'resolved' | 'closed',
  },
})
const qPage = toRef(qTableState, 'page')
const qPageSize = toRef(qTableState, 'pageSize')
const qSearch = toRef(qTableState, 'q')
const qStatus = toRef(qTableState.filters, 'status')

const questionsQ = useQuery({
  queryKey: ['community', 'qa', 'admin-questions', qSearch, qStatus, qPage, qPageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminQaQuestions({
    q: qSearch.value.trim() || undefined,
    status: qStatus.value,
    page: qPage.value,
    pageSize: qPageSize.value,
  }, signal),
})

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'open', label: te(null, 'open') },
  { value: 'resolved', label: te(null, 'resolved') },
  { value: 'closed', label: te(null, 'closed') },
])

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
  { key: 'title', label: t('community.qa.colQuestion'), minWidth: '240px' },
  { key: 'authorUid', label: t('community.common.author'), width: '100px' },
  { key: 'status', label: t('community.common.status'), width: '100px' },
  { key: 'answerCount', label: t('community.qa.colAnswers'), width: '84px', align: 'right' },
  { key: 'bountyCoins', label: t('community.qa.colBounty'), width: '90px', align: 'right' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '130px', align: 'right' },
])

const answerColumns = computed<DkTableColumn<QAAnswer>[]>(() => [
  { key: 'authorUid', label: t('community.common.author'), width: '100px' },
  { key: 'body', label: t('community.qa.colAnswerBody'), minWidth: '260px' },
  { key: 'netVotes', label: t('community.qa.colVotes'), width: '90px', align: 'right' },
  { key: 'collapsed', label: t('community.qa.colCollapseState'), width: '120px' },
  { key: 'actions', label: t('community.common.actions'), width: '180px', align: 'right' },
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
    await api.collapseAnswer(collapseTargetId.value, {
      reason: collapseReasonInput.value.trim() || undefined,
    })
    toast.success(t('community.qa.collapseSuccess'))
    collapseDialogOpen.value = false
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

// Delete Question / Answer Danger Dialogs
const deleteQuestionOpen = ref(false)
const deleteQuestionTarget = ref<QAQuestionSummary | null>(null)
const deletingQuestion = ref(false)

function promptDeleteQuestion(q: QAQuestionSummary) {
  deleteQuestionTarget.value = q
  deleteQuestionOpen.value = true
}

async function confirmDeleteQuestion() {
  if (!deleteQuestionTarget.value) return
  deletingQuestion.value = true
  try {
    await api.deleteQaQuestion(deleteQuestionTarget.value.questionId)
    toast.success(t('community.qa.deleteQuestionSuccess'))
    if (selectedQuestion.value?.questionId === deleteQuestionTarget.value.questionId) {
      selectedQuestion.value = null
    }
    deleteQuestionOpen.value = false
    deleteQuestionTarget.value = null
    await questionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.deleteQuestionFailed'))
  } finally {
    deletingQuestion.value = false
  }
}

const deleteAnswerOpen = ref(false)
const deleteAnswerTarget = ref<QAAnswer | null>(null)
const deletingAnswer = ref(false)

function promptDeleteAnswer(ans: QAAnswer) {
  deleteAnswerTarget.value = ans
  deleteAnswerOpen.value = true
}

async function confirmDeleteAnswer() {
  if (!deleteAnswerTarget.value) return
  deletingAnswer.value = true
  try {
    await api.deleteQaAnswer(deleteAnswerTarget.value.answerId)
    toast.success(t('community.qa.deleteAnswerSuccess'))
    deleteAnswerOpen.value = false
    deleteAnswerTarget.value = null
    await Promise.all([answersQ.refetch(), questionsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.deleteAnswerFailed'))
  } finally {
    deletingAnswer.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="questionsQ.data.value?.items ?? []"
      :columns="questionColumns"
      row-key="questionId"
      :failed="questionsQ.isError.value"
      :loading="questionsQ.isFetching.value"
      :stale="questionsQ.isPlaceholderData.value"
      :active-key="selectedQuestion?.questionId ?? null"
      :page="qPage"
      :page-size="qPageSize"
      :max-height="340"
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
      @retry="questionsQ.refetch()"
      @row-click="q => { selectedQuestion = q; aPage = 1 }"
      @update:page="p => { qPage = p }"
      @update:page-size="s => { qPageSize = s; qPage = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="qSearch"
          :search-placeholder="t('community.qa.searchPlaceholder')"
          :show-reset="Boolean(qSearch || qStatus !== 'all')"
          :loading="questionsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { qSearch = ''; qStatus = 'all'; qPage = 1 }"
          @refresh="questionsQ.refetch()"
        >
          <DkSelect
            v-model="qStatus"
            :label="t('community.common.status')"
            :options="statusOptions"
            @update:model-value="qPage = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.questionId" />
      </template>

      <template #cell-authorUid="{ row }">
        <DkButton
          variant="text"
          size="sm"
          @click.stop="navigateToEntity({ kind: 'account', uid: row.authorUid })"
        >
          #{{ row.authorUid }}
        </DkButton>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'resolved' ? 'success' : row.status === 'closed' ? 'neutral' : 'info'" size="sm">
          {{ te(null, row.status) }}
        </DkBadge>
      </template>

      <template #cell-answerCount="{ row }">
        <DkText variant="body" tabular>{{ row.answerCount }}</DkText>
      </template>

      <template #cell-bountyCoins="{ row }">
        <DkText variant="body" tabular>{{ row.bountyCoins }}</DkText>
      </template>

      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="eye" @click="selectedQuestion = row; aPage = 1">
            {{ t('community.common.review') }}
          </DkButton>
          <DkIconButton
            v-if="canModerate"
            icon="trash"
            :label="t('community.common.delete')"
            @click="promptDeleteQuestion(row)"
          />
        </DkStack>
      </template>
    </DkDataTable>

    <DkStack v-if="selectedQuestion" gap="sm">
      <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
        <DkText as="h3" variant="card-title">{{ t('community.qa.answersForQuestion', { title: selectedQuestion.title }) }}</DkText>
        <DkButton variant="text" size="sm" icon="refresh" :loading="answersQ.isFetching.value" @click="answersQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
      </DkStack>

      <DkDataTable
        :rows="answersQ.data.value?.items ?? []"
        :columns="answerColumns"
        row-key="answerId"
        :failed="answersQ.isError.value"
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
        @retry="answersQ.refetch()"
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
          <DkText variant="body" truncate>{{ row.bodyMarkdown }}</DkText>
        </template>

        <template #cell-netVotes="{ row }">
          <DkText variant="body" tabular>{{ row.netVotes }}</DkText>
        </template>

        <template #cell-collapsed="{ row }">
          <DkBadge :tone="row.collapsed ? 'danger' : 'success'" size="sm">
            {{ row.collapsed ? t('community.qa.stateCollapsed') : t('community.qa.stateVisible') }}
          </DkBadge>
        </template>

        <template #cell-actions="{ row }">
          <DkStack v-if="canModerate" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton
              v-if="!row.collapsed"
              variant="tonal"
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
            <DkIconButton
              icon="trash"
              :label="t('community.common.delete')"
              @click="promptDeleteAnswer(row)"
            />
          </DkStack>
        </template>
      </DkDataTable>
    </DkStack>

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

    <DkConfirmDangerDialog
      v-model:open="deleteQuestionOpen"
      :title="t('community.qa.deleteQuestionTitle')"
      :impact-summary="
        deleteQuestionTarget
          ? t('community.qa.deleteQuestionImpact', {
            title: deleteQuestionTarget.title,
            bounty: String(deleteQuestionTarget.bountyCoins),
          })
          : undefined
      "
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deletingQuestion"
      @confirm="confirmDeleteQuestion"
    />

    <DkConfirmDangerDialog
      v-model:open="deleteAnswerOpen"
      :title="t('community.qa.deleteAnswerTitle')"
      :impact-summary="deleteAnswerTarget ? t('community.qa.deleteAnswerImpact', { id: deleteAnswerTarget.answerId }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deletingAnswer"
      @confirm="confirmDeleteAnswer"
    />
  </DkStack>
</template>
