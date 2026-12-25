<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, type PickedAdminUser } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkField,
  DkGrid,
  DkKeyValue,
  DkSection,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
  type DkKeyValueItem,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  GrowthAdminAdjustExpData,
  GrowthEnqueueAnnualReportData,
  ReactionsAdminGrantCoinsData,
} from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const reviewing = ref<'exp' | 'coins' | 'report' | null>(null)
const confirming = computed({
  get: () => reviewing.value !== null,
  set: (open) => {
    if (!open) reviewing.value = null
  },
})
const canGrowth = computed(() => can({ allOf: ['admin.growth.manage'] }))
const canGrantCoins = computed(() => can({ allOf: ['admin.users.write'] }))
const canReadUsers = computed(() => can({ allOf: ['admin.users.read'] }))

// ---------------------------------------------------------------------------
// 1. Target User Economy Inspector (AdminUserPicker + Live Level/EXP + Coin Wallet)
// ---------------------------------------------------------------------------

const selectedUid = ref<number | null>(null)
const selectedUser = ref<PickedAdminUser | null>(null)

const levelQ = useQuery({
  queryKey: computed(() => ['community', 'economy', 'user-level', selectedUid.value ?? 0]),
  enabled: () => Boolean(selectedUid.value && selectedUid.value > 0),
  queryFn: ({ signal }) => api.getUserGrowthLevel(selectedUid.value!, signal),
})

const walletQ = useQuery({
  queryKey: computed(() => ['community', 'economy', 'user-wallet', selectedUid.value ?? 0]),
  enabled: () => Boolean(selectedUid.value && selectedUid.value > 0 && canReadUsers.value),
  queryFn: ({ signal }) => api.getAdminUserCoinWallet(selectedUid.value!, signal),
})

const userSnapshotItems = computed<DkKeyValueItem[]>(() => {
  const items: DkKeyValueItem[] = []
  if (levelQ.data.value) {
    items.push(
      { key: 'level', label: t('community.economy.snapshotLevel'), value: `LV${levelQ.data.value.level}`, tabular: true },
      { key: 'exp', label: t('community.economy.snapshotExp'), value: formatNumber(levelQ.data.value.totalExp), tabular: true },
      {
        key: 'member',
        label: t('community.economy.snapshotMembership'),
        value: levelQ.data.value.isFormalMember
          ? t('community.economy.formalMember')
          : t('community.economy.registeredMember'),
      },
    )
  }
  if (walletQ.data.value) {
    items.push(
      { key: 'coins', label: t('community.economy.snapshotCoins'), value: formatNumber(walletQ.data.value.balance), tabular: true },
      {
        key: 'earnedSpent',
        label: t('community.economy.snapshotEarnedSpent'),
        value: `${formatNumber(walletQ.data.value.totalEarned)} / ${formatNumber(walletQ.data.value.totalSpent)}`,
        tabular: true,
      },
      {
        key: 'dailyGrant',
        label: t('community.economy.snapshotDailyGrant'),
        value: walletQ.data.value.dailyGrantClaimedToday
          ? t('community.economy.claimedToday')
          : t('community.economy.unclaimedToday'),
      },
    )
  }
  return items
})

function refreshUserSnapshot() {
  if (!selectedUid.value) return
  void levelQ.refetch()
  if (canReadUsers.value) void walletQ.refetch()
}

// ---------------------------------------------------------------------------
// 2. Adjust User EXP (POST /api/v1/admin/users/{uid}/exp/adjust)
// ---------------------------------------------------------------------------

const expForm = reactive({ delta: '100', reason: '' })
const expSubmitting = ref(false)
const lastExpResult = ref<GrowthAdminAdjustExpData | null>(null)

async function submitExpAdjust(confirmed = false) {
  if (!canGrowth.value || expSubmitting.value) return
  const uid = selectedUid.value
  const delta = Number(expForm.delta.trim())
  if (!uid || !Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.economy.selectUserFirst'))
    return
  }
  if (!Number.isSafeInteger(delta) || delta === 0 || delta < -1000000 || delta > 1000000) {
    toast.warning(t('community.economy.invalidExpDelta'))
    return
  }
  if (!confirmed) {
    reviewing.value = 'exp'
    return
  }
  expSubmitting.value = true
  try {
    lastExpResult.value = await api.adjustUserExp(uid, {
      delta,
      reason: expForm.reason.trim() || undefined,
    })
    reviewing.value = null
    toast.success(t('community.economy.expSuccess', { uid, delta }))
    expForm.reason = ''
    refreshUserSnapshot()
  } catch (err) {
    reportApiErrorToast(err, t('community.economy.expFailed'))
  } finally {
    expSubmitting.value = false
  }
}

// ---------------------------------------------------------------------------
// 3. Grant User Coins (POST /api/v1/admin/users/{uid}/coins/grant)
// ---------------------------------------------------------------------------

const coinsForm = reactive({ amount: '10', reason: '' })
const coinsSubmitting = ref(false)
const lastCoinsResult = ref<ReactionsAdminGrantCoinsData | null>(null)

async function submitCoinsGrant(confirmed = false) {
  if (!canGrantCoins.value || coinsSubmitting.value) return
  const uid = selectedUid.value
  const amount = Number(coinsForm.amount.trim())
  if (!uid || !Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.economy.selectUserFirst'))
    return
  }
  if (!Number.isSafeInteger(amount) || amount < 1 || amount > 10000) {
    toast.warning(t('community.economy.invalidCoinAmount'))
    return
  }
  if (!confirmed) {
    reviewing.value = 'coins'
    return
  }
  coinsSubmitting.value = true
  try {
    lastCoinsResult.value = await api.grantUserCoins(uid, {
      amount,
      reason: coinsForm.reason.trim() || undefined,
    })
    reviewing.value = null
    toast.success(t('community.economy.coinsSuccess', { uid, amount }))
    coinsForm.reason = ''
    refreshUserSnapshot()
  } catch (err) {
    reportApiErrorToast(err, t('community.economy.coinsFailed'))
  } finally {
    coinsSubmitting.value = false
  }
}

// ---------------------------------------------------------------------------
// 4. Annual Report Batch Job Trigger (POST /api/v1/admin/annual-reports/{year}/generate)
// ---------------------------------------------------------------------------

const reportForm = reactive({
  year: String(new Date().getUTCFullYear()),
  targetUid: null as number | null,
})
const reportSubmitting = ref(false)
const lastReportResult = ref<GrowthEnqueueAnnualReportData | null>(null)

async function submitAnnualReport(confirmed = false) {
  if (!canGrowth.value || reportSubmitting.value) return
  const year = Number(reportForm.year.trim())
  if (!Number.isSafeInteger(year) || year < 2020 || year > 2100) {
    toast.warning(t('community.economy.invalidYear'))
    return
  }
  if (!confirmed) {
    reviewing.value = 'report'
    return
  }
  reportSubmitting.value = true
  try {
    lastReportResult.value = await api.generateAnnualReports(year, {
      uid: reportForm.targetUid && reportForm.targetUid > 0 ? reportForm.targetUid : undefined,
    })
    reviewing.value = null
    toast.success(t('community.economy.reportSuccess', { year }))
  } catch (err) {
    reportApiErrorToast(err, t('community.economy.reportFailed'))
  } finally {
    reportSubmitting.value = false
  }
}

const reviewAction = computed(() =>
  t(
    reviewing.value === 'coins'
      ? 'community.economy.coinsSubmitBtn'
      : reviewing.value === 'exp'
        ? 'community.economy.expSubmitBtn'
        : 'community.economy.reportSubmitBtn',
  ),
)
const reviewSummary = computed(() => {
  const userTag = selectedUser.value
    ? `${selectedUser.value.nickname || selectedUser.value.username} (UID #${selectedUid.value})`
    : `UID #${selectedUid.value}`
  if (reviewing.value === 'exp') return `${userTag} · ${t('community.economy.expDeltaLabel')} ${expForm.delta}`
  if (reviewing.value === 'coins') return `${userTag} · ${t('community.economy.coinsAmountLabel')} ${coinsForm.amount}`
  const scope = reportForm.targetUid ? `UID #${reportForm.targetUid}` : t('community.economy.allAccounts')
  return `${reportForm.year} · ${scope}`
})

function confirmReview() {
  if (reviewing.value === 'exp') void submitExpAdjust(true)
  if (reviewing.value === 'coins') void submitCoinsGrant(true)
  if (reviewing.value === 'report') void submitAnnualReport(true)
}
</script>

<template>
  <DkStack gap="lg">
    <!-- Target User Selection & Live Balance / Level Card -->
    <DkSection
      :title="t('community.economy.targetUserTitle')"
      :description="t('community.economy.targetUserDesc')"
    >
      <template #actions>
        <DkButton
          v-if="selectedUid"
          variant="tonal"
          size="sm"
          icon="refresh"
          :loading="levelQ.isFetching.value || walletQ.isFetching.value"
          @click="refreshUserSnapshot"
        >
          {{ t('community.common.refresh') }}
        </DkButton>
      </template>

      <DkStack gap="md">
        <AdminUserPicker
          v-model="selectedUid"
          :label="t('community.economy.pickTargetUserLabel')"
          @select="u => { selectedUser = u }"
        />

        <DkSection v-if="selectedUid && userSnapshotItems.length > 0" surface="low">
          <DkKeyValue :items="userSnapshotItems" />
        </DkSection>
      </DkStack>
    </DkSection>

    <DkGrid min-item-width="290px" gap="lg">
      <!-- EXP Adjust -->
      <DkSection
        v-if="canGrowth"
        :title="t('community.economy.expTitle')"
        :description="t('community.economy.expDesc')"
      >
        <DkStack gap="sm">
          <DkField v-model="expForm.delta" type="number" :label="t('community.economy.expDeltaLabel')" :required="true" />
          <DkField v-model="expForm.reason" :label="t('community.common.reason')" :maxlength="200" />
          <DkButton
            variant="filled"
            size="sm"
            icon="trending-up"
            :loading="expSubmitting"
            :disabled="!selectedUid"
            @click="submitExpAdjust()"
          >
            {{ t('community.economy.expSubmitBtn') }}
          </DkButton>
        </DkStack>

        <DkTonalRow v-if="lastExpResult">
          <DkText variant="body" tabular>
            UID #{{ lastExpResult.uid }} · LV{{ lastExpResult.previousLevel }} → LV{{ lastExpResult.level }}
          </DkText>
          <DkBadge tone="primary" size="sm">{{ formatNumber(lastExpResult.totalExp) }} EXP</DkBadge>
        </DkTonalRow>
      </DkSection>

      <!-- Coins Grant -->
      <DkSection
        v-if="canGrantCoins"
        :title="t('community.economy.coinsTitle')"
        :description="t('community.economy.coinsDesc')"
      >
        <DkStack gap="sm">
          <DkField v-model="coinsForm.amount" type="number" :label="t('community.economy.coinsAmountLabel')" :required="true" />
          <DkField v-model="coinsForm.reason" :label="t('community.common.reason')" :maxlength="200" />
          <DkButton
            variant="filled"
            size="sm"
            icon="coins"
            :loading="coinsSubmitting"
            :disabled="!selectedUid"
            @click="submitCoinsGrant()"
          >
            {{ t('community.economy.coinsSubmitBtn') }}
          </DkButton>
        </DkStack>

        <DkTonalRow v-if="lastCoinsResult">
          <DkText variant="body" tabular>
            UID #{{ lastCoinsResult.uid }} (+{{ formatNumber(lastCoinsResult.amount) }})
          </DkText>
          <DkBadge tone="success" size="sm">{{ formatNumber(lastCoinsResult.balance) }}</DkBadge>
        </DkTonalRow>
      </DkSection>

      <!-- Annual Report Batch Generation -->
      <DkSection
        v-if="canGrowth"
        :title="t('community.economy.reportTitle')"
        :description="t('community.economy.reportDesc')"
      >
        <DkStack gap="sm">
          <DkField v-model="reportForm.year" type="number" :label="t('community.economy.yearLabel')" :required="true" />
          <AdminUserPicker
            v-model="reportForm.targetUid"
            :label="t('community.economy.optionalUserLabel')"
          />
          <DkButton
            variant="maintenance"
            size="sm"
            icon="play"
            :loading="reportSubmitting"
            :disabled="!reportForm.year.trim()"
            @click="submitAnnualReport()"
          >
            {{ t('community.economy.reportSubmitBtn') }}
          </DkButton>
        </DkStack>

        <DkTonalRow v-if="lastReportResult">
          <DkText variant="body" tabular>{{ lastReportResult.year }} · {{ lastReportResult.jobId }}</DkText>
          <DkBadge tone="info" size="sm">{{ te(null, lastReportResult.status) }}</DkBadge>
        </DkTonalRow>
      </DkSection>
    </DkGrid>

    <DkConfirmDangerDialog
      v-model:open="confirming"
      :title="reviewAction"
      :impact-summary="reviewSummary"
      :require-reason="false"
      :confirm-label="reviewAction"
      :cancel-label="t('community.common.cancel')"
      :loading="expSubmitting || coinsSubmitting || reportSubmitting"
      @confirm="confirmReview"
    />
  </DkStack>
</template>
