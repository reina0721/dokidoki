<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkField,
  DkGrid,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '~/ui'
import { computed, reactive, ref } from 'vue'
import type {
  NotificationsAdminSendSystemNoticeData,
  NotificationsSystemEventType,
} from '../api/communityApi.ts'
import { parseCsvPositiveInts, parseCsvStrings, useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canSend = computed(() => can({ allOf: ['admin.notifications.send'] }))

const eventTypeOptions = computed<DkSelectOption[]>(() => [
  { value: 'system_notice', label: t('community.broadcasts.event_system_notice') },
  { value: 'security_alert', label: t('community.broadcasts.event_security_alert') },
  { value: 'review_result', label: t('community.broadcasts.event_review_result') },
  { value: 'badge_grant', label: t('community.broadcasts.event_badge_grant') },
  { value: 'report_receipt', label: t('community.broadcasts.event_report_receipt') },
  { value: 'penalty', label: t('community.broadcasts.event_penalty') },
  { value: 'appeal_result', label: t('community.broadcasts.event_appeal_result') },
])

const form = reactive({
  eventType: 'system_notice' as NotificationsSystemEventType,
  title: '',
  summary: '',
  linkPath: '',
  targetKind: '',
  targetId: '',
  recipientUidsCsv: '',
  recipientAccountIdsCsv: '',
  broadcast: false,
})

const confirmOpen = ref(false)
const sending = ref(false)
const lastResult = ref<NotificationsAdminSendSystemNoticeData | null>(null)

const canSubmit = computed(() => {
  if (!form.title.trim()) return false
  if (form.broadcast) return true
  return (
    parseCsvPositiveInts(form.recipientUidsCsv).length > 0
    || parseCsvStrings(form.recipientAccountIdsCsv).length > 0
  )
})

function triggerSend() {
  if (!canSubmit.value) return
  if (form.broadcast) {
    confirmOpen.value = true
  } else {
    void executeSend()
  }
}

async function executeSend() {
  sending.value = true
  try {
    const uids = parseCsvPositiveInts(form.recipientUidsCsv)
    const accountIds = parseCsvStrings(form.recipientAccountIdsCsv)
    const res = await api.sendSystemNotification({
      eventType: form.eventType,
      title: form.title.trim(),
      summary: form.summary.trim() || undefined,
      linkPath: form.linkPath.trim() || undefined,
      targetKind: form.targetKind.trim() || undefined,
      targetId: form.targetId.trim() || undefined,
      recipientUids: !form.broadcast && uids.length > 0 ? uids : undefined,
      recipientAccountIds: !form.broadcast && accountIds.length > 0 ? accountIds : undefined,
      broadcast: form.broadcast,
    })
    lastResult.value = res
    toast.success(t('community.broadcasts.sendSuccess', { count: res.delivered }))
    confirmOpen.value = false
    form.title = ''
    form.summary = ''
  } catch (err) {
    reportApiErrorToast(err, t('community.broadcasts.sendFailed'))
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <DkSection :title="t('community.broadcasts.title')" :description="t('community.broadcasts.desc')">
      <DkStack gap="md">
        <DkGrid min-item-width="210px" gap="md">
          <DkSelect v-model="form.eventType" :label="t('community.broadcasts.eventTypeLabel')" :options="eventTypeOptions" />
          <DkField v-model="form.linkPath" :label="t('community.broadcasts.linkPathLabel')" placeholder="/announcements/..." :maxlength="512" />
        </DkGrid>

        <DkField v-model="form.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
        <DkField v-model="form.summary" type="textarea" :rows="4" :label="t('community.common.summary')" :maxlength="1000" />

        <DkGrid min-item-width="210px" gap="md">
          <DkField v-model="form.targetKind" :label="t('community.broadcasts.targetKindLabel')" />
          <DkField v-model="form.targetId" :label="t('community.broadcasts.targetIdLabel')" />
        </DkGrid>

        <DkSwitch v-model="form.broadcast" :label="t('community.broadcasts.broadcastSwitchLabel')" />

        <DkGrid v-if="!form.broadcast" min-item-width="210px" gap="md">
          <DkField
            v-model="form.recipientUidsCsv"
            :label="t('community.broadcasts.recipientUidsLabel')"
            placeholder="1001, 1002"
          />
          <DkField
            v-model="form.recipientAccountIdsCsv"
            :label="t('community.broadcasts.recipientAccountIdsLabel')"
          />
        </DkGrid>

        <DkStack v-if="canSend" direction="row" justify="end">
          <DkButton
            :variant="form.broadcast ? 'danger' : 'filled'"
            icon="bell"
            :loading="sending"
            :disabled="!canSubmit"
            @click="triggerSend"
          >
            {{ form.broadcast ? t('community.broadcasts.sendBroadcastBtn') : t('community.broadcasts.sendTargetedBtn') }}
          </DkButton>
        </DkStack>
      </DkStack>

      <DkTonalRow v-if="lastResult">
        <DkText variant="body">{{ t('community.broadcasts.lastReceipt') }}</DkText>
        <DkStack direction="row" gap="xs" align="center">
          <DkBadge tone="success" size="sm">{{ formatNumber(lastResult.delivered) }}</DkBadge>
          <DkBadge :tone="lastResult.broadcast ? 'warning' : 'info'" size="sm">
            {{ lastResult.broadcast ? t('community.broadcasts.modeBroadcast') : t('community.broadcasts.modeTargeted') }}
          </DkBadge>
        </DkStack>
      </DkTonalRow>
    </DkSection>

    <DkConfirmDangerDialog
      v-model:open="confirmOpen"
      :title="t('community.broadcasts.confirmBroadcastTitle')"
      :impact-summary="t('community.broadcasts.confirmBroadcastImpact', { title: form.title })"
      confirm-keyword="BROADCAST"
      :require-reason="false"
      :confirm-label="t('community.broadcasts.sendBroadcastBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="sending"
      @confirm="executeSend"
    />
  </DkStack>
</template>
