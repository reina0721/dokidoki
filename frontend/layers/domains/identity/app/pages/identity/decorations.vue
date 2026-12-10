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
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkIcon,
  DkSelect,
  DkSwitch,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '@dokidoki/ui'
import { computed, reactive, ref } from 'vue'
import {
  DECORATION_SLOTS,
  type DecorationCatalogItem,
  type DecorationSlot,
  type UserDecorationItem,
} from '../../api/identityApi.ts'
import {
  useDecorationCatalogQuery,
  useIdentityApi,
} from '../../composables/useIdentityQueries.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useIdentityApi()

const canWrite = computed(() => can({ allOf: ['admin.decorations.write'] }))

const slotFilter = ref<DecorationSlot | ''>('')
const searchText = ref('')
const catalogQ = useDecorationCatalogQuery(slotFilter)

const slotOptions = computed<DkSelectOption[]>(() =>
  DECORATION_SLOTS.map(slot => ({
    value: slot,
    label: t(`identity.decorations.slot_${slot}`),
  })),
)

const slotFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('identity.decorations.allSlots') },
  ...slotOptions.value,
])

const filteredItems = computed<DecorationCatalogItem[]>(() => {
  const rows = [...(catalogQ.data.value ?? [])]
  const q = searchText.value.trim().toLowerCase()
  if (!q) return rows
  return rows.filter(
    item =>
      item.itemId.toLowerCase().includes(q) ||
      item.name.toLowerCase().includes(q) ||
      (item.description?.toLowerCase().includes(q) ?? false),
  )
})

const columns = computed<DkTableColumn<DecorationCatalogItem>[]>(() => [
  { key: 'itemId', label: t('identity.decorations.colItemId'), width: '165px' },
  { key: 'name', label: t('identity.decorations.colName'), minWidth: '180px' },
  { key: 'slot', label: t('identity.decorations.colSlot'), width: '140px' },
  { key: 'flags', label: t('identity.decorations.colFlags'), width: '165px' },
  { key: 'updatedAt', label: t('identity.users.colUpdated'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '150px', align: 'right' },
])

// --- Catalog Upsert Dialog ---
const upsertOpen = ref(false)
const upsertEditing = ref(false)
const upsertSubmitting = ref(false)
const upsertForm = reactive({
  itemId: '',
  slot: 'avatar_frame' as DecorationSlot,
  name: '',
  description: '',
  assetKey: '',
  colorHex: '',
  freeForAll: false,
  active: true,
})

function openCreateDialog() {
  upsertEditing.value = false
  upsertForm.itemId = ''
  upsertForm.slot = 'avatar_frame'
  upsertForm.name = ''
  upsertForm.description = ''
  upsertForm.assetKey = ''
  upsertForm.colorHex = ''
  upsertForm.freeForAll = false
  upsertForm.active = true
  upsertOpen.value = true
}

function openEditDialog(item: DecorationCatalogItem) {
  upsertEditing.value = true
  upsertForm.itemId = item.itemId
  upsertForm.slot = item.slot
  upsertForm.name = item.name
  upsertForm.description = item.description ?? ''
  upsertForm.assetKey = item.assetKey ?? ''
  upsertForm.colorHex = item.colorHex ?? ''
  upsertForm.freeForAll = item.freeForAll
  upsertForm.active = item.active
  upsertOpen.value = true
}

async function submitUpsertCatalog() {
  if (!upsertForm.name.trim()) return
  upsertSubmitting.value = true
  try {
    await api.upsertDecorationCatalogItem({
      itemId: upsertForm.itemId.trim() || undefined,
      slot: upsertForm.slot,
      name: upsertForm.name.trim(),
      description: upsertForm.description.trim() || undefined,
      assetKey: upsertForm.assetKey.trim() || undefined,
      colorHex: upsertForm.colorHex.trim() || undefined,
      freeForAll: upsertForm.freeForAll,
      active: upsertForm.active,
    })
    toast.success(t('identity.decorations.catalogSaved'))
    upsertOpen.value = false
    void catalogQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.catalogSaveFailed'))
  } finally {
    upsertSubmitting.value = false
  }
}

// --- Delete Catalog Item ---
const deleteTarget = ref<DecorationCatalogItem | null>(null)
const deleteOpen = ref(false)
const deleteSubmitting = ref(false)

function promptDeleteCatalog(item: DecorationCatalogItem) {
  deleteTarget.value = item
  deleteOpen.value = true
}

async function confirmDeleteCatalog() {
  const target = deleteTarget.value
  if (!target) return
  deleteSubmitting.value = true
  try {
    await api.deleteDecorationCatalogItem(target.itemId)
    toast.success(t('identity.decorations.catalogDeleted', { itemId: target.itemId }))
    deleteOpen.value = false
    deleteTarget.value = null
    void catalogQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.catalogDeleteFailed'))
  } finally {
    deleteSubmitting.value = false
  }
}

// --- Grant / Revoke Decoration to User ---
const grantForm = reactive({
  uid: '',
  itemId: '',
  expiresLocal: '',
  source: 'admin_grant',
})
const grantSubmitting = ref(false)
const lastGranted = ref<UserDecorationItem | null>(null)

const revokeForm = reactive({
  uid: '',
  itemId: '',
})
const revokeDialogOpen = ref(false)
const revokeSubmitting = ref(false)

const catalogSelectOptions = computed<DkSelectOption[]>(() =>
  (catalogQ.data.value ?? []).map(item => ({
    value: item.itemId,
    label: `${item.name} (${item.itemId})`,
  })),
)

function parseExpires(localVal: string): string | undefined {
  const trimmed = localVal.trim()
  if (!trimmed) return undefined
  const parsed = new Date(trimmed)
  return Number.isNaN(parsed.getTime()) ? undefined : parsed.toISOString()
}

async function submitGrantUserDecoration() {
  const uid = Number.parseInt(grantForm.uid.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('identity.common.invalidUid'))
    return
  }
  const itemId = grantForm.itemId.trim()
  if (!itemId) return

  grantSubmitting.value = true
  try {
    const res = await api.grantUserDecoration(uid, {
      itemId,
      expiresAt: parseExpires(grantForm.expiresLocal),
      source: grantForm.source.trim() || undefined,
    })
    lastGranted.value = res
    toast.success(t('identity.decorations.grantSuccess', { uid, itemId }))
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.grantFailed'))
  } finally {
    grantSubmitting.value = false
  }
}

function requestRevokeUserDecoration() {
  const uid = Number.parseInt(revokeForm.uid.trim(), 10)
  if (!Number.isSafeInteger(uid) || uid <= 0) {
    toast.warning(t('identity.common.invalidUid'))
    return
  }
  if (!revokeForm.itemId.trim()) return
  revokeDialogOpen.value = true
}

async function confirmRevokeUserDecoration() {
  const uid = Number.parseInt(revokeForm.uid.trim(), 10)
  const itemId = revokeForm.itemId.trim()
  if (!Number.isSafeInteger(uid) || uid <= 0 || !itemId) return

  revokeSubmitting.value = true
  try {
    await api.revokeUserDecoration(uid, itemId)
    toast.success(t('identity.decorations.revokeSuccess', { uid, itemId }))
    revokeDialogOpen.value = false
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.revokeFailed'))
  } finally {
    revokeSubmitting.value = false
  }
}
</script>

<template>
  <div class="dk-decorations-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('identity.decorations.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('identity.decorations.subtitle') }}</p>
      </div>
      <div v-if="canWrite" class="dk-page-actions">
        <DkButton variant="filled" size="sm" icon="plus" @click="openCreateDialog">
          {{ t('identity.decorations.newCatalogItem') }}
        </DkButton>
      </div>
    </header>

    <DkFilterBar
      v-model:search="searchText"
      :search-placeholder="t('identity.decorations.searchPlaceholder')"
      :show-reset="Boolean(searchText || slotFilter)"
      :loading="catalogQ.isFetching.value"
      :reset-label="t('identity.common.reset')"
      :refresh-label="t('identity.common.refresh')"
      @reset="() => { searchText = ''; slotFilter = '' }"
      @refresh="catalogQ.refetch()"
    >
      <DkSelect
        :model-value="slotFilter"
        :options="slotFilterOptions"
        @update:model-value="v => { slotFilter = v as DecorationSlot | '' }"
      />
    </DkFilterBar>

    <DkDataTable
      :rows="filteredItems"
      :columns="columns"
      row-key="itemId"
      :loading="catalogQ.isLoading.value"
      :empty-title="t('identity.decorations.emptyCatalog')"
      :empty-description="t('identity.decorations.emptyCatalogDesc')"
      :row-action-label="canWrite ? t('identity.common.edit') : undefined"
      @row-click="row => { if (canWrite) openEditDialog(row) }"
    >
      <template #cell-itemId="{ row }">
        <code class="dk-code-pill">{{ row.itemId }}</code>
      </template>

      <template #cell-name="{ row }">
        <div class="dk-name-swatch">
          <span
            v-if="row.colorHex"
            class="dk-color-swatch"
            :style="{ backgroundColor: row.colorHex }"
          />
          <div class="dk-name-col">
            <strong>{{ row.name }}</strong>
            <span v-if="row.description" class="dk-muted-copy">{{ row.description }}</span>
          </div>
        </div>
      </template>

      <template #cell-slot="{ row }">
        <DkBadge tone="primary" size="sm">
          {{ t(`identity.decorations.slot_${row.slot}`) }}
        </DkBadge>
      </template>

      <template #cell-flags="{ row }">
        <div class="dk-chip-group">
          <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
            {{ row.active ? t('identity.decorations.activeYes') : t('identity.decorations.activeNo') }}
          </DkBadge>
          <DkBadge v-if="row.freeForAll" tone="info" size="sm">
            {{ t('identity.decorations.freeForAll') }}
          </DkBadge>
        </div>
      </template>

      <template #cell-updatedAt="{ row }">
        <span class="dk-muted-copy">{{ formatDateTime(row.updatedAt) }}</span>
      </template>

      <template #cell-actions="{ row }">
        <div v-if="canWrite" class="dk-row-actions">
          <DkButton variant="text" size="sm" @click.stop="openEditDialog(row)">
            {{ t('identity.common.edit') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('identity.common.delete')" @click.stop="promptDeleteCatalog(row)" />
        </div>
      </template>
    </DkDataTable>

    <!-- User Grant & Revoke Cards -->
    <div v-if="canWrite" class="dk-ops-grid">
      <DkElevatedCard padding="lg">
        <div class="dk-card-head">
          <DkIcon name="sparkles" :size="18" />
          <h2>{{ t('identity.decorations.grantTitle') }}</h2>
        </div>

        <div class="dk-dialog-form">
          <DkField
            v-model="grantForm.uid"
            type="number"
            :label="t('identity.users.colUid')"
            :placeholder="t('identity.rbac.lookupUidPlaceholder')"
            :required="true"
          />
          <DkSelect
            v-if="catalogSelectOptions.length > 0"
            v-model="grantForm.itemId"
            :label="t('identity.decorations.selectItem')"
            :placeholder="t('identity.decorations.selectItemPlaceholder')"
            :options="catalogSelectOptions"
          />
          <DkField
            v-model="grantForm.itemId"
            :label="t('identity.decorations.colItemId')"
            :required="true"
            :maxlength="64"
          />
          <DkField
            v-model="grantForm.expiresLocal"
            type="datetime-local"
            :label="t('identity.badges.expiresAtOptional')"
            :supporting-text="t('identity.badges.expiresAtHint')"
          />
          <DkField
            v-model="grantForm.source"
            :label="t('identity.decorations.grantSource')"
          />
        </div>

        <div v-if="lastGranted" class="dk-granted-preview">
          <DkTonalRow>
            <span>{{ lastGranted.name || lastGranted.itemId }}</span>
            <DkBadge tone="success" size="sm">{{ t('identity.decorations.grantedBadge') }}</DkBadge>
          </DkTonalRow>
        </div>

        <div class="dk-card-footer">
          <DkButton
            variant="filled"
            icon="sparkles"
            :disabled="!grantForm.uid.trim() || !grantForm.itemId.trim()"
            :loading="grantSubmitting"
            @click="submitGrantUserDecoration"
          >
            {{ t('identity.decorations.grantAction') }}
          </DkButton>
        </div>
      </DkElevatedCard>

      <DkElevatedCard padding="lg">
        <div class="dk-card-head">
          <DkIcon name="trash" :size="18" />
          <h2>{{ t('identity.decorations.revokeTitle') }}</h2>
        </div>

        <div class="dk-dialog-form">
          <DkField
            v-model="revokeForm.uid"
            type="number"
            :label="t('identity.users.colUid')"
            :placeholder="t('identity.rbac.lookupUidPlaceholder')"
            :required="true"
          />
          <DkSelect
            v-if="catalogSelectOptions.length > 0"
            v-model="revokeForm.itemId"
            :label="t('identity.decorations.selectItem')"
            :placeholder="t('identity.decorations.selectItemPlaceholder')"
            :options="catalogSelectOptions"
          />
          <DkField
            v-model="revokeForm.itemId"
            :label="t('identity.decorations.colItemId')"
            :required="true"
            :maxlength="64"
          />
        </div>

        <div class="dk-card-footer">
          <DkButton
            variant="danger"
            icon="trash"
            :disabled="!revokeForm.uid.trim() || !revokeForm.itemId.trim()"
            @click="requestRevokeUserDecoration"
          >
            {{ t('identity.decorations.revokeAction') }}
          </DkButton>
        </div>
      </DkElevatedCard>
    </div>

    <!-- Upsert Catalog Item Dialog -->
    <DkDialog
      v-model:open="upsertOpen"
      :title="upsertEditing ? t('identity.decorations.editCatalogItem') : t('identity.decorations.newCatalogItem')"
      size="md"
    >
      <div class="dk-dialog-form">
        <DkField
          v-model="upsertForm.itemId"
          :label="t('identity.decorations.colItemId')"
          :placeholder="t('identity.decorations.itemIdPlaceholder')"
          :disabled="upsertEditing"
          :maxlength="64"
        />
        <DkSelect
          v-model="upsertForm.slot"
          :label="t('identity.decorations.colSlot')"
          :options="slotOptions"
        />
        <DkField
          v-model="upsertForm.name"
          :label="t('identity.decorations.colName')"
          :required="true"
          :maxlength="100"
        />
        <DkField
          v-model="upsertForm.description"
          type="textarea"
          :rows="2"
          :label="t('identity.rbac.colDescription')"
          :maxlength="500"
        />
        <DkField
          v-model="upsertForm.assetKey"
          :label="t('identity.decorations.fieldAssetKey')"
          :maxlength="512"
        />
        <DkField
          v-model="upsertForm.colorHex"
          :label="t('identity.decorations.fieldColorHex')"
          placeholder="#FF6699"
        />
        <div class="dk-switch-row">
          <DkSwitch v-model="upsertForm.freeForAll" :label="t('identity.decorations.freeForAll')" />
          <DkSwitch v-model="upsertForm.active" :label="t('identity.decorations.activeYes')" />
        </div>
      </div>

      <template #footer>
        <DkButton variant="text" @click="upsertOpen = false">{{ t('identity.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          :disabled="!upsertForm.name.trim()"
          :loading="upsertSubmitting"
          @click="submitUpsertCatalog"
        >
          {{ t('identity.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Delete Catalog Item Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('identity.decorations.deleteCatalogTitle')"
      :impact-summary="t('identity.decorations.deleteCatalogImpact', { itemId: deleteTarget?.itemId ?? '' })"
      :require-reason="false"
      :confirm-label="t('identity.common.delete')"
      :cancel-label="t('identity.common.cancel')"
      :loading="deleteSubmitting"
      @confirm="confirmDeleteCatalog"
    />

    <!-- Revoke User Decoration Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="revokeDialogOpen"
      :title="t('identity.decorations.revokeTitle')"
      :impact-summary="t('identity.decorations.revokeImpact', { uid: revokeForm.uid, itemId: revokeForm.itemId })"
      :require-reason="false"
      :confirm-label="t('identity.decorations.revokeAction')"
      :cancel-label="t('identity.common.cancel')"
      :loading="revokeSubmitting"
      @confirm="confirmRevokeUserDecoration"
    />
  </div>
</template>

<style scoped>
.dk-decorations-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-code-pill {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-low);
  font-size: 12px;
}

.dk-name-swatch {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
}

.dk-color-swatch {
  width: 14px;
  height: 14px;
  border-radius: 4px;
  flex-shrink: 0;
}

.dk-name-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-chip-group,
.dk-row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dk-ops-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.dk-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 14px;
}

.dk-card-head h2 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 600;
}

.dk-dialog-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-switch-row {
  display: flex;
  flex-wrap: wrap;
  gap: 18px;
  padding-top: 4px;
}

.dk-granted-preview {
  margin-top: 12px;
}

.dk-card-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

@media (max-width: 960px) {
  .dk-ops-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
