<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminAssetUploader, AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkFilterBar,
  DkMediaThumb,
  DkSelect,
  DkSkeleton,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTableColumn,
} from '~/ui'
import { computed, reactive, ref, toRef } from 'vue'
import {
  DECORATION_SLOTS,
  type DecorationActiveFilter,
  type DecorationCatalogItem,
  type DecorationSlot,
} from '../../api/identityApi.ts'
import {
  useAdminDecorationCatalogQuery,
  useAdminUserDecorationsQuery,
  useIdentityApi,
} from '../../composables/useIdentityQueries.ts'

const { t, formatDateTime } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useIdentityApi()

const canWrite = computed(() => can({ allOf: ['admin.decorations.write'] }))
const canReadUsers = computed(() => can({ allOf: ['admin.users.read'] }))

const { state: tableState } = useUrlTableState({
  pageSize: 50,
  filters: {
    slot: '',
    active: 'all',
  },
})

const slotFilter = computed<DecorationSlot | ''>({
  get: () => (tableState.filters.slot as DecorationSlot | '') || '',
  set: (v) => {
    tableState.filters.slot = v
  },
})

const activeFilter = computed<DecorationActiveFilter>({
  get: () => {
    const a = tableState.filters.active
    if (a === 'true' || a === 'false') return a
    return 'all'
  },
  set: (v) => {
    tableState.filters.active = v
  },
})

const searchText = toRef(tableState, 'q')
const catalogQ = useAdminDecorationCatalogQuery(slotFilter, activeFilter)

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

const activeFilterOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('identity.decorations.activeFilterAll') },
  { value: 'true', label: t('identity.decorations.activeFilterTrue') },
  { value: 'false', label: t('identity.decorations.activeFilterFalse') },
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
  { key: 'visual', label: t('identity.decorations.colVisual'), width: '68px' },
  { key: 'itemId', label: t('identity.decorations.colItemId'), width: '165px' },
  { key: 'name', label: t('identity.decorations.colName'), minWidth: '180px' },
  { key: 'slot', label: t('identity.decorations.colSlot'), width: '140px' },
  { key: 'flags', label: t('identity.decorations.colFlags'), width: '165px' },
  { key: 'updatedAt', label: t('identity.users.colUpdated'), width: '165px' },
  { key: 'actions', label: t('identity.common.actions'), width: '190px', align: 'right' },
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

// --- User Backpack & Grant Drawer (replaces blind duplicate UID forms) ---
const backpackDrawerOpen = ref(false)
const backpackUid = ref<number | null>(null)
const grantItemId = ref('')
const grantExpiresLocal = ref('')
const grantSource = ref('admin_grant')
const grantSubmitting = ref(false)
const revokingItemId = ref<string | null>(null)

const userBackpackQ = useAdminUserDecorationsQuery(
  backpackUid,
  () => backpackDrawerOpen.value && canReadUsers.value,
)

const catalogSelectOptions = computed<DkSelectOption[]>(() =>
  (catalogQ.data.value ?? []).map(item => ({
    value: item.itemId,
    label: `${item.name} (${t(`identity.decorations.slot_${item.slot}`)})`,
  })),
)

const equippedSet = computed(() => {
  const eq = userBackpackQ.data.value?.equipped
  const set = new Set<string>()
  if (eq?.avatarFrameItemId) set.add(eq.avatarFrameItemId)
  if (eq?.spaceBgItemId) set.add(eq.spaceBgItemId)
  if (eq?.commentBubbleItemId) set.add(eq.commentBubbleItemId)
  if (eq?.nicknameColorItemId) set.add(eq.nicknameColorItemId)
  if (eq?.fanBadgeItemId) set.add(eq.fanBadgeItemId)
  return set
})

function openBackpackDrawer(preselectedItemId?: string) {
  if (preselectedItemId) {
    grantItemId.value = preselectedItemId
  }
  backpackDrawerOpen.value = true
}

function parseExpires(localVal: string): string | undefined {
  const trimmed = localVal.trim()
  if (!trimmed) return undefined
  const parsed = new Date(trimmed)
  return Number.isNaN(parsed.getTime()) ? undefined : parsed.toISOString()
}

async function submitGrantToSelectedUser() {
  const uid = backpackUid.value
  const itemId = grantItemId.value.trim()
  if (!uid || !itemId) return
  grantSubmitting.value = true
  try {
    await api.grantUserDecoration(uid, {
      itemId,
      expiresAt: parseExpires(grantExpiresLocal.value),
      source: grantSource.value.trim() || undefined,
    })
    toast.success(t('identity.decorations.grantSuccess', { uid, itemId }))
    void userBackpackQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.grantFailed'))
  } finally {
    grantSubmitting.value = false
  }
}

async function revokeFromSelectedUser(itemId: string) {
  const uid = backpackUid.value
  if (!uid) return
  revokingItemId.value = itemId
  try {
    await api.revokeUserDecoration(uid, itemId)
    toast.success(t('identity.decorations.revokeSuccess', { uid, itemId }))
    void userBackpackQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('identity.decorations.revokeFailed'))
  } finally {
    revokingItemId.value = null
  }
}
</script>

<template>
  <DkWorkPage class="dk-decorations-page" :title="t('identity.decorations.title')" :description="t('identity.decorations.subtitle')">
    <template #actions>
      <div v-if="canWrite" class="dk-page-actions">
        <DkButton variant="tonal" size="sm" icon="sparkles" @click="openBackpackDrawer()">
          {{ t('identity.decorations.userBackpackAction') }}
        </DkButton>
        <DkButton variant="filled" size="sm" icon="plus" @click="openCreateDialog">
          {{ t('identity.decorations.newCatalogItem') }}
        </DkButton>
      </div>
    </template>

    <DkDataTable
      :rows="filteredItems"
      :columns="columns"
      row-key="itemId"
      :loading="catalogQ.isFetching.value"
      :failed="catalogQ.isError.value"
      @retry="catalogQ.refetch()"
      :empty-title="t('identity.decorations.emptyCatalog')"
      :empty-description="t('identity.decorations.emptyCatalogDesc')"
      :row-action-label="canWrite ? t('identity.common.edit') : undefined"
      @row-click="row => { if (canWrite) openEditDialog(row) }"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="searchText"
          :search-placeholder="t('identity.decorations.searchPlaceholder')"
          :show-reset="Boolean(searchText || slotFilter || activeFilter !== 'all')"
          :loading="catalogQ.isFetching.value"
          :reset-label="t('identity.common.reset')"
          :refresh-label="t('identity.common.refresh')"
          @reset="() => { searchText = ''; slotFilter = ''; activeFilter = 'all' }"
          @refresh="catalogQ.refetch()"
        >
          <DkSelect
            :model-value="slotFilter"
            :options="slotFilterOptions"
            @update:model-value="v => { slotFilter = v as DecorationSlot | '' }"
          />
          <DkSelect
            v-model="activeFilter"
            :options="activeFilterOptions"
          />
        </DkFilterBar>
      </template>

      <template #cell-visual="{ row }">
        <DkMediaThumb
          v-if="row.assetKey"
          :src="row.assetKey"
          :alt="row.name"
          :width="40"
          :height="40"
          rounded="sm"
        />
        <span
          v-else-if="row.colorHex"
          class="dk-color-swatch dk-color-swatch--lg"
          :style="{ backgroundColor: row.colorHex }"
        />
        <DkText v-else variant="caption" tone="muted">—</DkText>
      </template>

      <template #cell-itemId="{ row }">
        <code class="dk-code-pill">{{ row.itemId }}</code>
      </template>

      <template #cell-name="{ row }">
        <div class="dk-name-col">
          <strong>{{ row.name }}</strong>
          <span v-if="row.description" class="dk-muted-copy">{{ row.description }}</span>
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
          <DkButton variant="text" size="sm" icon="sparkles" @click.stop="openBackpackDrawer(row.itemId)">
            {{ t('identity.decorations.grantAction') }}
          </DkButton>
          <DkIconButton icon="edit" :label="t('identity.common.edit')" @click.stop="openEditDialog(row)" />
          <DkIconButton icon="trash" :label="t('identity.common.delete')" @click.stop="promptDeleteCatalog(row)" />
        </div>
      </template>
    </DkDataTable>

    <!-- User Backpack & Grant Drawer -->
    <DkDrawer
      v-model:open="backpackDrawerOpen"
      :title="t('identity.decorations.userBackpackTitle')"
      :subtitle="t('identity.decorations.userBackpackDesc')"
      width="lg"
    >
      <DkStack gap="md">
        <AdminUserPicker v-model="backpackUid" :label="t('identity.rbac.pickUserLabel')" />

        <DkElevatedCard v-if="backpackUid" padding="md">
          <DkStack gap="sm">
            <DkText variant="body-strong">{{ t('identity.decorations.grantTitle') }}</DkText>
            <DkSelect
              v-model="grantItemId"
              :label="t('identity.decorations.selectItem')"
              :placeholder="t('identity.decorations.selectItemPlaceholder')"
              :options="catalogSelectOptions"
            />
            <DkField
              v-model="grantExpiresLocal"
              type="datetime-local"
              :label="t('identity.badges.expiresAtOptional')"
              :supporting-text="t('identity.badges.expiresAtHint')"
            />
            <DkField v-model="grantSource" :label="t('identity.decorations.grantSource')" />
            <div class="dk-card-footer">
              <DkButton
                variant="filled"
                size="sm"
                icon="sparkles"
                :disabled="!grantItemId"
                :loading="grantSubmitting"
                @click="submitGrantToSelectedUser"
              >
                {{ t('identity.decorations.grantAction') }}
              </DkButton>
            </div>
          </DkStack>
        </DkElevatedCard>

        <DkElevatedCard v-if="backpackUid && canReadUsers" padding="md">
          <DkStack gap="sm">
            <DkText variant="body-strong">{{ t('identity.compliance.inventoryTitle') }}</DkText>
            <DkSkeleton v-if="userBackpackQ.isLoading.value" variant="queue" :lines="3" />
            <DkEmptyState
              v-else-if="(userBackpackQ.data.value?.items.length ?? 0) === 0"
              icon="sparkles"
              :title="t('identity.decorations.backpackEmpty')"
            />
            <DkStack v-else gap="xs">
              <DkTonalRow v-for="item in userBackpackQ.data.value?.items ?? []" :key="item.itemId">
                <DkStack direction="row" gap="sm" align="center">
                  <DkMediaThumb v-if="item.assetKey" :src="item.assetKey" :alt="item.name || item.itemId" :width="36" :height="36" rounded="sm" />
                  <DkStack gap="xs">
                    <DkStack direction="row" gap="xs" align="center" wrap>
                      <DkText variant="body-strong">{{ item.name || item.itemId }}</DkText>
                      <DkBadge tone="neutral" size="sm">{{ t(`identity.decorations.slot_${item.slot}`) }}</DkBadge>
                      <DkBadge v-if="equippedSet.has(item.itemId)" tone="success" size="sm">{{ t('identity.compliance.equippedBadge') }}</DkBadge>
                      <DkBadge v-if="item.expired" tone="danger" size="sm">{{ t('identity.compliance.expiredBadge') }}</DkBadge>
                    </DkStack>
                    <DkText variant="caption" tone="muted">
                      {{ item.source || 'admin_grant' }}
                      <template v-if="item.expiresAt"> · {{ formatDateTime(item.expiresAt) }}</template>
                    </DkText>
                  </DkStack>
                </DkStack>
                <DkButton
                  variant="text"
                  size="sm"
                  icon="trash"
                  :loading="revokingItemId === item.itemId"
                  @click="revokeFromSelectedUser(item.itemId)"
                >
                  {{ t('identity.decorations.revokeAction') }}
                </DkButton>
              </DkTonalRow>
            </DkStack>
          </DkStack>
        </DkElevatedCard>
      </DkStack>
    </DkDrawer>

    <!-- Upsert Catalog Item Dialog (with AdminAssetUploader) -->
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
        <AdminAssetUploader
          v-model="upsertForm.assetKey"
          purpose="commerce-asset"
          :label="t('identity.decorations.fieldAssetKey')"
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
  </DkWorkPage>
</template>

<style scoped>
.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-code-pill {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--dk-surface-subtle);
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
}

.dk-color-swatch {
  display: inline-block;
  width: 14px;
  height: 14px;
  border-radius: 4px;
  flex-shrink: 0;
}

.dk-color-swatch--lg {
  width: 28px;
  height: 28px;
  border-radius: var(--dk-radius-sm);
}

.dk-name-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.dk-muted-copy {
  font-size: var(--dk-text-xs);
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

.dk-card-footer {
  margin-top: 8px;
  display: flex;
  justify-content: flex-end;
}
</style>
