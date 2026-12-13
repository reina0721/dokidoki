<script setup lang="ts">
import { ApiError, type PermissionRequirement } from '@dokidoki/contracts'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBanner, DkButton, DkCollapse, DkDialog, DkField, useToast } from '@dokidoki/ui'
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../composables/useAuth.ts'
import { usePermission } from '../composables/usePermission.ts'

interface InlineReauthAlert {
  tone: 'danger' | 'warning'
  title: string
  message: string
  code?: string
  pendingDeactivationCancel?: boolean
}

const auth = useAuth()
const { can } = usePermission()
const { t } = useConsoleI18n()
const toast = useToast()
const route = useRoute()
const router = useRouter()

const identifier = ref(auth.profile.value?.username ?? '')
const password = ref('')
const totpCode = ref('')
const challengeEmail = ref('')
const verificationCode = ref('')
const show2fa = ref(false)
const showEmailChallenge = ref(false)
const sendingEmailCode = ref(false)
const submitting = ref(false)
const inlineAlert = ref<InlineReauthAlert | null>(null)

watch(
  () => auth.reauthOpen.value,
  (isOpen) => {
    if (!isOpen) return
    if (auth.profile.value?.username) {
      identifier.value = auth.profile.value.username
    }
    password.value = ''
    totpCode.value = ''
    challengeEmail.value = ''
    verificationCode.value = ''
    show2fa.value = false
    showEmailChallenge.value = false
    inlineAlert.value = null
  },
  { immediate: true },
)

async function requestEmailCode() {
  const targetEmail = (challengeEmail.value.trim() || (identifier.value.includes('@') ? identifier.value.trim() : ''))
  if (sendingEmailCode.value || !targetEmail.includes('@')) return
  challengeEmail.value = targetEmail
  sendingEmailCode.value = true
  try {
    await auth.sendLoginEmailCode(targetEmail)
    toast.success(t('auth.emailCodeSent'))
  } catch (err) {
    reportApiErrorToast(err, t('auth.emailCodeSendFailed'))
  } finally {
    sendingEmailCode.value = false
  }
}

async function switchAccount() {
  await auth.logout()
  await router.push('/login')
}

async function submit(cancelDeactivation = false) {
  if (submitting.value || !identifier.value.trim() || !password.value) return
  submitting.value = true
  inlineAlert.value = null
  try {
    const { accountChanged } = await auth.reauthenticateInPlace({
      identifier: identifier.value,
      password: password.value,
      totpCode: totpCode.value || undefined,
      verificationCode: verificationCode.value || undefined,
      cancelDeactivation: cancelDeactivation || undefined,
    })
    password.value = ''
    totpCode.value = ''
    verificationCode.value = ''
    toast.success(t('auth.reauthSuccess'))
    if (accountChanged) {
      const req = route.meta?.permissions as PermissionRequirement | undefined
      if (req && !can(req)) {
        await router.replace('/?denied=1')
      }
    }
  } catch (err) {
    reportApiErrorToast(err, t('auth.loginFailed'))
    if (err instanceof ApiError) {
      if (err.code === 'accounts.totp_required' || err.code === 'accounts.totp_invalid') {
        show2fa.value = true
        inlineAlert.value = {
          tone: err.code === 'accounts.totp_required' ? 'warning' : 'danger',
          title: t('auth.totpRequiredTitle'),
          message: err.message,
          code: err.code,
        }
      } else if (err.code === 'accounts.email_code_required' || err.code === 'accounts.email_code_invalid') {
        showEmailChallenge.value = true
        if (!challengeEmail.value && identifier.value.includes('@')) {
          challengeEmail.value = identifier.value.trim()
        }
        inlineAlert.value = {
          tone: err.code === 'accounts.email_code_required' ? 'warning' : 'danger',
          title: t('auth.emailCodeRequiredTitle'),
          message: err.message,
          code: err.code,
        }
      } else if (err.code === 'accounts.account_deactivating') {
        inlineAlert.value = {
          tone: 'warning',
          title: t('auth.deactivationPendingTitle'),
          message: err.message || t('auth.deactivationPendingDesc'),
          code: err.code,
          pendingDeactivationCancel: true,
        }
      } else {
        inlineAlert.value = {
          tone: 'danger',
          title: t('auth.loginFailed'),
          message: err.message,
          code: err.code,
        }
      }
    } else {
      inlineAlert.value = {
        tone: 'danger',
        title: t('auth.loginFailed'),
        message: err instanceof Error ? err.message : t('auth.loginFailed'),
      }
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <DkDialog
    v-model:open="auth.reauthOpen.value"
    :title="t('auth.reauthTitle')"
    :description="t('auth.reauthDesc')"
    size="sm"
    :dismissible="false"
  >
    <form class="dk-auth-form" @submit.prevent="submit(false)">
      <DkBanner
        v-if="inlineAlert"
        :tone="inlineAlert.tone"
        :title="inlineAlert.title"
      >
        <span>{{ inlineAlert.message }}</span>
        <code v-if="inlineAlert.code" class="dk-auth-form__code">{{ inlineAlert.code }}</code>
        <template v-if="inlineAlert.pendingDeactivationCancel" #actions>
          <DkButton
            variant="tonal"
            size="sm"
            :loading="submitting"
            @click="submit(true)"
          >
            {{ t('auth.cancelDeactivationAndSignIn') }}
          </DkButton>
        </template>
      </DkBanner>

      <DkField v-model="identifier" :label="t('auth.identifier')" autocomplete="username" required />
      <DkField
        v-model="password"
        type="password"
        :label="t('auth.password')"
        autocomplete="current-password"
        required
        @enter="submit(false)"
      />
      <DkButton
        v-if="!show2fa"
        variant="text"
        size="sm"
        class="dk-auth-form__toggle"
        @click="show2fa = true"
      >
        {{ t('auth.have2faCode') }}
      </DkButton>
      <DkCollapse :open="show2fa">
        <DkField
          v-model="totpCode"
          :label="t('auth.totpOptional')"
          autocomplete="one-time-code"
          @enter="submit(false)"
        />
      </DkCollapse>

      <DkCollapse :open="showEmailChallenge">
        <div class="dk-auth-form__email-challenge">
          <div class="dk-auth-form__email-row">
            <DkField
              v-model="challengeEmail"
              type="email"
              :label="t('auth.emailForCodeLabel')"
              :placeholder="t('auth.emailForCodePlaceholder')"
              autocomplete="email"
              class="dk-auth-form__email-field"
            />
            <DkButton
              variant="tonal"
              size="sm"
              :loading="sendingEmailCode"
              :disabled="!(challengeEmail.trim() || identifier.trim()).includes('@')"
              @click="requestEmailCode"
            >
              {{ t('auth.sendEmailCode') }}
            </DkButton>
          </div>
          <DkField
            v-model="verificationCode"
            :label="t('auth.emailCodeOptional')"
            autocomplete="one-time-code"
            @enter="submit(false)"
          />
        </div>
      </DkCollapse>
    </form>

    <template #footer>
      <DkButton variant="tonal" icon="log-out" :disabled="submitting" @click="switchAccount">
        {{ t('auth.switchAccount') }}
      </DkButton>
      <DkButton variant="filled" :loading="submitting" @click="submit(false)">
        {{ t('auth.reauthSubmit') }}
      </DkButton>
    </template>
  </DkDialog>
</template>

<style scoped>
.dk-auth-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-auth-form__toggle {
  align-self: flex-start;
}

.dk-auth-form__code {
  display: inline-block;
  margin-top: 4px;
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
  opacity: 0.85;
}

.dk-auth-form__email-challenge {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-auth-form__email-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.dk-auth-form__email-field {
  flex: 1 1 auto;
  min-inline-size: 0;
}
</style>
