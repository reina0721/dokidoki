<script setup lang="ts">
import type { NormalizedPage } from '@dokidoki/contracts'
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkRadio,
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkElevatedCard,
  DkEmptyState,
  DkQueryError,
  DkField,
  DkIcon,
  DkLinearProgress,
  DkSelect,
  DkSkeleton,
  DkStageTransition,
  DkSwitch,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useSiteApi } from '../../composables/useSiteApi.ts'
import type {
  RuntimeConfigClusterStatus,
  RuntimeConfigFieldSpec,
  RuntimeConfigReloadMode,
  RuntimeConfigRevision,
  RuntimeConfigSchema,
} from '../../types/site.ts'

const { t, formatDateTime } = useConsoleI18n()
const router = useRouter()
const toast = useToast()
const api = useSiteApi()
const { has } = usePermission()
const canWrite = computed(() => has('admin.runtimeconfig.write'))

const namespaceSearch = ref('')
const selectedNamespace = ref('')
const activeViewTab = ref('editor')
const rawJsonMode = ref(false)
const revisionPage = ref(1)
const revisionPageSize = ref(20)

const formValues = ref<Record<string, unknown>>({})
const rawJsonText = ref('{}')
const changeNote = ref('')
const saving = ref(false)
const reloading = ref(false)
const lastClusterStatus = ref<RuntimeConfigClusterStatus | null>(null)

const rollbackDialogOpen = ref(false)
const rollbackTarget = ref<RuntimeConfigRevision | null>(null)
const rollingBack = ref(false)

const schemasQ = useQuery({
  queryKey: ['site', 'runtime-config', 'schemas'],
  queryFn: ({ signal }) => api.listRuntimeConfigSchemas(signal),
})

const filteredSchemas = computed<RuntimeConfigSchema[]>(() => {
  const all = schemasQ.data.value ?? []
  const q = namespaceSearch.value.trim().toLowerCase()
  if (!q) return all
  return all.filter(
    s =>
      s.namespace.toLowerCase().includes(q) ||
      s.owner.toLowerCase().includes(q) ||
      s.fields.some(f => f.key.toLowerCase().includes(q)),
  )
})

watch(
  () => schemasQ.data.value,
  (list) => {
    if (list && list.length > 0 && !selectedNamespace.value) {
      selectedNamespace.value = list[0]!.namespace
    }
  },
  { immediate: true },
)

const namespaceQ = useQuery({
  queryKey: ['site', 'runtime-config', 'namespace', selectedNamespace],
  enabled: () => Boolean(selectedNamespace.value),
  queryFn: ({ signal }) => api.getRuntimeConfigNamespace(selectedNamespace.value, signal),
})

const revisionsQ = useQuery<NormalizedPage<RuntimeConfigRevision>>({
  queryKey: ['site', 'runtime-config', 'revisions', selectedNamespace, revisionPage, revisionPageSize],
  enabled: () => Boolean(selectedNamespace.value) && activeViewTab.value === 'revisions',
  placeholderData: (prev, prevQuery) =>
    prevQuery?.queryKey[3] === selectedNamespace.value ? prev : undefined,
  queryFn: ({ signal }) =>
    api.listRuntimeConfigRevisions(
      selectedNamespace.value,
      { page: revisionPage.value, pageSize: revisionPageSize.value },
      signal,
    ),
})

watch(
  () => namespaceQ.data.value,
  (view) => {
    if (!view) return
    const next: Record<string, unknown> = {}
    for (const field of view.schema.fields) {
      const current = view.values[field.key] ?? view.defaults[field.key] ?? field.default
      next[field.key] = current
    }
    formValues.value = next
    rawJsonText.value = JSON.stringify(view.values ?? {}, null, 2)
  },
  { immediate: true },
)

watch(selectedNamespace, () => {
  revisionPage.value = 1
  changeNote.value = ''
  rawJsonMode.value = false
})

const isTopologyManaged = computed(() => selectedNamespace.value === 'system.topology')

const hasLockedLocalFields = (schema: RuntimeConfigSchema): boolean =>
  schema.fields.some(f => Boolean(f.lockedLocal))

const viewTabs = computed<DkTabItem[]>(() => [
  { id: 'editor', label: t('site.runtimeConfig.tabEditor'), icon: 'sliders' },
  { id: 'revisions', label: t('site.runtimeConfig.tabRevisions'), icon: 'clock' },
])

const fieldGroups = computed(() => {
  const groups = new Map<string, RuntimeConfigFieldSpec[]>()
  for (const field of namespaceQ.data.value?.schema?.fields ?? []) {
    const name = field.group || t('site.runtimeConfig.generalFields')
    const fields = groups.get(name) ?? []
    fields.push(field)
    groups.set(name, fields)
  }
  return [...groups].map(([name, fields]) => ({ name, fields }))
})

const revisionColumns = computed<DkTableColumn<RuntimeConfigRevision>[]>(() => [
  { key: 'version', label: t('site.runtimeConfig.colVersion'), width: '90px' },
  { key: 'action', label: t('site.runtimeConfig.colAction'), width: '110px' },
  { key: 'changeNote', label: t('site.runtimeConfig.colChangeNote'), minWidth: '180px' },
  { key: 'actorAccountId', label: t('site.runtimeConfig.colActor'), width: '150px' },
  { key: 'createdAt', label: t('site.runtimeConfig.colCreatedAt'), width: '170px' },
  { key: 'actions', label: t('site.common.actions'), width: '130px', align: 'right' },
])

function formatFieldString(field: RuntimeConfigFieldSpec): string {
  const val = formValues.value[field.key]
  if (val === undefined || val === null) return ''
  if (field.type === 'string_list' && Array.isArray(val)) {
    return val.map(String).join('\n')
  }
  if (field.type === 'json') {
    return typeof val === 'string' ? val : JSON.stringify(val, null, 2)
  }
  return String(val)
}

function updateFieldFromInput(field: RuntimeConfigFieldSpec, raw: string) {
  if (field.type === 'int') {
    const n = Number.parseInt(raw, 10)
    formValues.value[field.key] = Number.isFinite(n) ? n : raw
    return
  }
  if (field.type === 'float') {
    const n = Number.parseFloat(raw)
    formValues.value[field.key] = Number.isFinite(n) ? n : raw
    return
  }
  if (field.type === 'string_list') {
    formValues.value[field.key] = raw
      .split(/\r?\n/)
      .map(s => s.trim())
      .filter(Boolean)
    return
  }
  formValues.value[field.key] = raw
}

const reloadLabels: Record<RuntimeConfigReloadMode, string> = {
  hot: 'site.runtimeConfig.hotReload',
  hot_reload: 'site.runtimeConfig.hotReload',
  reconnect: 'site.runtimeConfig.reconnect',
  restart_required: 'site.runtimeConfig.restartRequired',
  bootstrap_only: 'site.runtimeConfig.bootstrapOnly',
}

function toggleJsonMode() {
  if (!rawJsonMode.value) {
    rawJsonText.value = JSON.stringify(buildEditableValuesPayload(), null, 2)
    rawJsonMode.value = true
  } else {
    try {
      const parsed = JSON.parse(rawJsonText.value) as Record<string, unknown>
      formValues.value = { ...formValues.value, ...parsed }
      rawJsonMode.value = false
    } catch {
      toast.error(t('site.runtimeConfig.invalidJson'))
    }
  }
}

function buildEditableValuesPayload(values = formValues.value): Record<string, unknown> {
  const view = namespaceQ.data.value
  if (!view) return {}
  const out: Record<string, unknown> = {}
  for (const field of view.schema.fields) {
    if (field.lockedLocal) continue
    if (!Object.hasOwn(values, field.key)) continue
    const raw = values[field.key]
    if (field.type === 'json' && typeof raw === 'string') {
      out[field.key] = raw.trim() ? JSON.parse(raw) : {}
    } else {
      out[field.key] = raw
    }
  }
  return out
}

async function saveNamespace() {
  const view = namespaceQ.data.value
  if (!canWrite.value || !view || isTopologyManaged.value) return
  saving.value = true
  try {
    let payloadValues: Record<string, unknown>
    if (rawJsonMode.value) {
      const parsed: unknown = JSON.parse(rawJsonText.value)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error(t('site.runtimeConfig.invalidJson'))
      payloadValues = buildEditableValuesPayload(parsed as Record<string, unknown>)
    } else {
      payloadValues = buildEditableValuesPayload()
    }
    await api.putRuntimeConfigNamespace(view.namespace, {
      expectedVersion: view.version,
      values: payloadValues,
      changeNote: changeNote.value.trim() || undefined,
    })
    toast.success(t('site.runtimeConfig.saveSuccess', { namespace: view.namespace }))
    changeNote.value = ''
    await namespaceQ.refetch()
    if (activeViewTab.value === 'revisions') {
      await revisionsQ.refetch()
    }
  } catch (err) {
    reportApiErrorToast(err, t('site.runtimeConfig.saveFailed'))
  } finally {
    saving.value = false
  }
}

function openRollback(rev: RuntimeConfigRevision) {
  rollbackTarget.value = rev
  rollbackDialogOpen.value = true
}

async function confirmRollback(payload: { reason: string }) {
  if (!canWrite.value) return
  if (!rollbackTarget.value || !selectedNamespace.value) return
  rollingBack.value = true
  try {
    await api.rollbackRuntimeConfigNamespace(selectedNamespace.value, {
      targetVersion: rollbackTarget.value.version,
      changeNote: payload.reason,
    })
    toast.success(
      t('site.runtimeConfig.rollbackSuccess', {
        namespace: selectedNamespace.value,
        version: rollbackTarget.value.version,
      }),
    )
    rollbackDialogOpen.value = false
    rollbackTarget.value = null
    await Promise.all([namespaceQ.refetch(), revisionsQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('site.runtimeConfig.rollbackFailed'))
  } finally {
    rollingBack.value = false
  }
}

async function triggerClusterReload() {
  if (!canWrite.value) return
  reloading.value = true
  try {
    const status = await api.reloadRuntimeConfig()
    lastClusterStatus.value = status
    toast.success(
      t('site.runtimeConfig.reloadSuccess', { seq: status.appliedSeq }),
    )
  } catch (err) {
    reportApiErrorToast(err, t('site.runtimeConfig.reloadFailed'))
  } finally {
    reloading.value = false
  }
}
</script>

<template>
  <DkWorkPage class="dk-site-page" :title="t('site.runtimeConfig.title')" :description="t('site.runtimeConfig.subtitle')">
    <template #actions>
      <DkButton
        variant="tonal"
        size="sm"
        icon="database"
        @click="router.push('/site/storage-topology')"
      >
        {{ t('site.nav.storageTopology') }}
      </DkButton>
      <DkButton
        variant="maintenance"
        size="sm"
        icon="zap"
        v-if="canWrite"
        :loading="reloading"
        @click="triggerClusterReload"
      >
        {{ t('site.runtimeConfig.reloadCluster') }}
      </DkButton>
    </template>

    <DkTonalRow v-if="lastClusterStatus">
      <div class="dk-cluster-meta">
        <DkIcon name="server" :size="15" />
        <span>
          {{
            t('site.runtimeConfig.clusterWatermark', {
              seq: lastClusterStatus.appliedSeq,
              storeId: lastClusterStatus.storeId,
              driver: lastClusterStatus.driver,
            })
          }}
        </span>
      </div>
      <DkBadge :tone="lastClusterStatus.restartRequired ? 'warning' : 'success'" size="sm">
        {{
          lastClusterStatus.restartRequired
            ? t('site.runtimeConfig.restartRequired')
            : t('site.runtimeConfig.clusterSynced')
        }}
      </DkBadge>
    </DkTonalRow>

    <div class="dk-rc-layout">
      <!-- Namespace Sidebar -->
      <DkElevatedCard padding="md" class="dk-rc-sidebar">
        <DkLinearProgress
          v-if="schemasQ.isFetching.value && Boolean(schemasQ.data.value)"
          attached="top"
        />
        <div class="dk-rc-sidebar__head">
          <span class="dk-rc-sidebar__title">
            {{ t('site.runtimeConfig.namespacesCount', { count: filteredSchemas.length }) }}
          </span>
          <DkIconButton
            icon="refresh"
            :label="t('site.common.refresh')"
            :loading="schemasQ.isFetching.value"
            @click="schemasQ.refetch()"
          />
        </div>

        <DkField
          v-model="namespaceSearch"
          type="search"
          :placeholder="t('site.runtimeConfig.searchNamespace')"
        />

        <div class="dk-rc-list">
          <DkQueryError v-if="schemasQ.isError.value" @retry="schemasQ.refetch()" />
          <DkSkeleton
            v-else-if="schemasQ.isPending.value && !schemasQ.data.value"
            variant="queue"
            :lines="6"
          />
          <template v-else>
            <DkRadio
              v-for="schema in filteredSchemas"
              :key="schema.namespace"
              name="runtime-config-namespace"
              :value="schema.namespace"
              v-model="selectedNamespace"
            >
              <span class="dk-rc-copy">
                <span class="dk-rc-item__top">
                  <span class="dk-rc-item__ns">{{ schema.namespace }}</span>
                  <DkBadge
                    v-if="hasLockedLocalFields(schema)"
                    tone="warning"
                    icon="lock"
                    size="sm"
                  >
                    lockedLocal
                  </DkBadge>
                </span>
                <span class="dk-rc-item__meta">
                  {{ schema.owner }} · {{ t('site.runtimeConfig.fieldCount', { count: schema.fields.length }) }}
                </span>
              </span>
            </DkRadio>

            <DkEmptyState
              v-if="filteredSchemas.length === 0"
              icon="search"
              :title="t('site.runtimeConfig.noNamespaces')"
            />
          </template>
        </div>
      </DkElevatedCard>

      <!-- Active Namespace Workspace -->
      <div class="dk-rc-main">
        <DkSkeleton
          v-if="schemasQ.isPending.value && !schemasQ.data.value"
          variant="detail"
          :lines="5"
        />
        <DkStageTransition
          v-else
          :stage-key="selectedNamespace || 'empty'"
          :order="filteredSchemas.map(s => s.namespace)"
        >
          <DkQueryError v-if="namespaceQ.isError.value" @retry="namespaceQ.refetch()" />
          <DkSkeleton
            v-else-if="Boolean(selectedNamespace) && namespaceQ.isPending.value && !namespaceQ.data.value"
            variant="detail"
            :lines="5"
          />
          <DkElevatedCard v-else-if="namespaceQ.data.value" padding="lg" class="dk-rc-workspace-card">
            <DkLinearProgress v-if="namespaceQ.isFetching.value" attached="top" />
            <div class="dk-rc-main__header">
              <div class="dk-rc-main__intro">
                <div class="dk-rc-main__title-row">
                  <h2 class="dk-rc-main__title">{{ namespaceQ.data.value.namespace }}</h2>
                  <DkBadge tone="primary" size="sm">
                    v{{ namespaceQ.data.value.version }}
                  </DkBadge>
                  <DkBadge tone="neutral" size="sm">
                    {{ namespaceQ.data.value.schema.owner }}
                  </DkBadge>
                </div>
                <p v-if="namespaceQ.data.value.updatedAt" class="dk-rc-main__meta">
                  {{
                    t('site.runtimeConfig.lastUpdated', {
                      time: formatDateTime(namespaceQ.data.value.updatedAt),
                      actor: namespaceQ.data.value.updatedBy || 'system',
                    })
                  }}
                </p>
              </div>

              <div class="dk-rc-main__tools">
                <DkTabs v-model="activeViewTab" :items="viewTabs" />
              </div>
            </div>

            <!-- Managed topology notice -->
            <DkTonalRow v-if="isTopologyManaged" class="dk-rc-topology-callout">
              <div class="dk-cluster-meta">
                <DkIcon name="info" :size="16" />
                <span>{{ t('site.runtimeConfig.topologyManagedHint') }}</span>
              </div>
              <DkButton
                variant="filled"
                size="sm"
                icon="arrow-right"
                @click="router.push('/site/storage-topology')"
              >
                {{ t('site.nav.storageTopology') }}
              </DkButton>
            </DkTonalRow>

            <DkStageTransition :stage-key="activeViewTab" :order="viewTabs.map(t => t.id)" layout="block">
              <!-- Schema-driven Editor / JSON Editor -->
              <div v-if="activeViewTab === 'editor'" class="dk-rc-editor">
                <template v-if="rawJsonMode && !isTopologyManaged">
                  <div v-if="canWrite" class="dk-rc-editor__mode-bar">
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="sliders"
                      @click="toggleJsonMode"
                    >
                      {{ t('site.runtimeConfig.formMode') }}
                    </DkButton>
                  </div>
                  <DkField
                    v-model="rawJsonText"
                    type="textarea"
                    :rows="14"
                    :label="t('site.runtimeConfig.rawJsonLabel')"
                  />
                </template>

                <div v-else class="dk-rc-fields">
                  <div
                    v-if="fieldGroups.length === 0 && canWrite && !isTopologyManaged"
                    class="dk-rc-editor__mode-bar"
                  >
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="terminal"
                      @click="toggleJsonMode"
                    >
                      {{ t('site.runtimeConfig.jsonMode') }}
                    </DkButton>
                  </div>
                  <section v-for="(group, groupIndex) in fieldGroups" :key="group.name" class="dk-rc-field-group" :aria-label="group.name">
                    <div class="dk-rc-field-group__head">
                      <h3>{{ group.name }}</h3>
                      <DkButton
                        v-if="groupIndex === 0 && canWrite && !isTopologyManaged"
                        variant="tonal"
                        size="sm"
                        icon="terminal"
                        @click="toggleJsonMode"
                      >
                        {{ t('site.runtimeConfig.jsonMode') }}
                      </DkButton>
                    </div>
                    <div
                      v-for="field in group.fields"
                      :key="field.key"
                      class="dk-rc-field-card"
                    >
                      <div class="dk-rc-field-card__head">
                        <code class="dk-code">{{ field.key }}</code>
                        <div class="dk-rc-field-card__name">
                          <DkBadge tone="neutral" size="sm">{{ field.type }}</DkBadge>
                          <DkBadge v-if="field.lockedLocal" tone="warning" icon="lock" size="sm">
                            {{ t('site.runtimeConfig.localOnly') }}
                          </DkBadge>
                          <DkBadge v-if="field.sensitive" tone="danger" icon="key" size="sm">
                            {{ t('site.runtimeConfig.sensitive') }}
                          </DkBadge>
                          <DkBadge
                            v-if="field.reloadMode"
                            :tone="field.reloadMode === 'restart_required' || field.reloadMode === 'reconnect' ? 'warning' : 'neutral'"
                            size="sm"
                          >
                            {{ reloadLabels[field.reloadMode] ? t(reloadLabels[field.reloadMode]) : field.reloadMode }}
                          </DkBadge>
                        </div>
                        <span v-if="field.default !== undefined && !field.sensitive" class="dk-rc-field-card__default">
                          {{ t('site.runtimeConfig.defaultValue', { value: String(field.default) }) }}
                        </span>
                      </div>

                      <div class="dk-rc-field-card__control">
                        <DkSwitch
                          v-if="field.type === 'bool'"
                          :aria-label="field.key"
                          :model-value="Boolean(formValues[field.key])"
                          :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                          :label="Boolean(formValues[field.key]) ? 'true' : 'false'"
                          @update:model-value="v => { formValues[field.key] = v }"
                        />
                        <DkSelect
                          v-else-if="field.enum && field.enum.length > 0"
                          :aria-label="field.key"
                          :model-value="formatFieldString(field)"
                          :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                          :options="field.enum.map(v => ({ label: v, value: v }))"
                          @update:model-value="v => updateFieldFromInput(field, v)"
                        />
                        <DkField
                          v-else-if="field.type === 'string_list' || field.type === 'json'"
                          type="textarea"
                          :aria-label="field.key"
                          :rows="4"
                          :model-value="formatFieldString(field)"
                          :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                          :supporting-text="
                            field.type === 'string_list'
                              ? t('site.runtimeConfig.onePerLineHint')
                              : t('site.runtimeConfig.jsonFieldHint')
                          "
                          @update:model-value="v => updateFieldFromInput(field, v)"
                        />
                        <DkField
                          v-else
                          :aria-label="field.key"
                          :min="field.min"
                          :max="field.max"
                          :step="field.type === 'float' ? 'any' : undefined"
                          :type="
                            field.sensitive
                              ? 'password'
                              : field.type === 'int' || field.type === 'float'
                                ? 'number'
                                : 'text'
                          "
                          :model-value="formatFieldString(field)"
                          :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                          :supporting-text="
                            field.min !== undefined || field.max !== undefined
                              ? t('site.runtimeConfig.allowedRange', { min: field.min ?? '−∞', max: field.max ?? '+∞' })
                              : field.descriptionKey
                          "
                          @update:model-value="v => updateFieldFromInput(field, v)"
                        />
                      </div>
                    </div>
                  </section>
                </div>

                <div v-if="canWrite && !isTopologyManaged" class="dk-rc-save-bar">
                  <DkField
                    v-model="changeNote"
                    :label="t('site.runtimeConfig.changeNoteLabel')"
                    :placeholder="t('site.runtimeConfig.changeNotePlaceholder')"
                    :maxlength="300"
                  />
                  <div class="dk-rc-save-bar__actions">
                    <DkButton
                      variant="tonal"
                      icon="refresh"
                      :loading="namespaceQ.isFetching.value"
                      @click="namespaceQ.refetch()"
                    >
                      {{ t('site.common.refresh') }}
                    </DkButton>
                    <DkButton
                      variant="filled"
                      icon="check"
                      :loading="saving"
                      @click="saveNamespace"
                    >
                      {{ t('site.runtimeConfig.saveChanges') }}
                    </DkButton>
                  </div>
                </div>
              </div>

              <!-- Revisions Table -->
              <div v-else class="dk-rc-revisions">
                <DkDataTable
                  :rows="[...(revisionsQ.data.value?.items ?? [])]"
                  :columns="revisionColumns"
                  row-key="version"
                  :loading="revisionsQ.isFetching.value"
                  :stale="revisionsQ.isPlaceholderData.value"
                  :failed="revisionsQ.isError.value"
                  @retry="revisionsQ.refetch()"
                  :page="revisionPage"
                  :page-size="revisionPageSize"
                  :page-meta="
                    revisionsQ.data.value
                      ? {
                        page: revisionsQ.data.value.page,
                        pageSize: revisionsQ.data.value.pageSize,
                        total: revisionsQ.data.value.total,
                        hasMore: revisionsQ.data.value.hasMore,
                      }
                      : null
                  "
                  :empty-title="t('site.runtimeConfig.noRevisions')"
                  @update:page="p => { revisionPage = p }"
                  @update:page-size="s => { revisionPageSize = s; revisionPage = 1 }"
                >
                  <template #cell-version="{ row }">
                    <span class="dk-tabular dk-strong">v{{ row.version }}</span>
                  </template>
                  <template #cell-action="{ row }">
                    <DkBadge :tone="row.action === 'rollback' ? 'warning' : 'primary'" size="sm">
                      {{ row.action }}
                    </DkBadge>
                  </template>
                  <template #cell-createdAt="{ row }">
                    <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
                  </template>
                  <template #cell-actions="{ row }">
                    <DkButton
                      v-if="canWrite && !isTopologyManaged && row.version !== namespaceQ.data.value?.version"
                      variant="tonal"
                      size="sm"
                      icon="rotate-ccw"
                      @click.stop="openRollback(row)"
                    >
                      {{ t('site.runtimeConfig.rollback') }}
                    </DkButton>
                  </template>
                </DkDataTable>
              </div>
            </DkStageTransition>
          </DkElevatedCard>

          <DkElevatedCard v-else padding="lg">
            <DkEmptyState
              icon="sliders"
              :title="t('site.runtimeConfig.selectNamespace')"
            />
          </DkElevatedCard>
        </DkStageTransition>
      </div>
    </div>

    <DkConfirmDangerDialog
      v-model:open="rollbackDialogOpen"
      :title="t('site.runtimeConfig.rollbackConfirmTitle')"
      :impact-summary="
        rollbackTarget
          ? t('site.runtimeConfig.rollbackConfirmImpact', {
            namespace: selectedNamespace,
            version: rollbackTarget.version,
          })
          : undefined
      "
      :confirm-label="t('site.runtimeConfig.rollback')"
      :cancel-label="t('site.common.cancel')"
      :reason-label="t('site.common.auditReason')"
      :loading="rollingBack"
      @confirm="confirmRollback"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-rc-field-group { min-inline-size: 0; }
.dk-rc-field-group__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  margin: 12px 0 8px;
  padding-inline-start: 12px;
}
.dk-rc-field-group:first-child .dk-rc-field-group__head { margin-top: 0; }
.dk-rc-field-group h3 { margin: 0; font-size: .875rem; font-weight: 650; color: var(--md-sys-color-on-surface-variant); }
.dk-rc-editor__mode-bar {
  display: flex;
  justify-content: flex-end;
}


.dk-cluster-meta {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--md-sys-color-on-surface);
}

.dk-rc-layout {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  gap: 18px;
  align-items: start;
}

.dk-rc-sidebar {
  position: relative;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-height: 76vh;
}

.dk-rc-workspace-card {
  position: relative;
  overflow: hidden;
}

.dk-rc-sidebar__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.dk-rc-sidebar__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-rc-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  overflow-y: auto;
  max-height: 60vh;
}

.dk-rc-copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.dk-rc-item__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.dk-rc-item__ns {
  font-size: 13px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dk-rc-item__meta {
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-rc-main {
  min-width: 0;
}

.dk-rc-main__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
}

.dk-rc-main__intro {
  min-width: 0;
}

.dk-rc-main__title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-rc-main__title {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
}

.dk-rc-main__meta {
  margin: 5px 0 0;
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-rc-main__tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  min-width: 0;
  max-width: 100%;
  --dk-button-height: var(--dk-control-height);
}

.dk-rc-topology-callout {
  margin-bottom: 16px;
}

.dk-rc-editor {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-rc-fields {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.dk-rc-field-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: start;
  gap: 8px 18px;
  padding: 12px;
  border-radius: var(--dk-radius-md);
}

.dk-rc-field-card:focus-within {
  background: color-mix(in srgb, var(--md-sys-color-primary) 5%, var(--md-sys-color-surface-container-lowest));
}

@container (min-width: 36rem) {
  .dk-rc-field-card {
    grid-template-columns: minmax(12rem, 2fr) minmax(0, 3fr);
  }
}

.dk-rc-field-card__head {
  display: flex;
  flex-direction: column;
  align-items: start;
  gap: 4px;
  min-width: 0;
}

.dk-rc-field-card__name {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.dk-code {
  overflow-wrap: anywhere;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  font-weight: 600;
}

.dk-rc-field-card__default {
  max-width: 100%;
  overflow-wrap: anywhere;
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-rc-save-bar {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-rc-save-bar__actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.dk-strong {
  font-weight: 600;
}

@media (max-width: 980px) {
  .dk-rc-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
