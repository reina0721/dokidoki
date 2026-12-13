<script setup lang="ts">
import { ApiError } from '@dokidoki/contracts'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBanner,
  DkButton,
  DkCollapse,
  DkElevatedCard,
  DkField,
  DkIcon,
  DkIconButton,
  DkSelect,
  useToast,
} from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../composables/useAuth.ts'

definePageMeta({
  layout: false,
})

const auth = useAuth()
const { t, locale, supportedLocales, localeLabels } = useConsoleI18n()
const toast = useToast()
const route = useRoute()
const router = useRouter()

const themeIcon = computed(() => {
  const mode = auth.visualSettings.value.themeType
  if (mode === 'system') return 'monitor'
  return mode === 'dark' ? 'moon' : 'sun'
})
const localeOptions = computed(() =>
  supportedLocales.map(code => ({
    value: code,
    label: localeLabels[code] ?? code,
  })),
)

function nextThemeMode(): 'system' | 'light' | 'dark' {
  const current = auth.visualSettings.value.themeType
  const osDark = auth.systemDark.value
  if (current === 'system') return osDark ? 'light' : 'dark'
  if (current === (osDark ? 'light' : 'dark')) return osDark ? 'dark' : 'light'
  return 'system'
}

async function toggleTheme() {
  try {
    await auth.updateVisualSettings({ themeType: nextThemeMode() })
  } catch (err) {
    reportApiErrorToast(err)
  }
}

async function onLocaleChange(next: string) {
  try {
    await auth.updateVisualSettings({ locale: next })
  } catch (err) {
    reportApiErrorToast(err)
  }
}

interface InlineLoginAlert {
  tone: 'danger' | 'warning'
  title: string
  message: string
  code?: string
  pendingDeactivationCancel?: boolean
}

const identifier = ref('')
const password = ref('')
const totpCode = ref('')
const challengeEmail = ref('')
const verificationCode = ref('')
const show2fa = ref(false)
const showEmailChallenge = ref(false)
const sendingEmailCode = ref(false)
const submitting = ref(false)
const inlineAlert = ref<InlineLoginAlert | null>(null)

const activeAlert = computed<InlineLoginAlert | null>(() => {
  if (inlineAlert.value) return inlineAlert.value
  const forced = auth.forcedLogoutNotice.value
  if (!forced) return null
  return {
    tone: 'danger',
    title: t('auth.forcedLogoutTitle'),
    message: forced.message,
    code: forced.code,
  }
})

watch([identifier, password], () => {
  if (inlineAlert.value && !show2fa.value && !showEmailChallenge.value) {
    inlineAlert.value = null
  } else if (inlineAlert.value?.pendingDeactivationCancel) {
    inlineAlert.value = null
  }
  if (auth.forcedLogoutNotice.value) {
    auth.dismissForcedLogoutNotice()
  }
})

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

async function submit(cancelDeactivation = false) {
  if (submitting.value || !identifier.value.trim() || !password.value) return
  submitting.value = true
  inlineAlert.value = null
  auth.dismissForcedLogoutNotice()
  try {
    await auth.login({
      identifier: identifier.value,
      password: password.value,
      totpCode: totpCode.value || undefined,
      verificationCode: verificationCode.value || undefined,
      cancelDeactivation: cancelDeactivation || undefined,
    })
    toast.success(t('auth.loginSuccess'))
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    await router.push(redirect.startsWith('/') ? redirect : '/')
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
  <main class="dk-login-page">
    <header class="dk-login-topbar">
      <div class="dk-login-topbar__tools">
        <div class="dk-login-locale-wrap">
          <DkSelect
            icon="globe"
            appearance="compact"
            :model-value="locale"
            :options="localeOptions"
            :label="t('i18n.switchLanguage')"
            class="dk-login-locale-select"
            @update:model-value="onLocaleChange"
          />
        </div>
        <DkIconButton
          :icon="themeIcon"
          :label="t('auth.setup.toggleTheme')"
          @click="toggleTheme"
        />
      </div>
    </header>
    <div class="dk-login-center">
      <DkElevatedCard padding="lg" :level="2" class="dk-login-card">
        <div class="dk-login-brand">
          <div class="dk-login-brand__mark">
            <DkIcon name="shield-check" :size="22" />
          </div>
          <div>
            <h1 class="dk-login-brand__title">{{ t('auth.consoleTitle') }}</h1>
            <p class="dk-login-brand__sub">{{ t('auth.consoleSubtitle') }}</p>
          </div>
        </div>

        <DkBanner
          v-if="activeAlert"
          :tone="activeAlert.tone"
          :title="activeAlert.title"
        >
          <span>{{ activeAlert.message }}</span>
          <code v-if="activeAlert.code" class="dk-login-alert-code">{{ activeAlert.code }}</code>
          <template v-if="activeAlert.pendingDeactivationCancel" #actions>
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

        <form class="dk-login-form" @submit.prevent="submit(false)">
          <DkField
            v-model="identifier"
            :label="t('auth.identifier')"
            :placeholder="t('auth.identifierPlaceholder')"
            autocomplete="username"
            required
          />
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
            variant="text" size="sm" class="dk-login-toggle"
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
            <div class="dk-login-email-challenge">
              <div class="dk-login-email-row">
                <DkField
                  v-model="challengeEmail"
                  type="email"
                  :label="t('auth.emailForCodeLabel')"
                  :placeholder="t('auth.emailForCodePlaceholder')"
                  autocomplete="email"
                  class="dk-login-email-field"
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

          <DkButton
            type="submit"
            variant="filled"
            icon="shield-check"
            :loading="submitting"
            class="dk-login-submit"
          >
            {{ t('auth.signIn') }}
          </DkButton>
        </form>
      </DkElevatedCard>
    </div>
  </main>
</template>

<style scoped>
.dk-login-page {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  padding: 16px 24px 32px;
  background: var(--md-sys-color-surface-container-low);
}

.dk-login-topbar {
  display: flex;
  justify-content: flex-end;
  max-width: 1120px;
  width: 100%;
  margin: 0 auto;
}

.dk-login-topbar__tools {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px 4px 12px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-lowest);
  box-shadow: var(--dk-shadow-card);
}

.dk-login-locale-wrap {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-login-locale-select {
  max-inline-size: 11rem;
}

.dk-login-center {
  flex: 1;
  display: grid;
  place-items: center;
  padding: 20px 0;
}

.dk-login-card {
  width: min(420px, 100%);
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.dk-login-brand {
  display: flex;
  align-items: center;
  gap: 14px;
}

.dk-login-brand__mark {
  width: 44px;
  height: 44px;
  border-radius: var(--dk-radius-md);
  display: grid;
  place-items: center;
  background: var(--md-sys-color-primary);
  color: var(--md-sys-color-on-primary);
}

.dk-login-brand__title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}

.dk-login-brand__sub {
  margin: 2px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-login-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-login-toggle {
  align-self: flex-start;
}

.dk-login-alert-code {
  display: inline-block;
  margin-top: 4px;
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
  opacity: 0.85;
}

.dk-login-email-challenge {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-login-email-row {
  display: flex;
  align-items: flex-end;
  gap: 8px;
}

.dk-login-email-field {
  flex: 1 1 auto;
  min-inline-size: 0;
}

.dk-login-submit {
  width: 100%;
  margin-top: 4px;
}
</style>
