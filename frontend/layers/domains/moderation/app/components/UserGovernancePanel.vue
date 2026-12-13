<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkLinearProgress,
  DkQueryError,
  DkField,
  DkIcon,
  DkSelect,
  DkSkeleton,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '@dokidoki/ui'
import { computed, reactive, ref, watch } from 'vue'
import {
  MODERATION_CAPABILITIES,
  type ModerationAdjustCreditScoreResult,
  type ModerationCapability,
  type ModerationCapabilityRestriction,
} from '../composables/moderationTypes.ts'
import {
  useAdjustUserCreditScoreMutation,
  useRevokeUserCapabilityRestrictionMutation,
  useSetUserCapabilityRestrictionMutation,
  useUserCapabilityRestrictionsQuery,
} from '../composables/useModerationApi.ts'

const props = withDefaults(
  defineProps<{
    uid: number
    accountId?: string
    compact?: boolean
  }>(),
  {
    compact: false,
  },
)

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()

const includeExpired = ref(false)
const restrictionsQ = useUserCapabilityRestrictionsQuery(
  () => props.uid,
  includeExpired,
  () => props.accountId,
)
const setRestrictionMut = useSetUserCapabilityRestrictionMutation()
const revokeRestrictionMut = useRevokeUserCapabilityRestrictionMutation()
const adjustCreditMut = useAdjustUserCreditScoreMutation()

const restrictionForm = reactive({
  capability: 'comment',
  durationPreset: '86400',
  customDurationSeconds: '',
  reason: '',
  violationClause: '',
  creditDelta: '0',
})

const creditForm = reactive({
  delta: '-5',
  reason: '',
  violationClause: '',
  issuePenaltyNotice: false,
})

const lastCreditResult = ref<ModerationAdjustCreditScoreResult | null>(null)
const revokeTarget = ref<ModerationCapabilityRestriction | null>(null)
const revokeDialogOpen = ref(false)

const capabilityOptions = computed<DkSelectOption[]>(() =>
  MODERATION_CAPABILITIES.map(cap => ({
    value: cap,
    label: t(`moderation.capabilities.${cap}`),
  })),
)

const durationPresetOptions = computed<DkSelectOption[]>(() => [
  { value: '3600', label: t('moderation.duration.1h') },
  { value: '86400', label: t('moderation.duration.24h') },
  { value: '604800', label: t('moderation.duration.7d') },
  { value: '2592000', label: t('moderation.duration.30d') },
  { value: '0', label: t('moderation.duration.permanent') },
  { value: 'custom', label: t('moderation.duration.custom') },
])

const durationSeconds = computed(() => {
  if (restrictionForm.durationPreset === '0') return 0
  const raw = restrictionForm.durationPreset === 'custom' ? restrictionForm.customDurationSeconds : restrictionForm.durationPreset
  const seconds = Number(raw)
  return raw.trim() && Number.isSafeInteger(seconds) && seconds > 0 ? seconds : undefined
})
const decision = ref<'restriction' | 'credit' | null>(null)
const decisionOpen = computed({ get: () => decision.value !== null, set: open => { if (!open) decision.value = null } })
watch(() => [props.uid, props.accountId], () => {
  decision.value = null
  revokeDialogOpen.value = false
  lastCreditResult.value = null
})
const decisionLabel = computed(() => t(decision.value === 'credit' ? 'moderation.userGov.submitCreditAdjust' : 'moderation.userGov.applyRestriction'))
const decisionImpact = computed(() => decision.value === 'credit'
  ? `UID #${props.uid} · ${t('moderation.userGov.creditDeltaLabel')} ${creditForm.delta} · ${creditForm.reason}`
  : `UID #${props.uid} · ${t(`moderation.capabilities.${restrictionForm.capability}`)} · ${durationSeconds.value === 0 ? t('moderation.duration.permanent') : t('moderation.userGov.customSecondsLabel') + ' ' + durationSeconds.value} · ${restrictionForm.reason}`)

function isRestrictionActive(item: ModerationCapabilityRestriction): boolean {
  if (item.revokedAt) return false
  if (item.permanent) return true
  return Boolean(item.expiresAt && item.expiresAt > Date.now())
}

async function submitRestriction() {
  if (durationSeconds.value === undefined || setRestrictionMut.isPending.value) return
  if (!restrictionForm.reason.trim()) {
    toast.warning(t('moderation.validation.reasonRequired'))
    return
  }
  const parsedDelta = Number.parseInt(restrictionForm.creditDelta, 10)
  try {
    await setRestrictionMut.mutateAsync({
      uid: props.uid,
      payload: {
        accountId: props.accountId?.trim() || undefined,
        capability: restrictionForm.capability as ModerationCapability,
        reason: restrictionForm.reason.trim(),
        violationClause: restrictionForm.violationClause.trim() || undefined,
        durationSeconds: durationSeconds.value,
        creditDelta: Number.isFinite(parsedDelta) && parsedDelta !== 0 ? parsedDelta : undefined,
      },
    })
    decision.value = null
    toast.success(t('moderation.userGov.restrictionSaved'))
    restrictionForm.reason = ''
    restrictionForm.violationClause = ''
    restrictionForm.creditDelta = '0'
  } catch (err) {
    reportApiErrorToast(err, t('moderation.userGov.restrictionFailed'))
  }
}

function promptRevoke(item: ModerationCapabilityRestriction) {
  revokeTarget.value = item
  revokeDialogOpen.value = true
}

async function confirmRevoke() {
  if (!revokeTarget.value) return
  try {
    await revokeRestrictionMut.mutateAsync({
      uid: props.uid,
      capability: revokeTarget.value.capability,
      accountId: props.accountId,
    })
    toast.success(t('moderation.userGov.restrictionRevoked'))
    revokeDialogOpen.value = false
    revokeTarget.value = null
  } catch (err) {
    reportApiErrorToast(err, t('moderation.userGov.revokeFailed'))
  }
}

async function submitCreditAdjust() {
  if (adjustCreditMut.isPending.value) return
  const delta = Number(creditForm.delta)
  if (!Number.isSafeInteger(delta) || delta === 0) {
    toast.warning(t('moderation.validation.nonZeroDelta'))
    return
  }
  if (!creditForm.reason.trim()) {
    toast.warning(t('moderation.validation.reasonRequired'))
    return
  }
  try {
    const res = await adjustCreditMut.mutateAsync({
      uid: props.uid,
      payload: {
        accountId: props.accountId?.trim() || undefined,
        delta,
        reason: creditForm.reason.trim(),
        violationClause: creditForm.violationClause.trim() || undefined,
        issuePenaltyNotice: creditForm.issuePenaltyNotice || undefined,
      },
    })
    decision.value = null
    lastCreditResult.value = res
    toast.success(t('moderation.userGov.creditAdjusted', { score: res.score }))
    creditForm.reason = ''
    creditForm.violationClause = ''
  } catch (err) {
    reportApiErrorToast(err, t('moderation.userGov.creditFailed'))
  }
}
</script>

<template>
  <div class="dk-user-gov" :class="{ 'dk-user-gov--compact': compact }">
    <!-- Active & Historical Capability Restrictions -->
    <DkElevatedCard :padding="compact ? 'sm' : 'md'" :tone="compact ? 'low' : 'surface'" class="dk-ug-restrictions-card">
      <DkLinearProgress
        v-if="restrictionsQ.isFetching.value && (restrictionsQ.data.value?.length ?? 0) > 0"
        attached="top"
      />
      <div class="dk-ug-header">
        <div class="dk-ug-heading">
          <DkIcon name="lock" :size="16" class="dk-ug-icon" />
          <h3 class="dk-ug-title">{{ t('moderation.userGov.restrictionsTitle') }}</h3>
          <DkBadge tone="primary" size="sm">uid:{{ uid }}</DkBadge>
        </div>
        <div class="dk-ug-tools">
          <DkSwitch
            v-model="includeExpired"
            :label="t('moderation.userGov.includeExpired')"
          />
          <DkButton
            variant="tonal"
            size="sm"
            icon="refresh"
            :loading="restrictionsQ.isFetching.value"
            @click="restrictionsQ.refetch()"
          >
            {{ t('moderation.common.refresh') }}
          </DkButton>
        </div>
      </div>

      <DkQueryError v-if="restrictionsQ.isError.value" @retry="restrictionsQ.refetch()" />
      <DkSkeleton
        v-else-if="restrictionsQ.isPending.value && !restrictionsQ.data.value"
        variant="queue"
        :lines="2"
      />
      <div v-else-if="restrictionsQ.isSuccess.value && (restrictionsQ.data.value ?? []).length === 0" class="dk-ug-empty">
        <DkEmptyState
          icon="shield-check"
          :title="t('moderation.userGov.noRestrictionsTitle')"
          :description="t('moderation.userGov.noRestrictionsDesc')"
        />
      </div>

      <div v-else class="dk-ug-list">
        <DkTonalRow v-for="item in restrictionsQ.data.value ?? []" :key="item.restrictionId">
          <div class="dk-ug-row-main">
            <div class="dk-ug-row-top">
              <DkBadge :tone="isRestrictionActive(item) ? 'danger' : 'neutral'" size="sm">
                {{ t(`moderation.capabilities.${item.capability}`) }}
              </DkBadge>
              <DkBadge :tone="item.permanent ? 'warning' : 'info'" size="sm">
                {{ item.permanent ? t('moderation.duration.permanent') : formatDateTime(item.expiresAt) }}
              </DkBadge>
              <DkBadge v-if="item.revokedAt" tone="success" size="sm">
                {{ t('moderation.userGov.revoked') }}
              </DkBadge>
            </div>
            <p class="dk-ug-row-reason">{{ item.reason }}</p>
            <div class="dk-ug-row-meta dk-tabular">
              <span v-if="item.violationClause">{{ item.violationClause }}</span>
              <span>{{ formatDateTime(item.issuedAt) }}</span>
            </div>
          </div>

          <DkButton
            v-if="isRestrictionActive(item)"
            variant="text"
            size="sm"
            icon="unlock"
            @click="promptRevoke(item)"
          >
            {{ t('moderation.userGov.revoke') }}
          </DkButton>
        </DkTonalRow>
      </div>
    </DkElevatedCard>

    <div class="dk-ug-forms" :class="{ 'dk-ug-forms--stack': compact }">
      <!-- Issue Single-Capability Restriction -->
      <DkElevatedCard :padding="compact ? 'sm' : 'md'">
        <div class="dk-ug-heading dk-ug-heading--mb">
          <DkIcon name="shield-alert" :size="16" class="dk-ug-icon" />
          <h3 class="dk-ug-title">{{ t('moderation.userGov.issueRestrictionTitle') }}</h3>
        </div>

        <div class="dk-ug-fields">
          <div class="dk-ug-field-row">
            <DkSelect
              v-model="restrictionForm.capability"
              :label="t('moderation.userGov.capabilityLabel')"
              :options="capabilityOptions"
            />
            <DkSelect
              v-model="restrictionForm.durationPreset"
              :label="t('moderation.userGov.durationLabel')"
              :options="durationPresetOptions"
            />
          </div>

          <DkField
            v-if="restrictionForm.durationPreset === 'custom'"
            v-model="restrictionForm.customDurationSeconds"
            type="number" :min="1" :step="1"
            :error="durationSeconds === undefined ? t('moderation.userGov.positiveSeconds') : undefined"
            :label="t('moderation.userGov.customSecondsLabel')"
            placeholder="86400"
          />

          <DkField
            v-model="restrictionForm.reason"
            :label="t('moderation.userGov.reasonLabel')"
            :placeholder="t('moderation.userGov.reasonPlaceholder')"
            required
          />

          <div class="dk-ug-field-row">
            <DkField
              v-model="restrictionForm.violationClause"
              :label="t('moderation.userGov.clauseLabel')"
              :placeholder="t('moderation.userGov.clausePlaceholder')"
            />
            <DkField
              v-model="restrictionForm.creditDelta"
              type="number"
              :label="t('moderation.userGov.optionalCreditDelta')"
              placeholder="0"
            />
          </div>

          <div class="dk-ug-submit">
            <DkButton
              variant="danger"
              size="sm"
              icon="lock"
              :loading="setRestrictionMut.isPending.value"
              :disabled="durationSeconds === undefined || !restrictionForm.reason.trim()"
              @click="decision = 'restriction'"
            >
              {{ t('moderation.userGov.applyRestriction') }}
            </DkButton>
          </div>
        </div>
      </DkElevatedCard>

      <!-- Adjust Community Credit Score -->
      <DkElevatedCard :padding="compact ? 'sm' : 'md'">
        <div class="dk-ug-heading dk-ug-heading--mb">
          <DkIcon name="award" :size="16" class="dk-ug-icon" />
          <h3 class="dk-ug-title">{{ t('moderation.userGov.creditTitle') }}</h3>
        </div>

        <div class="dk-ug-fields">
          <div class="dk-ug-field-row">
            <DkField
              v-model="creditForm.delta"
              type="number"
              :label="t('moderation.userGov.creditDeltaLabel')"
              placeholder="-5"
              required
            />
            <DkField
              v-model="creditForm.violationClause"
              :label="t('moderation.userGov.clauseLabel')"
              :placeholder="t('moderation.userGov.clausePlaceholder')"
            />
          </div>

          <DkField
            v-model="creditForm.reason"
            :label="t('moderation.userGov.reasonLabel')"
            :placeholder="t('moderation.userGov.creditReasonPlaceholder')"
            required
          />

          <DkSwitch
            v-model="creditForm.issuePenaltyNotice"
            :label="t('moderation.userGov.issuePenaltyNotice')"
          />

          <div class="dk-ug-submit">
            <DkButton
              variant="filled"
              size="sm"
              icon="check"
              :loading="adjustCreditMut.isPending.value"
              :disabled="!creditForm.reason.trim() || !Number.isSafeInteger(Number(creditForm.delta)) || !Number(creditForm.delta)"
              @click="decision = 'credit'"
            >
              {{ t('moderation.userGov.submitCreditAdjust') }}
            </DkButton>
          </div>

          <div v-if="lastCreditResult" class="dk-ug-receipt">
            <DkBadge tone="success" size="sm">
              {{ t('moderation.userGov.newCreditScore', { score: lastCreditResult.score }) }}
            </DkBadge>
            <span class="dk-ug-receipt__meta dk-tabular">
              {{ lastCreditResult.ledger.ledgerId }} ({{ lastCreditResult.ledger.delta > 0 ? `+${lastCreditResult.ledger.delta}` : lastCreditResult.ledger.delta }})
            </span>
          </div>
        </div>
      </DkElevatedCard>
    </div>

    <DkConfirmDangerDialog
      v-model:open="decisionOpen" :title="decisionLabel" :impact-summary="decisionImpact" :require-reason="false"
      :confirm-label="decisionLabel" :cancel-label="t('moderation.common.cancel')" :loading="setRestrictionMut.isPending.value || adjustCreditMut.isPending.value"
      @confirm="decision === 'restriction' ? submitRestriction() : submitCreditAdjust()"
    />
    <DkConfirmDangerDialog
      v-model:open="revokeDialogOpen"
      :title="t('moderation.userGov.revokeConfirmTitle')"
      :impact-summary="
        revokeTarget
          ? t('moderation.userGov.revokeConfirmImpact', {
            capability: t(`moderation.capabilities.${revokeTarget.capability}`),
            uid: String(uid),
          })
          : undefined
      "
      :require-reason="false"
      :confirm-label="t('moderation.userGov.revoke')"
      :cancel-label="t('moderation.common.cancel')"
      :loading="revokeRestrictionMut.isPending.value"
      @confirm="confirmRevoke"
    />
  </div>
</template>

<style scoped>
.dk-user-gov {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-ug-restrictions-card {
  position: relative;
  overflow: hidden;
}

.dk-ug-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.dk-ug-heading {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-ug-heading--mb {
  margin-bottom: 12px;
}

.dk-ug-icon {
  color: var(--md-sys-color-primary);
}

.dk-ug-title {
  margin: 0;
  font-size: 14.5px;
  font-weight: 600;
}

.dk-ug-tools {
  display: flex;
  align-items: center;
  gap: 12px;
}

.dk-ug-empty {
  padding: 6px 0;
}

.dk-ug-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-ug-row-main {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.dk-ug-row-top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-ug-row-reason {
  margin: 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
}

.dk-ug-row-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-ug-forms {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.dk-ug-forms--stack {
  grid-template-columns: minmax(0, 1fr);
}

.dk-ug-fields {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-ug-field-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.dk-ug-submit {
  display: flex;
  justify-content: flex-end;
}

.dk-ug-receipt {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-ug-receipt__meta {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

@media (max-width: 900px) {
  .dk-ug-forms,
  .dk-ug-field-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
