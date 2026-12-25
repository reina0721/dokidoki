<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkIcon,
  DkMediaThumb,
  DkSkeleton,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
} from '~/ui'
import { computed, ref } from 'vue'
import { HighSecCancelledError, type ProfileBadgeSummary } from '../api/identityApi.ts'
import {
  useAdminUserDecorationsQuery,
  useIdentityApi,
  useUserComplianceQuery,
  useUserDataExportsQuery,
} from '../composables/useIdentityQueries.ts'

const props = defineProps<{
  uid: number
  active: boolean
  punitiveBlocked: boolean
  activeBadge?: ProfileBadgeSummary | null
}>()

const emit = defineEmits<{
  mutated: []
}>()

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useIdentityApi()

const canRead = computed(() => can({ allOf: ['admin.users.read'] }))
const canModerate = computed(() => can({ allOf: ['admin.accounts.moderate'] }))
const canWriteDecorations = computed(() => can({ allOf: ['admin.decorations.write'] }))

const complianceQ = useUserComplianceQuery(() => props.uid, () => props.active && canRead.value)
const exportsQ = useUserDataExportsQuery(() => props.uid, () => props.active && canRead.value)
const decorationsQ = useAdminUserDecorationsQuery(() => props.uid, () => props.active && canRead.value)

// --- Real-name KYC Unbind ---
const unbindRealnameOpen = ref(false)
const unbindRealnameSubmitting = ref(false)

async function confirmUnbindRealname() {
  unbindRealnameSubmitting.value = true
  try {
    await api.unbindUserRealname(props.uid)
    unbindRealnameOpen.value = false
    toast.success(t('identity.compliance.realnameUnbindSuccess'))
    void complianceQ.refetch()
    emit('mutated')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.compliance.realnameUnbindFailed'))
  } finally {
    unbindRealnameSubmitting.value = false
  }
}

// --- Youth Mode PIN Reset ---
const resetPinOpen = ref(false)
const resetPinSubmitting = ref(false)

async function confirmResetYouthPin() {
  resetPinSubmitting.value = true
  try {
    await api.resetUserYouthModePin(props.uid)
    resetPinOpen.value = false
    toast.success(t('identity.compliance.youthResetPinSuccess'))
    void complianceQ.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.compliance.youthResetPinFailed'))
  } finally {
    resetPinSubmitting.value = false
  }
}

// --- Data Export Cooldown Reset ---
const resetCooldownSubmitting = ref(false)

async function resetExportCooldown() {
  resetCooldownSubmitting.value = true
  try {
    await api.resetUserDataExportCooldown(props.uid)
    toast.success(t('identity.compliance.exportsResetCooldownSuccess'))
    void exportsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.compliance.exportsResetCooldownFailed'))
  } finally {
    resetCooldownSubmitting.value = false
  }
}

// --- Revoke User Decoration ---
const revokingItemId = ref<string | null>(null)

const equippedItemIds = computed(() => {
  const eq = decorationsQ.data.value?.equipped
  const set = new Set<string>()
  if (eq?.avatarFrameItemId) set.add(eq.avatarFrameItemId)
  if (eq?.spaceBgItemId) set.add(eq.spaceBgItemId)
  if (eq?.commentBubbleItemId) set.add(eq.commentBubbleItemId)
  if (eq?.nicknameColorItemId) set.add(eq.nicknameColorItemId)
  if (eq?.fanBadgeItemId) set.add(eq.fanBadgeItemId)
  return set
})

async function revokeDecoration(itemId: string) {
  revokingItemId.value = itemId
  try {
    await api.revokeUserDecoration(props.uid, itemId)
    toast.success(t('identity.decorations.revokeSuccess', { uid: props.uid, itemId }))
    void decorationsQ.refetch()
    emit('mutated')
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.revokeFailed'))
  } finally {
    revokingItemId.value = null
  }
}
</script>

<template>
  <DkStack gap="md">
    <!-- 1. Real-Name Verification (KYC) -->
    <DkElevatedCard padding="md">
      <div class="dk-comp-head">
        <div class="dk-comp-title-group">
          <DkIcon name="id-card" :size="17" />
          <h3 class="dk-comp-title">{{ t('identity.compliance.realnameTitle') }}</h3>
        </div>
        <DkBadge
          :tone="complianceQ.data.value?.realname.verified ? 'success' : 'neutral'"
          size="sm"
        >
          {{ complianceQ.data.value?.realname.verified ? t('identity.compliance.realnameVerified') : t('identity.compliance.realnameUnverified') }}
        </DkBadge>
      </div>

      <DkSkeleton v-if="complianceQ.isLoading.value" variant="queue" :lines="2" />
      <DkStack v-else-if="complianceQ.data.value?.realname.verified" gap="xs">
        <DkTonalRow>
          <span>{{ t('identity.compliance.realnameMaskedName') }}</span>
          <DkStack direction="row" gap="xs" align="center">
            <DkText variant="body-strong">{{ complianceQ.data.value.realname.maskedName || '—' }}</DkText>
            <DkBadge :tone="complianceQ.data.value.realname.adult ? 'info' : 'warning'" size="sm">
              {{ complianceQ.data.value.realname.adult ? t('identity.compliance.realnameAdult') : t('identity.compliance.realnameMinor') }}
            </DkBadge>
          </DkStack>
        </DkTonalRow>
        <DkTonalRow v-if="complianceQ.data.value.realname.maskedDocument">
          <span>{{ t('identity.compliance.realnameMaskedDoc') }}</span>
          <DkText as="code" variant="mono">{{ complianceQ.data.value.realname.maskedDocument }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="complianceQ.data.value.realname.verifiedAt">
          <span>{{ t('identity.compliance.realnameVerifiedAt') }}</span>
          <DkText tabular>{{ formatDateTime(complianceQ.data.value.realname.verifiedAt) }}</DkText>
        </DkTonalRow>
        <div v-if="canModerate" class="dk-comp-footer">
          <DkButton
            variant="danger"
            size="sm"
            icon="trash"
            :disabled="punitiveBlocked"
            @click="unbindRealnameOpen = true"
          >
            {{ t('identity.compliance.realnameUnbindAction') }}
          </DkButton>
        </div>
      </DkStack>
    </DkElevatedCard>

    <!-- 2. Youth Mode Protection -->
    <DkElevatedCard padding="md">
      <div class="dk-comp-head">
        <div class="dk-comp-title-group">
          <DkIcon name="shield" :size="17" />
          <h3 class="dk-comp-title">{{ t('identity.compliance.youthTitle') }}</h3>
        </div>
        <DkBadge :tone="complianceQ.data.value?.youthMode.enabled ? 'info' : 'neutral'" size="sm">
          {{ complianceQ.data.value?.youthMode.enabled ? t('identity.compliance.youthEnabled') : t('identity.compliance.youthDisabled') }}
        </DkBadge>
      </div>

      <DkSkeleton v-if="complianceQ.isLoading.value" variant="queue" :lines="2" />
      <DkStack v-else-if="complianceQ.data.value?.youthMode" gap="xs">
        <DkTonalRow>
          <span>{{ t('identity.compliance.youthCurfew') }}</span>
          <DkText tabular>
            {{ String(complianceQ.data.value.youthMode.curfewStartHour).padStart(2, '0') }}:00 –
            {{ String(complianceQ.data.value.youthMode.curfewEndHour).padStart(2, '0') }}:00
            ({{ complianceQ.data.value.youthMode.timezone }})
          </DkText>
        </DkTonalRow>
        <DkTonalRow>
          <span>{{ t('identity.compliance.youthDailyLimit') }}</span>
          <DkText tabular>
            {{ Math.round(complianceQ.data.value.youthMode.usedSecondsToday / 60) }} / {{ complianceQ.data.value.youthMode.dailyLimitMinutes }} min
            <DkBadge v-if="complianceQ.data.value.youthMode.locked" tone="warning" size="sm">
              {{ t('identity.compliance.youthLocked') }}
            </DkBadge>
          </DkText>
        </DkTonalRow>
        <div v-if="canModerate && complianceQ.data.value.youthMode.enabled" class="dk-comp-footer">
          <DkButton
            variant="tonal"
            size="sm"
            icon="rotate-ccw"
            :disabled="punitiveBlocked"
            @click="resetPinOpen = true"
          >
            {{ t('identity.compliance.youthResetPinAction') }}
          </DkButton>
        </div>
      </DkStack>
    </DkElevatedCard>

    <!-- 3. Personal Data Exports -->
    <DkElevatedCard padding="md">
      <div class="dk-comp-head">
        <div class="dk-comp-title-group">
          <DkIcon name="download" :size="17" />
          <h3 class="dk-comp-title">{{ t('identity.compliance.exportsTitle') }}</h3>
          <DkBadge :tone="exportsQ.data.value?.cooldownActive ? 'warning' : 'success'" size="sm">
            {{ exportsQ.data.value?.cooldownActive ? t('identity.compliance.exportsCooldownActive') : t('identity.compliance.exportsCooldownClear') }}
          </DkBadge>
        </div>
        <DkButton
          v-if="canModerate && exportsQ.data.value?.cooldownActive"
          variant="tonal"
          size="sm"
          icon="rotate-ccw"
          :loading="resetCooldownSubmitting"
          @click="resetExportCooldown"
        >
          {{ t('identity.compliance.exportsResetCooldownAction') }}
        </DkButton>
      </div>

      <DkSkeleton v-if="exportsQ.isLoading.value" variant="queue" :lines="2" />
      <DkEmptyState
        v-else-if="(exportsQ.data.value?.items.length ?? 0) === 0"
        icon="download"
        :title="t('identity.compliance.exportsEmpty')"
      />
      <DkStack v-else gap="xs">
        <DkTonalRow v-for="exp in exportsQ.data.value?.items ?? []" :key="exp.exportId">
          <DkStack gap="xs">
            <DkStack direction="row" gap="xs" align="center">
              <DkText as="code" variant="mono">{{ exp.exportId.slice(0, 12) }}</DkText>
              <DkBadge
                :tone="exp.status === 'ready' ? 'success' : exp.status === 'failed' ? 'danger' : 'neutral'"
                size="sm"
              >
                {{ te(null, exp.status) }}
              </DkBadge>
            </DkStack>
            <DkText variant="caption" tone="muted">{{ formatDateTime(exp.requestedAt) }}</DkText>
          </DkStack>
          <DkText v-if="exp.archivePasswordHint" as="code" variant="mono" tone="muted">
            {{ exp.archivePasswordHint }}
          </DkText>
        </DkTonalRow>
      </DkStack>
    </DkElevatedCard>

    <!-- 4. Official Badge & Decorations Backpack -->
    <DkElevatedCard padding="md">
      <div class="dk-comp-head">
        <div class="dk-comp-title-group">
          <DkIcon name="sparkles" :size="17" />
          <h3 class="dk-comp-title">{{ t('identity.compliance.inventoryTitle') }}</h3>
        </div>
        <DkBadge v-if="activeBadge?.title" tone="primary" icon="award" size="sm">
          {{ activeBadge.title }}
        </DkBadge>
      </div>

      <DkSkeleton v-if="decorationsQ.isLoading.value" variant="queue" :lines="2" />
      <DkEmptyState
        v-else-if="(decorationsQ.data.value?.items.length ?? 0) === 0"
        icon="sparkles"
        :title="t('identity.compliance.decorationsEmpty')"
      />
      <DkStack v-else gap="xs">
        <DkTonalRow v-for="item in decorationsQ.data.value?.items ?? []" :key="item.itemId">
          <DkStack direction="row" gap="sm" align="center">
            <DkMediaThumb v-if="item.assetKey" :src="item.assetKey" :alt="item.name || item.itemId" :width="36" :height="36" rounded="sm" />
            <DkStack gap="xs">
              <DkStack direction="row" gap="xs" align="center" wrap>
                <DkText variant="body-strong">{{ item.name || item.itemId }}</DkText>
                <DkBadge tone="neutral" size="sm">{{ t(`identity.decorations.slot_${item.slot}`) }}</DkBadge>
                <DkBadge v-if="equippedItemIds.has(item.itemId)" tone="success" size="sm">
                  {{ t('identity.compliance.equippedBadge') }}
                </DkBadge>
                <DkBadge v-if="item.expired" tone="danger" size="sm">
                  {{ t('identity.compliance.expiredBadge') }}
                </DkBadge>
              </DkStack>
              <DkText variant="caption" tone="muted">
                {{ item.source || 'admin_grant' }}
                <template v-if="item.expiresAt"> · {{ formatDateTime(item.expiresAt) }}</template>
              </DkText>
            </DkStack>
          </DkStack>
          <DkButton
            v-if="canWriteDecorations"
            variant="text"
            size="sm"
            icon="trash"
            :loading="revokingItemId === item.itemId"
            @click="revokeDecoration(item.itemId)"
          >
            {{ t('identity.decorations.revokeAction') }}
          </DkButton>
        </DkTonalRow>
      </DkStack>
    </DkElevatedCard>

    <DkConfirmDangerDialog
      v-model:open="unbindRealnameOpen"
      :title="t('identity.compliance.realnameUnbindConfirmTitle')"
      :impact-summary="t('identity.compliance.realnameUnbindConfirmImpact', { uid })"
      confirm-keyword="UNBIND"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.compliance.realnameUnbindAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="unbindRealnameSubmitting"
      @confirm="confirmUnbindRealname"
    />

    <DkConfirmDangerDialog
      v-model:open="resetPinOpen"
      :title="t('identity.compliance.youthResetPinConfirmTitle')"
      :impact-summary="t('identity.compliance.youthResetPinConfirmImpact', { uid })"
      :require-reason="false"
      :confirm-label="t('identity.compliance.youthResetPinAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="resetPinSubmitting"
      @confirm="confirmResetYouthPin"
    />
  </DkStack>
</template>

<style scoped>
.dk-comp-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
}

.dk-comp-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-comp-title {
  margin: 0;
  font-size: var(--dk-text-subhead);
  font-weight: var(--dk-weight-semibold);
}

.dk-comp-footer {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
</style>
