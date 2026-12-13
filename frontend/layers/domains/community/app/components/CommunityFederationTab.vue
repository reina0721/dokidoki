<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkSelect,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type { FederationDomainAction, FederationDomainPolicy } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.federation.manage'] }))

const search = ref('')
const domainsQ = useQuery({
  queryKey: ['community', 'federation', 'domains'],
  queryFn: ({ signal }) => api.listFederationDomains(signal),
})

const filteredRows = computed<FederationDomainPolicy[]>(() => {
  const items = [...(domainsQ.data.value?.items ?? [])]
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(d =>
    d.domain.toLowerCase().includes(q)
    || d.action.toLowerCase().includes(q)
    || (d.reason?.toLowerCase().includes(q) ?? false),
  )
})

const actionOptions = computed<DkSelectOption[]>(() => [
  { value: 'allow', label: t('community.federation.actionAllow') },
  { value: 'silence', label: t('community.federation.actionSilence') },
  { value: 'block', label: t('community.federation.actionBlock') },
])

const columns = computed<DkTableColumn<FederationDomainPolicy>[]>(() => [
  { key: 'domain', label: t('community.federation.colDomain'), width: '220px' },
  { key: 'action', label: t('community.federation.colPolicy'), width: '120px' },
  { key: 'reason', label: t('community.common.reason'), minWidth: '200px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

function actionTone(action: FederationDomainAction): 'success' | 'warning' | 'danger' {
  if (action === 'allow') return 'success'
  if (action === 'silence') return 'warning'
  return 'danger'
}

const dialogOpen = ref(false)
const editingDomain = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  domain: '',
  action: 'silence' as FederationDomainAction,
  reason: '',
})

function openCreate() {
  editingDomain.value = null
  form.domain = ''
  form.action = 'silence'
  form.reason = ''
  dialogOpen.value = true
}

function openEdit(item: FederationDomainPolicy) {
  editingDomain.value = item.domain
  form.domain = item.domain
  form.action = item.action
  form.reason = item.reason ?? ''
  dialogOpen.value = true
}

async function savePolicy() {
  const domain = (editingDomain.value ?? form.domain).trim().toLowerCase()
  if (!domain) return
  saving.value = true
  try {
    await api.upsertFederationDomain(domain, {
      action: form.action,
      reason: form.reason.trim() || undefined,
    })
    toast.success(t('community.federation.saveSuccess', { domain }))
    dialogOpen.value = false
    await domainsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.federation.saveFailed'))
  } finally {
    saving.value = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<FederationDomainPolicy | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteFederationDomain(deleteTarget.value.domain)
    toast.success(t('community.federation.deleteSuccess', { domain: deleteTarget.value.domain }))
    deleteOpen.value = false
    deleteTarget.value = null
    await domainsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.federation.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <div class="dk-tab-pane">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="domain"
      :failed="domainsQ.isError.value"
      @retry="domainsQ.refetch()"
      :loading="domainsQ.isFetching.value"
      :stale="domainsQ.isPlaceholderData.value"
      :empty-title="t('community.federation.emptyTitle')"
      :empty-description="t('community.federation.emptyDesc')"
      :row-action-label="t('community.common.edit')"
      @row-click="openEdit"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.federation.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="domainsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="domainsQ.refetch()"
        >
          <template #actions>
            <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreate">
              {{ t('community.federation.upsertBtn') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>
      <template #cell-domain="{ row }">
        <strong>{{ row.domain }}</strong>
      </template>
      <template #cell-action="{ row }">
        <DkBadge :tone="actionTone(row.action)" size="sm">{{ row.action }}</DkBadge>
      </template>
      <template #cell-updatedAt="{ row }">
        <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>
      <template #cell-actions="{ row }">
        <div v-if="canManage" class="dk-row-actions" @click.stop>
          <DkButton variant="tonal" size="sm" icon="sliders" @click="openEdit(row)">
            {{ t('community.common.edit') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteTarget = row; deleteOpen = true }" />
        </div>
      </template>
    </DkDataTable>

    <DkDialog
      v-model:open="dialogOpen"
      :title="editingDomain ? t('community.federation.editTitle') : t('community.federation.upsertBtn')"
      size="md"
    >
      <div class="dk-form-stack">
        <DkField
          v-model="form.domain"
          :label="t('community.federation.colDomain')"
          placeholder="mastodon.example"
          :disabled="Boolean(editingDomain)"
          :required="true"
        />
        <DkSelect v-model="form.action" :label="t('community.federation.colPolicy')" :options="actionOptions" />
        <DkField v-model="form.reason" type="textarea" :rows="3" :label="t('community.common.reason')" :maxlength="500" />
      </div>
      <template #footer>
        <DkButton variant="text" @click="dialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="saving"
          :disabled="!editingDomain && !form.domain.trim()"
          @click="savePolicy"
        >
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.federation.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.federation.deleteImpact', { domain: deleteTarget.domain }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped>
.dk-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
