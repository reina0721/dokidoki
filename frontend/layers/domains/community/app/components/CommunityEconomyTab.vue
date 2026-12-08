<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkField,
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

const { t, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canGrowth = computed(() => can({ allOf: ['admin.growth.manage'] }))
const canGrantCoins = computed(() => can({ allOf: ['admin.users.write'] }))

// 1. Adjust User EXP (POST /api/v1/admin/users/{uid}/exp/adjust)
const expForm = reactive({ uid: '', delta: '100', reason: '' })
const expSubmitting = ref(false)
const lastExpResult = ref<GrowthAdminAdjustExpData | null>(null)

async function submitExpAdjust() {
  const uid = Number.parseInt(expForm.uid.trim(), 10)
  const delta = Number.parseInt(expForm.delta.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  if (!Number.isSafeInteger(delta) || delta === 0 || delta < -1000000 || delta > 1000000) {
    toast.warning(t('community.economy.invalidExpDelta'))
    return
  }
  expSubmitting.value = true
  try {
    lastExpResult.value = await api.adjustUserExp(uid, {
      delta,
      reason: expForm.reason.trim() || undefined,
    })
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

async function submitCoinsGrant() {
  const uid = Number.parseInt(coinsForm.uid.trim(), 10)
  const amount = Number.parseInt(coinsForm.amount.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  if (!Number.isSafeInteger(amount) || amount < 1 || amount > 10000) {
    toast.warning(t('community.economy.invalidCoinAmount'))
    return
  }
  coinsSubmitting.value = true
  try {
    lastCoinsResult.value = await api.grantUserCoins(uid, {
      amount,
      reason: coinsForm.reason.trim() || undefined,
    })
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

async function submitAnnualReport() {
  const year = Number.parseInt(reportForm.year.trim(), 10)
  if (!Number.isSafeInteger(year) || year < 2020 || year > 2100) {
    toast.warning(t('community.economy.invalidYear'))
    return
  }
  const uid = Number.parseInt(reportForm.uid.trim(), 10)
  reportSubmitting.value = true
  try {
    lastReportResult.value = await api.generateAnnualReports(year, {
      uid: Number.isSafeInteger(uid) && uid > 0 ? uid : undefined,
      accountId: reportForm.accountId.trim() || undefined,
    })
    toast.success(t('community.economy.reportSuccess', { year }))
  } catch (err) {
    reportApiErrorToast(err, t('community.economy.reportFailed'))
  } finally {
    reportSubmitting.value = false
  }
}
</script>

<template>
  <div class="dk-cards-grid">
    <!-- EXP Adjust -->
    <DkElevatedCard padding="md">
      <h3 class="dk-card-heading">{{ t('community.economy.expTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.economy.expDesc') }}</p>
      <div class="dk-form-stack">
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
          @click="submitExpAdjust"
        >
          {{ t('community.economy.expSubmitBtn') }}
        </DkButton>
      </div>
      <DkTonalRow v-if="lastExpResult" class="dk-mt-sm">
        <span>UID #{{ lastExpResult.uid }} · LV{{ lastExpResult.previousLevel }} → LV{{ lastExpResult.level }}</span>
        <DkBadge tone="primary" size="sm">{{ formatNumber(lastExpResult.totalExp) }} EXP</DkBadge>
      </DkTonalRow>
    </DkElevatedCard>

    <!-- Coins Grant -->
    <DkElevatedCard padding="md">
      <h3 class="dk-card-heading">{{ t('community.economy.coinsTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.economy.coinsDesc') }}</p>
      <div class="dk-form-stack">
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
          @click="submitCoinsGrant"
        >
          {{ t('community.economy.coinsSubmitBtn') }}
        </DkButton>
      </div>
      <DkTonalRow v-if="lastCoinsResult" class="dk-mt-sm">
        <span>UID #{{ lastCoinsResult.uid }} (+{{ formatNumber(lastCoinsResult.amount) }})</span>
        <DkBadge tone="success" size="sm">{{ formatNumber(lastCoinsResult.balance) }}</DkBadge>
      </DkTonalRow>
    </DkElevatedCard>

    <!-- Annual Report Batch Generation -->
    <DkElevatedCard padding="md">
      <h3 class="dk-card-heading">{{ t('community.economy.reportTitle') }}</h3>
      <p class="dk-muted-copy">{{ t('community.economy.reportDesc') }}</p>
      <div class="dk-form-stack">
        <DkField v-model="reportForm.year" type="number" :label="t('community.economy.yearLabel')" :required="true" />
        <DkField v-model="reportForm.uid" type="number" :label="t('community.economy.optionalUidLabel')" />
        <DkField v-model="reportForm.accountId" :label="t('community.economy.optionalAccountIdLabel')" />
        <DkButton
          v-if="canGrowth"
          variant="filled"
          size="sm"
          icon="play"
          :loading="reportSubmitting"
          :disabled="!reportForm.year.trim()"
          @click="submitAnnualReport"
        >
          {{ t('community.economy.reportSubmitBtn') }}
        </DkButton>
      </div>
      <DkTonalRow v-if="lastReportResult" class="dk-mt-sm">
        <span>{{ lastReportResult.year }} · {{ lastReportResult.jobId }}</span>
        <DkBadge tone="info" size="sm">{{ lastReportResult.status }}</DkBadge>
      </DkTonalRow>
    </DkElevatedCard>
  </div>
</template>

<style scoped>
.dk-cards-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(290px, 1fr));
  gap: 16px;
}

.dk-card-heading {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 12px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-mt-sm {
  margin-top: 12px;
}
</style>
