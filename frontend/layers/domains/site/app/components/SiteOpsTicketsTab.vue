<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkDataTable,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkLinearProgress,
  DkQueryError,
  DkSelect,
  DkSkeleton,
  DkSwitch,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type {
  SiteOperationsSupportTicket,
  TicketPriority,
  TicketStatus,
} from '../types/site.ts'

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const page = ref(1)
const pageSize = ref(20)
const filterStatus = ref('')
const filterCategory = ref('')
const filterPriority = ref('')
const filterAssignee = ref('')

const ticketsQ = useQuery({
  queryKey: ['site', 'ops', 'tickets', page, pageSize, filterStatus, filterCategory, filterPriority, filterAssignee],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listSupportTickets(
      {
        status: filterStatus.value || undefined,
        category: filterCategory.value || undefined,
        priority: filterPriority.value || undefined,
        assignee: filterAssignee.value.trim() || undefined,
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const statusFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: 'open', value: 'open' },
  { label: 'in_progress', value: 'in_progress' },
  { label: 'waiting_user', value: 'waiting_user' },
  { label: 'resolved', value: 'resolved' },
  { label: 'closed', value: 'closed' },
])

const statusOptions: readonly DkSelectOption[] = [
  { label: 'open', value: 'open' },
  { label: 'in_progress', value: 'in_progress' },
  { label: 'waiting_user', value: 'waiting_user' },
  { label: 'resolved', value: 'resolved' },
  { label: 'closed', value: 'closed' },
]

const categoryFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: 'bug', value: 'bug' },
  { label: 'account', value: 'account' },
  { label: 'content', value: 'content' },
  { label: 'billing', value: 'billing' },
  { label: 'suggestion', value: 'suggestion' },
  { label: 'other', value: 'other' },
])

const priorityFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: 'low', value: 'low' },
  { label: 'normal', value: 'normal' },
  { label: 'high', value: 'high' },
  { label: 'urgent', value: 'urgent' },
])

const priorityOptions: readonly DkSelectOption[] = [
  { label: 'low', value: 'low' },
  { label: 'normal', value: 'normal' },
  { label: 'high', value: 'high' },
  { label: 'urgent', value: 'urgent' },
]

const columns = computed<DkTableColumn<SiteOperationsSupportTicket>[]>(() => [
  { key: 'subject', label: t('site.ops.tickets.colSubject'), minWidth: '200px' },
  { key: 'category', label: t('site.ops.tickets.colCategory'), width: '110px' },
  { key: 'priority', label: t('site.ops.tickets.colPriority'), width: '100px' },
  { key: 'status', label: t('site.ops.tickets.colStatus'), width: '120px' },
  { key: 'assignee', label: t('site.ops.tickets.colAssignee'), width: '120px' },
  { key: 'lastReplyAt', label: t('site.ops.tickets.colLastReply'), width: '160px' },
])

// Detail drawer
const selectedTicketId = ref<string | null>(null)
const drawerOpen = ref(false)

const detailQ = useQuery({
  queryKey: ['site', 'ops', 'ticket-detail', selectedTicketId],
  enabled: () => Boolean(selectedTicketId.value) && drawerOpen.value,
  queryFn: ({ signal }) => api.getSupportTicket(selectedTicketId.value!, signal),
})

const editMeta = reactive({
  status: 'open' as TicketStatus,
  priority: 'normal' as TicketPriority,
  assignee: '',
})
const updatingTicket = ref(false)

const replyForm = reactive({
  body: '',
  internalNote: false,
  status: '' as '' | TicketStatus,
})
const sendingReply = ref(false)

watch(
  () => detailQ.data.value,
  (detail) => {
    if (!detail) return
    editMeta.status = detail.ticket.status
    editMeta.priority = detail.ticket.priority
    editMeta.assignee = detail.ticket.assignee ?? ''
  },
  { immediate: true },
)

function openTicket(row: SiteOperationsSupportTicket) {
  selectedTicketId.value = row.id
  replyForm.body = ''
  replyForm.internalNote = false
  replyForm.status = ''
  drawerOpen.value = true
}

async function saveTicketMeta() {
  if (!selectedTicketId.value) return
  updatingTicket.value = true
  try {
    await api.updateSupportTicket(selectedTicketId.value, {
      status: editMeta.status,
      priority: editMeta.priority,
      assignee: editMeta.assignee.trim() || undefined,
    })
    toast.success(t('site.ops.tickets.updateSuccess'))
    await Promise.all([detailQ.refetch(), ticketsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.tickets.updateFailed'))
  } finally {
    updatingTicket.value = false
  }
}

async function sendReply() {
  if (!selectedTicketId.value || !replyForm.body.trim()) return
  sendingReply.value = true
  try {
    await api.replySupportTicket(selectedTicketId.value, {
      body: replyForm.body.trim(),
      internalNote: replyForm.internalNote,
      status: replyForm.status || undefined,
    })
    toast.success(t('site.ops.tickets.replySuccess'))
    replyForm.body = ''
    await Promise.all([detailQ.refetch(), ticketsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.tickets.replyFailed'))
  } finally {
    sendingReply.value = false
  }
}

function priorityTone(p: TicketPriority): 'danger' | 'warning' | 'primary' | 'neutral' {
  if (p === 'urgent') return 'danger'
  if (p === 'high') return 'warning'
  if (p === 'normal') return 'primary'
  return 'neutral'
}

function statusTone(s: TicketStatus): 'success' | 'warning' | 'info' | 'neutral' {
  if (s === 'resolved' || s === 'closed') return 'success'
  if (s === 'waiting_user') return 'warning'
  if (s === 'in_progress') return 'info'
  return 'neutral'
}
</script>

<template>
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="[...(ticketsQ.data.value?.items ?? [])]"
      :columns="columns"
      row-key="id"
      :active-key="selectedTicketId"
      :loading="ticketsQ.isFetching.value"
      :stale="ticketsQ.isPlaceholderData.value"
      :failed="ticketsQ.isError.value"
      @retry="ticketsQ.refetch()"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        ticketsQ.data.value
          ? {
            page: ticketsQ.data.value.page,
            pageSize: ticketsQ.data.value.pageSize,
            total: ticketsQ.data.value.total,
            hasMore: ticketsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.ops.tickets.empty')"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
      :row-action-label="t('site.common.inspect')"
      @row-click="openTicket"
    >
      <template #toolbar>
        <DkFilterBar
          :show-search="false"
          :show-reset="Boolean(filterStatus || filterCategory || filterPriority || filterAssignee)"
          :loading="ticketsQ.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="() => { filterStatus = ''; filterCategory = ''; filterPriority = ''; filterAssignee = ''; page = 1 }"
          @refresh="ticketsQ.refetch()"
        >
          <DkSelect v-model="filterStatus" :label="t('site.ops.tickets.colStatus')" :options="statusFilterOptions" />
          <DkSelect v-model="filterCategory" :label="t('site.ops.tickets.colCategory')" :options="categoryFilterOptions" />
          <DkSelect v-model="filterPriority" :label="t('site.ops.tickets.colPriority')" :options="priorityFilterOptions" />
          <DkField v-model="filterAssignee" :label="t('site.ops.tickets.colAssignee')" placeholder="staff_id" />
        </DkFilterBar>
      </template>
      <template #cell-priority="{ row }">
        <DkBadge :tone="priorityTone(row.priority)" size="sm">{{ row.priority }}</DkBadge>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="statusTone(row.status)" size="sm">{{ row.status }}</DkBadge>
      </template>
      <template #cell-lastReplyAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.lastReplyAt) }}</span>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="detailQ.data.value?.ticket.subject ?? t('site.ops.tickets.detailTitle')"
      :subtitle="detailQ.data.value ? `#${detailQ.data.value.ticket.id} · uid:${detailQ.data.value.ticket.uid ?? '—'}` : undefined"
      width="xl"
    >
      <DkQueryError v-if="detailQ.isError.value" @retry="detailQ.refetch()" />
      <div v-else-if="detailQ.isPending.value && !detailQ.data.value" class="dk-stack-md">
        <DkSkeleton variant="detail" :lines="3" />
        <DkSkeleton variant="queue" :lines="3" />
      </div>
      <div v-else-if="detailQ.data.value" class="dk-stack-md">
        <DkLinearProgress v-if="detailQ.isFetching.value" />
        <!-- Triage Metadata Controls -->
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-form-row">
            <DkSelect v-model="editMeta.status" :label="t('site.ops.tickets.colStatus')" :options="statusOptions" />
            <DkSelect v-model="editMeta.priority" :label="t('site.ops.tickets.colPriority')" :options="priorityOptions" />
            <DkField v-model="editMeta.assignee" :label="t('site.ops.tickets.colAssignee')" />
          </div>
          <div class="dk-align-end">
            <DkButton variant="tonal" size="sm" icon="check" :loading="updatingTicket" @click="saveTicketMeta">
              {{ t('site.ops.tickets.updateMetaButton') }}
            </DkButton>
          </div>
        </DkElevatedCard>

        <!-- Conversation Thread -->
        <div class="dk-messages">
          <div
            v-for="msg in detailQ.data.value.messages"
            :key="msg.id"
            class="dk-msg"
            :class="{
              'dk-msg--staff': msg.authorRole === 'staff',
              'dk-msg--internal': Boolean(msg.internalNote),
            }"
          >
            <div class="dk-msg__head">
              <div class="dk-inline">
                <DkBadge :tone="msg.internalNote ? 'warning' : msg.authorRole === 'staff' ? 'primary' : 'neutral'" size="sm">
                  {{ msg.internalNote ? t('site.ops.tickets.internalNote') : msg.authorRole }}
                </DkBadge>
                <span class="dk-muted">{{ msg.authorAccountId || (msg.authorUid ? `uid:${msg.authorUid}` : '') }}</span>
              </div>
              <span class="dk-muted dk-tabular">{{ formatDateTime(msg.createdAt) }}</span>
            </div>
            <p class="dk-msg__body">{{ msg.body }}</p>
          </div>
        </div>

        <!-- Staff Reply / Internal Note Composer -->
        <DkElevatedCard padding="md" tone="low">
          <div class="dk-form-stack">
            <DkField
              v-model="replyForm.body"
              type="textarea"
              :rows="4"
              :label="t('site.ops.tickets.replyLabel')"
              :placeholder="t('site.ops.tickets.replyPlaceholder')"
            />
            <div class="dk-form-row">
              <DkSwitch v-model="replyForm.internalNote" :label="t('site.ops.tickets.internalNote')" />
              <DkSelect
                v-model="replyForm.status"
                :label="t('site.ops.tickets.nextStatusLabel')"
                :options="statusFilterOptions"
              />
            </div>
            <div class="dk-align-end">
              <DkButton
                variant="filled"
                icon="message-square"
                :loading="sendingReply"
                :disabled="!replyForm.body.trim()"
                @click="sendReply"
              >
                {{ t('site.ops.tickets.sendReplyButton') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>
      </div>
    </DkDrawer>
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-stack-md {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 10px;
  align-items: center;
}

.dk-align-end {
  display: flex;
  justify-content: flex-end;
  margin-top: 10px;
}

.dk-messages {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-msg {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-msg--staff {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 34%, transparent);
}

.dk-msg--internal {
  background: var(--dk-color-warning-container);
}

.dk-msg__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-msg__body {
  margin: 0;
  font-size: 13px;
  line-height: 1.55;
  white-space: pre-wrap;
}

.dk-inline {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
