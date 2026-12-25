<script setup lang="ts">
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { DkBadge, DkButton, DkDialog, DkField, useToast } from '~/ui'
import { ref, watch } from 'vue'
import { useHighSec } from '../composables/useHighSec.ts'

const highSec = useHighSec()
const { t } = useConsoleI18n()
const toast = useToast()

const password = ref('')
const totpCode = ref('')
const verificationCode = ref('')
const submitting = ref(false)
const passkeySubmitting = ref(false)

watch(highSec.modalOpen, open => {
  if (!open) {
    password.value = ''
    totpCode.value = ''
    verificationCode.value = ''
  }
})

async function submit() {
  if (!password.value || submitting.value || passkeySubmitting.value) return
  submitting.value = true
  try {
    const grant = await highSec.elevate({
      password: password.value,
      totpCode: totpCode.value || undefined,
      verificationCode: verificationCode.value || undefined,
    })
    password.value = ''
    totpCode.value = ''
    verificationCode.value = ''
    if (grant.elevated) toast.success(t('auth.highSecUnlocked'))
  } catch (err) {
    reportApiErrorToast(err, t('auth.highSecFailed'))
  } finally {
    submitting.value = false
  }
}

async function submitPasskey() {
  if (submitting.value || passkeySubmitting.value) return
  passkeySubmitting.value = true
  try {
    const grant = await highSec.elevateWithPasskey()
    if (grant.elevated) {
      password.value = ''
      totpCode.value = ''
      verificationCode.value = ''
      toast.success(t('auth.highSecUnlocked'))
    }
  } catch (err) {
    if (err instanceof DOMException && (err.name === 'NotAllowedError' || err.name === 'AbortError')) {
      return
    }
    reportApiErrorToast(err, t('auth.highSecFailed'))
  } finally {
    passkeySubmitting.value = false
  }
}
</script>

<template>
  <DkDialog
    v-model:open="highSec.modalOpen.value"
    :title="t('auth.highSecTitle')"
    :description="t('auth.highSecDesc')"
    size="sm"
    tier="security"
  >
    <div class="dk-highsec-notice">
      <DkBadge tone="warning" icon="shield-check">{{ t('auth.highSecServerSealed') }}</DkBadge>
    </div>

    <div v-if="highSec.passkeySupported" class="dk-highsec-passkey">
      <DkButton
        variant="tonal"
        icon="key-round"
        class="dk-highsec-passkey__btn"
        :disabled="submitting"
        :loading="passkeySubmitting"
        @click="submitPasskey"
      >
        {{ t('auth.highSecPasskey') }}
      </DkButton>
    </div>

    <form class="dk-auth-form" @submit.prevent="submit">
      <DkField
        v-model="password"
        type="password"
        :label="t('auth.password')"
        autocomplete="current-password"
        autofocus
        required
        @enter="submit"
      />
      <DkField
        v-model="totpCode"
        :label="t('auth.totpOptional')"
        autocomplete="one-time-code"
        @enter="submit"
      />
      <DkField
        v-model="verificationCode"
        :label="t('auth.emailCodeOptional')"
        autocomplete="one-time-code"
        @enter="submit"
      />
    </form>

    <template #footer>
      <DkButton variant="text" :disabled="submitting || passkeySubmitting" @click="highSec.modalOpen.value = false">
        {{ t('auth.cancel') }}
      </DkButton>
      <DkButton
        variant="security"
        icon="unlock"
        :disabled="!password || passkeySubmitting"
        :loading="submitting"
        @click="submit"
      >
        {{ t('auth.highSecConfirm') }}
      </DkButton>
    </template>
  </DkDialog>
</template>

<style scoped>
.dk-highsec-notice {
  margin-bottom: 12px;
}

.dk-highsec-passkey {
  margin-bottom: 14px;
}

.dk-highsec-passkey__btn {
  width: 100%;
}

.dk-auth-form {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
</style>
