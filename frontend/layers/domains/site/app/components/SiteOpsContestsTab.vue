<script setup lang="ts">
import type { NormalizedPage } from '@dokidoki/contracts'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkSelect,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type {
  ContestStatus,
  SiteOperationsContest,
  SiteOperationsContestEntry,
  SiteOperationsContestReward,
  SiteOperationsRewardTier,
  SiteOperationsSyncContestCandidateInput,
} from '../types/site.ts'

const { t, formatNumber, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const page = ref(1)
const pageSize = ref(20)
const filterStatus = ref('')

const contestsQ = useQuery({
  queryKey: ['site', 'ops', 'contests', page, pageSize, filterStatus],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listContests({ status: filterStatus.value || undefined, page: page.value, pageSize: pageSize.value }, signal),
})

const statusFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: 'draft', value: 'draft' },
  { label: 'open', value: 'open' },
  { label: 'judging', value: 'judging' },
  { label: 'settled', value: 'settled' },
  { label: 'archived', value: 'archived' },
])

const statusFormOptions: readonly DkSelectOption[] = [
  { label: 'draft', value: 'draft' },
  { label: 'open', value: 'open' },
  { label: 'judging', value: 'judging' },
  { label: 'settled', value: 'settled' },
  { label: 'archived', value: 'archived' },
]

const contestColumns = computed<DkTableColumn<SiteOperationsContest>[]>(() => [
  { key: 'title', label: t('site.ops.contests.colTitle'), minWidth: '180px' },
  { key: 'slug', label: t('site.ops.contests.colSlug'), width: '130px' },
  { key: 'status', label: t('site.ops.contests.colStatus'), width: '110px' },
  { key: 'entryCount', label: t('site.ops.contests.colEntries'), width: '90px', align: 'right' },
  { key: 'prizePoolCoins', label: t('site.ops.contests.colPrizePool'), width: '110px', align: 'right' },
  { key: 'actions', label: t('site.common.actions'), width: '210px', align: 'right' },
])

// Create / Edit Contest Dialog
const editorOpen = ref(false)
const editingId = ref<string | null>(null)
const savingContest = ref(false)
const contestForm = reactive({
  slug: '',
  title: '',
  description: '',
  coverUrl: '',
  tagNames: '',
  status: 'draft' as ContestStatus,
  judgeWeightPercent: '50',
  prizePoolCoins: '0',
  rewardTiers: [] as SiteOperationsRewardTier[],
})

function openCreateContest() {
  editingId.value = null
  contestForm.slug = ''
  contestForm.title = ''
  contestForm.description = ''
  contestForm.coverUrl = ''
  contestForm.tagNames = ''
  contestForm.status = 'draft'
  contestForm.judgeWeightPercent = '50'
  contestForm.prizePoolCoins = '1000'
  contestForm.rewardTiers = [{ rankFrom: 1, rankTo: 1, coins: 1000 }]
  editorOpen.value = true
}

function openEditContest(c: SiteOperationsContest) {
  editingId.value = c.id
  contestForm.slug = c.slug
  contestForm.title = c.title
  contestForm.description = c.description
  contestForm.coverUrl = c.coverUrl ?? ''
  contestForm.tagNames = (c.tagNames ?? []).join(', ')
  contestForm.status = c.status
  contestForm.judgeWeightPercent = String(c.judgeWeightPercent)
  contestForm.prizePoolCoins = String(c.prizePoolCoins)
  contestForm.rewardTiers = (c.rewardTiers ?? []).map(tier => ({ ...tier }))
  editorOpen.value = true
}

const validTiers = computed(() => {
  const sorted = contestForm.rewardTiers.toSorted((a, b) => a.rankFrom - b.rankFrom)
  return sorted.every((tier, i) => Number.isSafeInteger(tier.rankFrom) && Number.isSafeInteger(tier.rankTo)
    && Number.isSafeInteger(tier.coins) && tier.rankFrom > (sorted[i - 1]?.rankTo ?? 0)
    && tier.rankTo >= tier.rankFrom && tier.coins >= 0)
})
function addTier() {
  const rank = Math.max(0, ...contestForm.rewardTiers.map(tier => tier.rankTo)) + 1
  contestForm.rewardTiers.push({ rankFrom: rank, rankTo: rank, coins: 0 })
}
async function saveContest() {
  if (!contestForm.title.trim() || !validTiers.value) return
  savingContest.value = true
  try {
    const rewardTiers = contestForm.rewardTiers
    const tagNames = contestForm.tagNames
      .split(',')
      .map(s => s.trim())
      .filter(Boolean)
    const judgeWeightPercent = Math.max(0, Math.min(100, Number.parseInt(contestForm.judgeWeightPercent, 10) || 0))
    const prizePoolCoins = Math.max(0, Number.parseInt(contestForm.prizePoolCoins, 10) || 0)

    if (editingId.value) {
      await api.updateContest(editingId.value, {
        title: contestForm.title.trim(),
        description: contestForm.description.trim() || undefined,
        coverUrl: contestForm.coverUrl.trim() || undefined,
        tagNames,
        status: contestForm.status,
        judgeWeightPercent,
        prizePoolCoins,
        rewardTiers,
      })
      toast.success(t('site.ops.contests.updateSuccess'))
    } else {
      await api.createContest({
        slug: contestForm.slug.trim(),
        title: contestForm.title.trim(),
        description: contestForm.description.trim() || undefined,
        coverUrl: contestForm.coverUrl.trim() || undefined,
        tagNames,
        status: contestForm.status,
        judgeWeightPercent,
        prizePoolCoins,
        rewardTiers,
      })
      toast.success(t('site.ops.contests.createSuccess'))
    }
    editorOpen.value = false
    await contestsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.contests.saveFailed'))
  } finally {
    savingContest.value = false
  }
}

// Selected Contest Workspace Drawer (Entries, Sync, Score, Settle, Rewards)
const selectedContest = ref<SiteOperationsContest | null>(null)
const workspaceDrawerOpen = ref(false)
const entryPage = ref(1)

const entriesQ = useQuery<NormalizedPage<SiteOperationsContestEntry>>({
  queryKey: ['site', 'ops', 'contest-entries', () => selectedContest.value?.id ?? '', entryPage],
  enabled: () => Boolean(selectedContest.value?.id) && workspaceDrawerOpen.value,
  placeholderData: (prev, prevQuery) =>
    prevQuery?.queryKey[3] === (selectedContest.value?.id ?? '') ? prev : undefined,
  queryFn: ({ signal }) =>
    api.listContestEntries(selectedContest.value!.id, { page: entryPage.value, pageSize: 20 }, signal),
})

const rewardsQ = useQuery({
  queryKey: ['site', 'ops', 'contest-rewards', () => selectedContest.value?.id ?? ''],
  enabled: () => Boolean(selectedContest.value?.id) && workspaceDrawerOpen.value,
  queryFn: ({ signal }) => api.listContestRewards(selectedContest.value!.id, signal),
})

function openWorkspace(c: SiteOperationsContest) {
  selectedContest.value = c
  entryPage.value = 1
  workspaceDrawerOpen.value = true
}

// Sync entries modal
const syncOpen = ref(false)
const syncJson = ref(
  '[\n  { "workType": "video", "workRef": "DK10001", "workTitle": "Sample Entry", "authorAccountId": "00000000-0000-0000-0000-000000000001", "tags": ["spring"], "popularityScore": 100 }\n]',
)
const syncRequireTagMatch = ref(false)
const syncUpdatePopularity = ref(true)
const syncingEntries = ref(false)

async function submitSyncEntries() {
  if (!selectedContest.value) return
  syncingEntries.value = true
  try {
    const candidates = JSON.parse(syncJson.value) as SiteOperationsSyncContestCandidateInput[]
    const res = await api.syncContestEntries(selectedContest.value.id, {
      candidates,
      requireTagMatch: syncRequireTagMatch.value,
      updatePopularity: syncUpdatePopularity.value,
    })
    toast.success(
      t('site.ops.contests.syncSuccess', {
        enrolled: res.enrolled,
        updated: res.updated,
        skipped: res.skipped,
      }),
    )
    syncOpen.value = false
    await Promise.all([entriesQ.refetch(), contestsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.contests.syncFailed'))
  } finally {
    syncingEntries.value = false
  }
}

// Score entry modal
const scoreOpen = ref(false)
const scoreEntryTarget = ref<SiteOperationsContestEntry | null>(null)
const scoreJudge = ref('85')
const scorePopularity = ref('')
const scoringEntry = ref(false)

function openScoreEntry(entry: SiteOperationsContestEntry) {
  scoreEntryTarget.value = entry
  scoreJudge.value = String(entry.judgeScore ?? 0)
  scorePopularity.value = String(entry.popularityScore ?? 0)
  scoreOpen.value = true
}

async function submitScoreEntry() {
  if (!selectedContest.value || !scoreEntryTarget.value) return
  scoringEntry.value = true
  try {
    const judgeScore = Number.parseFloat(scoreJudge.value)
    const popularityScore = scorePopularity.value.trim()
      ? Number.parseFloat(scorePopularity.value)
      : undefined
    await api.scoreContestEntry(selectedContest.value.id, scoreEntryTarget.value.id, {
      judgeScore: Number.isFinite(judgeScore) ? judgeScore : 0,
      popularityScore: popularityScore !== undefined && Number.isFinite(popularityScore) ? popularityScore : undefined,
    })
    toast.success(t('site.ops.contests.scoreSuccess'))
    scoreOpen.value = false
    await entriesQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.contests.scoreFailed'))
  } finally {
    scoringEntry.value = false
  }
}

// Settle contest danger dialog
const settleOpen = ref(false)
const settling = ref(false)

async function confirmSettle() {
  if (!selectedContest.value) return
  settling.value = true
  try {
    const res = await api.settleContest(selectedContest.value.id)
    toast.success(
      t('site.ops.contests.settleSuccess', {
        ranked: res.rankedCount,
        coins: res.totalCoinsIssued,
      }),
    )
    settleOpen.value = false
    await Promise.all([entriesQ.refetch(), rewardsQ.refetch(), contestsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.contests.settleFailed'))
  } finally {
    settling.value = false
  }
}

const entryColumns = computed<DkTableColumn<SiteOperationsContestEntry>[]>(() => [
  { key: 'rank', label: '#', width: '60px' },
  { key: 'workRef', label: t('site.ops.contests.colWork'), minWidth: '150px' },
  { key: 'judgeScore', label: t('site.ops.contests.colJudge'), width: '90px', align: 'right' },
  { key: 'finalScore', label: t('site.ops.contests.colFinal'), width: '90px', align: 'right' },
  { key: 'actions', label: t('site.common.actions'), width: '110px', align: 'right' },
])

const rewardColumns = computed<DkTableColumn<SiteOperationsContestReward>[]>(() => [
  { key: 'rank', label: '#', width: '60px' },
  { key: 'uid', label: 'UID', width: '90px' },
  { key: 'coins', label: t('site.ops.contests.colCoins'), width: '90px', align: 'right' },
  { key: 'creditStatus', label: t('site.ops.contests.colStatus'), width: '140px' },
  { key: 'issuedAt', label: t('site.ops.contests.colIssuedAt'), width: '155px' },
])
</script>

<template>
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="[...(contestsQ.data.value?.items ?? [])]"
      :columns="contestColumns"
      row-key="id"
      :loading="contestsQ.isFetching.value"
      :stale="contestsQ.isPlaceholderData.value"
      :failed="contestsQ.isError.value"
      @retry="contestsQ.refetch()"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        contestsQ.data.value
          ? {
            page: contestsQ.data.value.page,
            pageSize: contestsQ.data.value.pageSize,
            total: contestsQ.data.value.total,
            hasMore: contestsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.ops.contests.empty')"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
      :row-action-label="t('site.ops.contests.manageButton')"
      @row-click="openWorkspace"
    >
      <template #toolbar>
        <DkFilterBar
          :show-search="false"
          :show-reset="Boolean(filterStatus)"
          :loading="contestsQ.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="() => { filterStatus = ''; page = 1 }"
          @refresh="contestsQ.refetch()"
        >
          <DkSelect v-model="filterStatus" :label="t('site.ops.contests.colStatus')" :options="statusFilterOptions" />
          <template #actions>
            <DkButton variant="filled" size="sm" icon="plus" @click="openCreateContest">
              {{ t('site.ops.contests.createButton') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>
      <template #cell-slug="{ row }">
        <code class="dk-code-sm">{{ row.slug }}</code>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="row.status === 'open' ? 'success' : row.status === 'settled' ? 'primary' : 'neutral'" size="sm">
          {{ row.status }}
        </DkBadge>
      </template>
      <template #cell-entryCount="{ row }">
        <span class="dk-tabular">{{ formatNumber(row.entryCount) }}</span>
      </template>
      <template #cell-prizePoolCoins="{ row }">
        <span class="dk-tabular">{{ formatNumber(row.prizePoolCoins) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div class="dk-row-actions" @click.stop>
          <DkButton variant="tonal" size="sm" icon="award" @click="openWorkspace(row)">
            {{ t('site.ops.contests.manageButton') }}
          </DkButton>
          <DkButton variant="text" size="sm" icon="sliders" @click="openEditContest(row)">
            {{ t('site.common.edit') }}
          </DkButton>
        </div>
      </template>
    </DkDataTable>

    <!-- Create / Edit Contest Dialog -->
    <DkDialog
      v-model:open="editorOpen"
      :title="editingId ? t('site.ops.contests.editTitle') : t('site.ops.contests.createButton')"
      size="lg"
    >
      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkField
            v-model="contestForm.slug"
            :label="t('site.ops.contests.colSlug')"
            :disabled="Boolean(editingId)"
            placeholder="spring-2026"
            :required="true"
          />
          <DkSelect v-model="contestForm.status" :label="t('site.ops.contests.colStatus')" :options="statusFormOptions" />
        </div>
        <DkField v-model="contestForm.title" :label="t('site.ops.contests.colTitle')" :required="true" />
        <DkField v-model="contestForm.description" type="textarea" :rows="3" :label="t('site.ops.contests.fieldDesc')" />
        <div class="dk-form-row">
          <DkField v-model="contestForm.tagNames" :label="t('site.ops.contests.fieldTags')" placeholder="spring, mad" />
          <DkField v-model="contestForm.judgeWeightPercent" type="number" :label="t('site.ops.contests.fieldJudgeWeight')" />
          <DkField v-model="contestForm.prizePoolCoins" type="number" :label="t('site.ops.contests.colPrizePool')" />
        </div>
        <section class="dk-form-stack">
          <h3>{{ t('site.ops.contests.fieldRewardTiers') }}</h3>
          <div v-for="(tier, index) in contestForm.rewardTiers" :key="index" class="dk-tier">
            <DkField :model-value="tier.rankFrom" type="number" :min="1" :label="t('site.ops.contests.fromRank')" @update:model-value="v => tier.rankFrom = Number(v)" />
            <DkField :model-value="tier.rankTo" type="number" :min="tier.rankFrom" :label="t('site.ops.contests.toRank')" @update:model-value="v => tier.rankTo = Number(v)" />
            <DkField :model-value="tier.coins" type="number" :min="0" :label="t('site.ops.contests.colCoins')" @update:model-value="v => tier.coins = Number(v)" />
            <DkField v-model="tier.title" :label="t('site.ops.contests.colTitle')" />
            <DkField v-model="tier.badgeCode" :label="t('site.ops.contests.badgeCode')" />
            <DkButton variant="text" icon="trash" @click="contestForm.rewardTiers.splice(index, 1)">{{ t('site.common.delete') }}</DkButton>
          </div>
          <p v-if="!validTiers" role="alert">{{ t('site.ops.contests.invalidTiers') }}</p>
          <DkButton variant="tonal" icon="plus" @click="addTier">{{ t('site.ops.contests.addTier') }}</DkButton>
        </section>
      </div>

      <template #footer>
        <DkButton variant="text" @click="editorOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="savingContest"
          :disabled="!validTiers || !contestForm.title.trim() || (!editingId && !contestForm.slug.trim())"
          @click="saveContest"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Contest Judging, Sync & Rewards Drawer -->
    <DkDrawer
      v-model:open="workspaceDrawerOpen"
      :title="selectedContest?.title ?? ''"
      :subtitle="selectedContest ? `${selectedContest.slug} · ${selectedContest.status}` : undefined"
      width="xl"
    >
      <template #header-actions>
        <DkButton variant="tonal" size="sm" icon="upload" @click="syncOpen = true">
          {{ t('site.ops.contests.syncEntriesButton') }}
        </DkButton>
        <DkButton
          variant="danger"
          size="sm"
          icon="award"
          :disabled="selectedContest?.status === 'settled'"
          @click="settleOpen = true"
        >
          {{ t('site.ops.contests.settleButton') }}
        </DkButton>
      </template>

      <div class="dk-stack-md">
        <DkElevatedCard padding="md" tone="low">
          <h3 class="dk-sub-title">{{ t('site.ops.contests.entriesTitle') }}</h3>
          <DkDataTable
            :rows="[...(entriesQ.data.value?.items ?? [])]"
            :columns="entryColumns"
            row-key="id"
            :loading="entriesQ.isFetching.value"
            :stale="entriesQ.isPlaceholderData.value"
            :failed="entriesQ.isError.value"
            @retry="entriesQ.refetch()"
            :max-height="320"
            :empty-title="t('site.ops.contests.noEntries')"
          >
            <template #cell-workRef="{ row }">
              <span>{{ row.workTitle || row.workRef }}</span>
            </template>
            <template #cell-actions="{ row }">
              <DkButton variant="tonal" size="sm" icon="award" @click.stop="openScoreEntry(row)">
                {{ t('site.ops.contests.scoreButton') }}
              </DkButton>
            </template>
          </DkDataTable>
        </DkElevatedCard>

        <DkElevatedCard padding="md" tone="low">
          <div class="dk-inline-between">
            <h3 class="dk-sub-title">{{ t('site.ops.contests.rewardsTitle') }}</h3>
            <DkButton variant="text" size="sm" icon="refresh" @click="rewardsQ.refetch()">
              {{ t('site.common.refresh') }}
            </DkButton>
          </div>
          <DkDataTable
            :rows="[...(rewardsQ.data.value ?? [])]"
            :columns="rewardColumns"
            row-key="id"
            :loading="rewardsQ.isFetching.value"
            :stale="rewardsQ.isPlaceholderData.value"
            :failed="rewardsQ.isError.value"
            @retry="rewardsQ.refetch()"
            :max-height="260"
            :empty-title="t('site.ops.contests.noRewards')"
          >
            <template #cell-creditStatus="{ row }">
              <DkBadge :tone="row.creditStatus === 'credited' ? 'success' : 'warning'" size="sm">
                {{ row.creditStatus }}
              </DkBadge>
            </template>
            <template #cell-issuedAt="{ row }">
              <span class="dk-tabular">{{ formatDateTime(row.issuedAt) }}</span>
            </template>
          </DkDataTable>
        </DkElevatedCard>
      </div>
    </DkDrawer>

    <!-- Sync Entries Dialog -->
    <DkDialog v-model:open="syncOpen" :title="t('site.ops.contests.syncEntriesButton')" size="lg">
      <div class="dk-form-stack">
        <DkField
          v-model="syncJson"
          type="textarea"
          :rows="7"
          :label="t('site.ops.contests.syncCandidatesLabel')"
        />
        <div class="dk-form-row">
          <DkSwitch v-model="syncRequireTagMatch" :label="t('site.ops.contests.requireTagMatch')" />
          <DkSwitch v-model="syncUpdatePopularity" :label="t('site.ops.contests.updatePopularity')" />
        </div>
      </div>
      <template #footer>
        <DkButton variant="text" @click="syncOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="upload" :loading="syncingEntries" @click="submitSyncEntries">
          {{ t('site.ops.contests.syncEntriesButton') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Score Entry Dialog -->
    <DkDialog v-model:open="scoreOpen" :title="t('site.ops.contests.scoreTitle')" size="sm">
      <div class="dk-form-stack">
        <DkTonalRow v-if="scoreEntryTarget">
          <span class="dk-muted">{{ t('site.ops.contests.colWork') }}</span>
          <code class="dk-code-sm">{{ scoreEntryTarget.workTitle || scoreEntryTarget.workRef }}</code>
        </DkTonalRow>
        <DkField v-model="scoreJudge" type="number" :label="t('site.ops.contests.colJudge')" />
        <DkField v-model="scorePopularity" type="number" :label="t('site.ops.contests.fieldPopularity')" />
      </div>
      <template #footer>
        <DkButton variant="text" @click="scoreOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="scoringEntry" @click="submitScoreEntry">
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Settle Contest Confirm -->
    <DkConfirmDangerDialog
      v-model:open="settleOpen"
      :title="t('site.ops.contests.settleConfirmTitle')"
      :impact-summary="
        selectedContest ? t('site.ops.contests.settleConfirmImpact', { title: selectedContest.title }) : undefined
      "
      :require-reason="false"
      confirm-keyword="SETTLE"
      :confirm-label="t('site.ops.contests.settleButton')"
      :cancel-label="t('site.common.cancel')"
      :loading="settling"
      @confirm="confirmSettle"
    />
  </div>
</template>

<style scoped>
.dk-tier { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr)); align-items: end; gap: 8px; padding: 12px; background: var(--md-sys-color-surface-container-low); border-radius: var(--dk-radius-md); }
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-stack-md {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-inline-between {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 10px;
}

.dk-sub-title {
  margin: 0 0 10px;
  font-size: 14.5px;
  font-weight: 600;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 10px;
  align-items: center;
}

.dk-code-sm {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
