<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState, type PickedAdminUser } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef } from 'vue'
import type {
  NotificationsSystemBroadcast,
  NotificationsSystemEventType,
} from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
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

function eventTypeLabel(eventType: string): string {
  const opt = eventTypeOptions.value.find(o => o.value === eventType)
  return opt ? opt.label : eventType
}

// Broadcast History Ledger (GET /api/v1/admin/notifications/system)
const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const search = toRef(tableState, 'q')

const historyQ = useQuery({
  queryKey: ['community', 'notifications', 'system-history', page, pageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listSystemNotifications({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<readonly NotificationsSystemBroadcast[]>(() => {
  const items = historyQ.data.value?.items ?? []
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(b =>
    b.title.toLowerCase().includes(q)
    || (b.summary?.toLowerCase().includes(q) ?? false)
    || b.eventType.toLowerCase().includes(q)
    || b.broadcastId.toLowerCase().includes(q),
  )
})

const columns = computed<DkTableColumn<NotificationsSystemBroadcast>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '240px' },
  { key: 'eventType', label: t('community.broadcasts.eventTypeLabel'), width: '140px' },
  { key: 'scope', label: t('community.broadcasts.colScope'), width: '110px' },
  { key: 'delivered', label: t('community.broadcasts.colDelivered'), width: '110px', align: 'right' },
  { key: 'status', label: t('community.common.status'), width: '120px' },
  { key: 'createdAt', label: t('community.common.createdAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '120px', align: 'right' },
])

// Recall Broadcast (DELETE /api/v1/admin/notifications/system/{broadcastId})
const recallTarget = ref<NotificationsSystemBroadcast | null>(null)
const recallConfirmOpen = ref(false)
const recalling = ref(false)

function openRecallConfirm(row: NotificationsSystemBroadcast) {
  recallTarget.value = row
  recallConfirmOpen.value = true
}

async function confirmRecall() {
  if (!recallTarget.value) return
  recalling.value = true
  try {
    const res = await api.recallSystemNotification(recallTarget.value.broadcastId)
    toast.success(t('community.broadcasts.recallSuccess', { count: formatNumber(res.recalledCount ?? 0) }))
    recallConfirmOpen.value = false
    recallTarget.value = null
    await historyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.broadcasts.recallFailed'))
  } finally {
    recalling.value = false
  }
}

// Compose Drawer
const drawerOpen = ref(false)
const pickerUid = ref<number | null>(null)
const selectedRecipients = ref<PickedAdminUser[]>([])
const form = reactive({
  eventType: 'system_notice' as NotificationsSystemEventType,
  title: '',
  summary: '',
  linkPath: '',
  targetKind: '',
  targetId: '',
  broadcast: false,
})

const confirmOpen = ref(false)
const sending = ref(false)

function openComposeDrawer() {
  form.eventType = 'system_notice'
  form.title = ''
  form.summary = ''
  form.linkPath = ''
  form.targetKind = ''
  form.targetId = ''
  form.broadcast = false
  pickerUid.value = null
  selectedRecipients.value = []
  drawerOpen.value = true
}

function onRecipientSelected(user: PickedAdminUser | null) {
  if (!user) return
  if (!selectedRecipients.value.some(u => u.accountId === user.accountId)) {
    selectedRecipients.value = [...selectedRecipients.value, user]
  }
  pickerUid.value = null
}

function removeRecipient(accountId: string) {
  selectedRecipients.value = selectedRecipients.value.filter(u => u.accountId !== accountId)
}

const canSubmit = computed(() => {
  if (!form.title.trim()) return false
  if (form.broadcast) return true
  return selectedRecipients.value.length > 0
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
    const res = await api.sendSystemNotification({
      eventType: form.eventType,
      title: form.title.trim(),
      summary: form.summary.trim() || undefined,
      linkPath: form.linkPath.trim() || undefined,
      targetKind: form.targetKind.trim() || undefined,
      targetId: form.targetId.trim() || undefined,
      recipientUids: !form.broadcast ? selectedRecipients.value.map(u => u.uid) : undefined,
      broadcast: form.broadcast,
    })
    toast.success(t('community.broadcasts.sendSuccess', { count: res.delivered }))
    confirmOpen.value = false
    drawerOpen.value = false
    await historyQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.broadcasts.sendFailed'))
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="broadcastId"
      :failed="historyQ.isError.value"
      :loading="historyQ.isFetching.value"
      :stale="historyQ.isPlaceholderData.value"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        historyQ.data.value
          ? {
            page: historyQ.data.value.page,
            pageSize: historyQ.data.value.pageSize,
            total: historyQ.data.value.total,
            hasMore: historyQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('community.broadcasts.emptyHistory')"
      :empty-description="t('community.broadcasts.emptyHistoryDesc')"
      @retry="historyQ.refetch()"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.broadcasts.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="historyQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="historyQ.refetch()"
        >
          <template #actions>
            <DkButton v-if="canSend" variant="filled" size="sm" icon="bell" @click="openComposeDrawer">
              {{ t('community.broadcasts.composeBtn') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.summary || row.broadcastId" :mono-secondary="!row.summary" />
      </template>

      <template #cell-eventType="{ row }">
        <DkBadge tone="info" size="sm">{{ eventTypeLabel(row.eventType) }}</DkBadge>
      </template>

      <template #cell-scope="{ row }">
        <DkBadge :tone="row.broadcast ? 'warning' : 'neutral'" size="sm">
          {{ row.broadcast ? t('community.broadcasts.modeBroadcast') : t('community.broadcasts.modeTargeted') }}
        </DkBadge>
      </template>

      <template #cell-delivered="{ row }">
        <DkText variant="body-strong" tabular>{{ formatNumber(row.delivered) }}</DkText>
      </template>

      <template #cell-status="{ row }">
        <DkBadge :tone="row.recalled ? 'neutral' : 'success'" size="sm">
          {{ row.recalled ? t('community.broadcasts.statusRecalled') : t('community.broadcasts.statusDelivered') }}
        </DkBadge>
      </template>

      <template #cell-createdAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkButton
          v-if="canSend && !row.recalled"
          variant="danger"
          size="sm"
          icon="rotate-ccw"
          @click.stop="openRecallConfirm(row)"
        >
          {{ t('community.broadcasts.recallBtn') }}
        </DkButton>
      </template>
    </DkDataTable>

    <!-- Compose System Notice Drawer -->
    <DkDrawer
      v-model:open="drawerOpen"
      :title="t('community.broadcasts.title')"
      :subtitle="t('community.broadcasts.desc')"
      width="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="200px" gap="md">
          <DkSelect v-model="form.eventType" :label="t('community.broadcasts.eventTypeLabel')" :options="eventTypeOptions" />
          <DkField v-model="form.linkPath" :label="t('community.broadcasts.linkPathLabel')" placeholder="/announcements/..." :maxlength="512" />
        </DkGrid>

        <DkField v-model="form.title" :label="t('community.common.title')" :required="true" :maxlength="200" />
        <DkField v-model="form.summary" type="textarea" :rows="4" :label="t('community.common.summary')" :maxlength="1000" />

        <DkGrid min-item-width="200px" gap="md">
          <DkField v-model="form.targetKind" :label="t('community.broadcasts.targetKindLabel')" />
          <DkField v-model="form.targetId" :label="t('community.broadcasts.targetIdLabel')" />
        </DkGrid>

        <DkSwitch v-model="form.broadcast" :label="t('community.broadcasts.broadcastSwitchLabel')" />

        <DkSection v-if="!form.broadcast" :title="t('community.broadcasts.recipientsSectionTitle')">
          <DkStack gap="sm">
            <AdminUserPicker
              v-model="pickerUid"
              :label="t('community.broadcasts.addRecipientLabel')"
              @select="onRecipientSelected"
            />
            <DkStack v-if="selectedRecipients.length > 0" gap="xs">
              <DkTonalRow v-for="user in selectedRecipients" :key="user.accountId">
                <DkStack direction="row" gap="xs" align="center" wrap>
                  <DkText variant="body-strong">{{ user.nickname || user.username }}</DkText>
                  <DkText variant="caption" tone="muted">@{{ user.username }}</DkText>
                  <DkBadge tone="neutral" size="sm">UID #{{ user.uid }}</DkBadge>
                </DkStack>
                <DkIconButton icon="x" :label="t('community.common.delete')" @click="removeRecipient(user.accountId)" />
              </DkTonalRow>
            </DkStack>
            <DkText v-else variant="caption" tone="muted">
              {{ t('community.broadcasts.emptyRecipientsHint') }}
            </DkText>
          </DkStack>
        </DkSection>

        <!-- Live Message Card Preview -->
        <DkSection :title="t('community.broadcasts.previewTitle')" surface="low">
          <DkElevatedCard padding="md">
            <DkStack gap="xs">
              <DkStack direction="row" gap="xs" align="center" justify="between">
                <DkBadge tone="primary" size="sm">{{ eventTypeLabel(form.eventType) }}</DkBadge>
                <DkBadge :tone="form.broadcast ? 'warning' : 'info'" size="sm">
                  {{ form.broadcast ? t('community.broadcasts.modeBroadcast') : t('community.broadcasts.modeTargeted') }}
                </DkBadge>
              </DkStack>
              <DkText variant="card-title">{{ form.title.trim() || t('community.broadcasts.previewTitleFallback') }}</DkText>
              <DkText v-if="form.summary.trim()" as="p" variant="body" tone="muted" class="dk-prose-pre">
                {{ form.summary.trim() }}
              </DkText>
              <DkText v-if="form.linkPath.trim()" as="code" variant="mono" tone="muted">
                {{ form.linkPath.trim() }}
              </DkText>
            </DkStack>
          </DkElevatedCard>
        </DkSection>
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="drawerOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton
          :variant="form.broadcast ? 'danger' : 'filled'"
          icon="bell"
          :loading="sending"
          :disabled="!canSubmit"
          @click="triggerSend"
        >
          {{ form.broadcast ? t('community.broadcasts.sendBroadcastBtn') : t('community.broadcasts.sendTargetedBtn') }}
        </DkButton>
      </template>
    </DkDrawer>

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

    <DkConfirmDangerDialog
      v-model:open="recallConfirmOpen"
      :title="t('community.broadcasts.recallConfirmTitle')"
      :impact-summary="recallTarget ? t('community.broadcasts.recallConfirmImpact', { title: recallTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.broadcasts.recallBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="recalling"
      @confirm="confirmRecall"
    />
  </DkStack>
</template>

<style scoped>
.dk-prose-pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
