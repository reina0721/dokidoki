<script setup lang="ts">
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
  DkSwitch,
  useToast,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useSiteApi } from '../../composables/useSiteApi.ts'
import type { RuntimeConfigFeatureFlag } from '../../types/site.ts'

const { t, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const page = ref(1)
const pageSize = ref(20)
const searchQuery = ref('')

const flagsQ = useQuery({
  queryKey: ['site', 'feature-flags', page, pageSize],
  queryFn: ({ signal }) => api.listFeatureFlags({ page: page.value, pageSize: pageSize.value }, signal),
})

const filteredRows = computed<RuntimeConfigFeatureFlag[]>(() => {
  const rows = [...(flagsQ.data.value?.items ?? [])]
  const q = searchQuery.value.trim().toLowerCase()
  if (!q) return rows
  return rows.filter(
    r =>
      r.key.toLowerCase().includes(q) ||
      (r.description ?? '').toLowerCase().includes(q) ||
      (r.variant ?? '').toLowerCase().includes(q),
  )
})

const columns = computed<DkTableColumn<RuntimeConfigFeatureFlag>[]>(() => [
  { key: 'key', label: t('site.featureFlags.colKey'), minWidth: '180px' },
  { key: 'status', label: t('site.featureFlags.colStatus'), width: '160px' },
  { key: 'rolloutPercent', label: t('site.featureFlags.colRollout'), width: '110px', align: 'right' },
  { key: 'targeting', label: t('site.featureFlags.colTargeting'), minWidth: '170px' },
  { key: 'updatedAt', label: t('site.featureFlags.colUpdatedAt'), width: '165px' },
  { key: 'actions', label: t('site.common.actions'), width: '240px', align: 'right' },
])

// Create / Edit Dialog
const editorOpen = ref(false)
const editingKey = ref<string | null>(null)
const saving = ref(false)
const form = reactive({
  key: '',
  description: '',
  enabled: false,
  rolloutPercent: '0',
  allowRoles: '',
  allowUids: '',
  denyUids: '',
  variant: '',
  reason: '',
})

function openCreate() {
  editingKey.value = null
  form.key = ''
  form.description = ''
  form.enabled = false
  form.rolloutPercent = '0'
  form.allowRoles = ''
  form.allowUids = ''
  form.denyUids = ''
  form.variant = ''
  form.reason = ''
  editorOpen.value = true
}

function openEdit(flag: RuntimeConfigFeatureFlag) {
  editingKey.value = flag.key
  form.key = flag.key
  form.description = flag.description ?? ''
  form.enabled = flag.enabled
  form.rolloutPercent = String(flag.rolloutPercent ?? 0)
  form.allowRoles = (flag.allowRoles ?? []).join(', ')
  form.allowUids = (flag.allowUids ?? []).join(', ')
  form.denyUids = (flag.denyUids ?? []).join(', ')
  form.variant = flag.variant ?? ''
  form.reason = ''
  editorOpen.value = true
}

function parseCsvStrings(raw: string): string[] {
  return raw
    .split(',')
    .map(s => s.trim())
    .filter(Boolean)
}

function parseCsvInts(raw: string): number[] {
  return raw
    .split(',')
    .map(s => Number.parseInt(s.trim(), 10))
    .filter(n => Number.isFinite(n) && n > 0)
}

async function submitFlag() {
  const rollout = Math.max(0, Math.min(100, Number.parseInt(form.rolloutPercent, 10) || 0))
  const allowRoles = parseCsvStrings(form.allowRoles)
  const allowUids = parseCsvInts(form.allowUids)
  const denyUids = parseCsvInts(form.denyUids)
  saving.value = true
  try {
    if (editingKey.value) {
      await api.patchFeatureFlag(editingKey.value, {
        description: form.description.trim(),
        enabled: form.enabled,
        rolloutPercent: rollout,
        allowRoles,
        allowUids,
        denyUids,
        variant: form.variant.trim() || undefined,
        reason: form.reason.trim() || undefined,
      })
      toast.success(t('site.featureFlags.updateSuccess', { key: editingKey.value }))
    } else {
      await api.createFeatureFlag({
        key: form.key.trim(),
        description: form.description.trim() || undefined,
        enabled: form.enabled,
        rolloutPercent: rollout,
        allowRoles,
        allowUids,
        denyUids,
        variant: form.variant.trim() || undefined,
        reason: form.reason.trim() || undefined,
      })
      toast.success(t('site.featureFlags.createSuccess', { key: form.key.trim() }))
    }
    editorOpen.value = false
    await flagsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.featureFlags.saveFailed'))
  } finally {
    saving.value = false
  }
}

// Kill-Switch Danger Dialog
const killSwitchOpen = ref(false)
const killSwitchTarget = ref<RuntimeConfigFeatureFlag | null>(null)
const killSwitchSubmitting = ref(false)

function openKillSwitch(flag: RuntimeConfigFeatureFlag) {
  killSwitchTarget.value = flag
  killSwitchOpen.value = true
}

async function confirmKillSwitch(payload: { reason: string }) {
  if (!killSwitchTarget.value) return
  const nextActive = !killSwitchTarget.value.killSwitch
  killSwitchSubmitting.value = true
  try {
    await api.setFeatureFlagKillSwitch(killSwitchTarget.value.key, {
      active: nextActive,
      reason: payload.reason,
    })
    toast.success(
      nextActive
        ? t('site.featureFlags.killSwitchActivated', { key: killSwitchTarget.value.key })
        : t('site.featureFlags.killSwitchCleared', { key: killSwitchTarget.value.key }),
    )
    killSwitchOpen.value = false
    killSwitchTarget.value = null
    await flagsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.featureFlags.killSwitchFailed'))
  } finally {
    killSwitchSubmitting.value = false
  }
}

// Delete Danger Dialog
const deleteOpen = ref(false)
const deleteTarget = ref<RuntimeConfigFeatureFlag | null>(null)
const deleting = ref(false)

function openDelete(flag: RuntimeConfigFeatureFlag) {
  deleteTarget.value = flag
  deleteOpen.value = true
}

async function confirmDelete() {
  if (!deleteTarget.value) return
  deleting.value = true
  try {
    await api.deleteFeatureFlag(deleteTarget.value.key)
    toast.success(t('site.featureFlags.deleteSuccess', { key: deleteTarget.value.key }))
    deleteOpen.value = false
    deleteTarget.value = null
    await flagsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.featureFlags.deleteFailed'))
  } finally {
    deleting.value = false
  }
}
</script>

<template>
  <div class="dk-site-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('site.featureFlags.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('site.featureFlags.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkButton variant="filled" size="sm" icon="plus" @click="openCreate">
          {{ t('site.featureFlags.createFlag') }}
        </DkButton>
      </div>
    </header>

    <DkFilterBar
      v-model:search="searchQuery"
      :search-placeholder="t('site.featureFlags.searchPlaceholder')"
      :show-reset="Boolean(searchQuery)"
      :loading="flagsQ.isFetching.value"
      :reset-label="t('site.common.reset')"
      :refresh-label="t('site.common.refresh')"
      @reset="searchQuery = ''"
      @refresh="flagsQ.refetch()"
    />

    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="key"
      :loading="flagsQ.isFetching.value"
      :page="page"
      :page-size="pageSize"
      :page-meta="
        flagsQ.data.value
          ? {
            page: flagsQ.data.value.page,
            pageSize: flagsQ.data.value.pageSize,
            total: flagsQ.data.value.total,
            hasMore: flagsQ.data.value.hasMore,
          }
          : null
      "
      :empty-title="t('site.featureFlags.empty')"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
      :row-action-label="t('site.common.edit')"
      @row-click="openEdit"
    >
      <template #cell-key="{ row }">
        <div class="dk-flag-key-cell">
          <code class="dk-code">{{ row.key }}</code>
          <span v-if="row.description" class="dk-muted">{{ row.description }}</span>
        </div>
      </template>

      <template #cell-status="{ row }">
        <div class="dk-inline-badges">
          <DkBadge v-if="row.killSwitch" tone="danger" icon="shield-alert" size="sm">
            {{ t('site.featureFlags.killed') }}
          </DkBadge>
          <DkBadge v-else :tone="row.enabled ? 'success' : 'neutral'" size="sm">
            {{ row.enabled ? t('site.common.enabled') : t('site.common.disabled') }}
          </DkBadge>
        </div>
      </template>

      <template #cell-rolloutPercent="{ row }">
        <span class="dk-tabular dk-strong">{{ row.rolloutPercent }}%</span>
      </template>

      <template #cell-targeting="{ row }">
        <span class="dk-muted">
          {{
            [
              row.allowRoles?.length ? `roles:${row.allowRoles.length}` : '',
              row.allowUids?.length ? `+uids:${row.allowUids.length}` : '',
              row.denyUids?.length ? `-uids:${row.denyUids.length}` : '',
              row.variant ? `var:${row.variant}` : '',
            ]
              .filter(Boolean)
              .join(' · ') || '—'
          }}
        </span>
      </template>

      <template #cell-updatedAt="{ row }">
        <span class="dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
      </template>

      <template #cell-actions="{ row }">
        <div class="dk-row-actions" @click.stop>
          <DkButton
            :variant="row.killSwitch ? 'tonal' : 'danger'"
            size="sm"
            icon="zap"
            @click="openKillSwitch(row)"
          >
            {{ row.killSwitch ? t('site.featureFlags.clearKillSwitch') : t('site.featureFlags.killSwitch') }}
          </DkButton>
          <DkButton variant="tonal" size="sm" icon="sliders" @click="openEdit(row)">
            {{ t('site.common.edit') }}
          </DkButton>
          <DkIconButton icon="trash" :label="t('site.common.delete')" @click="openDelete(row)" />
        </div>
      </template>
    </DkDataTable>

    <!-- Create / Edit Flag Dialog -->
    <DkDialog
      v-model:open="editorOpen"
      :title="editingKey ? t('site.featureFlags.editFlagTitle', { key: editingKey }) : t('site.featureFlags.createFlag')"
      size="md"
    >
      <div class="dk-form-stack">
        <DkField
          v-model="form.key"
          :label="t('site.featureFlags.fieldKey')"
          :disabled="Boolean(editingKey)"
          placeholder="video.ai_chapters"
          :required="true"
        />
        <DkField v-model="form.description" :label="t('site.featureFlags.fieldDescription')" />
        <div class="dk-form-row">
          <DkSwitch v-model="form.enabled" :label="t('site.featureFlags.fieldEnabled')" />
          <DkField
            v-model="form.rolloutPercent"
            type="number"
            :label="t('site.featureFlags.fieldRollout')"
          />
        </div>
        <DkField
          v-model="form.allowRoles"
          :label="t('site.featureFlags.fieldAllowRoles')"
          placeholder="admin, beta_tester"
        />
        <div class="dk-form-row">
          <DkField
            v-model="form.allowUids"
            :label="t('site.featureFlags.fieldAllowUids')"
            placeholder="10001, 10002"
          />
          <DkField
            v-model="form.denyUids"
            :label="t('site.featureFlags.fieldDenyUids')"
            placeholder="99999"
          />
        </div>
        <DkField v-model="form.variant" :label="t('site.featureFlags.fieldVariant')" placeholder="v2" />
        <DkField v-model="form.reason" :label="t('site.common.auditReason')" />
      </div>

      <template #footer>
        <DkButton variant="text" @click="editorOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="saving"
          :disabled="!editingKey && !form.key.trim()"
          @click="submitFlag"
        >
          {{ t('site.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Kill-Switch Confirm Dialog -->
    <DkConfirmDangerDialog
      v-model:open="killSwitchOpen"
      :title="t('site.featureFlags.killSwitchConfirmTitle')"
      :impact-summary="
        killSwitchTarget
          ? killSwitchTarget.killSwitch
            ? t('site.featureFlags.killSwitchClearImpact', { key: killSwitchTarget.key })
            : t('site.featureFlags.killSwitchActivateImpact', { key: killSwitchTarget.key })
          : undefined
      "
      :confirm-label="
        killSwitchTarget?.killSwitch
          ? t('site.featureFlags.clearKillSwitch')
          : t('site.featureFlags.killSwitch')
      "
      :cancel-label="t('site.common.cancel')"
      :reason-label="t('site.common.auditReason')"
      :loading="killSwitchSubmitting"
      @confirm="confirmKillSwitch"
    />

    <!-- Delete Flag Confirm Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteOpen"
      :title="t('site.featureFlags.deleteConfirmTitle')"
      :impact-summary="
        deleteTarget ? t('site.featureFlags.deleteConfirmImpact', { key: deleteTarget.key }) : undefined
      "
      :require-reason="false"
      :confirm-keyword="deleteTarget?.key"
      :confirm-label="t('site.common.delete')"
      :cancel-label="t('site.common.cancel')"
      :loading="deleting"
      @confirm="confirmDelete"
    />
  </div>
</template>

<style scoped>
.dk-site-page {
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

.dk-flag-key-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.dk-inline-badges {
  display: inline-flex;
  align-items: center;
  gap: 6px;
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

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 12px;
  align-items: center;
}

.dk-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  font-weight: 600;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
}

.dk-strong {
  font-weight: 600;
}
</style>
