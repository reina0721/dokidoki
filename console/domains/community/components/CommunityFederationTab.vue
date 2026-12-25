<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkIconButton,
  DkSection,
  DkSelect,
  DkStack,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  FederationAdminActor,
  FederationDomainAction,
  FederationDomainPolicy,
} from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.federation.manage'] }))

// ---------------------------------------------------------------------------
// 1. Remote Instance Domain Policies
// ---------------------------------------------------------------------------

const search = useRouteQueryState('q', '')
const domainsQ = useQuery({
  queryKey: ['community', 'federation', 'domains'],
  queryFn: ({ signal }) => api.listFederationDomains(signal),
})

const filteredRows = computed<readonly FederationDomainPolicy[]>(() => {
  const items = domainsQ.data.value?.items ?? []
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

// ---------------------------------------------------------------------------
// 2. Local Federated Actors Directory (GET / POST .../disable)
// ---------------------------------------------------------------------------

const actorSearch = ref('')
const actorEnabledFilter = ref<'' | 'true' | 'false'>('')
const actorPage = ref(1)

const actorStatusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  { value: 'true', label: t('community.common.enabled') },
  { value: 'false', label: t('community.common.disabled') },
])

const actorsQ = useQuery({
  queryKey: ['community', 'federation', 'actors', actorEnabledFilter, actorSearch, actorPage],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminFederationActors(
      {
        enabled: actorEnabledFilter.value === '' ? undefined : actorEnabledFilter.value === 'true',
        q: actorSearch.value,
        page: actorPage.value,
        pageSize: 20,
      },
      signal,
    ),
})

const actorColumns = computed<DkTableColumn<FederationAdminActor>[]>(() => [
  { key: 'handle', label: t('community.federation.colActor'), minWidth: '210px' },
  { key: 'uid', label: t('community.common.authorUid'), width: '100px' },
  { key: 'metrics', label: t('community.federation.colActorMetrics'), width: '160px', align: 'right' },
  { key: 'enabled', label: t('community.common.status'), width: '100px' },
  { key: 'updatedAt', label: t('community.common.updatedAt'), width: '155px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const disableActorTarget = ref<FederationAdminActor | null>(null)
const disableActorOpen = ref(false)
const disablingActor = ref(false)

async function confirmDisableActor() {
  if (!disableActorTarget.value) return
  disablingActor.value = true
  try {
    await api.disableAdminFederationActor(disableActorTarget.value.handle)
    toast.success(t('community.federation.disableActorSuccess', { handle: disableActorTarget.value.handle }))
    disableActorOpen.value = false
    disableActorTarget.value = null
    await actorsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.federation.disableActorFailed'))
  } finally {
    disablingActor.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <!-- 1. Domain Policies -->
    <DkSection :title="t('community.federation.domainsSectionTitle')">
      <DkDataTable
        :rows="filteredRows"
        :columns="columns"
        row-key="domain"
        :failed="domainsQ.isError.value"
        :loading="domainsQ.isFetching.value"
        :stale="domainsQ.isPlaceholderData.value"
        :max-height="300"
        :empty-title="t('community.federation.emptyTitle')"
        :empty-description="t('community.federation.emptyDesc')"
        :row-action-label="t('community.common.edit')"
        @retry="domainsQ.refetch()"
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
          <DkText variant="body-strong">{{ row.domain }}</DkText>
        </template>

        <template #cell-action="{ row }">
          <DkBadge :tone="actionTone(row.action)" size="sm">{{ te(null, row.action) }}</DkBadge>
        </template>

        <template #cell-updatedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
        </template>

        <template #cell-actions="{ row }">
          <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
            <DkButton variant="tonal" size="sm" icon="sliders" @click="openEdit(row)">
              {{ t('community.common.edit') }}
            </DkButton>
            <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteTarget = row; deleteOpen = true }" />
          </DkStack>
        </template>
      </DkDataTable>
    </DkSection>

    <!-- 2. Local Federated Actors Directory -->
    <DkSection
      :title="t('community.federation.actorsTitle')"
      :description="t('community.federation.actorsDesc')"
    >
      <DkDataTable
        :rows="actorsQ.data.value?.items ?? []"
        :columns="actorColumns"
        row-key="accountId"
        :failed="actorsQ.isError.value"
        :loading="actorsQ.isFetching.value"
        :stale="actorsQ.isPlaceholderData.value"
        :page="actorPage"
        :max-height="300"
        :page-meta="
          actorsQ.data.value
            ? {
              page: actorsQ.data.value.page,
              pageSize: actorsQ.data.value.pageSize,
              total: actorsQ.data.value.total,
              hasMore: actorsQ.data.value.hasMore,
            }
            : null
        "
        :empty-title="t('community.federation.emptyActors')"
        @retry="actorsQ.refetch()"
        @update:page="p => { actorPage = p }"
      >
        <template #toolbar>
          <DkFilterBar
            v-model:search="actorSearch"
            :search-placeholder="t('community.federation.actorSearchPlaceholder')"
            :show-reset="Boolean(actorSearch || actorEnabledFilter)"
            :loading="actorsQ.isFetching.value"
            :reset-label="t('community.common.reset')"
            :refresh-label="t('community.common.refresh')"
            @reset="() => { actorSearch = ''; actorEnabledFilter = ''; actorPage = 1 }"
            @refresh="actorsQ.refetch()"
          >
            <DkSelect v-model="actorEnabledFilter" :label="t('community.common.status')" :options="actorStatusOptions" @update:model-value="actorPage = 1" />
          </DkFilterBar>
        </template>

        <template #cell-handle="{ row }">
          <DkCellMeta :primary="`@${row.handle}`" :secondary="row.actorUri" mono-secondary />
        </template>
        <template #cell-uid="{ row }">
          <DkButton variant="text" size="sm" @click.stop="navigateToEntity({ kind: 'account', uid: row.uid })">
            #{{ row.uid }}
          </DkButton>
        </template>
        <template #cell-metrics="{ row }">
          <DkText variant="caption" tone="muted" tabular>
            {{ formatNumber(row.followerCount) }} / {{ formatNumber(row.outboxCount) }}
          </DkText>
        </template>
        <template #cell-enabled="{ row }">
          <DkBadge :tone="row.enabled ? 'success' : 'neutral'" size="sm">
            {{ row.enabled ? t('community.common.enabled') : t('community.common.disabled') }}
          </DkBadge>
        </template>
        <template #cell-updatedAt="{ row }">
          <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
        </template>
        <template #cell-actions="{ row }">
          <DkButton
            v-if="canManage && row.enabled"
            variant="danger"
            size="sm"
            icon="ban"
            @click.stop="() => { disableActorTarget = row; disableActorOpen = true }"
          >
            {{ t('community.federation.disableActorBtn') }}
          </DkButton>
        </template>
      </DkDataTable>
    </DkSection>

    <DkDialog
      v-model:open="dialogOpen"
      :title="editingDomain ? t('community.federation.editTitle') : t('community.federation.upsertBtn')"
      size="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="form.domain"
          :label="t('community.federation.colDomain')"
          placeholder="mastodon.example"
          :disabled="Boolean(editingDomain)"
          :required="true"
        />
        <DkSelect v-model="form.action" :label="t('community.federation.colPolicy')" :options="actionOptions" />
        <DkField v-model="form.reason" type="textarea" :rows="3" :label="t('community.common.reason')" :maxlength="500" />
      </DkStack>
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

    <DkConfirmDangerDialog
      v-model:open="disableActorOpen"
      :title="t('community.federation.disableActorTitle')"
      :impact-summary="disableActorTarget ? t('community.federation.disableActorImpact', { handle: disableActorTarget.handle }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.federation.disableActorBtn')"
      :cancel-label="t('community.common.cancel')"
      :loading="disablingActor"
      @confirm="confirmDisableActor"
    />
  </DkStack>
</template>
