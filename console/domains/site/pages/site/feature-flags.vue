<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { AdminUserPicker, reportApiErrorToast, useUrlTableState } from '~/platform/data'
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
  DkSection,
  DkStack,
  DkSwitch,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, toRef, watch } from 'vue'
import { useSiteApi } from '../../composables/useSiteApi.ts'
import type {
  RuntimeConfigFeatureFlag,
  RuntimeConfigFeatureFlagEvaluationResult,
} from '../../types/site.ts'

const { t, te, formatDateTime } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()
const { has } = usePermission()
const canWrite = computed(() => has('admin.featureflags.write'))

const { state: tableState } = useUrlTableState({
  pageSize: 50,
  filters: {},
})
const page = toRef(tableState, 'page')
const pageSize = toRef(tableState, 'pageSize')
const searchQuery = toRef(tableState, 'q')

watch(searchQuery, () => {
  page.value = 1
})

const flagsQ = useQuery({
  queryKey: ['site', 'feature-flags', page, pageSize, searchQuery],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listFeatureFlags(
      { q: searchQuery.value.trim() || undefined, page: page.value, pageSize: pageSize.value },
      signal,
    ),
})

const activeFlagsQuery = flagsQ
const filteredRows = computed<readonly RuntimeConfigFeatureFlag[]>(() => flagsQ.data.value?.items ?? [])
const tablePageMeta = computed(() =>
  flagsQ.data.value
    ? {
      page: flagsQ.data.value.page,
      pageSize: flagsQ.data.value.pageSize,
      total: flagsQ.data.value.total,
      hasMore: flagsQ.data.value.hasMore,
    }
    : null,
)

const ROLE_PRESETS = ['admin', 'super_admin', 'moderator', 'creator', 'vip'] as const
const uidHelperTarget = ref<number | null>(null)

function appendRolePreset(role: string) {
  const existing = parseCsvStrings(form.allowRoles)
  if (!existing.includes(role)) {
    form.allowRoles = [...existing, role].join(', ')
  }
}

function appendPickedUid(listField: 'allowUids' | 'denyUids') {
  if (!uidHelperTarget.value) return
  const existing = parseCsvInts(form[listField])
  if (!existing.includes(uidHelperTarget.value)) {
    form[listField] = [...existing, uidHelperTarget.value].join(', ')
  }
  uidHelperTarget.value = null
}

// Live Flag Evaluation Simulator
const simOpen = ref(false)
const simKeysText = ref('')
const simRunning = ref(false)
const simResults = ref<RuntimeConfigFeatureFlagEvaluationResult[]>([])

function openSimulator() {
  if (!simKeysText.value.trim()) {
    simKeysText.value = filteredRows.value.slice(0, 10).map(r => r.key).join(', ')
  }
  simOpen.value = true
}

async function runFlagSimulation() {
  const keys = parseCsvStrings(simKeysText.value)
  if (keys.length === 0) return
  simRunning.value = true
  try {
    const res = await api.evaluateFeatureFlags(keys)
    simResults.value = Object.values(res.flags ?? {})
  } catch (err) {
    reportApiErrorToast(err, t('site.featureFlags.simFailed'))
  } finally {
    simRunning.value = false
  }
}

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
  if (!canWrite.value) return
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
  if (!canWrite.value) return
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
  if (!canWrite.value) return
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
  if (!canWrite.value) return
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
  <DkWorkPage class="dk-site-page" :title="t('site.featureFlags.title')" :description="t('site.featureFlags.subtitle')">
    <template #actions>
      <DkButton variant="tonal" size="sm" icon="play" @click="openSimulator">
        {{ t('site.featureFlags.simButton') }}
      </DkButton>
      <DkButton v-if="canWrite" variant="filled" size="sm" icon="plus" @click="openCreate">
        {{ t('site.featureFlags.createFlag') }}
      </DkButton>
    </template>

    <DkDataTable
      :rows="filteredRows"
      :columns="columns"
      row-key="key"
      :loading="activeFlagsQuery.isFetching.value"
      :stale="activeFlagsQuery.isPlaceholderData.value"
      :failed="activeFlagsQuery.isError.value"
      @retry="activeFlagsQuery.refetch()"
      :page="page"
      :page-size="pageSize"
      :page-meta="tablePageMeta"
      :empty-title="t('site.featureFlags.empty')"
      @update:page="p => { page = p }"
      @update:page-size="s => { pageSize = s; page = 1 }"
      :row-action-label="canWrite ? t('site.common.edit') : undefined"
      @row-click="openEdit"
    >
      <template #toolbar>
        <DkFilterBar
          v-model:search="searchQuery"
          :search-placeholder="t('site.featureFlags.searchPlaceholder')"
          :show-reset="Boolean(searchQuery)"
          :loading="activeFlagsQuery.isFetching.value"
          :reset-label="t('site.common.reset')"
          :refresh-label="t('site.common.refresh')"
          @reset="searchQuery = ''"
          @refresh="activeFlagsQuery.refetch()"
        />
      </template>
      <template #cell-key="{ row }">
        <DkStack gap="xs">
          <DkText as="code" variant="mono">{{ row.key }}</DkText>
          <DkText v-if="row.description" variant="caption" tone="muted" truncate>
            {{ row.description }}
          </DkText>
        </DkStack>
      </template>

      <template #cell-status="{ row }">
        <DkStack direction="row" align="center" gap="xs">
          <DkBadge v-if="row.killSwitch" tone="danger" icon="shield-alert" size="sm">
            {{ t('site.featureFlags.killed') }}
          </DkBadge>
          <DkBadge v-else :tone="row.enabled ? 'success' : 'neutral'" size="sm">
            {{ row.enabled ? t('site.common.enabled') : t('site.common.disabled') }}
          </DkBadge>
        </DkStack>
      </template>

      <template #cell-rolloutPercent="{ row }">
        <DkText variant="body-strong" tabular>{{ row.rolloutPercent }}%</DkText>
      </template>

      <template #cell-targeting="{ row }">
        <DkText variant="caption" tone="muted" truncate>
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
        </DkText>
      </template>

      <template #cell-updatedAt="{ row }">
        <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
      </template>

      <template #cell-actions="{ row }">
        <DkStack v-if="canWrite" direction="row" align="center" justify="end" gap="xs" @click.stop>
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
        </DkStack>
      </template>
    </DkDataTable>

    <!-- Create / Edit Flag Dialog -->
    <DkDialog
      v-model:open="editorOpen"
      :title="editingKey ? t('site.featureFlags.editFlagTitle', { key: editingKey }) : t('site.featureFlags.createFlag')"
      size="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="form.key"
          :label="t('site.featureFlags.fieldKey')"
          :disabled="Boolean(editingKey)"
          placeholder="video.ai_chapters"
          :required="true"
        />
        <DkField v-model="form.description" :label="t('site.featureFlags.fieldDescription')" />
        <DkGrid cols="auto" min-item-width="170px" gap="md">
          <DkSwitch v-model="form.enabled" :label="t('site.featureFlags.fieldEnabled')" />
          <DkField
            v-model="form.rolloutPercent"
            type="number"
            :label="t('site.featureFlags.fieldRollout')"
          />
        </DkGrid>
        <DkField
          v-model="form.allowRoles"
          :label="t('site.featureFlags.fieldAllowRoles')"
          placeholder="admin, beta_tester"
        />
        <DkStack direction="row" align="center" gap="xs" wrap>
          <DkText variant="caption" tone="muted">{{ t('site.featureFlags.rolePresets') }}</DkText>
          <DkButton
            v-for="role in ROLE_PRESETS"
            :key="role"
            variant="tonal"
            size="sm"
            @click="appendRolePreset(role)"
          >
            +{{ role }}
          </DkButton>
        </DkStack>
        <DkSection surface="low" padding="sm">
          <DkStack gap="xs">
            <AdminUserPicker
              v-model="uidHelperTarget"
              :label="t('site.featureFlags.uidPickerLabel')"
            />
            <DkStack v-if="uidHelperTarget" direction="row" gap="xs">
              <DkButton variant="tonal" size="sm" icon="plus" @click="appendPickedUid('allowUids')">
                {{ t('site.featureFlags.addToAllowUids') }}
              </DkButton>
              <DkButton variant="danger" size="sm" icon="plus" @click="appendPickedUid('denyUids')">
                {{ t('site.featureFlags.addToDenyUids') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>
        <DkGrid cols="auto" min-item-width="170px" gap="md">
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
        </DkGrid>
        <DkField v-model="form.variant" :label="t('site.featureFlags.fieldVariant')" placeholder="v2" />
        <DkField v-model="form.reason" :label="t('site.common.auditReason')" />
      </DkStack>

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

    <!-- Live Flag Hit Simulator Dialog -->
    <DkDialog
      v-model:open="simOpen"
      :title="t('site.featureFlags.simTitle')"
      :description="t('site.featureFlags.simDesc')"
      size="md"
    >
      <DkStack gap="md">
        <DkField
          v-model="simKeysText"
          :label="t('site.featureFlags.simKeysLabel')"
          placeholder="video.ai_chapters, search.v2"
          @enter="runFlagSimulation"
        />
        <DkStack v-if="simResults.length > 0" gap="xs">
          <DkTonalRow v-for="item in simResults" :key="item.key">
            <DkStack gap="xs">
              <DkText as="code" variant="mono">{{ item.key }}</DkText>
              <DkText variant="caption" tone="muted">
                {{ te(null, item.reason) }}<span v-if="item.variant"> · {{ item.variant }}</span>
              </DkText>
            </DkStack>
            <DkBadge :tone="item.killSwitched ? 'danger' : item.enabled ? 'success' : 'neutral'" size="sm">
              {{ item.enabled ? t('site.common.enabled') : t('site.common.disabled') }}
            </DkBadge>
          </DkTonalRow>
        </DkStack>
      </DkStack>
      <template #footer>
        <DkButton variant="text" @click="simOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="play" :loading="simRunning" :disabled="!simKeysText.trim()" @click="runFlagSimulation">
          {{ t('site.featureFlags.simRun') }}
        </DkButton>
      </template>
    </DkDialog>
  </DkWorkPage>
</template>
