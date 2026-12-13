<script setup lang="ts">
import { usePermittedTabs } from '@dokidoki/platform-shell'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkIcon,
  DkSelect,
  DkStageTransition,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, reactive, ref } from 'vue'
import UserGovernancePanel from '../../components/UserGovernancePanel.vue'
import {
  MODERATION_REASON_CATEGORIES,
  type ModerationAppeal,
  type ModerationAppealDecision,
  type ModerationAppealStatus,
  type ModerationJuryCasePublic,
  type ModerationReasonCategory,
} from '../../composables/moderationTypes.ts'
import {
  useAppealsQuery,
  useCreateJuryCaseMutation,
  useResolveAppealMutation,
} from '../../composables/useModerationApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()
const { navigateToEntity } = useEntityNavigator()

const { activeTab, allowed } = usePermittedTabs({
  appeals: ['admin.moderation.appeals.review'],
  jury: ['admin.moderation.cases.review'],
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
  governanceUidInput.value = String(uid)
  governanceAccountIdInput.value = accountId ?? ''
  activeGovernanceUid.value = uid
  activeGovernanceAccountId.value = accountId ?? ''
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
// Tab 2: Community Jury Dispatch
// -----------------------------------------------------------------------------
const createJuryMut = useCreateJuryCaseMutation()
const juryForm = reactive({
  caseId: '',
  targetType: 'comment',
  targetId: '',
  reasonCategory: 'other',
  title: '',
  body: '',
  contextText: '',
})

const dispatchedCases = ref<ModerationJuryCasePublic[]>([])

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
    dispatchedCases.value = [created, ...dispatchedCases.value]
    toast.success(t('moderation.jury.dispatchSuccess', { id: created.juryCaseId }))
    juryForm.caseId = ''
    juryForm.targetId = ''
    juryForm.title = ''
    juryForm.body = ''
    juryForm.contextText = ''
  } catch (err) {
    reportApiErrorToast(err, t('moderation.jury.dispatchFailed'))
  }
}

// -----------------------------------------------------------------------------
// Tab 3: User Governance (Capability Restrictions + Credit Score)
// -----------------------------------------------------------------------------
function parseGovernanceUid(input: string) {
  const raw = input.trim()
  const uid = Number(raw)
  return /^\d+$/.test(raw) && Number.isSafeInteger(uid) && uid > 0 ? uid : 0
}

const governanceUidInput = ref(appealTable.filters.uid || '')
const governanceAccountIdInput = ref('')
const inputUid = computed(() => parseGovernanceUid(governanceUidInput.value))
const activeGovernanceUid = ref(inputUid.value)
const activeGovernanceAccountId = ref('')
const showingGovernanceUser = computed(() => inputUid.value > 0 && inputUid.value === activeGovernanceUid.value
  && governanceAccountIdInput.value.trim() === activeGovernanceAccountId.value)

function loadGovernanceUser() {
  const parsed = inputUid.value
  if (!parsed || !allowed('governance')) return
  activeGovernanceUid.value = parsed
  activeGovernanceAccountId.value = governanceAccountIdInput.value.trim()
  appealTable.filters.uid = String(parsed)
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
      <DkTabs v-model="activeTab" :items="tabs" />
    </template>

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: Appeals Queue -->
      <template v-if="activeTab === 'appeals'">
        <DkDataTable
          :rows="[...(appealsQ.data.value?.items ?? [])]"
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

      <!-- Tab 2: Community Jury Dispatch -->
      <div v-else-if="activeTab === 'jury'" class="dk-jury-grid">
        <DkElevatedCard padding="lg">
          <div class="dk-card-heading">
            <DkIcon name="scale" :size="17" />
            <h2>{{ t('moderation.jury.dispatchTitle') }}</h2>
          </div>
          <p class="dk-card-desc">{{ t('moderation.jury.dispatchDesc') }}</p>

          <div class="dk-form-stack">
            <DkField
              v-model="juryForm.caseId"
              :label="t('moderation.jury.caseIdLabel')"
              :placeholder="t('moderation.jury.caseIdPlaceholder')"
            />

            <div class="dk-form-row">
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
            </div>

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
              :rows="4"
              :label="t('moderation.jury.bodyLabel')"
              :placeholder="t('moderation.jury.bodyPlaceholder')"
            />

            <DkField
              v-model="juryForm.contextText"
              type="textarea"
              :rows="3"
              :label="t('moderation.jury.contextLabel')"
              :placeholder="t('moderation.jury.contextPlaceholder')"
            />

            <div class="dk-form-submit">
              <DkButton
                variant="filled"
                icon="scale"
                :loading="createJuryMut.isPending.value"
                @click="submitJuryDispatch"
              >
                {{ t('moderation.jury.dispatchSubmit') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>

        <DkElevatedCard padding="lg">
          <div class="dk-card-heading">
            <DkIcon name="list-checks" :size="17" />
            <h2>{{ t('moderation.jury.recentTitle') }}</h2>
          </div>

          <DkEmptyState
            v-if="dispatchedCases.length === 0"
            icon="scale"
            :title="t('moderation.jury.recentEmptyTitle')"
            :description="t('moderation.jury.recentEmptyDesc')"
          />

          <div v-else class="dk-jury-list">
            <DkTonalRow v-for="jc in dispatchedCases" :key="jc.juryCaseId">
              <div class="dk-jury-item">
                <div class="dk-jury-item-top">
                  <DkBadge tone="primary" size="sm">{{ jc.juryCaseId }}</DkBadge>
                  <DkBadge tone="info" size="sm">{{ jc.targetType }}</DkBadge>
                  <DkBadge tone="warning" size="sm">{{ jc.reasonCategory }}</DkBadge>
                  <span class="dk-tabular dk-muted">{{ formatDateTime(jc.createdAt) }}</span>
                </div>
                <p v-if="jc.scrubbedTitle" class="dk-jury-item-title">{{ jc.scrubbedTitle }}</p>
                <p class="dk-jury-item-body">{{ jc.scrubbedBody }}</p>
                <div class="dk-jury-votes dk-tabular">
                  <span>{{ t('moderation.jury.votesViolation', { count: jc.violationVotes }) }}</span>
                  <span>{{ t('moderation.jury.votesNoViolation', { count: jc.noViolationVotes }) }}</span>
                  <span>{{ t('moderation.jury.votesAbstain', { count: jc.abstainVotes }) }}</span>
                </div>
              </div>
            </DkTonalRow>
          </div>
        </DkElevatedCard>
      </div>

      <!-- Tab 3: User Governance (Capability Restrictions + Credit Score) -->
      <div v-else-if="activeTab === 'governance'" class="dk-gov-wrap">
        <DkElevatedCard padding="md">
          <div class="dk-gov-lookup">
            <div class="dk-gov-lookup-fields">
              <DkField
                v-model="governanceUidInput"
                type="number"
                :min="1" :step="1"
                :error="governanceUidInput && !inputUid ? t('moderation.userGov.invalidUid') : undefined"
                :label="t('moderation.userGov.uidLookupLabel')"
                placeholder="10001"
                @enter="loadGovernanceUser"
              />
              <DkField
                v-model="governanceAccountIdInput"
                :label="t('moderation.userGov.accountIdOptional')"
                :placeholder="t('moderation.userGov.accountIdPlaceholder')"
                @enter="loadGovernanceUser"
              />
            </div>
            <div class="dk-gov-lookup-actions">
              <DkButton variant="filled" icon="search" :disabled="!inputUid" @click="loadGovernanceUser">
                {{ t('moderation.userGov.loadUser') }}
              </DkButton>
              <DkButton
                v-if="showingGovernanceUser"
                variant="tonal"
                icon="user"
                @click="navigateToEntity({ kind: 'account', uid: activeGovernanceUid })"
              >
                {{ t('moderation.userGov.openAccountProfile') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>

        <UserGovernancePanel
          v-if="activeGovernanceUid > 0"
          v-show="showingGovernanceUser"
          :key="`${activeGovernanceUid}/${activeGovernanceAccountId}`"
          :uid="activeGovernanceUid"
          :account-id="activeGovernanceAccountId || undefined"
        />
        <DkElevatedCard v-if="!showingGovernanceUser" padding="lg">
          <DkEmptyState
            icon="user-cog"
            :title="t('moderation.userGov.enterUidTitle')"
            :description="t('moderation.userGov.enterUidDesc')"
          />
        </DkElevatedCard>
      </div>
    </DkStageTransition>

    <!-- Appeal Inspection & Resolution Drawer -->
    <DkDrawer
      v-model:open="appealDrawerOpen"
      :title="t('moderation.appeals.drawerTitle')"
      :subtitle="selectedAppeal ? `${selectedAppeal.appealId} · ${selectedAppeal.penaltyId}` : undefined"
      width="lg"
    >
      <div v-if="selectedAppeal" class="dk-drawer-stack">
        <div class="dk-drawer-badges">
          <DkBadge :tone="appealStatusTone(selectedAppeal.status)">
            {{ t(`moderation.appeals.status_${selectedAppeal.status}`) }}
          </DkBadge>
          <DkBadge v-if="selectedAppeal.uid" tone="primary">
            uid:{{ selectedAppeal.uid }}
          </DkBadge>
          <DkButton
            v-if="selectedAppeal.uid && allowed('governance')"
            variant="text"
            size="sm"
            icon="user-cog"
            @click="inspectUserFromAppeal(selectedAppeal.uid, selectedAppeal.accountId)"
          >
            {{ t('moderation.appeals.openUserGovernance') }}
          </DkButton>
        </div>

        <DkElevatedCard padding="md" tone="low">
          <h3 class="dk-subhead">{{ t('moderation.appeals.statementHeading') }}</h3>
          <p class="dk-statement-body">{{ selectedAppeal.statement }}</p>

          <div v-if="selectedAppeal.evidenceAssetKeys.length > 0" class="dk-chip-row">
            <DkBadge
              v-for="asset in selectedAppeal.evidenceAssetKeys"
              :key="asset"
              tone="neutral"
              size="sm"
              icon="image"
            >
              {{ asset }}
            </DkBadge>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-if="selectedAppeal.status === 'pending'" padding="md">
          <h3 class="dk-subhead">{{ t('moderation.appeals.resolveHeading') }}</h3>
          <div class="dk-form-stack">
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
            <div class="dk-form-submit">
              <DkButton
                :variant="appealDecision === 'approve' ? 'filled' : 'danger'"
                icon="check"
                :loading="resolveAppealMut.isPending.value"
                @click="submitResolveAppeal"
              >
                {{ t('moderation.appeals.submitResolution') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>

        <DkElevatedCard v-else padding="md" tone="low">
          <h3 class="dk-subhead">{{ t('moderation.appeals.outcomeHeading') }}</h3>
          <p class="dk-statement-body">{{ selectedAppeal.resolutionNote || '—' }}</p>
          <p class="dk-muted dk-tabular">
            {{ selectedAppeal.reviewerId || '—' }} · {{ formatDateTime(selectedAppeal.reviewedAt) }}
          </p>
        </DkElevatedCard>
      </div>
    </DkDrawer>
  </DkWorkPage>
</template>

<style scoped>

.dk-jury-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  align-items: stretch;
}

.dk-card-heading {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}

.dk-card-heading h2 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 600;
}

.dk-card-desc {
  margin: 0 0 14px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.dk-form-submit {
  display: flex;
  justify-content: flex-end;
}

.dk-jury-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-jury-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
}

.dk-jury-item-top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-jury-item-title {
  margin: 0;
  font-size: 13.5px;
  font-weight: 600;
}

.dk-jury-item-body {
  margin: 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
  white-space: pre-wrap;
}

.dk-jury-votes {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-gov-wrap {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-gov-lookup {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
}

.dk-gov-lookup-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(180px, 240px));
  gap: 10px;
}

.dk-gov-lookup-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-drawer-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-drawer-badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-subhead {
  margin: 0 0 8px;
  font-size: 14px;
  font-weight: 600;
}

.dk-statement-body {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.55;
  white-space: pre-wrap;
}

.dk-chip-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 10px;
}

.dk-muted {
  margin: 6px 0 0;
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

@media (max-width: 960px) {
  .dk-jury-grid,
  .dk-form-row,
  .dk-gov-lookup-fields {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
