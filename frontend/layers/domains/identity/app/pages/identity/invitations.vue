<script setup lang="ts">
import { isApiError } from '@dokidoki/contracts'
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkTonalRow,
  useToast,
} from '@dokidoki/ui'
import { computed, ref } from 'vue'
import {
  normalizeInvitationCode,
  type AdminInvitationAssignee,
} from '../../api/identityApi.ts'
import { useIdentityApi } from '../../composables/useIdentityQueries.ts'

type LookupResult =
  | { kind: 'claimed'; data: AdminInvitationAssignee; available: boolean }
  | { kind: 'unclaimed'; code: string; available: boolean }
  | { kind: 'not_found'; code: string }

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useIdentityApi()

const canRead = computed(() => can({ allOf: ['admin.invitations.read'] }))
const canWrite = computed(() => can({ allOf: ['admin.invitations.write'] }))

const codeInput = ref('')
const lookingUp = ref(false)
const result = ref<LookupResult | null>(null)
const recentCodes = ref<string[]>([])

const revokeDialogOpen = ref(false)
const revokeTargetCode = ref('')
const revokeSubmitting = ref(false)

const codePattern = /^[A-Z0-9]{4}-[A-Z0-9]{4}-[A-Z0-9]{4}$/
const normalizedInput = computed(() => normalizeInvitationCode(codeInput.value))
const inputValid = computed(() => codePattern.test(normalizedInput.value))

function recordRecent(code: string) {
  recentCodes.value = [code, ...recentCodes.value.filter(c => c !== code)].slice(0, 8)
}

async function runLookup(rawCode?: string) {
  const code = normalizeInvitationCode(rawCode ?? codeInput.value)
  codeInput.value = code
  if (!codePattern.test(code)) {
    toast.warning(t('identity.invitations.invalidCodeHint'))
    return
  }

  lookingUp.value = true
  try {
    const availPromise = api
      .checkInvitationAvailability(code)
      .then(r => r.available)
      .catch(() => false)

    try {
      const [assignee, available] = await Promise.all([
        api.inspectAdminInvitation(code),
        availPromise,
      ])
      result.value = { kind: 'claimed', data: assignee, available }
      recordRecent(code)
    } catch (err) {
      if (isApiError(err) && err.status === 409) {
        const available = await availPromise
        result.value = { kind: 'unclaimed', code, available }
        recordRecent(code)
        return
      }
      if (isApiError(err) && err.status === 404) {
        result.value = { kind: 'not_found', code }
        return
      }
      reportApiErrorToast(err, t('identity.invitations.lookupFailed'))
    }
  } finally {
    lookingUp.value = false
  }
}

function promptRevoke(code: string) {
  const normalized = normalizeInvitationCode(code)
  if (!codePattern.test(normalized)) {
    toast.warning(t('identity.invitations.invalidCodeHint'))
    return
  }
  revokeTargetCode.value = normalized
  revokeDialogOpen.value = true
}

async function confirmRevoke() {
  const code = revokeTargetCode.value
  if (!code) return
  revokeSubmitting.value = true
  try {
    await api.disableAdminInvitation(code)
    toast.success(t('identity.invitations.revokeSuccess', { code }))
    revokeDialogOpen.value = false
    if (result.value) {
      if (result.value.kind === 'unclaimed' && result.value.code === code) {
        result.value = { kind: 'unclaimed', code, available: false }
      } else if (result.value.kind === 'claimed' && result.value.data.code === code) {
        result.value = { ...result.value, available: false }
      }
    }
  } catch (err) {
    reportApiErrorToast(err, t('identity.invitations.revokeFailed'))
  } finally {
    revokeSubmitting.value = false
  }
}
</script>

<template>
  <div class="dk-invitations-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('identity.invitations.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('identity.invitations.subtitle') }}</p>
      </div>
    </header>

    <DkElevatedCard padding="lg">
      <div class="dk-lookup-bar">
        <DkField
          v-model="codeInput"
          :label="t('identity.invitations.codeLabel')"
          placeholder="ABCD-EFGH-JKLM"
          :supporting-text="t('identity.invitations.codeFormatHint')"
          :error="codeInput.trim() && !inputValid ? t('identity.invitations.invalidCodeHint') : undefined"
          @enter="runLookup()"
        />
        <div class="dk-lookup-actions">
          <DkButton
            v-if="canRead"
            variant="filled"
            icon="search"
            :disabled="!inputValid"
            :loading="lookingUp"
            @click="runLookup()"
          >
            {{ t('identity.invitations.lookupAction') }}
          </DkButton>
          <DkButton
            v-if="canWrite"
            variant="danger"
            icon="trash"
            :disabled="!inputValid"
            @click="promptRevoke(normalizedInput)"
          >
            {{ t('identity.invitations.revokeAction') }}
          </DkButton>
        </div>
      </div>

      <div v-if="recentCodes.length > 0" class="dk-recent-strip">
        <span class="dk-muted-copy">{{ t('identity.invitations.recentLookups') }}</span>
        <div class="dk-recent-pills">
          <DkButton
            v-for="code in recentCodes"
            :key="code"
            variant="tonal"
            size="sm"
            icon="ticket"
            @click="runLookup(code)"
          >
            {{ code }}
          </DkButton>
        </div>
      </div>
    </DkElevatedCard>

    <DkElevatedCard padding="lg">
      <DkEmptyState
        v-if="!result"
        icon="ticket"
        :title="t('identity.invitations.emptyTitle')"
        :description="t('identity.invitations.emptyDesc')"
      />

      <DkEmptyState
        v-else-if="result.kind === 'not_found'"
        icon="alert-triangle"
        :title="t('identity.invitations.notFoundTitle')"
        :description="t('identity.invitations.notFoundDesc', { code: result.code })"
      />

      <div v-else-if="result.kind === 'unclaimed'" class="dk-result-stack">
        <div class="dk-result-head">
          <div class="dk-result-title">
            <DkIcon name="ticket" :size="18" />
            <code class="dk-result-code">{{ result.code }}</code>
          </div>
          <DkBadge :tone="result.available ? 'success' : 'neutral'" size="md">
            {{ result.available ? t('identity.invitations.stateAvailable') : t('identity.invitations.stateDisabled') }}
          </DkBadge>
        </div>

        <DkTonalRow>
          <span>{{ t('identity.invitations.claimStatus') }}</span>
          <DkBadge tone="info" size="sm">{{ t('identity.invitations.unclaimedBadge') }}</DkBadge>
        </DkTonalRow>

        <div v-if="canWrite && result.available" class="dk-result-footer">
          <DkButton variant="danger" icon="trash" @click="promptRevoke(result.code)">
            {{ t('identity.invitations.revokeAction') }}
          </DkButton>
        </div>
      </div>

      <div v-else class="dk-result-stack">
        <div class="dk-result-head">
          <div class="dk-result-title">
            <DkIcon name="ticket" :size="18" />
            <code class="dk-result-code">{{ result.data.code }}</code>
          </div>
          <DkBadge tone="primary" icon="user-check" size="md">
            {{ t('identity.invitations.claimedBadge') }}
          </DkBadge>
        </div>

        <DkTonalRow>
          <span>{{ t('identity.invitations.assigneeUid') }}</span>
          <div class="dk-inline-actions">
            <strong class="dk-tabular">#{{ result.data.assigneeUid }}</strong>
            <DkButton
              variant="tonal"
              size="sm"
              icon="external-link"
              @click="navigateToEntity({ kind: 'account', uid: result.data.assigneeUid, accountId: result.data.assigneeAccountId })"
            >
              {{ t('identity.rbac.openUserDrawer') }}
            </DkButton>
          </div>
        </DkTonalRow>

        <DkTonalRow>
          <span>{{ t('identity.invitations.assigneeAccountId') }}</span>
          <code class="dk-mono-val">{{ result.data.assigneeAccountId }}</code>
        </DkTonalRow>

        <DkTonalRow v-if="result.data.usedAt">
          <span>{{ t('identity.invitations.usedAt') }}</span>
          <span>{{ formatDateTime(result.data.usedAt) }}</span>
        </DkTonalRow>

        <div v-if="canWrite" class="dk-result-footer">
          <DkButton variant="danger" icon="trash" @click="promptRevoke(result.data.code)">
            {{ t('identity.invitations.revokeAction') }}
          </DkButton>
        </div>
      </div>
    </DkElevatedCard>

    <DkConfirmDangerDialog
      v-model:open="revokeDialogOpen"
      :title="t('identity.invitations.revokeConfirmTitle')"
      :impact-summary="t('identity.invitations.revokeConfirmImpact', { code: revokeTargetCode })"
      :confirm-keyword="revokeTargetCode"
      :require-reason="false"
      :keyword-label="t('identity.common.confirmKeywordLabel')"
      :confirm-label="t('identity.invitations.revokeAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="revokeSubmitting"
      @confirm="confirmRevoke"
    />
  </div>
</template>

<style scoped>
.dk-invitations-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-lookup-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 12px;
}

.dk-lookup-bar > :first-child {
  flex: 1 1 260px;
  max-width: 420px;
}

.dk-lookup-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  padding-top: 4px;
}

.dk-recent-strip {
  margin-top: 14px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-recent-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-result-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-result-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 6px;
}

.dk-result-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-result-code {
  font-size: 16px;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.dk-inline-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.dk-mono-val {
  font-size: 12px;
  word-break: break-all;
}

.dk-result-footer {
  margin-top: 8px;
  display: flex;
  justify-content: flex-end;
}
</style>
