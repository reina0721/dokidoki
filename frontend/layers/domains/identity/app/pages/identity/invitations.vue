<script setup lang="ts">
import { isApiError } from '@dokidoki/contracts'
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkAnimatedList,
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkSection,
  DkStack,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
} from '@dokidoki/ui'
import { computed, ref } from 'vue'
import {
  normalizeInvitationCode,
  type AdminInvitationAssignee,
} from '../../api/identityApi.ts'
import { useIdentityApi } from '../../composables/useIdentityQueries.ts'

type LookupResult =
  | { kind: 'claimed'; data: AdminInvitationAssignee; available: boolean | null }
  | { kind: 'unclaimed'; code: string; available: boolean | null }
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
const hasLookedUp = ref(false)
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

let lookupRevision = 0
async function runLookup(rawCode?: string) {
  if (!canRead.value) return
  const code = normalizeInvitationCode(rawCode ?? codeInput.value)
  codeInput.value = code
  if (!codePattern.test(code)) {
    toast.warning(t('identity.invitations.invalidCodeHint'))
    return
  }

  const revision = ++lookupRevision
  lookingUp.value = true
  try {
    const availPromise = api
      .checkInvitationAvailability(code)
      .then(r => r.available)
      .catch(() => null)

    try {
      const [assignee, available] = await Promise.all([
        api.inspectAdminInvitation(code),
        availPromise,
      ])
      if (revision !== lookupRevision) return
      result.value = { kind: 'claimed', data: assignee, available }
      hasLookedUp.value = true
      recordRecent(code)
    } catch (err) {
      if (revision !== lookupRevision) return
      if (isApiError(err) && err.status === 409) {
        const available = await availPromise
        if (revision !== lookupRevision) return
        result.value = { kind: 'unclaimed', code, available }
        hasLookedUp.value = true
        recordRecent(code)
        return
      }
      if (isApiError(err) && err.status === 404) {
        result.value = { kind: 'not_found', code }
        hasLookedUp.value = true
        return
      }
      reportApiErrorToast(err, t('identity.invitations.lookupFailed'))
    }
  } finally {
    if (revision === lookupRevision) lookingUp.value = false
  }
}

function promptRevoke(code: string) {
  if (!canWrite.value) return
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
  if (!canWrite.value || !code) return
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
  <DkWorkPage class="dk-invitations-page" :title="t('identity.invitations.title')" :description="t('identity.invitations.subtitle')">
    <DkElevatedCard padding="lg">
      <DkStack gap="md">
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

        <DkStack v-if="recentCodes.length > 0" gap="sm">
          <DkText variant="caption" tone="muted">{{ t('identity.invitations.recentLookups') }}</DkText>
          <DkAnimatedList gap="sm">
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
          </DkAnimatedList>
        </DkStack>
      </DkStack>
    </DkElevatedCard>

    <DkSection padding="lg">
      <DkAsyncBoundary
        :loading="lookingUp"
        :resolved="hasLookedUp"
        :has-data="Boolean(result)"
        :empty="!result"
        skeleton-variant="detail"
        :skeleton-lines="4"
        empty-icon="ticket"
        :empty-title="t('identity.invitations.emptyTitle')"
        :empty-description="t('identity.invitations.emptyDesc')"
      >
        <DkEmptyState
          v-if="result?.kind === 'not_found'"
          icon="alert-triangle"
          :title="t('identity.invitations.notFoundTitle')"
          :description="t('identity.invitations.notFoundDesc', { code: result.code })"
        />

        <DkStack v-else-if="result?.kind === 'unclaimed'" gap="sm">
          <DkStack direction="row" justify="between" align="center" wrap>
            <DkStack direction="row" gap="sm" align="center">
              <DkIcon name="ticket" :size="18" />
              <code class="dk-result-code">{{ result.code }}</code>
            </DkStack>
            <DkBadge :tone="result.available ? 'success' : 'neutral'" size="md">
              {{ result.available === null ? t('identity.invitations.stateUnknown') : result.available ? t('identity.invitations.stateAvailable') : t('identity.invitations.stateDisabled') }}
            </DkBadge>
          </DkStack>

          <DkTonalRow>
            <span>{{ t('identity.invitations.claimStatus') }}</span>
            <DkBadge tone="info" size="sm">{{ t('identity.invitations.unclaimedBadge') }}</DkBadge>
          </DkTonalRow>

          <DkStack v-if="canWrite && result.available" direction="row" justify="end">
            <DkButton variant="danger" icon="trash" @click="promptRevoke(result.code)">
              {{ t('identity.invitations.revokeAction') }}
            </DkButton>
          </DkStack>
        </DkStack>

        <DkStack v-else-if="result?.kind === 'claimed'" gap="sm">
          <DkStack direction="row" justify="between" align="center" wrap>
            <DkStack direction="row" gap="sm" align="center">
              <DkIcon name="ticket" :size="18" />
              <code class="dk-result-code">{{ result.data.code }}</code>
            </DkStack>
            <DkBadge tone="primary" icon="user-check" size="md">
              {{ t('identity.invitations.claimedBadge') }}
            </DkBadge>
          </DkStack>

          <DkTonalRow>
            <span>{{ t('identity.invitations.assigneeUid') }}</span>
            <DkStack direction="row" gap="sm" align="center">
              <strong class="dk-tabular">#{{ result.data.assigneeUid }}</strong>
              <DkButton
                variant="tonal"
                size="sm"
                icon="external-link"
                @click="navigateToEntity({ kind: 'account', uid: result.data.assigneeUid, accountId: result.data.assigneeAccountId })"
              >
                {{ t('identity.rbac.openUserDrawer') }}
              </DkButton>
            </DkStack>
          </DkTonalRow>

          <DkTonalRow>
            <span>{{ t('identity.invitations.assigneeAccountId') }}</span>
            <DkText as="code" variant="mono">{{ result.data.assigneeAccountId }}</DkText>
          </DkTonalRow>

          <DkTonalRow v-if="result.data.usedAt">
            <span>{{ t('identity.invitations.usedAt') }}</span>
            <DkText tabular>{{ formatDateTime(result.data.usedAt) }}</DkText>
          </DkTonalRow>

          <DkStack v-if="canWrite" direction="row" justify="end">
            <DkButton variant="danger" icon="trash" @click="promptRevoke(result.data.code)">
              {{ t('identity.invitations.revokeAction') }}
            </DkButton>
          </DkStack>
        </DkStack>
      </DkAsyncBoundary>
    </DkSection>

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
  </DkWorkPage>
</template>

<style scoped>
.dk-lookup-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--dk-space-3, 12px);
}

.dk-lookup-bar > :first-child {
  flex: 1 1 260px;
  max-width: 420px;
}

.dk-lookup-actions {
  display: flex;
  align-items: center;
  gap: var(--dk-space-2, 8px);
  padding-top: 21px;
}

.dk-result-code {
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-md);
  font-weight: var(--dk-weight-bold);
  letter-spacing: 0.04em;
}
</style>
