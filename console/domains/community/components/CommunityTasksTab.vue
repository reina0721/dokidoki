<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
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
import type { GrowthTaskDefData, GrowthTaskKind } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.growth.manage'] }))

const filterKind = useRouteQueryState<GrowthTaskKind | ''>('kind', '', {
  allowed: ['', 'novice', 'daily'] as const,
})
const search = useRouteQueryState('q', '')

const tasksQ = useQuery({
  queryKey: ['community', 'growth', 'tasks', filterKind],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) => api.listTasks(filterKind.value, signal),
})

const filteredRows = computed<readonly GrowthTaskDefData[]>(() => {
  const items = tasksQ.data.value ?? []
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(task =>
    task.title.toLowerCase().includes(q)
    || task.taskId.toLowerCase().includes(q)
    || task.actionKey.toLowerCase().includes(q),
  )
})

const kindFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('community.common.all') },
  { value: 'novice', label: t('community.tasks.kindNovice') },
  { value: 'daily', label: t('community.tasks.kindDaily') },
])

const kindFormOptions = computed<DkSelectOption[]>(() => [
  { value: 'novice', label: t('community.tasks.kindNovice') },
  { value: 'daily', label: t('community.tasks.kindDaily') },
])

const columns = computed<DkTableColumn<GrowthTaskDefData>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '210px' },
  { key: 'kind', label: t('community.tasks.colKind'), width: '100px' },
  { key: 'actionKey', label: t('community.tasks.colActionKey'), width: '160px' },
  { key: 'targetCount', label: t('community.tasks.colTarget'), width: '90px', align: 'right' },
  { key: 'rewards', label: t('community.tasks.colRewards'), width: '140px', align: 'right' },
  { key: 'active', label: t('community.common.status'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '140px', align: 'right' },
])

const dialogOpen = ref(false)
const editingId = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  taskId: '',
  kind: 'daily' as GrowthTaskKind,
  title: '',
  description: '',
  actionKey: '',
  targetCount: '1',
  expReward: '10',
  coinReward: '1',
  active: true,
})

function openCreate() {
  editingId.value = null
  form.taskId = ''
  form.kind = 'daily'
  form.title = ''
  form.description = ''
  form.actionKey = ''
  form.targetCount = '1'
  form.expReward = '10'
  form.coinReward = '1'
  form.active = true
  dialogOpen.value = true
}

function openEdit(item: GrowthTaskDefData) {
  editingId.value = item.taskId
  form.taskId = item.taskId
  form.kind = item.kind
  form.title = item.title
  form.description = item.description ?? ''
  form.actionKey = item.actionKey
  form.targetCount = String(item.targetCount)
  form.expReward = String(item.expReward)
  form.coinReward = String(item.coinReward)
  form.active = item.active
  dialogOpen.value = true
}

async function saveTask() {
  const targetCount = Number.parseInt(form.targetCount, 10)
  if (!form.title.trim() || !form.actionKey.trim() || !Number.isSafeInteger(targetCount) || targetCount < 1) return

  saving.value = true
  try {
    if (editingId.value) {
      await api.updateTask(editingId.value, {
        title: form.title.trim(),
        description: form.description.trim() || undefined,
        actionKey: form.actionKey.trim(),
        targetCount,
        expReward: Math.max(0, Number.parseInt(form.expReward, 10) || 0),
        coinReward: Math.max(0, Number.parseInt(form.coinReward, 10) || 0),
        active: form.active,
      })
      toast.success(t('community.tasks.updateSuccess'))
    } else {
      await api.createTask({
        taskId: form.taskId.trim() || undefined,
        kind: form.kind,
        title: form.title.trim(),
        description: form.description.trim() || undefined,
        actionKey: form.actionKey.trim(),
        targetCount,
        expReward: Math.max(0, Number.parseInt(form.expReward, 10) || 0),
        coinReward: Math.max(0, Number.parseInt(form.coinReward, 10) || 0),
        active: form.active,
      })
      toast.success(t('community.tasks.createSuccess'))
    }
    dialogOpen.value = false
    await tasksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.tasks.saveFailed'))
  } finally {
    saving.value = false
  }
}

const deleteOpen = ref(false)
const deleteTarget = ref<GrowthTaskDefData | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteTask(deleteTarget.value.taskId)
    toast.success(t('community.tasks.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
    await tasksQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.tasks.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <DkStack gap="md">
    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="taskId"
      :failed="tasksQ.isError.value"
      :loading="tasksQ.isFetching.value"
      :stale="tasksQ.isPlaceholderData.value"
      :empty-title="t('community.tasks.emptyTitle')"
      :row-action-label="t('community.common.edit')"
      @retry="tasksQ.refetch()"
      @row-click="openEdit"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.tasks.searchPlaceholder')"
          :show-reset="Boolean(search || filterKind)"
          :loading="tasksQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="() => { search = ''; filterKind = '' }"
          @refresh="tasksQ.refetch()"
        >
          <DkSelect v-model="filterKind" :label="t('community.tasks.colKind')" :options="kindFilterOptions" />
          <template #actions>
            <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreate">
              {{ t('community.tasks.createBtn') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.taskId" mono-secondary />
      </template>

      <template #cell-kind="{ row }">
        <DkBadge :tone="row.kind === 'novice' ? 'primary' : 'info'" size="sm">{{ te(null, row.kind) }}</DkBadge>
      </template>

      <template #cell-actionKey="{ row }">
        <DkText as="code" variant="mono" tone="muted" truncate>{{ row.actionKey }}</DkText>
      </template>

      <template #cell-targetCount="{ row }">
        <DkText variant="body" tabular>{{ formatNumber(row.targetCount) }}</DkText>
      </template>

      <template #cell-rewards="{ row }">
        <DkText variant="body" tabular>{{ row.expReward }} EXP / {{ row.coinReward }} C</DkText>
      </template>

      <template #cell-active="{ row }">
        <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
          {{ row.active ? t('community.common.enabled') : t('community.common.disabled') }}
        </DkBadge>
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

    <DkDialog
      v-model:open="dialogOpen"
      :title="editingId ? t('community.tasks.editTitle') : t('community.tasks.createBtn')"
      size="md"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="150px" gap="md">
          <DkField v-model="form.taskId" :label="t('community.tasks.taskIdOptional')" :disabled="Boolean(editingId)" />
          <DkSelect v-model="form.kind" :label="t('community.tasks.colKind')" :options="kindFormOptions" :disabled="Boolean(editingId)" />
        </DkGrid>
        <DkField v-model="form.title" :label="t('community.common.title')" :required="true" :maxlength="100" />
        <DkField v-model="form.description" :label="t('community.common.description')" :maxlength="300" />
        <DkField v-model="form.actionKey" :label="t('community.tasks.colActionKey')" :required="true" placeholder="watch_video" />
        <DkGrid min-item-width="150px" gap="md">
          <DkField v-model="form.targetCount" type="number" :label="t('community.tasks.colTarget')" :required="true" />
          <DkField v-model="form.expReward" type="number" :label="t('community.tasks.expRewardLabel')" />
          <DkField v-model="form.coinReward" type="number" :label="t('community.tasks.coinRewardLabel')" />
        </DkGrid>
        <DkSwitch v-model="form.active" :label="t('community.common.enabled')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="dialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="saving" @click="saveTask">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.tasks.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.tasks.deleteImpact', { title: deleteTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>
