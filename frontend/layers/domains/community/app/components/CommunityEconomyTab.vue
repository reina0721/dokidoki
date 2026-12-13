<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkField,
  DkGrid,
  DkSection,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
} from '@dokidoki/ui'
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

// 1. Adjust User EXP (POST /api/v1/admin/users/{uid}/exp/adjust)
const expForm = reactive({ uid: '', delta: '100', reason: '' })
const expSubmitting = ref(false)
const lastExpResult = ref<GrowthAdminAdjustExpData | null>(null)

async function submitExpAdjust(confirmed = false) {
  if (!canGrowth.value || expSubmitting.value) return
  const uid = Number(expForm.uid.trim())
  const delta = Number(expForm.delta.trim())
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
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
  } catch (err) {
    reportApiErrorToast(err, t('community.economy.expFailed'))
  } finally {
    expSubmitting.value = false
  }
}

// 2. Grant User Coins (POST /api/v1/admin/users/{uid}/coins/grant)
const coinsForm = reactive({ uid: '', amount: '10', reason: '' })
const coinsSubmitting = ref(false)
const lastCoinsResult = ref<ReactionsAdminGrantCoinsData | null>(null)

async function submitCoinsGrant(confirmed = false) {
  if (!canGrantCoins.value || coinsSubmitting.value) return
  const uid = Number(coinsForm.uid.trim())
  const amount = Number(coinsForm.amount.trim())
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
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
  } catch (err) {
    reportApiErrorToast(err, t('community.economy.coinsFailed'))
  } finally {
    coinsSubmitting.value = false
  }
}

// 3. Annual Report Batch Job Trigger (POST /api/v1/admin/annual-reports/{year}/generate)
const reportForm = reactive({
  year: String(new Date().getUTCFullYear()),
  uid: '',
  accountId: '',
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
  const uid = Number(reportForm.uid.trim())
  if (reportForm.uid.trim() && (!Number.isSafeInteger(uid) || uid <= 0)) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  if (!confirmed) {
    reviewing.value = 'report'
    return
  }
  reportSubmitting.value = true
  try {
    lastReportResult.value = await api.generateAnnualReports(year, {
      uid: Number.isSafeInteger(uid) && uid > 0 ? uid : undefined,
      accountId: reportForm.accountId.trim() || undefined,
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
  if (reviewing.value === 'exp') return `UID #${expForm.uid} · ${t('community.economy.expDeltaLabel')} ${expForm.delta}`
  if (reviewing.value === 'coins') return `UID #${coinsForm.uid} · ${t('community.economy.coinsAmountLabel')} ${coinsForm.amount}`
  const scope = [reportForm.uid && `UID #${reportForm.uid}`, reportForm.accountId.trim()].filter(Boolean).join(' · ')
  return `${reportForm.year} · ${scope || t('community.economy.allAccounts')}`
})

function confirmReview() {
  if (reviewing.value === 'exp') void submitExpAdjust(true)
  if (reviewing.value === 'coins') void submitCoinsGrant(true)
  if (reviewing.value === 'report') void submitAnnualReport(true)
}
</script>

<template>
  <DkGrid min-item-width="290px" gap="lg">
    <!-- EXP Adjust -->
    <DkSection
      v-if="canGrowth"
      :title="t('community.economy.expTitle')"
      :description="t('community.economy.expDesc')"
    >
      <DkStack gap="sm">
        <DkField v-model="expForm.uid" type="number" :label="t('community.common.targetUid')" :required="true" />
        <DkField v-model="expForm.delta" type="number" :label="t('community.economy.expDeltaLabel')" :required="true" />
        <DkField v-model="expForm.reason" :label="t('community.common.reason')" :maxlength="200" />
        <DkButton
          v-if="canGrowth"
          variant="filled"
          size="sm"
          icon="trending-up"
          :loading="expSubmitting"
          :disabled="!expForm.uid.trim()"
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
        <DkField v-model="coinsForm.uid" type="number" :label="t('community.common.targetUid')" :required="true" />
        <DkField v-model="coinsForm.amount" type="number" :label="t('community.economy.coinsAmountLabel')" :required="true" />
        <DkField v-model="coinsForm.reason" :label="t('community.common.reason')" :maxlength="200" />
        <DkButton
          v-if="canGrantCoins"
          variant="filled"
          size="sm"
          icon="coins"
          :loading="coinsSubmitting"
          :disabled="!coinsForm.uid.trim()"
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
        <DkField v-model="reportForm.uid" type="number" :label="t('community.economy.optionalUidLabel')" />
        <DkField v-model="reportForm.accountId" :label="t('community.economy.optionalAccountIdLabel')" />
        <DkButton
          v-if="canGrowth"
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
  </DkGrid>
</template>
