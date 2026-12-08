<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkButton, DkDialog, DkField, useToast } from '@dokidoki/ui'
import { ref } from 'vue'
import { useAuth } from '../composables/useAuth.ts'

const auth = useAuth()
const { t } = useConsoleI18n()
const toast = useToast()

const identifier = ref(auth.profile.value?.username ?? '')
const password = ref('')
const totpCode = ref('')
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
    password.value = ''
    totpCode.value = ''
    toast.success(t('auth.reauthSuccess'))
  } catch (err) {
    reportApiErrorToast(err, t('auth.loginFailed'))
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
    <form class="dk-auth-form" @submit.prevent="submit">
      <DkField v-model="identifier" :label="t('auth.identifier')" autocomplete="username" required />
      <DkField
        v-model="password"
        type="password"
        :label="t('auth.password')"
        autocomplete="current-password"
        required
      />
      <DkField
        v-model="totpCode"
        :label="t('auth.totpOptional')"
        autocomplete="one-time-code"
      />
    </form>

    <template #footer>
      <DkButton variant="filled" :loading="submitting" @click="submit">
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
</style>
