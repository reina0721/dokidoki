<script setup lang="ts">
import type { PermissionRequirement } from '@dokidoki/contracts'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkButton, DkDialog, DkField, useToast } from '@dokidoki/ui'
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuth } from '../composables/useAuth.ts'
import { usePermission } from '../composables/usePermission.ts'

const auth = useAuth()
const { can } = usePermission()
const { t } = useConsoleI18n()
const toast = useToast()
const route = useRoute()
const router = useRouter()

const identifier = ref(auth.profile.value?.username ?? '')
const password = ref('')
const totpCode = ref('')
const show2fa = ref(false)
const submitting = ref(false)

watch(
  () => auth.reauthOpen.value,
  (isOpen) => {
    if (!isOpen) return
    if (auth.profile.value?.username) {
      identifier.value = auth.profile.value.username
    }
    password.value = ''
    totpCode.value = ''
    show2fa.value = false
  },
  { immediate: true },
)

async function submit() {
  if (submitting.value || !identifier.value.trim() || !password.value) return
  submitting.value = true
  try {
    const { accountChanged } = await auth.reauthenticateInPlace({
      identifier: identifier.value,
      password: password.value,
      totpCode: totpCode.value || undefined,
    })
    password.value = ''
    totpCode.value = ''
    toast.success(t('auth.reauthSuccess'))
    if (accountChanged) {
      const req = route.meta?.permissions as PermissionRequirement | undefined
      if (req && !can(req)) {
        await router.replace('/?denied=1')
      }
    }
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
        @enter="submit"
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
      <DkField
        v-else
        v-model="totpCode"
        :label="t('auth.totpOptional')"
        autocomplete="one-time-code"
        @enter="submit"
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

.dk-auth-form__toggle {
  align-self: flex-start;
}
</style>
