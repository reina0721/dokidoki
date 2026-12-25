<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkFilterBar,
  DkIconButton,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkTabs,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type { CocreateDebate, CocreateForm, CocreatePoll } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canModerate = computed(() => can({ allOf: ['admin.moderation.cases.review'] }))

const subTab = ref<'polls' | 'debates' | 'forms'>('polls')
const subTabs = computed<DkTabItem[]>(() => [
  { id: 'polls', label: t('community.cocreate.tabPolls'), icon: 'list-checks', badge: pollsQ.data.value?.total },
  { id: 'debates', label: t('community.cocreate.tabDebates'), icon: 'scale', badge: debatesQ.data.value?.total },
  { id: 'forms', label: t('community.cocreate.tabForms'), icon: 'file-text', badge: formsQ.data.value?.total },
])

// --- Polls ---
const pollState = reactive({
  q: '',
  status: 'all' as 'all' | 'open' | 'closed',
  page: 1,
  pageSize: 20,
})
const pollsQ = useQuery({
  queryKey: computed(() => ['community', 'cocreate', 'polls', pollState.q, pollState.status, pollState.page, pollState.pageSize]),
  enabled: () => subTab.value === 'polls',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminCocreatePolls({
    q: pollState.q.trim() || undefined,
    status: pollState.status,
    page: pollState.page,
    pageSize: pollState.pageSize,
  }, signal),
})

// --- Debates ---
const debateState = reactive({
  q: '',
  status: 'all' as 'all' | 'open' | 'closed' | 'settled',
  page: 1,
  pageSize: 20,
})
const debatesQ = useQuery({
  queryKey: computed(() => ['community', 'cocreate', 'debates', debateState.q, debateState.status, debateState.page, debateState.pageSize]),
  enabled: () => subTab.value === 'debates',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminCocreateDebates({
    q: debateState.q.trim() || undefined,
    status: debateState.status,
    page: debateState.page,
    pageSize: debateState.pageSize,
  }, signal),
})

// --- Forms ---
const formState = reactive({
  q: '',
  status: 'all' as 'all' | 'open' | 'closed',
  page: 1,
  pageSize: 20,
})
const formsQ = useQuery({
  queryKey: computed(() => ['community', 'cocreate', 'forms', formState.q, formState.status, formState.page, formState.pageSize]),
  enabled: () => subTab.value === 'forms',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listAdminCocreateForms({
    q: formState.q.trim() || undefined,
    status: formState.status,
    page: formState.page,
    pageSize: formState.pageSize,
  }, signal),
})

const openCloseOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'open', label: te(null, 'open') },
  { value: 'closed', label: te(null, 'closed') },
])

const debateStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('community.common.all') },
  { value: 'open', label: te(null, 'open') },
  { value: 'closed', label: te(null, 'closed') },
  { value: 'settled', label: te(null, 'settled') },
])

const pollColumns = computed<DkTableColumn<CocreatePoll>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'creatorUid', label: t('community.common.author'), width: '105px' },
  { key: 'votes', label: t('community.cocreate.colVotes'), width: '120px', align: 'right' },
  { key: 'status', label: t('community.common.status'), width: '100px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '130px', align: 'right' },
])

const debateColumns = computed<DkTableColumn<CocreateDebate>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'creatorUid', label: t('community.common.author'), width: '105px' },
  { key: 'stances', label: t('community.cocreate.colStances'), width: '180px' },
  { key: 'status', label: t('community.common.status'), width: '100px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '130px', align: 'right' },
])

const formColumns = computed<DkTableColumn<CocreateForm>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '220px' },
  { key: 'ownerUid', label: t('community.common.author'), width: '105px' },
  { key: 'kind', label: t('community.cocreate.colFormKind'), width: '140px' },
  { key: 'submissions', label: t('community.cocreate.colSubmissions'), width: '110px', align: 'right' },
  { key: 'status', label: t('community.common.status'), width: '100px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '130px', align: 'right' },
])

// --- Detail Inspection Drawer ---
const drawerOpen = ref(false)
const inspectedPoll = ref<CocreatePoll | null>(null)
const inspectedDebate = ref<CocreateDebate | null>(null)
const inspectedForm = ref<CocreateForm | null>(null)

function inspectPoll(item: CocreatePoll) {
  inspectedPoll.value = item
  inspectedDebate.value = null
  inspectedForm.value = null
  drawerOpen.value = true
}

function inspectDebate(item: CocreateDebate) {
  inspectedPoll.value = null
  inspectedDebate.value = item
  inspectedForm.value = null
  drawerOpen.value = true
}

function inspectForm(item: CocreateForm) {
  inspectedPoll.value = null
  inspectedDebate.value = null
  inspectedForm.value = item
  drawerOpen.value = true
}

// --- Cascade Delete Confirmation ---
const deleteOpen = ref(false)
const deleting = ref(false)
const deleteTarget = ref<{ kind: 'poll' | 'debate' | 'form'; id: string; title: string } | null>(null)

function promptDelete(kind: 'poll' | 'debate' | 'form', id: string, title: string) {
  deleteTarget.value = { kind, id, title }
  deleteOpen.value = true
}

async function confirmDelete() {
  const target = deleteTarget.value
  if (!target) return
  deleting.value = true
  try {
    if (target.kind === 'poll') {
      await api.deleteAdminCocreatePoll(target.id)
      if (inspectedPoll.value?.pollId === target.id) drawerOpen.value = false
      await pollsQ.refetch()
    } else if (target.kind === 'debate') {
      await api.deleteAdminCocreateDebate(target.id)
      if (inspectedDebate.value?.debateId === target.id) drawerOpen.value = false
      await debatesQ.refetch()
    } else {
      await api.deleteAdminCocreateForm(target.id)
      if (inspectedForm.value?.formId === target.id) drawerOpen.value = false
      await formsQ.refetch()
    }
    toast.success(t('community.cocreate.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('community.cocreate.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkTabs v-model="subTab" :items="subTabs" :label="t('community.content.tabs.cocreate')" />

    <!-- Polls -->
    <DkDataTable
      v-if="subTab === 'polls'"
      :rows="pollsQ.data.value?.items ?? []"
      :columns="pollColumns"
      row-key="pollId"
      :failed="pollsQ.isError.value"
      :loading="pollsQ.isFetching.value"
      :stale="pollsQ.isPlaceholderData.value"
      :page="pollState.page"
      :page-size="pollState.pageSize"
      :page-meta="pollsQ.data.value ? { page: pollsQ.data.value.page, pageSize: pollsQ.data.value.pageSize, total: pollsQ.data.value.total, hasMore: pollsQ.data.value.hasMore } : null"
      :empty-title="t('community.cocreate.emptyPolls')"
      :row-action-label="t('community.common.review')"
      @retry="pollsQ.refetch()"
      @row-click="inspectPoll"
      @update:page="p => { pollState.page = p }"
      @update:page-size="s => { pollState.pageSize = s; pollState.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="pollState.q"
          :search-placeholder="t('community.cocreate.searchPlaceholder')"
          :show-reset="Boolean(pollState.q || pollState.status !== 'all')"
          :loading="pollsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { pollState.q = ''; pollState.status = 'all'; pollState.page = 1 }"
          @refresh="pollsQ.refetch()"
        >
          <DkSelect
            v-model="pollState.status"
            :label="t('community.common.status')"
            :options="openCloseOptions"
            @update:model-value="pollState.page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.description || row.pollId" />
      </template>
      <template #cell-creatorUid="{ row }">
        <DkButton variant="text" size="sm" @click.stop="navigateToEntity({ kind: 'account', uid: row.creatorUid })">
          #{{ row.creatorUid }}
        </DkButton>
      </template>
      <template #cell-votes="{ row }">
        <DkText variant="body" tabular>{{ formatNumber(row.totalVotes) }} ({{ formatNumber(row.totalVoters) }})</DkText>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'open' ? 'success' : 'neutral'" size="sm">{{ te(null, row.status) }}</DkBadge>
      </template>
      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>
      <template #cell-actions="{ row }">
        <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="eye" @click="inspectPoll(row)">
            {{ t('community.common.review') }}
          </DkButton>
          <DkIconButton
            v-if="canModerate"
            icon="trash"
            :label="t('community.common.delete')"
            @click="promptDelete('poll', row.pollId, row.title)"
          />
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Debates -->
    <DkDataTable
      v-else-if="subTab === 'debates'"
      :rows="debatesQ.data.value?.items ?? []"
      :columns="debateColumns"
      row-key="debateId"
      :failed="debatesQ.isError.value"
      :loading="debatesQ.isFetching.value"
      :stale="debatesQ.isPlaceholderData.value"
      :page="debateState.page"
      :page-size="debateState.pageSize"
      :page-meta="debatesQ.data.value ? { page: debatesQ.data.value.page, pageSize: debatesQ.data.value.pageSize, total: debatesQ.data.value.total, hasMore: debatesQ.data.value.hasMore } : null"
      :empty-title="t('community.cocreate.emptyDebates')"
      :row-action-label="t('community.common.review')"
      @retry="debatesQ.refetch()"
      @row-click="inspectDebate"
      @update:page="p => { debateState.page = p }"
      @update:page-size="s => { debateState.pageSize = s; debateState.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="debateState.q"
          :search-placeholder="t('community.cocreate.searchPlaceholder')"
          :show-reset="Boolean(debateState.q || debateState.status !== 'all')"
          :loading="debatesQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { debateState.q = ''; debateState.status = 'all'; debateState.page = 1 }"
          @refresh="debatesQ.refetch()"
        >
          <DkSelect
            v-model="debateState.status"
            :label="t('community.common.status')"
            :options="debateStatusOptions"
            @update:model-value="debateState.page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.description || row.debateId" />
      </template>
      <template #cell-creatorUid="{ row }">
        <DkButton variant="text" size="sm" @click.stop="navigateToEntity({ kind: 'account', uid: row.creatorUid })">
          #{{ row.creatorUid }}
        </DkButton>
      </template>
      <template #cell-stances="{ row }">
        <DkText variant="caption" tabular>{{ row.redLabel }} ({{ row.redCount }}) vs {{ row.blueLabel }} ({{ row.blueCount }})</DkText>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'open' ? 'success' : row.status === 'settled' ? 'info' : 'neutral'" size="sm">
          {{ te(null, row.status) }}
        </DkBadge>
      </template>
      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>
      <template #cell-actions="{ row }">
        <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="eye" @click="inspectDebate(row)">
            {{ t('community.common.review') }}
          </DkButton>
          <DkIconButton
            v-if="canModerate"
            icon="trash"
            :label="t('community.common.delete')"
            @click="promptDelete('debate', row.debateId, row.title)"
          />
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Forms -->
    <DkDataTable
      v-else
      :rows="formsQ.data.value?.items ?? []"
      :columns="formColumns"
      row-key="formId"
      :failed="formsQ.isError.value"
      :loading="formsQ.isFetching.value"
      :stale="formsQ.isPlaceholderData.value"
      :page="formState.page"
      :page-size="formState.pageSize"
      :page-meta="formsQ.data.value ? { page: formsQ.data.value.page, pageSize: formsQ.data.value.pageSize, total: formsQ.data.value.total, hasMore: formsQ.data.value.hasMore } : null"
      :empty-title="t('community.cocreate.emptyForms')"
      :row-action-label="t('community.common.review')"
      @retry="formsQ.refetch()"
      @row-click="inspectForm"
      @update:page="p => { formState.page = p }"
      @update:page-size="s => { formState.pageSize = s; formState.page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="formState.q"
          :search-placeholder="t('community.cocreate.searchPlaceholder')"
          :show-reset="Boolean(formState.q || formState.status !== 'all')"
          :loading="formsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { formState.q = ''; formState.status = 'all'; formState.page = 1 }"
          @refresh="formsQ.refetch()"
        >
          <DkSelect
            v-model="formState.status"
            :label="t('community.common.status')"
            :options="openCloseOptions"
            @update:model-value="formState.page = 1"
          />
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.description || row.formId" />
      </template>
      <template #cell-ownerUid="{ row }">
        <DkButton variant="text" size="sm" @click.stop="navigateToEntity({ kind: 'account', uid: row.ownerUid })">
          #{{ row.ownerUid }}
        </DkButton>
      </template>
      <template #cell-kind="{ row }">
        <DkBadge tone="info" size="sm">{{ te(null, row.kind) }}</DkBadge>
      </template>
      <template #cell-submissions="{ row }">
        <DkText variant="body" tabular>{{ formatNumber(row.submissionCount) }}</DkText>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'open' ? 'success' : 'neutral'" size="sm">{{ te(null, row.status) }}</DkBadge>
      </template>
      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>
      <template #cell-actions="{ row }">
        <DkStack direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="eye" @click="inspectForm(row)">
            {{ t('community.common.review') }}
          </DkButton>
          <DkIconButton
            v-if="canModerate"
            icon="trash"
            :label="t('community.common.delete')"
            @click="promptDelete('form', row.formId, row.title)"
          />
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Co-Create Inspection Drawer -->
    <DkDrawer
      v-model:open="drawerOpen"
      :title="inspectedPoll?.title || inspectedDebate?.title || inspectedForm?.title || t('community.content.tabs.cocreate')"
      :subtitle="inspectedPoll?.pollId || inspectedDebate?.debateId || inspectedForm?.formId"
      width="lg"
    >
      <DkStack v-if="inspectedPoll" gap="md">
        <DkSection surface="low">
          <DkKeyValue
            :items="[
              { key: 'mode', label: t('community.cocreate.selectionMode'), value: te(null, inspectedPoll.selectionMode) },
              { key: 'votes', label: t('community.cocreate.colVotes'), value: `${inspectedPoll.totalVotes} / ${inspectedPoll.totalVoters}`, tabular: true },
              { key: 'status', label: t('community.common.status'), value: te(null, inspectedPoll.status) },
            ]"
          />
        </DkSection>
        <DkSection :title="t('community.cocreate.optionsHeading')">
          <DkStack gap="xs">
            <DkTonalRow v-for="opt in inspectedPoll.options" :key="opt.optionId">
              <DkText variant="body">{{ opt.text }}</DkText>
              <DkText variant="caption" tone="muted" tabular>{{ formatNumber(opt.voteCount) }}</DkText>
            </DkTonalRow>
          </DkStack>
        </DkSection>
      </DkStack>

      <DkStack v-else-if="inspectedDebate" gap="md">
        <DkSection surface="low">
          <DkKeyValue
            :items="[
              { key: 'red', label: inspectedDebate.redLabel, value: inspectedDebate.redCount, tabular: true },
              { key: 'blue', label: inspectedDebate.blueLabel, value: inspectedDebate.blueCount, tabular: true },
              { key: 'status', label: t('community.common.status'), value: te(null, inspectedDebate.status) },
            ]"
          />
        </DkSection>
        <DkSection v-if="inspectedDebate.description" :title="t('community.common.description')">
          <DkText as="p" variant="body">{{ inspectedDebate.description }}</DkText>
        </DkSection>
      </DkStack>

      <DkStack v-else-if="inspectedForm" gap="md">
        <DkSection surface="low">
          <DkKeyValue
            :items="[
              { key: 'kind', label: t('community.cocreate.colFormKind'), value: te(null, inspectedForm.kind) },
              { key: 'submissions', label: t('community.cocreate.colSubmissions'), value: inspectedForm.submissionCount, tabular: true },
              { key: 'quota', label: t('community.cocreate.quotaLabel'), value: `${inspectedForm.registeredCount} / ${inspectedForm.maxQuota}`, tabular: true },
            ]"
          />
        </DkSection>
        <DkSection :title="t('community.cocreate.questionsHeading')">
          <DkStack gap="xs">
            <DkTonalRow v-for="q in inspectedForm.questions" :key="q.questionId">
              <DkText variant="body">{{ q.label }}</DkText>
              <DkBadge tone="neutral" size="sm">{{ te(null, q.type) }}</DkBadge>
            </DkTonalRow>
          </DkStack>
        </DkSection>
      </DkStack>

      <template v-if="canModerate" #footer>
        <DkButton
          variant="danger"
          icon="trash"
          @click="
            inspectedPoll
              ? promptDelete('poll', inspectedPoll.pollId, inspectedPoll.title)
              : inspectedDebate
                ? promptDelete('debate', inspectedDebate.debateId, inspectedDebate.title)
                : inspectedForm
                  ? promptDelete('form', inspectedForm.formId, inspectedForm.title)
                  : undefined
          "
        >
          {{ t('community.common.delete') }}
        </DkButton>
      </template>
    </DkDrawer>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.cocreate.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.cocreate.deleteImpact', { title: deleteTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>
