<script setup lang="ts">
import { usePermittedTabs, useEntityNavigator } from '~/platform/shell'
import { AdminAssetPreview, AdminUserPicker, reportApiErrorToast, useUrlTableState, type PickedAdminUser } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkCellMeta,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkKeyValue,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkTabs,
  DkText,
  sanitizePreviewHtml,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { computed, reactive, ref } from 'vue'
import UserGovernancePanel from '../../components/UserGovernancePanel.vue'
import {
  buildSafeSnapshotHtml,
  MODERATION_REASON_CATEGORIES,
  type ModerationAppeal,
  type ModerationAppealDecision,
  type ModerationAppealStatus,
  type ModerationCommunityNote,
  type ModerationCommunityNoteStatus,
  type ModerationJuryCaseAdmin,
  type ModerationJuryCaseStatus,
  type ModerationJuryVerdict,
  type ModerationReasonCategory,
} from '../../composables/moderationTypes.ts'
import {
  useAppealsQuery,
  useCommunityNotesQuery,
  useCreateJuryCaseMutation,
  useJuryCasesQuery,
  useOverrideCommunityNoteMutation,
  useOverrideJuryCaseMutation,
  useResolveAppealMutation,
} from '../../composables/useModerationApi.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const toast = useToast()
const { navigateToEntity } = useEntityNavigator()

const { activeTab, allowed } = usePermittedTabs({
  appeals: ['admin.moderation.appeals.review'],
  jury: ['admin.moderation.cases.review'],
  notes: ['admin.moderation.cases.review'],
  governance: ['admin.moderation.users.restrict'],
})

// -----------------------------------------------------------------------------
// Tab 1: Appeals Review
// -----------------------------------------------------------------------------
const { state: appealTable, hasActiveFilters, reset: resetAppeals } = useUrlTableState({
  pageSize: 20,
  filters: {
    status: 'pending',
    uid: '',
  },
})

const appealsQ = useAppealsQuery(() => ({
  status: appealTable.filters.status as 'all' | ModerationAppealStatus | '',
  page: appealTable.page,
  pageSize: appealTable.pageSize,
}), () => activeTab.value === 'appeals')

const resolveAppealMut = useResolveAppealMutation()

const selectedAppeal = ref<ModerationAppeal | null>(null)
const appealDrawerOpen = ref(false)
const appealDecision = ref('approve')
const appealResolutionNote = ref('')

const sanitizedAppealSnapshotHtml = computed(() =>
  buildSafeSnapshotHtml(selectedAppeal.value?.caseSnapshot?.body, sanitizePreviewHtml),
)

function openAppealDrawer(row: ModerationAppeal) {
  selectedAppeal.value = row
  appealDecision.value = 'approve'
  appealResolutionNote.value = ''
  appealDrawerOpen.value = true
}

async function submitResolveAppeal() {
  if (!selectedAppeal.value) return
  try {
    const updated = await resolveAppealMut.mutateAsync({
      appealId: selectedAppeal.value.appealId,
      payload: {
        decision: appealDecision.value as ModerationAppealDecision,
        resolutionNote: appealResolutionNote.value.trim() || undefined,
      },
    })
    selectedAppeal.value = updated
    toast.success(t('moderation.appeals.resolveSuccess'))
  } catch (err) {
    reportApiErrorToast(err, t('moderation.appeals.resolveFailed'))
  }
}

function inspectUserFromAppeal(uid?: number, accountId?: string) {
  if (!allowed('governance') || !uid || !Number.isSafeInteger(uid) || uid <= 0) return
  activeGovernanceUid.value = uid
  activeGovernanceAccountId.value = accountId ?? ''
  activeGovernanceRoles.value = []
  pickedGovernanceUser.value = null
  appealTable.filters.uid = String(uid)
  appealDrawerOpen.value = false
  activeTab.value = 'governance'
}

const appealStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'pending', label: t('moderation.appeals.statusPending') },
  { value: 'approved', label: t('moderation.appeals.statusApproved') },
  { value: 'rejected', label: t('moderation.appeals.statusRejected') },
])

const appealDecisionOptions = computed<DkSelectOption[]>(() => [
  { value: 'approve', label: t('moderation.appeals.decisionApprove') },
  { value: 'reject', label: t('moderation.appeals.decisionReject') },
])

const appealColumns = computed<DkTableColumn<ModerationAppeal>[]>(() => [
  { key: 'appealId', label: t('moderation.appeals.colAppealId'), width: '150px' },
  { key: 'penaltyId', label: t('moderation.appeals.colPenaltyId'), width: '150px' },
  { key: 'uid', label: t('moderation.appeals.colUser'), width: '110px' },
  { key: 'statement', label: t('moderation.appeals.colStatement'), minWidth: '220px' },
  { key: 'status', label: t('moderation.appeals.colStatus'), width: '115px' },
  { key: 'createdAt', label: t('moderation.appeals.colCreatedAt'), width: '160px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '120px', align: 'right' },
])

function appealStatusTone(status: ModerationAppealStatus): 'warning' | 'success' | 'danger' {
  if (status === 'approved') return 'success'
  if (status === 'rejected') return 'danger'
  return 'warning'
}

// -----------------------------------------------------------------------------
// Tab 2: Persistent Community Jury Queue + Manual Dispatch + Admin Override
// -----------------------------------------------------------------------------
const juryState = reactive({
  status: 'all' as 'all' | ModerationJuryCaseStatus,
  page: 1,
  pageSize: 20,
})
const juryCasesQ = useJuryCasesQuery(() => ({
  status: juryState.status,
  page: juryState.page,
  pageSize: juryState.pageSize,
}), () => activeTab.value === 'jury')

const createJuryMut = useCreateJuryCaseMutation()
const overrideJuryMut = useOverrideJuryCaseMutation()

const dispatchDialogOpen = ref(false)
const juryForm = reactive({
  caseId: '',
  targetType: 'comment',
  targetId: '',
  reasonCategory: 'other',
  title: '',
  body: '',
  contextText: '',
})

const overrideJuryOpen = ref(false)
const overrideJuryTarget = ref<ModerationJuryCaseAdmin | null>(null)
const overrideJuryVerdict = ref<ModerationJuryVerdict>('violation')
const overrideJuryNote = ref('')

const juryStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'open', label: t('moderation.status.open') },
  { value: 'settled', label: t('moderation.jury.statusSettled') },
])

const juryVerdictOptions = computed<DkSelectOption[]>(() => [
  { value: 'violation', label: t('moderation.jury.verdict_violation') },
  { value: 'no_violation', label: t('moderation.jury.verdict_no_violation') },
  { value: 'inconclusive', label: t('moderation.jury.verdict_inconclusive') },
])

const reasonCategoryOptions = computed<DkSelectOption[]>(() =>
  MODERATION_REASON_CATEGORIES.map(r => ({
    value: r,
    label: t(`moderation.reasonCategory.${r}`),
  })),
)

const juryTargetTypeOptions = computed<DkSelectOption[]>(() => [
  { value: 'comment', label: t('moderation.jury.targetComment') },
  { value: 'danmaku', label: t('moderation.jury.targetDanmaku') },
  { value: 'post', label: t('moderation.jury.targetPost') },
  { value: 'moment', label: t('moderation.jury.targetMoment') },
])

const juryColumns = computed<DkTableColumn<ModerationJuryCaseAdmin>[]>(() => [
  { key: 'content', label: t('moderation.jury.colContent'), minWidth: '240px' },
  { key: 'target', label: t('moderation.jury.targetTypeLabel'), width: '140px' },
  { key: 'votes', label: t('moderation.jury.colVotes'), width: '210px' },
  { key: 'status', label: t('moderation.appeals.colStatus'), width: '130px' },
  { key: 'createdAt', label: t('moderation.appeals.colCreatedAt'), width: '155px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '130px', align: 'right' },
])

async function submitJuryDispatch() {
  if (!juryForm.caseId.trim() && (!juryForm.targetId.trim() || !juryForm.body.trim())) {
    toast.warning(t('moderation.jury.validationRequired'))
    return
  }
  try {
    const created = await createJuryMut.mutateAsync({
      caseId: juryForm.caseId.trim() || undefined,
      targetType: juryForm.targetType || undefined,
      targetId: juryForm.targetId.trim() || undefined,
      title: juryForm.title.trim() || undefined,
      body: juryForm.body.trim() || undefined,
      contextText: juryForm.contextText.trim() || undefined,
      reasonCategory: juryForm.reasonCategory as ModerationReasonCategory,
    })
    toast.success(t('moderation.jury.dispatchSuccess', { id: created.juryCaseId }))
    dispatchDialogOpen.value = false
    juryForm.caseId = ''
    juryForm.targetId = ''
    juryForm.title = ''
    juryForm.body = ''
    juryForm.contextText = ''
  } catch (err) {
    reportApiErrorToast(err, t('moderation.jury.dispatchFailed'))
  }
}

function openOverrideJury(row: ModerationJuryCaseAdmin) {
  overrideJuryTarget.value = row
  overrideJuryVerdict.value = row.finalVerdict ?? 'violation'
  overrideJuryNote.value = ''
  overrideJuryOpen.value = true
}

async function submitOverrideJury() {
  if (!overrideJuryTarget.value) return
  try {
    await overrideJuryMut.mutateAsync({
      juryCaseId: overrideJuryTarget.value.juryCaseId,
      payload: {
        verdict: overrideJuryVerdict.value,
        note: overrideJuryNote.value.trim() || undefined,
      },
    })
    toast.success(t('moderation.jury.overrideSuccess'))
    overrideJuryOpen.value = false
    overrideJuryTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.jury.overrideFailed'))
  }
}

// -----------------------------------------------------------------------------
// Tab 3: Community Notes Governance
// -----------------------------------------------------------------------------
const notesState = reactive({
  status: 'all' as 'all' | ModerationCommunityNoteStatus,
  q: '',
  page: 1,
  pageSize: 20,
})
const notesQ = useCommunityNotesQuery(() => ({
  status: notesState.status,
  q: notesState.q,
  page: notesState.page,
  pageSize: notesState.pageSize,
}), () => activeTab.value === 'notes')

const overrideNoteMut = useOverrideCommunityNoteMutation()
const overrideNoteOpen = ref(false)
const overrideNoteTarget = ref<ModerationCommunityNote | null>(null)
const overrideNoteStatus = ref<ModerationCommunityNoteStatus>('helpful')
const overrideNoteReason = ref('')

const noteStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('moderation.common.allStatuses') },
  { value: 'needs_more_ratings', label: t('moderation.notes.status_needs_more_ratings') },
  { value: 'helpful', label: t('moderation.notes.status_helpful') },
  { value: 'not_helpful', label: t('moderation.notes.status_not_helpful') },
])

const noteOverrideOptions = computed<DkSelectOption[]>(() => [
  { value: 'helpful', label: t('moderation.notes.status_helpful') },
  { value: 'not_helpful', label: t('moderation.notes.status_not_helpful') },
  { value: 'needs_more_ratings', label: t('moderation.notes.status_needs_more_ratings') },
])

const noteColumns = computed<DkTableColumn<ModerationCommunityNote>[]>(() => [
  { key: 'summary', label: t('moderation.notes.colSummary'), minWidth: '260px' },
  { key: 'target', label: t('moderation.notes.colTarget'), width: '150px' },
  { key: 'ratings', label: t('moderation.notes.colRatings'), width: '160px' },
  { key: 'status', label: t('moderation.appeals.colStatus'), width: '140px' },
  { key: 'createdAt', label: t('moderation.appeals.colCreatedAt'), width: '155px' },
  { key: 'actions', label: t('moderation.common.actions'), width: '130px', align: 'right' },
])

function noteStatusTone(status: ModerationCommunityNoteStatus): 'success' | 'danger' | 'warning' {
  if (status === 'helpful') return 'success'
  if (status === 'not_helpful') return 'danger'
  return 'warning'
}

function openOverrideNote(note: ModerationCommunityNote) {
  overrideNoteTarget.value = note
  overrideNoteStatus.value = note.status
  overrideNoteReason.value = ''
  overrideNoteOpen.value = true
}

async function submitOverrideNote() {
  if (!overrideNoteTarget.value) return
  try {
    await overrideNoteMut.mutateAsync({
      noteId: overrideNoteTarget.value.noteId,
      payload: {
        status: overrideNoteStatus.value,
        reason: overrideNoteReason.value.trim() || undefined,
      },
    })
    toast.success(t('moderation.notes.overrideSuccess'))
    overrideNoteOpen.value = false
    overrideNoteTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.notes.overrideFailed'))
  }
}

// -----------------------------------------------------------------------------
// Tab 4: User Governance (AdminUserPicker + Live Credit & Restrictions)
// -----------------------------------------------------------------------------
function parseInitialUid(raw: string): number | null {
  const uid = Number(raw.trim())
  return /^\d+$/.test(raw.trim()) && Number.isSafeInteger(uid) && uid > 0 ? uid : null
}

const activeGovernanceUid = ref<number | null>(parseInitialUid(appealTable.filters.uid || ''))
const activeGovernanceAccountId = ref('')
const activeGovernanceRoles = ref<readonly string[]>([])
const pickedGovernanceUser = ref<PickedAdminUser | null>(null)

function onGovernanceUserPicked(user: PickedAdminUser | null) {
  pickedGovernanceUser.value = user
  if (user) {
    activeGovernanceUid.value = user.uid
    activeGovernanceAccountId.value = user.accountId
    activeGovernanceRoles.value = user.roles ?? []
    appealTable.filters.uid = String(user.uid)
  } else {
    activeGovernanceUid.value = null
    activeGovernanceAccountId.value = ''
    activeGovernanceRoles.value = []
    appealTable.filters.uid = ''
  }
}

const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'appeals',
    label: t('moderation.appeals.tabAppeals'),
    icon: 'file-text',
    badge: appealsQ.data.value?.total,
  },
  {
    id: 'jury',
    label: t('moderation.appeals.tabJury'),
    icon: 'scale',
    badge: juryCasesQ.data.value?.total,
  },
  {
    id: 'notes',
    label: t('moderation.notes.tabNotes'),
    icon: 'message-square',
    badge: notesQ.data.value?.total,
  },
  {
    id: 'governance',
    label: t('moderation.appeals.tabGovernance'),
    icon: 'user-cog',
  },
].filter(tab => allowed(tab.id)))
</script>

<template>
  <DkWorkPage class="dk-aj-page" :title="t('moderation.appeals.title')" :description="t('moderation.appeals.subtitle')">
    <template #actions>
      <DkTabs v-model="activeTab" :items="tabs" :label="t('moderation.appeals.title')" />
    </template>

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: Appeals Queue -->
      <template v-if="activeTab === 'appeals'">
        <DkDataTable
          :rows="appealsQ.data.value?.items ?? []"
          :columns="appealColumns"
          row-key="appealId"
          :failed="appealsQ.isError.value"
          @retry="appealsQ.refetch()"
          :loading="appealsQ.isFetching.value"
          :stale="appealsQ.isPlaceholderData.value"
          :page-meta="appealsQ.data.value ? {
            page: appealsQ.data.value.page,
            pageSize: appealsQ.data.value.pageSize,
            total: appealsQ.data.value.total,
            hasMore: appealsQ.data.value.hasMore,
          } : null"
          :page="appealTable.page"
          :page-size="appealTable.pageSize"
          :empty-title="t('moderation.appeals.emptyTitle')"
          :empty-description="t('moderation.appeals.emptyDesc')"
          :row-action-label="t('moderation.common.inspect')"
          @row-click="openAppealDrawer"
          @update:page="p => { appealTable.page = p }"
          @update:page-size="s => { appealTable.pageSize = s; appealTable.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="hasActiveFilters"
              :loading="appealsQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="resetAppeals"
              @refresh="appealsQ.refetch()"
            >
              <DkSelect
                v-model="appealTable.filters.status"
                :options="appealStatusOptions"
                @update:model-value="appealTable.page = 1"
              />
            </DkFilterBar>
          </template>
          <template #cell-uid="{ row }">
            <span class="dk-tabular">{{ row.uid ? `uid:${row.uid}` : '—' }}</span>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="appealStatusTone(row.status)" size="sm">
              {{ t(`moderation.appeals.status_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton variant="tonal" size="sm" icon="eye" @click.stop="openAppealDrawer(row)">
              {{ t('moderation.common.inspect') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- Tab 2: Persistent Community Jury Queue -->
      <template v-else-if="activeTab === 'jury'">
        <DkDataTable
          :rows="juryCasesQ.data.value?.items ?? []"
          :columns="juryColumns"
          row-key="juryCaseId"
          :failed="juryCasesQ.isError.value"
          @retry="juryCasesQ.refetch()"
          :loading="juryCasesQ.isFetching.value"
          :stale="juryCasesQ.isPlaceholderData.value"
          :page-meta="juryCasesQ.data.value ? {
            page: juryCasesQ.data.value.page,
            pageSize: juryCasesQ.data.value.pageSize,
            total: juryCasesQ.data.value.total,
            hasMore: juryCasesQ.data.value.hasMore,
          } : null"
          :page="juryState.page"
          :page-size="juryState.pageSize"
          :empty-title="t('moderation.jury.recentEmptyTitle')"
          :empty-description="t('moderation.jury.recentEmptyDesc')"
          :row-action-label="t('moderation.jury.overrideBtn')"
          @row-click="openOverrideJury"
          @update:page="p => { juryState.page = p }"
          @update:page-size="s => { juryState.pageSize = s; juryState.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="juryState.status !== 'all'"
              :loading="juryCasesQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="() => { juryState.status = 'all'; juryState.page = 1 }"
              @refresh="juryCasesQ.refetch()"
            >
              <DkSelect
                v-model="juryState.status"
                :options="juryStatusOptions"
                @update:model-value="juryState.page = 1"
              />
              <template #actions>
                <DkButton variant="filled" size="sm" icon="scale" @click="dispatchDialogOpen = true">
                  {{ t('moderation.jury.dispatchSubmit') }}
                </DkButton>
              </template>
            </DkFilterBar>
          </template>

          <template #cell-content="{ row }">
            <DkCellMeta
              :primary="row.scrubbedTitle || row.juryCaseId"
              :secondary="row.scrubbedBody"
            />
          </template>
          <template #cell-target="{ row }">
            <DkStack gap="xs">
              <DkBadge tone="info" size="sm">{{ te(null, row.targetType) }}</DkBadge>
              <DkBadge tone="warning" size="sm">{{ te(null, row.reasonCategory) }}</DkBadge>
            </DkStack>
          </template>
          <template #cell-votes="{ row }">
            <DkStack direction="row" gap="xs" wrap>
              <DkBadge tone="danger" size="sm">{{ t('moderation.jury.votesViolation', { count: row.violationVotes }) }}</DkBadge>
              <DkBadge tone="success" size="sm">{{ t('moderation.jury.votesNoViolation', { count: row.noViolationVotes }) }}</DkBadge>
              <DkBadge tone="neutral" size="sm">{{ t('moderation.jury.votesAbstain', { count: row.abstainVotes }) }}</DkBadge>
            </DkStack>
          </template>
          <template #cell-status="{ row }">
            <DkStack gap="xs">
              <DkBadge :tone="row.status === 'settled' ? 'success' : 'warning'" size="sm">
                {{ row.status === 'settled' ? t('moderation.jury.statusSettled') : t('moderation.status.open') }}
              </DkBadge>
              <DkBadge v-if="row.finalVerdict" tone="primary" size="sm">
                {{ t(`moderation.jury.verdict_${row.finalVerdict}`) }}
              </DkBadge>
            </DkStack>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton variant="tonal" size="sm" icon="gavel" @click.stop="openOverrideJury(row)">
              {{ t('moderation.jury.overrideBtn') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- Tab 3: Community Notes Governance -->
      <template v-else-if="activeTab === 'notes'">
        <DkDataTable
          :rows="notesQ.data.value?.items ?? []"
          :columns="noteColumns"
          row-key="noteId"
          :failed="notesQ.isError.value"
          @retry="notesQ.refetch()"
          :loading="notesQ.isFetching.value"
          :stale="notesQ.isPlaceholderData.value"
          :page-meta="notesQ.data.value ? {
            page: notesQ.data.value.page,
            pageSize: notesQ.data.value.pageSize,
            total: notesQ.data.value.total,
            hasMore: notesQ.data.value.hasMore,
          } : null"
          :page="notesState.page"
          :page-size="notesState.pageSize"
          :empty-title="t('moderation.notes.emptyTitle')"
          :empty-description="t('moderation.notes.emptyDesc')"
          :row-action-label="t('moderation.notes.overrideBtn')"
          @row-click="openOverrideNote"
          @update:page="p => { notesState.page = p }"
          @update:page-size="s => { notesState.pageSize = s; notesState.page = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="notesState.q"
              :search-placeholder="t('moderation.notes.searchPlaceholder')"
              :show-reset="Boolean(notesState.q || notesState.status !== 'all')"
              :loading="notesQ.isFetching.value"
              :reset-label="t('moderation.common.reset')"
              :refresh-label="t('moderation.common.refresh')"
              @reset="() => { notesState.q = ''; notesState.status = 'all'; notesState.page = 1 }"
              @refresh="notesQ.refetch()"
            >
              <DkSelect
                v-model="notesState.status"
                :options="noteStatusOptions"
                @update:model-value="notesState.page = 1"
              />
            </DkFilterBar>
          </template>

          <template #cell-summary="{ row }">
            <DkCellMeta :primary="row.summary" :secondary="te(null, row.classification)" />
          </template>
          <template #cell-target="{ row }">
            <DkText variant="mono">{{ row.targetType }}:{{ row.targetRef }}</DkText>
          </template>
          <template #cell-ratings="{ row }">
            <DkText variant="caption" tone="muted" tabular>
              {{ row.helpfulCount }} / {{ row.totalRaters }} ({{ Math.round(row.totalHelpfulRatio * 100) }}%)
            </DkText>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="noteStatusTone(row.status)" size="sm">
              {{ t(`moderation.notes.status_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
          <template #cell-actions="{ row }">
            <DkButton variant="tonal" size="sm" icon="sliders" @click.stop="openOverrideNote(row)">
              {{ t('moderation.notes.overrideBtn') }}
            </DkButton>
          </template>
        </DkDataTable>
      </template>

      <!-- Tab 4: User Governance (AdminUserPicker + Live Credit & Restrictions) -->
      <DkStack v-else-if="activeTab === 'governance'" gap="lg">
        <DkElevatedCard padding="md">
          <DkStack direction="row" gap="md" align="end" justify="between" wrap>
            <div class="dk-gov-picker">
              <AdminUserPicker
                :model-value="activeGovernanceUid"
                :selected-user="pickedGovernanceUser"
                :label="t('moderation.userGov.uidLookupLabel')"
                @select="onGovernanceUserPicked"
              />
            </div>
            <DkButton
              v-if="activeGovernanceUid && activeGovernanceUid > 0"
              variant="tonal"
              icon="user"
              @click="navigateToEntity({ kind: 'account', uid: activeGovernanceUid })"
            >
              {{ t('moderation.userGov.openAccountProfile') }}
            </DkButton>
          </DkStack>
        </DkElevatedCard>

        <UserGovernancePanel
          v-if="activeGovernanceUid && activeGovernanceUid > 0"
          :key="`${activeGovernanceUid}/${activeGovernanceAccountId}`"
          :uid="activeGovernanceUid"
          :account-id="activeGovernanceAccountId || undefined"
          :roles="activeGovernanceRoles"
        />
        <DkElevatedCard v-else padding="lg">
          <DkEmptyState
            icon="user-cog"
            :title="t('moderation.userGov.enterUidTitle')"
            :description="t('moderation.userGov.enterUidDesc')"
          />
        </DkElevatedCard>
      </DkStack>
    </DkStageTransition>

    <!-- Appeal Inspection & Resolution Drawer (Full Context: Original Penalty + Frozen Snapshot vs Appellant Statement) -->
    <DkDrawer
      v-model:open="appealDrawerOpen"
      :title="t('moderation.appeals.drawerTitle')"
      :subtitle="selectedAppeal ? `${selectedAppeal.appealId} · ${selectedAppeal.penaltyId}` : undefined"
      width="xl"
    >
      <DkStack v-if="selectedAppeal" gap="md">
        <DkStack direction="row" gap="sm" align="center" wrap>
          <DkBadge :tone="appealStatusTone(selectedAppeal.status)">
            {{ t(`moderation.appeals.status_${selectedAppeal.status}`) }}
          </DkBadge>
          <DkBadge v-if="selectedAppeal.uid" tone="primary">
            uid:{{ selectedAppeal.uid }}
          </DkBadge>
          <DkButton
            v-if="selectedAppeal.caseId"
            variant="text"
            size="sm"
            icon="shield-check"
            @click="navigateToEntity({ kind: 'moderation_case', caseId: selectedAppeal.caseId })"
          >
            {{ t('moderation.appeals.openOriginalCase') }}
          </DkButton>
          <DkButton
            v-if="selectedAppeal.uid && allowed('governance')"
            variant="text"
            size="sm"
            icon="user-cog"
            @click="inspectUserFromAppeal(selectedAppeal.uid, selectedAppeal.accountId)"
          >
            {{ t('moderation.appeals.openUserGovernance') }}
          </DkButton>
        </DkStack>

        <DkGrid :cols="2" gap="md">
          <!-- Original Penalty & Frozen Violation Snapshot -->
          <DkSection :title="t('moderation.appeals.originalViolationHeading')" surface="low">
            <DkStack gap="sm">
              <DkKeyValue
                v-if="selectedAppeal.penalty"
                :items="[
                  { key: 'reason', label: t('moderation.userGov.reasonLabel'), value: selectedAppeal.penalty.reason },
                  ...(selectedAppeal.penalty.violationClause ? [{ key: 'clause', label: t('moderation.userGov.clauseLabel'), value: selectedAppeal.penalty.violationClause }] : []),
                  ...(selectedAppeal.penalty.capability ? [{ key: 'cap', label: t('moderation.userGov.capabilityLabel'), value: t(`moderation.capabilities.${selectedAppeal.penalty.capability}`) }] : []),
                  ...(selectedAppeal.penalty.creditDelta ? [{ key: 'delta', label: t('moderation.userGov.creditDeltaLabel'), value: String(selectedAppeal.penalty.creditDelta), tabular: true }] : []),
                ]"
              />
              <DkText v-if="selectedAppeal.caseSnapshot?.title" variant="body-strong">
                {{ selectedAppeal.caseSnapshot.title }}
              </DkText>
              <!-- eslint-disable-next-line vue/no-v-html -->
              <div v-if="sanitizedAppealSnapshotHtml" class="dk-snapshot-box" v-html="sanitizedAppealSnapshotHtml" />
              <AdminAssetPreview
                v-if="(selectedAppeal.caseSnapshot?.mediaKeys ?? []).length > 0"
                :assets="selectedAppeal.caseSnapshot!.mediaKeys"
                :thumb-width="96"
                :thumb-height="72"
              />
              <DkText
                v-if="!selectedAppeal.penalty && !selectedAppeal.caseSnapshot"
                variant="caption"
                tone="muted"
              >
                {{ t('moderation.appeals.noOriginalContext') }}
              </DkText>
            </DkStack>
          </DkSection>

          <!-- Appellant Statement & Evidence Gallery -->
          <DkSection :title="t('moderation.appeals.statementHeading')" surface="low">
            <DkStack gap="md">
              <DkText as="p" variant="body" class="dk-prewrap">{{ selectedAppeal.statement }}</DkText>
              <AdminAssetPreview
                v-if="selectedAppeal.evidenceAssetKeys.length > 0"
                :assets="selectedAppeal.evidenceAssetKeys"
                :thumb-width="112"
                :thumb-height="84"
              />
            </DkStack>
          </DkSection>
        </DkGrid>

        <DkSection v-if="selectedAppeal.status === 'pending'" :title="t('moderation.appeals.resolveHeading')">
          <DkStack gap="md">
            <DkSelect
              v-model="appealDecision"
              :label="t('moderation.appeals.decisionLabel')"
              :options="appealDecisionOptions"
            />
            <DkField
              v-model="appealResolutionNote"
              type="textarea"
              :rows="3"
              :label="t('moderation.appeals.resolutionNoteLabel')"
              :placeholder="t('moderation.appeals.resolutionNotePlaceholder')"
            />
            <DkStack direction="row" justify="end">
              <DkButton
                :variant="appealDecision === 'approve' ? 'filled' : 'danger'"
                icon="check"
                :loading="resolveAppealMut.isPending.value"
                @click="submitResolveAppeal"
              >
                {{ t('moderation.appeals.submitResolution') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>

        <DkSection v-else :title="t('moderation.appeals.outcomeHeading')" surface="low">
          <DkText as="p" variant="body" class="dk-prewrap">{{ selectedAppeal.resolutionNote || '—' }}</DkText>
          <DkText as="p" variant="caption" tone="muted" tabular>
            {{ selectedAppeal.reviewerId || '—' }} · {{ formatDateTime(selectedAppeal.reviewedAt) }}
          </DkText>
        </DkSection>
      </DkStack>
    </DkDrawer>

    <!-- Manual Jury Dispatch Dialog -->
    <DkDialog
      v-model:open="dispatchDialogOpen"
      :title="t('moderation.jury.dispatchTitle')"
      :description="t('moderation.jury.dispatchDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="juryForm.caseId"
          :label="t('moderation.jury.caseIdLabel')"
          :placeholder="t('moderation.jury.caseIdPlaceholder')"
        />
        <DkGrid :cols="2" gap="sm">
          <DkSelect
            v-model="juryForm.targetType"
            :label="t('moderation.jury.targetTypeLabel')"
            :options="juryTargetTypeOptions"
          />
          <DkField
            v-model="juryForm.targetId"
            :label="t('moderation.jury.targetIdLabel')"
            :placeholder="t('moderation.jury.targetIdPlaceholder')"
          />
        </DkGrid>
        <DkSelect
          v-model="juryForm.reasonCategory"
          :label="t('moderation.jury.reasonCategoryLabel')"
          :options="reasonCategoryOptions"
        />
        <DkField
          v-model="juryForm.title"
          :label="t('moderation.jury.titleLabel')"
          :placeholder="t('moderation.jury.titlePlaceholder')"
        />
        <DkField
          v-model="juryForm.body"
          type="textarea"
          :rows="3"
          :label="t('moderation.jury.bodyLabel')"
          :placeholder="t('moderation.jury.bodyPlaceholder')"
        />
        <DkField
          v-model="juryForm.contextText"
          type="textarea"
          :rows="2"
          :label="t('moderation.jury.contextLabel')"
          :placeholder="t('moderation.jury.contextPlaceholder')"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="dispatchDialogOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="scale" :loading="createJuryMut.isPending.value" @click="submitJuryDispatch">
          {{ t('moderation.jury.dispatchSubmit') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Admin Override Jury Verdict Dialog -->
    <DkDialog
      v-model:open="overrideJuryOpen"
      :title="t('moderation.jury.overrideDialogTitle')"
      :description="overrideJuryTarget?.juryCaseId"
      size="sm"
    >
      <DkStack gap="md">
        <DkText v-if="overrideJuryTarget" variant="body" class="dk-prewrap">
          {{ overrideJuryTarget.scrubbedBody }}
        </DkText>
        <DkSelect
          v-model="overrideJuryVerdict"
          :label="t('moderation.jury.verdictLabel')"
          :options="juryVerdictOptions"
        />
        <DkField
          v-model="overrideJuryNote"
          type="textarea"
          :rows="2"
          :label="t('moderation.appeals.resolutionNoteLabel')"
          :placeholder="t('moderation.appeals.resolutionNotePlaceholder')"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="overrideJuryOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="overrideJuryMut.isPending.value" @click="submitOverrideJury">
          {{ t('moderation.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Admin Override Community Note Status Dialog -->
    <DkDialog
      v-model:open="overrideNoteOpen"
      :title="t('moderation.notes.overrideDialogTitle')"
      :description="overrideNoteTarget?.noteId"
      size="sm"
    >
      <DkStack gap="md">
        <DkText v-if="overrideNoteTarget" variant="body" class="dk-prewrap">
          {{ overrideNoteTarget.summary }}
        </DkText>
        <DkSelect
          v-model="overrideNoteStatus"
          :label="t('moderation.appeals.colStatus')"
          :options="noteOverrideOptions"
        />
        <DkField
          v-model="overrideNoteReason"
          type="textarea"
          :rows="2"
          :label="t('moderation.userGov.reasonLabel')"
          :placeholder="t('moderation.appeals.resolutionNotePlaceholder')"
        />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="overrideNoteOpen = false">{{ t('moderation.common.cancel') }}</DkButton>
        <DkButton variant="filled" :loading="overrideNoteMut.isPending.value" @click="submitOverrideNote">
          {{ t('moderation.common.save') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkWorkPage>
</template>

<style scoped>
.dk-prewrap {
  white-space: pre-wrap;
}

.dk-gov-picker {
  flex: 1 1 320px;
  max-width: 480px;
}

.dk-snapshot-box {
  padding: 10px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  font-size: var(--dk-text-sm);
  line-height: 1.55;
  word-break: break-word;
}
</style>
