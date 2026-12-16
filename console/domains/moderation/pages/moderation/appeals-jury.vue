<script setup lang="ts">
import { usePermittedTabs } from '~/platform/shell'
import { reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkMediaThumb,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkTabs,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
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

const { t, te, formatDateTime } = useConsoleI18n()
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
const previewAssetKey = ref<string | null>(null)
const evidencePreviewOpen = ref(false)
const previewImageFailed = ref(false)

function resolveEvidenceAssetUrl(assetKey: string): string {
  return `/api/v1/media/assets/${encodeURIComponent(assetKey)}`
}

function openEvidencePreview(assetKey: string) {
  previewAssetKey.value = assetKey
  previewImageFailed.value = false
  evidencePreviewOpen.value = true
}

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

      <!-- Tab 2: Community Jury Dispatch -->
      <DkGrid v-else-if="activeTab === 'jury'" :cols="2" gap="lg">
        <DkSection :description="t('moderation.jury.dispatchDesc')" padding="lg">
          <template #header>
            <DkStack direction="row" gap="sm" align="center">
              <DkIcon name="scale" :size="17" />
              <DkText as="h2" variant="section-title">{{ t('moderation.jury.dispatchTitle') }}</DkText>
            </DkStack>
          </template>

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

            <DkStack direction="row" justify="end">
              <DkButton
                variant="filled"
                icon="scale"
                :loading="createJuryMut.isPending.value"
                @click="submitJuryDispatch"
              >
                {{ t('moderation.jury.dispatchSubmit') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>

        <DkSection padding="lg">
          <template #header>
            <DkStack direction="row" gap="sm" align="center">
              <DkIcon name="list-checks" :size="17" />
              <DkText as="h2" variant="section-title">{{ t('moderation.jury.recentTitle') }}</DkText>
            </DkStack>
          </template>

          <DkEmptyState
            v-if="dispatchedCases.length === 0"
            icon="scale"
            :title="t('moderation.jury.recentEmptyTitle')"
            :description="t('moderation.jury.recentEmptyDesc')"
          />

          <DkStack v-else gap="sm">
            <DkTonalRow v-for="jc in dispatchedCases" :key="jc.juryCaseId">
              <DkStack gap="xs">
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkBadge tone="primary" size="sm">{{ jc.juryCaseId }}</DkBadge>
                  <DkBadge tone="info" size="sm">{{ te(null, jc.targetType) }}</DkBadge>
                  <DkBadge tone="warning" size="sm">{{ te(null, jc.reasonCategory) }}</DkBadge>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(jc.createdAt) }}</DkText>
                </DkStack>
                <DkText v-if="jc.scrubbedTitle" as="p" variant="body-strong">{{ jc.scrubbedTitle }}</DkText>
                <DkText as="p" variant="body" class="dk-prewrap">{{ jc.scrubbedBody }}</DkText>
                <DkStack direction="row" gap="md" wrap>
                  <DkText variant="caption" tone="muted" tabular>
                    {{ t('moderation.jury.votesViolation', { count: jc.violationVotes }) }}
                  </DkText>
                  <DkText variant="caption" tone="muted" tabular>
                    {{ t('moderation.jury.votesNoViolation', { count: jc.noViolationVotes }) }}
                  </DkText>
                  <DkText variant="caption" tone="muted" tabular>
                    {{ t('moderation.jury.votesAbstain', { count: jc.abstainVotes }) }}
                  </DkText>
                </DkStack>
              </DkStack>
            </DkTonalRow>
          </DkStack>
        </DkSection>
      </DkGrid>

      <!-- Tab 3: User Governance (Capability Restrictions + Credit Score) -->
      <DkStack v-else-if="activeTab === 'governance'" gap="lg">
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
            <DkStack direction="row" gap="sm" wrap>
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
            </DkStack>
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
      </DkStack>
    </DkStageTransition>

    <!-- Appeal Inspection & Resolution Drawer -->
    <DkDrawer
      v-model:open="appealDrawerOpen"
      :title="t('moderation.appeals.drawerTitle')"
      :subtitle="selectedAppeal ? `${selectedAppeal.appealId} · ${selectedAppeal.penaltyId}` : undefined"
      width="lg"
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
            v-if="selectedAppeal.uid && allowed('governance')"
            variant="text"
            size="sm"
            icon="user-cog"
            @click="inspectUserFromAppeal(selectedAppeal.uid, selectedAppeal.accountId)"
          >
            {{ t('moderation.appeals.openUserGovernance') }}
          </DkButton>
        </DkStack>

        <DkSection :title="t('moderation.appeals.statementHeading')" surface="low">
          <DkText as="p" variant="body" class="dk-prewrap">{{ selectedAppeal.statement }}</DkText>

          <DkStack v-if="selectedAppeal.evidenceAssetKeys.length > 0" gap="xs" class="dk-appeal-evidence-list">
            <DkTonalRow
              v-for="asset in selectedAppeal.evidenceAssetKeys"
              :key="asset"
              padding="sm"
            >
              <div class="dk-appeal-evidence-row">
                <DkStack direction="row" gap="sm" align="center" class="dk-appeal-evidence-meta">
                  <DkMediaThumb
                    :src="resolveEvidenceAssetUrl(asset)"
                    :alt="asset"
                    :width="64"
                    :height="48"
                    rounded="sm"
                  />
                  <DkText variant="mono" class="dk-appeal-evidence-key">{{ asset }}</DkText>
                </DkStack>
                <DkStack direction="row" gap="xs" align="center">
                  <DkButton
                    variant="text"
                    size="sm"
                    icon="eye"
                    @click="openEvidencePreview(asset)"
                  >
                    {{ t('moderation.appeals.previewEvidence') }}
                  </DkButton>
                  <DkButton
                    variant="tonal"
                    size="sm"
                    icon="external-link"
                    :href="resolveEvidenceAssetUrl(asset)"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    {{ t('moderation.appeals.openEvidence') }}
                  </DkButton>
                </DkStack>
              </div>
            </DkTonalRow>
          </DkStack>
        </DkSection>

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

    <!-- Appeal Evidence Lightbox Dialog -->
    <DkDialog
      v-model:open="evidencePreviewOpen"
      :title="t('moderation.appeals.previewEvidence')"
      :description="previewAssetKey ?? undefined"
      size="lg"
    >
      <div v-if="previewAssetKey" class="dk-appeal-evidence-preview">
        <img
          v-if="!previewImageFailed"
          :src="resolveEvidenceAssetUrl(previewAssetKey)"
          :alt="previewAssetKey"
          class="dk-appeal-evidence-img"
          @error="previewImageFailed = true"
        />
        <DkEmptyState
          v-else
          icon="file-text"
          :title="t('moderation.appeals.evidenceNonImageTitle')"
          :description="t('moderation.appeals.evidenceNonImageDesc')"
        />
      </div>
      <template #footer>
        <DkButton variant="text" @click="evidencePreviewOpen = false">
          {{ t('moderation.common.cancel') }}
        </DkButton>
        <DkButton
          v-if="previewAssetKey"
          variant="filled"
          icon="external-link"
          :href="resolveEvidenceAssetUrl(previewAssetKey)"
          target="_blank"
          rel="noopener noreferrer"
        >
          {{ t('moderation.appeals.openEvidence') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkWorkPage>
</template>

<style scoped>
.dk-prewrap {
  white-space: pre-wrap;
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

@media (max-width: 960px) {
  .dk-gov-lookup-fields {
    grid-template-columns: minmax(0, 1fr);
  }
}

.dk-appeal-evidence-list {
  margin-top: 12px;
}

.dk-appeal-evidence-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-appeal-evidence-meta {
  min-width: 0;
  flex: 1 1 220px;
}

.dk-appeal-evidence-key {
  word-break: break-all;
}

.dk-appeal-evidence-preview {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 240px;
  padding: 12px;
  border-radius: var(--dk-radius-md);
  background-color: var(--dk-surface-inset, var(--md-sys-color-surface-container));
}

.dk-appeal-evidence-img {
  max-width: 100%;
  max-height: 62vh;
  object-fit: contain;
  border-radius: var(--dk-radius-sm);
}
</style>
