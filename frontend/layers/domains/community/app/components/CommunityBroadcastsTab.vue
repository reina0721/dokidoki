<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkElevatedCard,
  DkField,
  DkSelect,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '@dokidoki/ui'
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

const eventTypeOptions: readonly DkSelectOption[] = [
  { value: 'system_notice', label: 'system_notice' },
  { value: 'security_alert', label: 'security_alert' },
  { value: 'review_result', label: 'review_result' },
  { value: 'badge_grant', label: 'badge_grant' },
  { value: 'report_receipt', label: 'report_receipt' },
  { value: 'penalty', label: 'penalty' },
  { value: 'appeal_result', label: 'appeal_result' },
]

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
  <div class="dk-tab-pane">
    <DkElevatedCard padding="md">
      <h3 class="dk-card-heading">{{ t('community.broadcasts.title') }}</h3>
      <p class="dk-muted-copy">{{ t('community.broadcasts.desc') }}</p>

      <div class="dk-form-stack">
        <div class="dk-form-row">
          <DkSelect v-model="form.eventType" :label="t('community.broadcasts.eventTypeLabel')" :options="eventTypeOptions" />
          <DkField v-model="form.linkPath" :label="t('community.broadcasts.linkPathLabel')" placeholder="/announcements/..." :maxlength="512" />
        </div>

        <DkField v-model="form.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
        <DkField v-model="form.summary" type="textarea" :rows="4" :label="t('community.common.summary')" :maxlength="1000" />

        <div class="dk-form-row">
          <DkField v-model="form.targetKind" :label="t('community.broadcasts.targetKindLabel')" />
          <DkField v-model="form.targetId" :label="t('community.broadcasts.targetIdLabel')" />
        </div>

        <DkSwitch v-model="form.broadcast" :label="t('community.broadcasts.broadcastSwitchLabel')" />

        <div v-if="!form.broadcast" class="dk-form-row">
          <DkField
            v-model="form.recipientUidsCsv"
            :label="t('community.broadcasts.recipientUidsLabel')"
            placeholder="1001, 1002"
          />
          <DkField
            v-model="form.recipientAccountIdsCsv"
            :label="t('community.broadcasts.recipientAccountIdsLabel')"
          />
        </div>

        <div v-if="canSend" class="dk-actions-end">
          <DkButton
            :variant="form.broadcast ? 'danger' : 'filled'"
            icon="bell"
            :loading="sending"
            :disabled="!canSubmit"
            @click="triggerSend"
          >
            {{ form.broadcast ? t('community.broadcasts.sendBroadcastBtn') : t('community.broadcasts.sendTargetedBtn') }}
          </DkButton>
        </div>
      </div>

      <DkTonalRow v-if="lastResult" class="dk-mt-md">
        <span>{{ t('community.broadcasts.lastReceipt') }}</span>
        <div class="dk-receipt-badges">
          <DkBadge tone="success" size="sm">{{ formatNumber(lastResult.delivered) }}</DkBadge>
          <DkBadge :tone="lastResult.broadcast ? 'warning' : 'info'" size="sm">
            {{ lastResult.broadcast ? t('community.broadcasts.modeBroadcast') : t('community.broadcasts.modeTargeted') }}
          </DkBadge>
        </div>
      </DkTonalRow>
    </DkElevatedCard>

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
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-card-heading {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}

.dk-muted-copy {
  margin: 0 0 14px;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 10px;
}

.dk-actions-end {
  display: flex;
  justify-content: flex-end;
}

.dk-mt-md {
  margin-top: 14px;
}

.dk-receipt-badges {
  display: inline-flex;
  gap: 6px;
}
</style>
