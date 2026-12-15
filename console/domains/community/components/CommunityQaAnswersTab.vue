<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkCodeBlock,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkSection,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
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

// Direct Answer Moderation by ID
const directAnswerId = ref('')
const directCollapseReason = ref('')
const directAnswer = ref<QAAnswer | null>(null)
const directLoading = ref(false)
const directLookupFailed = ref(false)

async function lookupAnswer() {
  const id = directAnswerId.value.trim()
  if (!id) return
  directLoading.value = true
  directLookupFailed.value = false
  try {
    directAnswer.value = await api.getAnswerDetail(id)
  } catch (err) {
    directLookupFailed.value = true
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
    directLookupFailed.value = false
    toast.success(t('community.qa.uncollapseSuccess'))
    if (selectedQuestion.value) void answersQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.qa.uncollapseFailed'))
  } finally {
    directLoading.value = false
  }
}

// Question Browser + Answers Queue
const { state: qTableState } = useUrlTableState({
  pageSize: 10,
  filters: {},
})
const qPage = toRef(qTableState, 'page')
const qPageSize = toRef(qTableState, 'pageSize')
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
  <DkStack gap="md">
    <DkSection
      :title="t('community.qa.directCardTitle')"
      :description="t('community.qa.directCardDesc')"
      :busy="directLoading && directAnswer !== null"
    >
      <DkGrid min-item-width="220px" gap="md">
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
      </DkGrid>

      <DkStack direction="row" gap="sm" align="center" wrap>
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
      </DkStack>

      <DkAsyncBoundary
        v-if="directLoading || directLookupFailed || directAnswer !== null"
        :loading="directLoading"
        :failed="directLookupFailed"
        :resolved="directAnswer !== null"
        :has-data="directAnswer !== null"
        :empty="false"
        :show-progress="false"
        skeleton-variant="detail"
        :skeleton-lines="3"
        @retry="lookupAnswer"
      >
        <DkStack v-if="directAnswer" gap="sm">
          <DkTonalRow>
            <DkText variant="body" tabular>{{ directAnswer.answerId }} (UID #{{ directAnswer.authorUid }})</DkText>
            <DkBadge :tone="directAnswer.collapsed ? 'danger' : 'success'" size="sm">
              {{ directAnswer.collapsed ? t('community.qa.stateCollapsed') : t('community.qa.stateVisible') }}
            </DkBadge>
          </DkTonalRow>
          <DkCodeBlock :code="directAnswer.bodyMarkdown" max-height="220px" />
        </DkStack>
      </DkAsyncBoundary>
    </DkSection>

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
      @retry="questionsQ.refetch()"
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
          <DkText variant="label" tone="muted">{{ t('community.qa.browseQuestionsHint') }}</DkText>
        </DkFilterBar>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'resolved' ? 'success' : 'info'" size="sm">{{ te(null, row.status) }}</DkBadge>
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
  </DkStack>
</template>
