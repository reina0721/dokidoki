<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkButton, DkElevatedCard, DkField, DkIcon, useToast } from '@dokidoki/ui'
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../composables/useAuth.ts'

definePageMeta({
  layout: false,
})

const auth = useAuth()
const { t } = useConsoleI18n()
const toast = useToast()
const route = useRoute()
const router = useRouter()

const identifier = ref('')
const password = ref('')
const totpCode = ref('')
const show2fa = ref(false)
const submitting = ref(false)

async function submit() {
  if (!identifier.value.trim() || !password.value) return
  submitting.value = true
  try {
    await auth.login({
      identifier: identifier.value,
      password: password.value,
      totpCode: totpCode.value || undefined,
    })
    toast.success(t('auth.loginSuccess'))
    const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/'
    await router.push(redirect.startsWith('/') ? redirect : '/')
  } catch (err) {
    reportApiErrorToast(err, t('auth.loginFailed'))
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <main class="dk-login-page">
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

      <form class="dk-login-form" @submit.prevent="submit">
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
          @enter="submit"
        />

        <button
          v-if="!show2fa"
          type="button"
          class="dk-login-toggle"
          @click="show2fa = true"
        >
          {{ t('auth.have2faCode') }}
        </button>
        <DkField
          v-else
          v-model="totpCode"
          :label="t('auth.totpOptional')"
          autocomplete="one-time-code"
          @enter="submit"
        />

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
  </main>
</template>

<style scoped>
.dk-login-page {
  min-height: 100vh;
  display: grid;
  place-items: center;
  padding: 24px;
  background: var(--md-sys-color-surface-container-low);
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
  border: none;
  background: transparent;
  color: var(--md-sys-color-primary);
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
  padding: 0;
}

.dk-login-submit {
  width: 100%;
  margin-top: 4px;
}
</style>
