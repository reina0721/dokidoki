<script setup lang="ts">
import { AdminAssetUploader, reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkMediaThumb,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type { PlacementKind, SiteOperationsPlacement } from '../types/site.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const page = ref(1)
const pageSize = ref(20)
const filterKind = ref('')
const filterLocale = ref('')
const filterEnabled = ref('')

const placementsQ = useQuery({
  queryKey: ['site', 'ops', 'placements', page, pageSize, filterKind, filterLocale, filterEnabled],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listPlacements(
      {
        kind: filterKind.value || undefined,
        locale: filterLocale.value.trim() || undefined,
        enabled: filterEnabled.value === '' ? undefined : filterEnabled.value === 'true',
        page: page.value,
        pageSize: pageSize.value,
      },
      signal,
    ),
})

const kindFormOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.ops.placements.kind_banner'), value: 'banner' },
  { label: t('site.ops.placements.kind_partition_featured'), value: 'partition_featured' },
  { label: t('site.ops.placements.kind_popup_notice'), value: 'popup_notice' },
])

const kindFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  ...kindFormOptions.value,
])

const enabledFilterOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.common.all'), value: '' },
  { label: t('site.common.enabled'), value: 'true' },
  { label: t('site.common.disabled'), value: 'false' },
])

const columns = computed<DkTableColumn<SiteOperationsPlacement>[]>(() => [
  { key: 'title', label: t('site.ops.placements.colTitle'), minWidth: '180px' },
  { key: 'kind', label: t('site.ops.placements.colKind'), width: '140px' },
  { key: 'locale', label: t('site.ops.placements.colLocale'), width: '90px' },
  { key: 'priority', label: t('site.ops.placements.colPriority'), width: '90px', align: 'right' },
  { key: 'enabled', label: t('site.ops.placements.colStatus'), width: '100px' },
  { key: 'updatedAt', label: t('site.ops.placements.colUpdatedAt'), width: '160px' },
  { key: 'actions', label: t('site.common.actions'), width: '145px', align: 'right' },
])

const editorOpen = ref(false)
const editingId = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  kind: 'banner' as PlacementKind,
  partitionId: '',
  title: '',
  subtitle: '',
  imageUrl: '',
  linkUrl: '',
  priority: '100',
  locale: 'zh-Hans',
  enabled: true,
  startAt: '',
  endAt: '',
  dismissible: true,
  frequencyCapHours: '24',
})

function msToLocalInput(ms?: number): string {
  if (!ms) return ''
  const d = new Date(ms)
  if (Number.isNaN(d.getTime())) return ''
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16)
}

function localInputToMs(val: string): number | undefined {
  if (!val.trim()) return undefined
  const ms = Date.parse(val)
  return Number.isFinite(ms) ? ms : undefined
}

function openCreate() {
  editingId.value = null
  form.kind = 'banner'
  form.partitionId = ''
  form.title = ''
  form.subtitle = ''
  form.imageUrl = ''
  form.linkUrl = ''
  form.priority = '100'
  form.locale = 'zh-Hans'
  form.enabled = true
  form.startAt = ''
  form.endAt = ''
  form.dismissible = true
  form.frequencyCapHours = '24'
  editorOpen.value = true
}

function openEdit(item: SiteOperationsPlacement) {
  editingId.value = item.id
  form.kind = item.kind
  form.partitionId = item.partitionId ?? ''
  form.title = item.title
  form.subtitle = item.subtitle ?? ''
  form.imageUrl = item.imageUrl ?? ''
  form.linkUrl = item.linkUrl ?? ''
  form.priority = String(item.priority)
  form.locale = item.locale || 'zh-Hans'
  form.enabled = item.enabled
  form.startAt = msToLocalInput(item.startAt)
  form.endAt = msToLocalInput(item.endAt)
  form.dismissible = item.dismissible
  form.frequencyCapHours = String(item.frequencyCapHours ?? 0)
  editorOpen.value = true
}

async function savePlacement() {
  if (!form.title.trim()) return
  saving.value = true
  const payload = {
    kind: form.kind,
    partitionId: form.partitionId.trim() || undefined,
    title: form.title.trim(),
    subtitle: form.subtitle.trim() || undefined,
    imageUrl: form.imageUrl.trim() || undefined,
    linkUrl: form.linkUrl.trim() || undefined,
    priority: Number.parseInt(form.priority, 10) || 0,
    locale: form.locale.trim() || 'zh-Hans',
    enabled: form.enabled,
    startAt: localInputToMs(form.startAt),
    endAt: localInputToMs(form.endAt),
    dismissible: form.dismissible,
    frequencyCapHours: Math.max(0, Number.parseInt(form.frequencyCapHours, 10) || 0),
  }
  try {
    if (editingId.value) {
      await api.updatePlacement(editingId.value, payload)
      toast.success(t('site.ops.placements.updateSuccess'))
    } else {
      await api.createPlacement(payload)
      toast.success(t('site.ops.placements.createSuccess'))
    }
    editorOpen.value = false
    await placementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.placements.saveFailed'))
  } finally {
    saving.value = false
  }
}

const quickMutatingId = ref<string | null>(null)

async function quickToggleEnabled(item: SiteOperationsPlacement) {
  quickMutatingId.value = item.id
  try {
    await api.updatePlacement(item.id, { enabled: !item.enabled })
    toast.success(t('site.ops.placements.updateSuccess'))
    await placementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.placements.saveFailed'))
  } finally {
    quickMutatingId.value = null
  }
}

async function quickBumpPriority(item: SiteOperationsPlacement, delta: number) {
  quickMutatingId.value = item.id
  try {
    await api.updatePlacement(item.id, { priority: Math.max(0, item.priority + delta) })
    await placementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.placements.saveFailed'))
  } finally {
    quickMutatingId.value = null
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<SiteOperationsPlacement | null>(null)
const deleting = ref(false)

function openDelete(item: SiteOperationsPlacement) {
  deleteTarget.value = item
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deletePlacement(deleteTarget.value.id)
    toast.success(t('site.ops.placements.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
    await placementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.ops.placements.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="placementsQ.data.value?.items ?? []"
      :columns="columns"
      row-key="id"
      :loading="placementsQ.isFetching.value"
      :stale="placementsQ.isPlaceholderData.value"
      :failed="placementsQ.isError.value"
      @retry="placementsQ.refetch()"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        placementsQ.data.value
          ? {
            page: placementsQ.data.value.page,
            pageSize: placementsQ.data.value.pageSize,
            total: placementsQ.data.value.total,
            hasMore: placementsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.ops.placements.empty')"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
      :row-action-label="t('site.common.edit')"
      @row-click="openEdit"
    >
      <template #toolbar>
        <DkFilterBar
          :show-search="false"
          :show-reset="Boolean(filterKind || filterLocale || filterEnabled)"
          :loading="placementsQ.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="() => { filterKind = ''; filterLocale = ''; filterEnabled = ''; page = 1 }"
          @refresh="placementsQ.refetch()"
        >
          <DkSelect v-model="filterKind" :label="t('site.ops.placements.colKind')" :options="kindFilterOptions" />
          <DkSelect v-model="filterEnabled" :label="t('site.ops.placements.colStatus')" :options="enabledFilterOptions" />
          <DkField v-model="filterLocale" :label="t('site.ops.placements.colLocale')" placeholder="zh-Hans" />
          <template #actions>
            <DkButton variant="filled" size="sm" icon="plus" @click="openCreate">
              {{ t('site.ops.placements.createButton') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>
      <template #cell-title="{ row }">
        <DkStack direction="row" align="center" gap="sm">
          <DkMediaThumb v-if="row.imageUrl" :src="row.imageUrl" :alt="row.title" :width="52" :height="32" />
          <DkStack gap="xs">
            <DkText as="strong" variant="body-strong" truncate>{{ row.title }}</DkText>
            <DkText v-if="row.subtitle" variant="caption" tone="muted" truncate>{{ row.subtitle }}</DkText>
          </DkStack>
        </DkStack>
      </template>
      <template #cell-kind="{ row }">
        <DkBadge tone="info" size="sm">{{ te(null, row.kind) }}</DkBadge>
      </template>
      <template #cell-priority="{ row }">
        <DkStack direction="row" align="center" justify="end" gap="xs" @click.stop>
          <DkIconButton
            icon="chevron-up"
            :label="t('site.ops.placements.priorityUp')"
            :disabled="quickMutatingId === row.id"
            @click="quickBumpPriority(row, 10)"
          />
          <DkText tabular>{{ row.priority }}</DkText>
          <DkIconButton
            icon="chevron-down"
            :label="t('site.ops.placements.priorityDown')"
            :disabled="quickMutatingId === row.id"
            @click="quickBumpPriority(row, -10)"
          />
        </DkStack>
      </template>
      <template #cell-enabled="{ row }">
        <DkBadge :tone="row.enabled ? 'success' : 'neutral'" size="sm">
          {{ row.enabled ? t('site.common.enabled') : t('site.common.disabled') }}
        </DkBadge>
      </template>
      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
      </template>
      <template #cell-actions="{ row }">
        <DkStack direction="row" align="center" justify="end" gap="xs" @click.stop>
          <DkButton
            variant="text"
            size="sm"
            :loading="quickMutatingId === row.id"
            @click="quickToggleEnabled(row)"
          >
            {{ row.enabled ? t('site.common.disabled') : t('site.common.enabled') }}
          </DkButton>
          <DkButton variant="tonal" size="sm" icon="sliders" @click="openEdit(row)">
            {{ t('site.common.edit') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('site.common.delete')" @click="openDelete(row)" />
        </DkStack>
      </template>
    </DkDataTable>

    <DkDialog
      v-model:open="editorOpen"
      :title="editingId ? t('site.ops.placements.editTitle') : t('site.ops.placements.createButton')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid cols="auto" min-item-width="170px" gap="md">
          <DkSelect v-model="form.kind" :label="t('site.ops.placements.colKind')" :options="kindFormOptions" />
          <DkField v-model="form.locale" :label="t('site.ops.placements.colLocale')" placeholder="zh-Hans" />
          <DkField v-model="form.priority" type="number" :label="t('site.ops.placements.colPriority')" />
        </DkGrid>
        <DkField v-model="form.title" :label="t('site.ops.placements.colTitle')" :required="true" />
        <DkField v-model="form.subtitle" :label="t('site.ops.placements.fieldSubtitle')" />
        <AdminAssetUploader
          v-model="form.imageUrl"
          purpose="banner-image"
          :label="t('site.ops.placements.fieldImageUrl')"
        />
        <DkField v-model="form.linkUrl" type="url" :label="t('site.ops.placements.fieldLinkUrl')" />
        <DkGrid cols="auto" min-item-width="170px" gap="md">
          <DkField v-model="form.partitionId" :label="t('site.ops.placements.fieldPartitionId')" />
          <DkField v-model="form.frequencyCapHours" type="number" :label="t('site.ops.placements.fieldFreqCap')" />
        </DkGrid>
        <DkGrid cols="auto" min-item-width="170px" gap="md">
          <DkField v-model="form.startAt" type="datetime-local" :label="t('site.ops.placements.fieldStartAt')" />
          <DkField v-model="form.endAt" type="datetime-local" :label="t('site.ops.placements.fieldEndAt')" />
        </DkGrid>
        <DkGrid cols="auto" min-item-width="170px" gap="md">
          <DkSwitch v-model="form.enabled" :label="t('site.common.enabled')" />
          <DkSwitch v-model="form.dismissible" :label="t('site.ops.placements.fieldDismissible')" />
        </DkGrid>
      </DkStack>

      <template #footer>
        <DkButton variant="text" @click="editorOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="saving"
          :disabled="!form.title.trim()"
          @click="savePlacement"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('site.ops.placements.deleteTitle')"
      :impact-summary="
        deleteTarget ? t('site.ops.placements.deleteImpact', { title: deleteTarget.title }) : undefined
      "
      :require-reason="false"
      :confirm-label="t('site.common.delete')"
      :cancel-label="t('site.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>
