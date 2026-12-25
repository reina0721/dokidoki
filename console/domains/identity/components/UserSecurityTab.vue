<script setup lang="ts">
import { usePermission } from '~/platform/auth'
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
  DkIcon,
  DkSkeleton,
  DkStack,
  DkText,
  DkTonalRow,
  useToast,
} from '~/ui'
import { computed, ref, watch } from 'vue'
import {
  HighSecCancelledError,
  type PasskeyItemData,
  type PatTokenItemData,
} from '../api/identityApi.ts'
import {
  useIdentityApi,
  useUser2FAQuery,
  useUserPasskeysQuery,
  useUserSessionsQuery,
  useUserTokensQuery,
} from '../composables/useIdentityQueries.ts'

const props = defineProps<{
  uid: number
  active: boolean
  punitiveBlocked: boolean
}>()

const emit = defineEmits<{
  mutated: []
}>()

const { t, te, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useIdentityApi()

const canModerate = computed(() => can({ allOf: ['admin.accounts.moderate'] }))
const canRead = computed(() => can({ allOf: ['admin.users.read'] }))

const sessionsQ = useUserSessionsQuery(() => props.uid, () => props.active && canRead.value)
const twoFactorQ = useUser2FAQuery(() => props.uid, () => props.active && canRead.value)
const passkeysQ = useUserPasskeysQuery(() => props.uid, () => props.active && canRead.value)
const tokensQ = useUserTokensQuery(() => props.uid, () => props.active && canRead.value)

// --- Password Reset ---
const newPasswordInput = ref('')
const resetPwdConfirmOpen = ref(false)
const resetPwdSubmitting = ref(false)
const lastGeneratedPassword = ref<string | null>(null)

watch(
  () => props.uid,
  () => {
    newPasswordInput.value = ''
    lastGeneratedPassword.value = null
  },
)

function generateStrongPassword(length = 16): string {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!@#$%^&*'
  const buf = new Uint32Array(length)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(buf)
  } else {
    for (let i = 0; i < length; i++) buf[i] = Math.floor(Math.random() * 0xffffffff)
  }
  let out = ''
  for (let i = 0; i < length; i++) {
    out += chars[buf[i]! % chars.length]
  }
  return out
}

function fillRandomPassword() {
  newPasswordInput.value = generateStrongPassword(16)
}

async function confirmResetPassword(payload: { reason: string }) {
  const candidate = newPasswordInput.value.trim() || generateStrongPassword(16)
  if (candidate.length < 8) {
    toast.warning(t('identity.users.fieldPasswordHint'))
    return
  }
  resetPwdSubmitting.value = true
  try {
    await api.resetUserPassword(props.uid, {
      newPassword: candidate,
      reason: payload.reason.trim() || undefined,
    })
    lastGeneratedPassword.value = candidate
    newPasswordInput.value = ''
    resetPwdConfirmOpen.value = false
    toast.success(t('identity.security.resetPasswordSuccess'))
    void sessionsQ.refetch()
    void tokensQ.refetch()
    emit('mutated')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.security.resetPasswordFailed'))
  } finally {
    resetPwdSubmitting.value = false
  }
}

async function copyTempPassword() {
  if (!lastGeneratedPassword.value || typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(lastGeneratedPassword.value)
    toast.info(t('identity.common.copied'))
  } catch {
    // Ignore clipboard restrictions
  }
}

// --- Sessions ---
const revokingSessionId = ref<string | null>(null)
const kickAllOpen = ref(false)
const kickAllSubmitting = ref(false)

async function kickSingleSession(sessionId: string) {
  revokingSessionId.value = sessionId
  try {
    await api.revokeUserSession(props.uid, sessionId)
    toast.success(t('identity.security.sessionRevoked'))
    void sessionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.security.sessionRevokeFailed'))
  } finally {
    revokingSessionId.value = null
  }
}

async function confirmKickAll() {
  kickAllSubmitting.value = true
  try {
    await api.revokeAllUserSessions(props.uid)
    kickAllOpen.value = false
    toast.success(t('identity.security.allSessionsRevoked'))
    void sessionsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.security.allSessionsRevokeFailed'))
  } finally {
    kickAllSubmitting.value = false
  }
}

// --- 2FA ---
const unbind2faOpen = ref(false)
const unbind2faSubmitting = ref(false)

const twoFactorLabel = computed(() => {
  const m = twoFactorQ.data.value?.method
  if (m === 'totp') return t('identity.security.twoFactorTotp')
  if (m === 'email') return t('identity.security.twoFactorEmail')
  return t('identity.security.twoFactorNone')
})

async function confirmUnbind2FA() {
  unbind2faSubmitting.value = true
  try {
    await api.unbindUser2FA(props.uid)
    unbind2faOpen.value = false
    toast.success(t('identity.security.unbind2faSuccess'))
    void twoFactorQ.refetch()
    emit('mutated')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.security.unbind2faFailed'))
  } finally {
    unbind2faSubmitting.value = false
  }
}

// --- Passkeys ---
const unbindPasskeyTarget = ref<PasskeyItemData | null>(null)
const unbindPasskeyOpen = ref(false)
const unbindPasskeySubmitting = ref(false)

function promptUnbindPasskey(pk: PasskeyItemData) {
  unbindPasskeyTarget.value = pk
  unbindPasskeyOpen.value = true
}

async function confirmUnbindPasskey() {
  const target = unbindPasskeyTarget.value
  if (!target) return
  unbindPasskeySubmitting.value = true
  try {
    await api.deleteUserPasskey(props.uid, target.credentialId)
    unbindPasskeyOpen.value = false
    unbindPasskeyTarget.value = null
    toast.success(t('identity.security.passkeyUnbindSuccess'))
    void passkeysQ.refetch()
    emit('mutated')
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('identity.security.passkeyUnbindFailed'))
  } finally {
    unbindPasskeySubmitting.value = false
  }
}

// --- Personal Access Tokens ---
const revokingTokenId = ref<string | null>(null)

async function revokeToken(tok: PatTokenItemData) {
  revokingTokenId.value = tok.id
  try {
    await api.revokeUserToken(props.uid, tok.id)
    toast.success(t('identity.security.tokenRevokeSuccess'))
    void tokensQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.security.tokenRevokeFailed'))
  } finally {
    revokingTokenId.value = null
  }
}
</script>

<template>
  <DkStack gap="md">
    <!-- 1. Emergency Password Reset -->
    <DkElevatedCard v-if="canModerate" padding="md">
      <div class="dk-sec-head">
        <div class="dk-sec-title-group">
          <DkIcon name="key-round" :size="17" />
          <h3 class="dk-sec-title">{{ t('identity.security.passwordResetTitle') }}</h3>
        </div>
        <DkBadge tone="warning" size="sm">High-Sec</DkBadge>
      </div>
      <p class="dk-sec-desc">{{ t('identity.security.passwordResetDesc') }}</p>

      <DkBanner
        v-if="lastGeneratedPassword"
        tone="success"
        :title="t('identity.security.generatedPasswordNotice')"
        class="dk-sec-banner"
      >
        <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
          <DkText as="code" variant="mono">{{ lastGeneratedPassword }}</DkText>
          <DkButton size="sm" variant="tonal" icon="copy" @click="copyTempPassword">
            {{ t('identity.common.copy') }}
          </DkButton>
        </DkStack>
      </DkBanner>

      <div class="dk-pwd-row">
        <DkField
          v-model="newPasswordInput"
          :label="t('identity.security.newPasswordLabel')"
          :placeholder="t('identity.security.newPasswordPlaceholder')"
          :disabled="punitiveBlocked"
        />
        <DkButton
          variant="tonal"
          size="sm"
          icon="sparkles"
          :disabled="punitiveBlocked"
          @click="fillRandomPassword"
        >
          {{ t('identity.users.generatePassword') }}
        </DkButton>
      </div>

      <div class="dk-sec-footer">
        <DkButton
          variant="danger"
          size="sm"
          icon="lock"
          :disabled="punitiveBlocked"
          @click="resetPwdConfirmOpen = true"
        >
          {{ t('identity.security.resetPasswordAction') }}
        </DkButton>
      </div>
    </DkElevatedCard>

    <!-- 2. Active Login Sessions -->
    <DkElevatedCard padding="md">
      <div class="dk-sec-head">
        <div class="dk-sec-title-group">
          <DkIcon name="monitor" :size="17" />
          <h3 class="dk-sec-title">{{ t('identity.security.sessionsTitle') }}</h3>
          <DkBadge tone="neutral" size="sm">{{ sessionsQ.data.value?.length ?? 0 }}</DkBadge>
        </div>
        <DkStack direction="row" gap="xs" align="center">
          <DkButton
            variant="text"
            size="sm"
            icon="refresh"
            :loading="sessionsQ.isFetching.value"
            @click="sessionsQ.refetch()"
          >
            {{ t('identity.common.refresh') }}
          </DkButton>
          <DkButton
            v-if="canModerate && (sessionsQ.data.value?.length ?? 0) > 0"
            variant="danger"
            size="sm"
            icon="log-out"
            :disabled="punitiveBlocked"
            @click="kickAllOpen = true"
          >
            {{ t('identity.security.kickAllAction') }}
          </DkButton>
        </DkStack>
      </div>

      <DkSkeleton v-if="sessionsQ.isLoading.value" variant="queue" :lines="2" />
      <DkEmptyState
        v-else-if="(sessionsQ.data.value?.length ?? 0) === 0"
        icon="monitor"
        :title="t('identity.security.sessionsEmpty')"
      />
      <DkStack v-else gap="xs">
        <DkTonalRow v-for="s in sessionsQ.data.value" :key="s.sessionId">
          <DkStack gap="xs" class="dk-sec-item-meta">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText variant="body-strong">{{ s.userAgent || s.sessionId.slice(0, 12) }}</DkText>
              <DkBadge v-if="s.trusted" tone="success" size="sm">{{ t('identity.security.sessionTrusted') }}</DkBadge>
            </DkStack>
            <DkText variant="caption" tone="muted">
              {{ s.maskedIp || '—' }}
              <template v-if="s.geoCountry || s.geoCity"> · {{ [s.geoCountry, s.geoRegion, s.geoCity].filter(Boolean).join(' ') }}</template>
              · {{ t('identity.security.sessionLastSeen') }}: {{ formatDateTime(s.lastSeenAt) }}
            </DkText>
          </DkStack>
          <DkButton
            v-if="canModerate"
            variant="text"
            size="sm"
            icon="x"
            :disabled="punitiveBlocked"
            :loading="revokingSessionId === s.sessionId"
            @click="kickSingleSession(s.sessionId)"
          >
            {{ t('identity.security.kickSingleAction') }}
          </DkButton>
        </DkTonalRow>
      </DkStack>
    </DkElevatedCard>

    <!-- 3. Two-Factor Authentication -->
    <DkElevatedCard padding="md">
      <div class="dk-sec-head">
        <div class="dk-sec-title-group">
          <DkIcon name="shield-check" :size="17" />
          <h3 class="dk-sec-title">{{ t('identity.security.twoFactorTitle') }}</h3>
        </div>
        <DkBadge :tone="twoFactorQ.data.value?.enabled ? 'success' : 'neutral'" size="sm">
          {{ twoFactorLabel }}
        </DkBadge>
      </div>

      <DkSkeleton v-if="twoFactorQ.isLoading.value" variant="queue" :lines="1" />
      <DkStack v-else-if="twoFactorQ.data.value" gap="xs">
        <DkTonalRow>
          <span>{{ t('identity.security.twoFactorMethod') }}</span>
          <DkText variant="body-strong">{{ twoFactorLabel }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="twoFactorQ.data.value.createdAt">
          <span>{{ t('identity.security.twoFactorEnabledAt') }}</span>
          <DkText tabular>{{ formatDateTime(twoFactorQ.data.value.createdAt) }}</DkText>
        </DkTonalRow>
        <div v-if="canModerate && twoFactorQ.data.value.enabled" class="dk-sec-footer">
          <DkButton
            variant="danger"
            size="sm"
            icon="shield-off"
            :disabled="punitiveBlocked"
            @click="unbind2faOpen = true"
          >
            {{ t('identity.security.unbind2faAction') }}
          </DkButton>
        </div>
      </DkStack>
    </DkElevatedCard>

    <!-- 4. Passkeys -->
    <DkElevatedCard padding="md">
      <div class="dk-sec-head">
        <div class="dk-sec-title-group">
          <DkIcon name="fingerprint" :size="17" />
          <h3 class="dk-sec-title">{{ t('identity.security.passkeysTitle') }}</h3>
          <DkBadge tone="neutral" size="sm">{{ passkeysQ.data.value?.items.length ?? 0 }}</DkBadge>
        </div>
      </div>

      <DkSkeleton v-if="passkeysQ.isLoading.value" variant="queue" :lines="2" />
      <DkEmptyState
        v-else-if="(passkeysQ.data.value?.items.length ?? 0) === 0"
        icon="key"
        :title="t('identity.security.passkeysEmpty')"
      />
      <DkStack v-else gap="xs">
        <DkTonalRow v-for="pk in passkeysQ.data.value?.items ?? []" :key="pk.credentialId">
          <DkStack gap="xs" class="dk-sec-item-meta">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText variant="body-strong">{{ pk.label || pk.credentialId.slice(0, 14) }}</DkText>
              <DkBadge v-if="pk.cloneWarning" tone="danger" size="sm">{{ t('identity.security.passkeyCloneWarning') }}</DkBadge>
              <DkBadge v-for="tr in pk.transports" :key="tr" tone="neutral" size="sm">{{ tr }}</DkBadge>
            </DkStack>
            <DkText variant="caption" tone="muted">
              {{ formatDateTime(pk.createdAt) }}
              <template v-if="pk.lastUsedAt"> · {{ t('identity.security.sessionLastSeen') }}: {{ formatDateTime(pk.lastUsedAt) }}</template>
            </DkText>
          </DkStack>
          <DkButton
            v-if="canModerate"
            variant="danger"
            size="sm"
            icon="trash"
            :disabled="punitiveBlocked"
            @click="promptUnbindPasskey(pk)"
          >
            {{ t('identity.security.passkeyUnbindAction') }}
          </DkButton>
        </DkTonalRow>
      </DkStack>
    </DkElevatedCard>

    <!-- 5. Personal Access Tokens -->
    <DkElevatedCard padding="md">
      <div class="dk-sec-head">
        <div class="dk-sec-title-group">
          <DkIcon name="key" :size="17" />
          <h3 class="dk-sec-title">{{ t('identity.security.tokensTitle') }}</h3>
          <DkBadge tone="neutral" size="sm">{{ tokensQ.data.value?.items.length ?? 0 }}</DkBadge>
        </div>
      </div>

      <DkSkeleton v-if="tokensQ.isLoading.value" variant="queue" :lines="2" />
      <DkEmptyState
        v-else-if="(tokensQ.data.value?.items.length ?? 0) === 0"
        icon="key"
        :title="t('identity.security.tokensEmpty')"
      />
      <DkStack v-else gap="xs">
        <DkTonalRow v-for="tok in tokensQ.data.value?.items ?? []" :key="tok.id">
          <DkStack gap="xs" class="dk-sec-item-meta">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText variant="body-strong">{{ tok.name }}</DkText>
              <DkText as="code" variant="mono" tone="muted">{{ tok.tokenPrefix }}…</DkText>
              <DkBadge
                :tone="tok.status === 'active' ? 'success' : tok.status === 'revoked' ? 'danger' : 'neutral'"
                size="sm"
              >
                {{ te(null, tok.status) }}
              </DkBadge>
            </DkStack>
            <DkText variant="caption" tone="muted">
              {{ tok.scopes.join(', ') }}
              · {{ t('identity.security.sessionExpires') }}: {{ formatDateTime(new Date(tok.expiresAt).toISOString()) }}
            </DkText>
          </DkStack>
          <DkButton
            v-if="canModerate && tok.status === 'active'"
            variant="text"
            size="sm"
            icon="x"
            :disabled="punitiveBlocked"
            :loading="revokingTokenId === tok.id"
            @click="revokeToken(tok)"
          >
            {{ t('identity.security.tokenRevokeAction') }}
          </DkButton>
        </DkTonalRow>
      </DkStack>
    </DkElevatedCard>

    <!-- Confirmation Dialogs -->
    <DkConfirmDangerDialog
      v-model:open="resetPwdConfirmOpen"
      :title="t('identity.security.resetPasswordConfirmTitle')"
      :impact-summary="t('identity.security.resetPasswordConfirmImpact', { uid })"
      confirm-keyword="RESET"
      :require-reason="false"
      :reason-label="t('identity.common.auditReason')"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.security.resetPasswordAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="resetPwdSubmitting"
      @confirm="confirmResetPassword"
    />

    <DkConfirmDangerDialog
      v-model:open="kickAllOpen"
      :title="t('identity.security.kickAllConfirmTitle')"
      :impact-summary="t('identity.security.kickAllConfirmImpact', { uid })"
      :require-reason="false"
      :confirm-label="t('identity.security.kickAllAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="kickAllSubmitting"
      @confirm="confirmKickAll"
    />

    <DkConfirmDangerDialog
      v-model:open="unbind2faOpen"
      :title="t('identity.security.unbind2faConfirmTitle')"
      :impact-summary="t('identity.security.unbind2faConfirmImpact', { uid })"
      confirm-keyword="UNBIND"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.security.unbind2faAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="unbind2faSubmitting"
      @confirm="confirmUnbind2FA"
    />

    <DkConfirmDangerDialog
      v-model:open="unbindPasskeyOpen"
      :title="t('identity.security.passkeyUnbindConfirmTitle')"
      :impact-summary="t('identity.security.passkeyUnbindConfirmImpact', { uid, label: unbindPasskeyTarget?.label || unbindPasskeyTarget?.credentialId || '' })"
      :require-reason="false"
      :confirm-label="t('identity.security.passkeyUnbindAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="unbindPasskeySubmitting"
      @confirm="confirmUnbindPasskey"
    />
  </DkStack>
</template>

<style scoped>
.dk-sec-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 10px;
}

.dk-sec-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-sec-title {
  margin: 0;
  font-size: var(--dk-text-subhead);
  font-weight: var(--dk-weight-semibold);
}

.dk-sec-desc {
  margin: 0 0 12px;
  font-size: var(--dk-text-sm);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-sec-banner {
  margin-bottom: 12px;
}

.dk-pwd-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.dk-pwd-row > :first-child {
  flex: 1 1 auto;
}

.dk-sec-footer {
  margin-top: 12px;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.dk-sec-item-meta {
  min-width: 0;
}
</style>
