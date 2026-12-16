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
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import type {
  PlaygroundsAchievementCatalog,
  PlaygroundsAchievementCriteriaType,
} from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, te, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.playgrounds.manage'] }))

const search = useRouteQueryState('q', '')
const achievementsQ = useQuery({
  queryKey: ['community', 'playgrounds', 'achievements'],
  queryFn: ({ signal }) => api.listPublicAchievements(signal),
})

const filteredRows = computed<readonly PlaygroundsAchievementCatalog[]>(() => {
  const items = achievementsQ.data.value ?? []
  const q = search.value.trim().toLowerCase()
  if (!q) return items
  return items.filter(a => a.title.toLowerCase().includes(q) || a.achievementId.toLowerCase().includes(q))
})

const criteriaOptions = computed<DkSelectOption[]>(() => [
  { value: 'open', label: t('community.achievements.criteria_open') },
  { value: 'manual', label: t('community.achievements.criteria_manual') },
  { value: 'account_age_days', label: t('community.achievements.criteria_account_age_days') },
  { value: 'uid_range', label: t('community.achievements.criteria_uid_range') },
  { value: 'claim_code', label: t('community.achievements.criteria_claim_code') },
])

const columns = computed<DkTableColumn<PlaygroundsAchievementCatalog>[]>(() => [
  { key: 'title', label: t('community.common.title'), minWidth: '210px' },
  { key: 'criteriaType', label: t('community.achievements.colCriteria'), width: '140px' },
  { key: 'unlockCount', label: t('community.achievements.colUnlocks'), width: '110px', align: 'right' },
  { key: 'enabled', label: t('community.common.status'), width: '100px' },
  { key: 'actions', label: t('community.common.actions'), width: '200px', align: 'right' },
])

// Create / Edit Dialog
const dialogOpen = ref(false)
const editingId = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  achievementId: '',
  title: '',
  description: '',
  clueText: '',
  category: '',
  certPrefix: 'DK',
  criteriaType: 'manual' as PlaygroundsAchievementCriteriaType,
  minAccountAgeDays: '',
  maxUid: '',
  claimCode: '',
  maxSupply: '',
  sortOrder: '0',
  hidden: false,
  enabled: true,
})

function openCreate() {
  editingId.value = null
  form.achievementId = ''
  form.title = ''
  form.description = ''
  form.clueText = ''
  form.category = ''
  form.certPrefix = 'DK'
  form.criteriaType = 'manual'
  form.minAccountAgeDays = ''
  form.maxUid = ''
  form.claimCode = ''
  form.maxSupply = ''
  form.sortOrder = '0'
  form.hidden = false
  form.enabled = true
  dialogOpen.value = true
}

function openEdit(item: PlaygroundsAchievementCatalog) {
  editingId.value = item.achievementId
  form.achievementId = item.achievementId
  form.title = item.title
  form.description = item.description ?? ''
  form.clueText = item.clueText ?? ''
  form.category = item.category ?? ''
  form.certPrefix = item.certPrefix ?? ''
  form.criteriaType = item.criteriaType
  form.minAccountAgeDays = item.minAccountAgeDays !== undefined ? String(item.minAccountAgeDays) : ''
  form.maxUid = item.maxUid !== undefined ? String(item.maxUid) : ''
  form.claimCode = ''
  form.maxSupply = item.maxSupply !== undefined ? String(item.maxSupply) : ''
  form.sortOrder = String(item.sortOrder ?? 0)
  form.hidden = item.hidden
  form.enabled = item.enabled
  dialogOpen.value = true
}

async function saveAchievement() {
  if (!form.title.trim()) return
  saving.value = true
  const minAge = Number.parseInt(form.minAccountAgeDays.trim(), 10)
  const maxUid = Number.parseInt(form.maxUid.trim(), 10)
  const maxSupply = Number.parseInt(form.maxSupply.trim(), 10)
  const common = {
    title: form.title.trim(),
    description: form.description.trim() || undefined,
    clueText: form.clueText.trim() || undefined,
    category: form.category.trim() || undefined,
    certPrefix: form.certPrefix.trim() || undefined,
    criteriaType: form.criteriaType,
    minAccountAgeDays: Number.isSafeInteger(minAge) && minAge >= 0 ? minAge : undefined,
    maxUid: Number.isSafeInteger(maxUid) && maxUid >= 0 ? maxUid : undefined,
    claimCode: form.claimCode.trim() || undefined,
    maxSupply: Number.isSafeInteger(maxSupply) && maxSupply >= 0 ? maxSupply : undefined,
    sortOrder: Number.parseInt(form.sortOrder, 10) || 0,
    hidden: form.hidden,
    enabled: form.enabled,
  }
  try {
    if (editingId.value) {
      await api.updateAchievement(editingId.value, common)
      toast.success(t('community.achievements.updateSuccess'))
    } else {
      if (!form.achievementId.trim()) return
      await api.createAchievement({ achievementId: form.achievementId.trim(), ...common })
      toast.success(t('community.achievements.createSuccess'))
    }
    dialogOpen.value = false
    await achievementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.achievements.saveFailed'))
  } finally {
    saving.value = false
  }
}

// Grant Dialog (POST /api/v1/admin/users/{uid}/achievements/{achievementId}/grant)
const grantOpen = ref(false)
const grantTarget = ref<PlaygroundsAchievementCatalog | null>(null)
const grantUid = ref('')
const grantReason = ref('')
const granting = ref(false)

function openGrant(item: PlaygroundsAchievementCatalog) {
  grantTarget.value = item
  grantUid.value = ''
  grantReason.value = ''
  grantOpen.value = true
}

async function submitGrant() {
  if (!grantTarget.value) return
  const uid = Number.parseInt(grantUid.value.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('community.common.invalidUid'))
    return
  }
  granting.value = true
  try {
    const res = await api.grantUserAchievement(uid, grantTarget.value.achievementId, {
      reason: grantReason.value.trim() || undefined,
    })
    toast.success(t('community.achievements.grantSuccess', { uid, cert: res.certCode }))
    grantOpen.value = false
    await achievementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.achievements.grantFailed'))
  } finally {
    granting.value = false
  }
}

// Delete Confirm
const deleteOpen = ref(false)
const deleteTarget = ref<PlaygroundsAchievementCatalog | null>(null)
const deleting = ref(false)

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteAchievement(deleteTarget.value.achievementId)
    toast.success(t('community.achievements.deleteSuccess'))
    deleteOpen.value = false
    deleteTarget.value = null
    await achievementsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.achievements.deleteFailed'))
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
      row-key="achievementId"
      :failed="achievementsQ.isError.value"
      :loading="achievementsQ.isFetching.value"
      :stale="achievementsQ.isPlaceholderData.value"
      :empty-title="t('community.achievements.emptyTitle')"
      :row-action-label="t('community.common.edit')"
      @retry="achievementsQ.refetch()"
      @row-click="openEdit"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="search"
          :search-placeholder="t('community.achievements.searchPlaceholder')"
          :show-reset="Boolean(search)"
          :loading="achievementsQ.isFetching.value"
          :reset-label="t('community.common.reset')"
          :refresh-label="t('community.common.refresh')"
          @reset="search = ''"
          @refresh="achievementsQ.refetch()"
        >
          <template #actions>
            <DkButton v-if="canManage" variant="filled" size="sm" icon="plus" @click="openCreate">
              {{ t('community.achievements.createBtn') }}
            </DkButton>
          </template>
        </DkFilterBar>
      </template>

      <template #cell-title="{ row }">
        <DkCellMeta :primary="row.title" :secondary="row.achievementId" mono-secondary />
      </template>

      <template #cell-criteriaType="{ row }">
        <DkBadge tone="info" size="sm">{{ te(null, row.criteriaType) }}</DkBadge>
      </template>

      <template #cell-unlockCount="{ row }">
        <DkText variant="body" tabular>{{ formatNumber(row.unlockCount) }}</DkText>
      </template>

      <template #cell-enabled="{ row }">
        <DkBadge :tone="row.enabled ? 'success' : 'neutral'" size="sm">
          {{ row.enabled ? t('community.common.enabled') : t('community.common.disabled') }}
        </DkBadge>
      </template>

      <template #cell-actions="{ row }">
        <DkStack v-if="canManage" direction="row" gap="xs" align="center" justify="end" @click.stop>
          <DkButton variant="tonal" size="sm" icon="award" @click="openGrant(row)">
            {{ t('community.achievements.grantBtn') }}
          </DkButton>
          <DkIconButton icon="sliders" :label="t('community.common.edit')" @click="openEdit(row)" />
          <DkIconButton icon="trash" :label="t('community.common.delete')" @click="() => { deleteTarget = row; deleteOpen = true }" />
        </DkStack>
      </template>
    </DkDataTable>

    <DkDialog
      v-model:open="dialogOpen"
      :title="editingId ? t('community.achievements.editTitle') : t('community.achievements.createBtn')"
      size="lg"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="form.achievementId" :label="t('community.achievements.idLabel')" :disabled="Boolean(editingId)" :required="true" />
          <DkField v-model="form.title" :label="t('community.common.title')" :required="true" />
        </DkGrid>
        <DkField v-model="form.description" :label="t('community.common.description')" />
        <DkGrid min-item-width="160px" gap="md">
          <DkSelect v-model="form.criteriaType" :label="t('community.achievements.colCriteria')" :options="criteriaOptions" />
          <DkField v-model="form.certPrefix" :label="t('community.achievements.certPrefixLabel')" />
          <DkField v-model="form.maxSupply" type="number" :label="t('community.achievements.maxSupplyLabel')" />
        </DkGrid>
        <DkGrid min-item-width="160px" gap="md">
          <DkField v-model="form.category" :label="t('community.common.category')" />
          <DkField v-model="form.minAccountAgeDays" type="number" :label="t('community.achievements.minAgeLabel')" />
          <DkField v-model="form.claimCode" :label="t('community.achievements.claimCodeLabel')" />
        </DkGrid>
        <DkStack direction="row" gap="lg" align="center" wrap>
          <DkSwitch v-model="form.enabled" :label="t('community.common.enabled')" />
          <DkSwitch v-model="form.hidden" :label="t('community.achievements.hiddenLabel')" />
        </DkStack>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="dialogOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="saving" @click="saveAchievement">
          {{ t('community.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkDialog
      v-model:open="grantOpen"
      :title="t('community.achievements.grantDialogTitle')"
      :description="grantTarget?.title"
      size="sm"
    >
      <DkStack gap="md">
        <DkField v-model="grantUid" type="number" :label="t('community.common.targetUid')" :required="true" />
        <DkField v-model="grantReason" :label="t('community.common.reason')" />
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="grantOpen = false">{{ t('community.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="award" :loading="granting" :disabled="!grantUid.trim()" @click="submitGrant">
          {{ t('community.achievements.grantBtn') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('community.achievements.deleteTitle')"
      :impact-summary="deleteTarget ? t('community.achievements.deleteImpact', { title: deleteTarget.title }) : undefined"
      :require-reason="false"
      :confirm-label="t('community.common.delete')"
      :cancel-label="t('community.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </DkStack>
</template>
