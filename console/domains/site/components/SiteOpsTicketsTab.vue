<script setup lang="ts">
import { useAuth } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkDataTable,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkSection,
  DkSelect,
  DkSkeleton,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type {
  SiteOperationsSupportTicket,
  TicketPriority,
  TicketStatus,
} from '../types/site.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const auth = useAuth()
const { navigateToEntity: navigateEntity } = useEntityNavigator()
const toast = useToast()
const api = useSiteApi()

const page = ref(1)
const pageSize = ref(20)
const filterSearch = ref('')
const filterUid = ref<number | null>(null)
const filterStatus = ref('')
const filterCategory = ref('')
const filterPriority = ref('')
const filterAssignee = ref('')

const ticketsQ = useQuery({
  queryKey: ['site', 'ops', 'tickets', page, pageSize, filterSearch, filterUid, filterStatus, filterCategory, filterPriority, filterAssignee],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listSupportTickets(
      {
        q: filterSearch.value.trim() || undefined,
        uid: filterUid.value ?? undefined,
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

const statusOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.ops.tickets.status_open'), value: 'open' },
  { label: t('site.ops.tickets.status_in_progress'), value: 'in_progress' },
  { label: t('site.ops.tickets.status_waiting_user'), value: 'waiting_user' },
  { label: t('site.ops.tickets.status_resolved'), value: 'resolved' },
  { label: t('site.ops.tickets.status_closed'), value: 'closed' },
])

const statusFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  ...statusOptions.value,
])

const categoryFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: t('site.ops.tickets.category_bug'), value: 'bug' },
  { label: t('site.ops.tickets.category_account'), value: 'account' },
  { label: t('site.ops.tickets.category_content'), value: 'content' },
  { label: t('site.ops.tickets.category_billing'), value: 'billing' },
  { label: t('site.ops.tickets.category_suggestion'), value: 'suggestion' },
  { label: t('site.ops.tickets.category_other'), value: 'other' },
])

const priorityOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.ops.tickets.priority_low'), value: 'low' },
  { label: t('site.ops.tickets.priority_normal'), value: 'normal' },
  { label: t('site.ops.tickets.priority_high'), value: 'high' },
  { label: t('site.ops.tickets.priority_urgent'), value: 'urgent' },
])

const priorityFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  ...priorityOptions.value,
])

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

function assignTicketToMe() {
  const me = auth.state.session
  if (!me) return
  editMeta.assignee = me.uid ? `uid:${me.uid}` : (me.accountId ?? '')
  if (editMeta.status === 'open') editMeta.status = 'in_progress'
  void saveTicketMeta()
}

function jumpToUser(uid?: number | null) {
  if (uid && uid > 0) void navigateEntity({ kind: 'account', uid })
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
  <DkStack gap="md">
    <DkDataTable
      :rows="ticketsQ.data.value?.items ?? []"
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
          v-model:search="filterSearch"
          :search-placeholder="t('site.ops.tickets.searchPlaceholder')"
          :show-reset="Boolean(filterSearch || filterUid || filterStatus || filterCategory || filterPriority || filterAssignee)"
          :loading="ticketsQ.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="() => { filterSearch = ''; filterUid = null; filterStatus = ''; filterCategory = ''; filterPriority = ''; filterAssignee = ''; page = 1 }"
          @refresh="ticketsQ.refetch()"
        >
          <AdminUserPicker v-model="filterUid" :label="t('site.ops.tickets.filterUser')" />
          <DkSelect v-model="filterStatus" :label="t('site.ops.tickets.colStatus')" :options="statusFilterOptions" />
          <DkSelect v-model="filterCategory" :label="t('site.ops.tickets.colCategory')" :options="categoryFilterOptions" />
          <DkSelect v-model="filterPriority" :label="t('site.ops.tickets.colPriority')" :options="priorityFilterOptions" />
          <DkField v-model="filterAssignee" :label="t('site.ops.tickets.colAssignee')" placeholder="staff_id" />
        </DkFilterBar>
      </template>
      <template #cell-priority="{ row }">
        <DkBadge :tone="priorityTone(row.priority)" size="sm">{{ te(null, row.priority) }}</DkBadge>
      </template>
      <template #cell-status="{ row }">
        <DkBadge :tone="statusTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
      </template>
      <template #cell-lastReplyAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.lastReplyAt) }}</DkText>
      </template>
    </DkDataTable>

    <DkDrawer
      v-model:open="drawerOpen"
      :title="detailQ.data.value?.ticket.subject ?? t('site.ops.tickets.detailTitle')"
      :subtitle="detailQ.data.value ? `#${detailQ.data.value.ticket.id} · uid:${detailQ.data.value.ticket.uid ?? '—'}` : undefined"
      width="xl"
    >
      <DkAsyncBoundary
        :loading="detailQ.isFetching.value"
        :failed="detailQ.isError.value"
        :has-data="Boolean(detailQ.data.value)"
        :resolved="detailQ.isSuccess.value"
        :scope-key="selectedTicketId ?? ''"
        @retry="detailQ.refetch()"
      >
        <template #skeleton>
          <DkStack gap="lg">
            <DkSkeleton variant="detail" :lines="3" />
            <DkSkeleton variant="queue" :lines="3" />
          </DkStack>
        </template>

        <DkStack v-if="detailQ.data.value" gap="lg">
          <!-- Triage Metadata Controls -->
          <DkSection surface="low" padding="md">
            <DkStack v-if="detailQ.data.value.ticket.uid" direction="row" align="center" justify="between" gap="sm" wrap>
              <DkButton variant="text" size="sm" class="dk-tabular" @click="jumpToUser(detailQ.data.value.ticket.uid)">
                {{ t('site.ops.tickets.submitterLabel', { uid: detailQ.data.value.ticket.uid }) }}
              </DkButton>
              <DkButton
                v-if="auth.state.session"
                variant="tonal"
                size="sm"
                icon="user-check"
                :loading="updatingTicket"
                @click="assignTicketToMe"
              >
                {{ t('site.ops.tickets.assignToMe') }}
              </DkButton>
            </DkStack>
            <DkGrid cols="auto" min-item-width="150px" gap="md">
              <DkSelect v-model="editMeta.status" :label="t('site.ops.tickets.colStatus')" :options="statusOptions" />
              <DkSelect v-model="editMeta.priority" :label="t('site.ops.tickets.colPriority')" :options="priorityOptions" />
              <DkField v-model="editMeta.assignee" :label="t('site.ops.tickets.colAssignee')" />
            </DkGrid>
            <template #footer>
              <DkButton variant="tonal" size="sm" icon="check" :loading="updatingTicket" @click="saveTicketMeta">
                {{ t('site.ops.tickets.updateMetaButton') }}
              </DkButton>
            </template>
          </DkSection>

          <!-- Conversation Thread -->
          <DkStack gap="sm">
            <div
              v-for="msg in detailQ.data.value.messages"
              :key="msg.id"
              class="dk-msg"
              :class="{
                'dk-msg--staff': msg.authorRole === 'staff',
                'dk-msg--internal': Boolean(msg.internalNote),
              }"
            >
              <DkStack direction="row" align="center" justify="between" gap="sm" wrap>
                <DkStack direction="row" align="center" gap="xs">
                  <DkBadge :tone="msg.internalNote ? 'warning' : msg.authorRole === 'staff' ? 'primary' : 'neutral'" size="sm">
                    {{ msg.internalNote ? t('site.ops.tickets.internalNote') : msg.authorRole }}
                  </DkBadge>
                  <DkText variant="caption" tone="muted">
                    {{ msg.authorAccountId || (msg.authorUid ? `uid:${msg.authorUid}` : '') }}
                  </DkText>
                </DkStack>
                <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(msg.createdAt) }}</DkText>
              </DkStack>
              <p class="dk-msg__body">{{ msg.body }}</p>
            </div>
          </DkStack>

          <!-- Staff Reply / Internal Note Composer -->
          <DkSection surface="low" padding="md">
            <DkField
              v-model="replyForm.body"
              type="textarea"
              :rows="4"
              :label="t('site.ops.tickets.replyLabel')"
              :placeholder="t('site.ops.tickets.replyPlaceholder')"
            />
            <DkGrid cols="auto" min-item-width="150px" gap="md">
              <DkSwitch v-model="replyForm.internalNote" :label="t('site.ops.tickets.internalNote')" />
              <DkSelect
                v-model="replyForm.status"
                :label="t('site.ops.tickets.nextStatusLabel')"
                :options="statusFilterOptions"
              />
            </DkGrid>
            <template #footer>
              <DkButton
                variant="filled"
                icon="message-square"
                :loading="sendingReply"
                :disabled="!replyForm.body.trim()"
                @click="sendReply"
              >
                {{ t('site.ops.tickets.sendReplyButton') }}
              </DkButton>
            </template>
          </DkSection>
        </DkStack>
      </DkAsyncBoundary>
    </DkDrawer>
  </DkStack>
</template>

<style scoped>
.dk-msg {
  display: flex;
  flex-direction: column;
  gap: var(--dk-space-2);
  padding: var(--dk-card-pad-sm);
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
}

.dk-msg--staff {
  background: color-mix(in srgb, var(--md-sys-color-primary-container) 34%, transparent);
}

.dk-msg--internal {
  background: var(--dk-color-warning-container);
}

.dk-msg__body {
  margin: 0;
  font-size: var(--dk-text-body);
  line-height: var(--dk-leading-relaxed);
  white-space: pre-wrap;
}
</style>
