<script setup lang="ts">
import { useAuth } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkGrid,
  DkIcon,
  DkQueryError,
  DkRefreshVeil,
  DkSelect,
  DkSkeleton,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '~/ui'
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
  useUserGovernanceQuery,
} from '../composables/useModerationApi.ts'

const props = withDefaults(
  defineProps<{
    uid: number
    accountId?: string
    roles?: readonly string[]
    compact?: boolean
  }>(),
  {
    compact: false,
    roles: undefined,
  },
)

const { t, formatDateTime } = useConsoleI18n()
const auth = useAuth()
const toast = useToast()

const punitiveGuardReason = computed<string | null>(() => {
  const pol = auth.governancePolicy.value
  const selfUid = auth.profile.value?.uid
  const operatorIsSuperAdmin = (auth.profile.value?.roles ?? []).includes('super_admin')
  const targetRoles = props.roles ?? []
  const targetIsSuperAdmin = targetRoles.includes('super_admin')
  const targetHasAdminRole = targetRoles.some(role => role !== 'user')

  if (pol.preventSelfLockout && selfUid && selfUid === props.uid) {
    return t('moderation.userGov.guardSelfForbidden')
  }
  if (
    pol.enforcePrivilegeHierarchy
    && !operatorIsSuperAdmin
    && (targetIsSuperAdmin || (targetHasAdminRole && pol.adminTargetActionPolicy === 'allow_super_admin_direct'))
  ) {
    return t('moderation.userGov.guardHierarchyDenied')
  }
  if (targetHasAdminRole && pol.adminTargetActionPolicy === 'require_role_unassign') {
    return t('moderation.userGov.guardRoleUnassignRequired')
  }
  return null
})

const includeExpired = ref(false)
const governanceQ = useUserGovernanceQuery(
  () => props.uid,
  () => props.accountId,
)
const restrictionsQ = useUserCapabilityRestrictionsQuery(
  () => props.uid,
  includeExpired,
  () => props.accountId,
)
const setRestrictionMut = useSetUserCapabilityRestrictionMutation()
const revokeRestrictionMut = useRevokeUserCapabilityRestrictionMutation()
const adjustCreditMut = useAdjustUserCreditScoreMutation()

function standingTone(standing?: string): 'success' | 'info' | 'warning' | 'danger' {
  if (standing === 'excellent') return 'success'
  if (standing === 'good') return 'info'
  if (standing === 'warning') return 'warning'
  return 'danger'
}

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
  <DkStack class="dk-user-gov" :class="{ 'dk-user-gov--compact': compact }" gap="lg">
    <DkBanner
      v-if="punitiveGuardReason"
      tone="warning"
      :title="t('moderation.userGov.guardBannerTitle')"
    >
      {{ punitiveGuardReason }}
    </DkBanner>

    <!-- Live Credit Score & Governance Standing Summary -->
    <DkElevatedCard :padding="compact ? 'sm' : 'md'" tone="low">
      <DkStack gap="sm">
        <DkStack direction="row" gap="sm" align="center" justify="between" wrap>
          <DkStack direction="row" gap="sm" align="center">
            <DkIcon name="award" :size="16" class="dk-ug-icon" />
            <DkText as="h3" variant="card-title">{{ t('moderation.userGov.creditStandingTitle') }}</DkText>
            <DkBadge tone="primary" size="sm">uid:{{ uid }}</DkBadge>
          </DkStack>
          <DkButton
            variant="tonal"
            size="sm"
            icon="refresh"
            :loading="governanceQ.isFetching.value"
            @click="governanceQ.refetch()"
          >
            {{ t('moderation.common.refresh') }}
          </DkButton>
        </DkStack>

        <DkSkeleton v-if="governanceQ.isPending.value && !governanceQ.data.value" variant="queue" :lines="1" />
        <DkStack v-else-if="governanceQ.data.value" direction="row" gap="lg" align="center" wrap>
          <DkStack direction="row" gap="xs" align="baseline">
            <DkText variant="section-title" tone="primary" tabular>
              {{ governanceQ.data.value.creditScore.score }}
            </DkText>
            <DkText variant="caption" tone="muted" tabular>
              / {{ governanceQ.data.value.creditScore.maxScore }}
            </DkText>
          </DkStack>
          <DkBadge :tone="standingTone(governanceQ.data.value.creditScore.standing)" size="sm">
            {{ t(`moderation.userGov.standing_${governanceQ.data.value.creditScore.standing}`) }}
          </DkBadge>
          <DkText variant="caption" tone="muted" tabular>
            {{ t('moderation.userGov.activeRestrictionsSummary', { count: governanceQ.data.value.creditScore.activeRestrictionsCount }) }}
          </DkText>
          <DkText variant="caption" tone="muted" tabular>
            {{ t('moderation.userGov.penaltiesSummary', { count: governanceQ.data.value.penalties.length }) }}
          </DkText>
        </DkStack>
      </DkStack>
    </DkElevatedCard>

    <!-- Active & Historical Capability Restrictions -->
    <DkElevatedCard :padding="compact ? 'sm' : 'md'" :tone="compact ? 'low' : 'surface'" class="dk-ug-restrictions-card">
      <DkStack gap="md">
        <DkStack direction="row" gap="sm" align="center" justify="between" wrap>
          <DkStack direction="row" gap="sm" align="center">
            <DkIcon name="lock" :size="16" class="dk-ug-icon" />
            <DkText as="h3" variant="card-title">{{ t('moderation.userGov.restrictionsTitle') }}</DkText>
            <DkBadge tone="primary" size="sm">uid:{{ uid }}</DkBadge>
          </DkStack>
          <DkStack direction="row" gap="md" align="center">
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
          </DkStack>
        </DkStack>

        <DkRefreshVeil :active="restrictionsQ.isFetching.value && restrictionsQ.data.value !== undefined">
          <DkQueryError v-if="restrictionsQ.isError.value" @retry="restrictionsQ.refetch()" />
          <DkSkeleton
            v-else-if="restrictionsQ.isPending.value && restrictionsQ.data.value === undefined"
            variant="queue"
            :lines="2"
          />
          <DkEmptyState
            v-else-if="(restrictionsQ.data.value ?? []).length === 0"
            icon="shield-check"
            :title="t('moderation.userGov.noRestrictionsTitle')"
            :description="t('moderation.userGov.noRestrictionsDesc')"
          />

          <DkStack v-else gap="sm">
            <DkTonalRow v-for="item in restrictionsQ.data.value ?? []" :key="item.restrictionId">
              <DkStack gap="xs">
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkBadge :tone="isRestrictionActive(item) ? 'danger' : 'neutral'" size="sm">
                    {{ t(`moderation.capabilities.${item.capability}`) }}
                  </DkBadge>
                  <DkBadge :tone="item.permanent ? 'warning' : 'info'" size="sm">
                    {{ item.permanent ? t('moderation.duration.permanent') : formatDateTime(item.expiresAt) }}
                  </DkBadge>
                  <DkBadge v-if="item.revokedAt" tone="success" size="sm">
                    {{ t('moderation.userGov.revoked') }}
                  </DkBadge>
                </DkStack>
                <DkText as="p" variant="body">{{ item.reason }}</DkText>
                <DkStack direction="row" gap="sm" wrap>
                  <DkText v-if="item.violationClause" variant="caption" tone="muted" tabular>
                    {{ item.violationClause }}
                  </DkText>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(item.issuedAt) }}</DkText>
                </DkStack>
              </DkStack>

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
          </DkStack>
        </DkRefreshVeil>
      </DkStack>
    </DkElevatedCard>

    <DkGrid :cols="compact ? 1 : 2" gap="lg">
      <!-- Issue Single-Capability Restriction -->
      <DkElevatedCard :padding="compact ? 'sm' : 'md'">
        <DkStack gap="md">
          <DkStack direction="row" gap="sm" align="center">
            <DkIcon name="shield-alert" :size="16" class="dk-ug-icon" />
            <DkText as="h3" variant="card-title">{{ t('moderation.userGov.issueRestrictionTitle') }}</DkText>
          </DkStack>

          <DkGrid :cols="2" gap="sm">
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
          </DkGrid>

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

          <DkGrid :cols="2" gap="sm">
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
          </DkGrid>

          <DkStack direction="row" justify="end">
            <DkButton
              variant="danger"
              size="sm"
              icon="lock"
              :loading="setRestrictionMut.isPending.value"
              :disabled="Boolean(punitiveGuardReason) || durationSeconds === undefined || !restrictionForm.reason.trim()"
              @click="decision = 'restriction'"
            >
              {{ t('moderation.userGov.applyRestriction') }}
            </DkButton>
          </DkStack>
        </DkStack>
      </DkElevatedCard>

      <!-- Adjust Community Credit Score -->
      <DkElevatedCard :padding="compact ? 'sm' : 'md'">
        <DkStack gap="md">
          <DkStack direction="row" gap="sm" align="center">
            <DkIcon name="award" :size="16" class="dk-ug-icon" />
            <DkText as="h3" variant="card-title">{{ t('moderation.userGov.creditTitle') }}</DkText>
          </DkStack>

          <DkGrid :cols="2" gap="sm">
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
          </DkGrid>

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

          <DkStack direction="row" justify="end">
            <DkButton
              variant="filled"
              size="sm"
              icon="check"
              :loading="adjustCreditMut.isPending.value"
              :disabled="(Boolean(punitiveGuardReason) && Number(creditForm.delta) < 0) || !creditForm.reason.trim() || !Number.isSafeInteger(Number(creditForm.delta)) || !Number(creditForm.delta)"
              @click="decision = 'credit'"
            >
              {{ t('moderation.userGov.submitCreditAdjust') }}
            </DkButton>
          </DkStack>

          <DkBanner
            v-if="lastCreditResult"
            tone="success"
            :title="t('moderation.userGov.newCreditScore', { score: lastCreditResult.score })"
          >
            <DkText variant="mono" tabular>
              {{ lastCreditResult.ledger.ledgerId }} ({{ lastCreditResult.ledger.delta > 0 ? `+${lastCreditResult.ledger.delta}` : lastCreditResult.ledger.delta }})
            </DkText>
          </DkBanner>
        </DkStack>
      </DkElevatedCard>
    </DkGrid>

    <!-- Credit Ledger & Penalty History -->
    <DkGrid v-if="governanceQ.data.value" :cols="compact ? 1 : 2" gap="lg">
      <DkElevatedCard :padding="compact ? 'sm' : 'md'" tone="low">
        <DkStack gap="sm">
          <DkText as="h3" variant="card-title">{{ t('moderation.userGov.creditLedgerTitle') }}</DkText>
          <DkText v-if="governanceQ.data.value.creditLedger.length === 0" variant="caption" tone="muted">
            {{ t('moderation.userGov.noLedgerEntries') }}
          </DkText>
          <DkStack v-else gap="xs">
            <DkTonalRow v-for="entry in governanceQ.data.value.creditLedger.slice(0, 12)" :key="entry.ledgerId">
              <DkStack gap="xs">
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkBadge :tone="entry.delta >= 0 ? 'success' : 'danger'" size="sm">
                    {{ entry.delta > 0 ? `+${entry.delta}` : entry.delta }}
                  </DkBadge>
                  <DkText variant="caption" tone="muted" tabular>→ {{ entry.balanceAfter }}</DkText>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(entry.createdAt) }}</DkText>
                </DkStack>
                <DkText variant="body">{{ entry.reason }}</DkText>
              </DkStack>
            </DkTonalRow>
          </DkStack>
        </DkStack>
      </DkElevatedCard>

      <DkElevatedCard :padding="compact ? 'sm' : 'md'" tone="low">
        <DkStack gap="sm">
          <DkText as="h3" variant="card-title">{{ t('moderation.userGov.penaltyHistoryTitle') }}</DkText>
          <DkText v-if="governanceQ.data.value.penalties.length === 0" variant="caption" tone="muted">
            {{ t('moderation.userGov.noPenalties') }}
          </DkText>
          <DkStack v-else gap="xs">
            <DkTonalRow v-for="pen in governanceQ.data.value.penalties.slice(0, 12)" :key="pen.penaltyId">
              <DkStack gap="xs">
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkBadge :tone="pen.status === 'active' ? 'danger' : pen.status === 'overturned' ? 'success' : 'neutral'" size="sm">
                    {{ t(`moderation.userGov.penaltyStatus_${pen.status}`) }}
                  </DkBadge>
                  <DkBadge v-if="pen.capability" tone="warning" size="sm">
                    {{ t(`moderation.capabilities.${pen.capability}`) }}
                  </DkBadge>
                  <DkText v-if="pen.creditDelta" variant="caption" tone="muted" tabular>{{ pen.creditDelta }}</DkText>
                  <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(pen.createdAt) }}</DkText>
                </DkStack>
                <DkText variant="body">{{ pen.reason }}</DkText>
                <DkText v-if="pen.violationClause" variant="caption" tone="muted">{{ pen.violationClause }}</DkText>
              </DkStack>
            </DkTonalRow>
          </DkStack>
        </DkStack>
      </DkElevatedCard>
    </DkGrid>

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
  </DkStack>
</template>

<style scoped>
.dk-ug-restrictions-card {
  position: relative;
  overflow: hidden;
}

.dk-ug-icon {
  color: var(--md-sys-color-primary);
}
</style>
