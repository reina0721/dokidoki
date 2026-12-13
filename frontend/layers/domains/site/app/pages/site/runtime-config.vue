<script setup lang="ts">
import type { NormalizedPage } from '@dokidoki/contracts'
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkEmptyState,
  DkField,
  DkIconButton,
  DkQueryError,
  DkRadio,
  DkSection,
  DkSelect,
  DkSkeletonForm,
  DkStack,
  DkStageTransition,
  DkSwitch,
  DkTabs,
  DkText,
  DkWorkPage,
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

    <DkBanner
      v-if="lastClusterStatus"
      :tone="lastClusterStatus.restartRequired ? 'warning' : 'success'"
      icon="server"
    >
      {{
        t('site.runtimeConfig.clusterWatermark', {
          seq: lastClusterStatus.appliedSeq,
          storeId: lastClusterStatus.storeId,
          driver: lastClusterStatus.driver,
        })
      }}
      <template #actions>
        <DkBadge :tone="lastClusterStatus.restartRequired ? 'warning' : 'success'" size="sm">
          {{
            lastClusterStatus.restartRequired
              ? t('site.runtimeConfig.restartRequired')
              : t('site.runtimeConfig.clusterSynced')
          }}
        </DkBadge>
      </template>
    </DkBanner>

    <div class="dk-rc-layout">
      <!-- Namespace Sidebar -->
      <DkSection
        padding="md"
        :busy="schemasQ.isFetching.value && schemasQ.isFetched.value"
        class="dk-rc-sidebar"
      >
        <DkStack direction="row" align="center" justify="between" gap="sm">
          <DkText variant="body-strong" tone="muted">
            {{ t('site.runtimeConfig.namespacesCount', { count: filteredSchemas.length }) }}
          </DkText>
          <DkIconButton
            icon="refresh"
            :label="t('site.common.refresh')"
            :loading="schemasQ.isFetching.value"
            @click="schemasQ.refetch()"
          />
        </DkStack>

        <DkField
          v-model="namespaceSearch"
          type="search"
          :placeholder="t('site.runtimeConfig.searchNamespace')"
        />

        <div class="dk-rc-list">
          <DkAsyncBoundary
            :loading="schemasQ.isFetching.value"
            :failed="schemasQ.isError.value"
            :has-data="(schemasQ.data.value?.length ?? 0) > 0"
            :resolved="schemasQ.isSuccess.value"
            :empty="filteredSchemas.length === 0"
            skeleton-variant="queue"
            :skeleton-lines="6"
            empty-icon="search"
            :empty-title="t('site.runtimeConfig.noNamespaces')"
            :show-progress="false"
            @retry="schemasQ.refetch()"
          >
            <DkStack gap="xs">
              <DkRadio
                v-for="schema in filteredSchemas"
                :key="schema.namespace"
                name="runtime-config-namespace"
                :value="schema.namespace"
                v-model="selectedNamespace"
              >
                <span class="dk-rc-copy">
                  <span class="dk-rc-item__top">
                    <DkText variant="body-strong" truncate>{{ schema.namespace }}</DkText>
                    <DkBadge
                      v-if="hasLockedLocalFields(schema)"
                      tone="warning"
                      icon="lock"
                      size="sm"
                    >
                      lockedLocal
                    </DkBadge>
                  </span>
                  <DkText variant="caption" tone="muted">
                    {{ schema.owner }} · {{ t('site.runtimeConfig.fieldCount', { count: schema.fields.length }) }}
                  </DkText>
                </span>
              </DkRadio>
            </DkStack>
          </DkAsyncBoundary>
        </div>
      </DkSection>

      <!-- Active Namespace Workspace -->
      <div class="dk-rc-main">
        <DkSkeletonForm
          v-if="schemasQ.isPending.value && !schemasQ.isFetched.value"
          :fields="4"
          :columns="2"
        />
        <DkStageTransition
          v-else
          :stage-key="selectedNamespace || 'empty'"
          :order="filteredSchemas.map(s => s.namespace)"
        >
          <DkQueryError v-if="namespaceQ.isError.value && !namespaceQ.data.value" @retry="namespaceQ.refetch()" />
          <DkSkeletonForm
            v-else-if="Boolean(selectedNamespace) && namespaceQ.isPending.value && !namespaceQ.isFetched.value"
            :fields="4"
            :columns="2"
          />
          <DkSection
            v-else-if="namespaceQ.data.value"
            padding="lg"
            gap="lg"
            :busy="namespaceQ.isFetching.value && namespaceQ.isFetched.value"
          >
            <div class="dk-rc-main__header">
              <DkStack gap="xs">
                <DkStack direction="row" align="center" gap="sm" wrap>
                  <h2 class="dk-rc-main__title">{{ namespaceQ.data.value.namespace }}</h2>
                  <DkBadge tone="primary" size="sm">
                    v{{ namespaceQ.data.value.version }}
                  </DkBadge>
                  <DkBadge tone="neutral" size="sm">
                    {{ namespaceQ.data.value.schema.owner }}
                  </DkBadge>
                </DkStack>
                <DkText v-if="namespaceQ.data.value.updatedAt" as="p" variant="caption" tone="muted">
                  {{
                    t('site.runtimeConfig.lastUpdated', {
                      time: formatDateTime(namespaceQ.data.value.updatedAt),
                      actor: namespaceQ.data.value.updatedBy || 'system',
                    })
                  }}
                </DkText>
              </DkStack>

              <div class="dk-rc-main__tools">
                <DkTabs v-model="activeViewTab" :items="viewTabs" />
              </div>
            </div>

            <!-- Managed topology notice -->
            <DkBanner v-if="isTopologyManaged" tone="info">
              {{ t('site.runtimeConfig.topologyManagedHint') }}
              <template #actions>
                <DkButton
                  variant="filled"
                  size="sm"
                  icon="arrow-right"
                  @click="router.push('/site/storage-topology')"
                >
                  {{ t('site.nav.storageTopology') }}
                </DkButton>
              </template>
            </DkBanner>

            <DkStageTransition :stage-key="activeViewTab" :order="viewTabs.map(t => t.id)" layout="block">
              <!-- Schema-driven Editor / JSON Editor -->
              <DkStack v-if="activeViewTab === 'editor'" gap="lg">
                <template v-if="rawJsonMode && !isTopologyManaged">
                  <DkStack v-if="canWrite" direction="row" justify="end">
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="sliders"
                      @click="toggleJsonMode"
                    >
                      {{ t('site.runtimeConfig.formMode') }}
                    </DkButton>
                  </DkStack>
                  <DkField
                    v-model="rawJsonText"
                    type="textarea"
                    :rows="14"
                    :label="t('site.runtimeConfig.rawJsonLabel')"
                  />
                </template>

                <div v-else class="dk-rc-fields">
                  <DkStack
                    v-if="fieldGroups.length === 0 && canWrite && !isTopologyManaged"
                    direction="row"
                    justify="end"
                  >
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="terminal"
                      @click="toggleJsonMode"
                    >
                      {{ t('site.runtimeConfig.jsonMode') }}
                    </DkButton>
                  </DkStack>
                  <section v-for="(group, groupIndex) in fieldGroups" :key="group.name" class="dk-rc-field-group" :aria-label="group.name">
                    <div class="dk-rc-field-group__head">
                      <DkText as="h3" variant="card-title" tone="muted">{{ group.name }}</DkText>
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
                      <DkStack align="start" gap="xs">
                        <DkText as="code" variant="mono" class="dk-rc-code">{{ field.key }}</DkText>
                        <DkStack direction="row" align="center" gap="xs" wrap>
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
                        </DkStack>
                        <DkText
                          v-if="field.default !== undefined && !field.sensitive"
                          variant="caption"
                          tone="muted"
                          class="dk-rc-code"
                        >
                          {{ t('site.runtimeConfig.defaultValue', { value: String(field.default) }) }}
                        </DkText>
                      </DkStack>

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

                <DkSection v-if="canWrite && !isTopologyManaged" surface="low" padding="md">
                  <DkField
                    v-model="changeNote"
                    :label="t('site.runtimeConfig.changeNoteLabel')"
                    :placeholder="t('site.runtimeConfig.changeNotePlaceholder')"
                    :maxlength="300"
                  />
                  <template #footer>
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
                  </template>
                </DkSection>
              </DkStack>

              <!-- Revisions Table -->
              <div v-else>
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
                    <DkText variant="body-strong" tabular>v{{ row.version }}</DkText>
                  </template>
                  <template #cell-action="{ row }">
                    <DkBadge :tone="row.action === 'rollback' ? 'warning' : 'primary'" size="sm">
                      {{ row.action }}
                    </DkBadge>
                  </template>
                  <template #cell-createdAt="{ row }">
                    <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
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
          </DkSection>

          <DkSection v-else padding="lg">
            <DkEmptyState
              icon="sliders"
              :title="t('site.runtimeConfig.selectNamespace')"
            />
          </DkSection>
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
.dk-rc-layout {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  gap: var(--dk-layout-gap);
  align-items: start;
}

.dk-rc-sidebar {
  max-height: 76vh;
}

.dk-rc-list {
  overflow-y: auto;
  max-height: 60vh;
}

.dk-rc-copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--dk-space-1);
  min-width: 0;
}

.dk-rc-item__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--dk-space-2);
}

.dk-rc-main {
  min-width: 0;
}

.dk-rc-main__header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--dk-space-3);
}

.dk-rc-main__title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-bold);
}

.dk-rc-main__tools {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--dk-toolbar-gap);
  min-width: 0;
  max-width: 100%;
  --dk-button-height: var(--dk-control-height);
}

.dk-rc-fields {
  container-type: inline-size;
  display: flex;
  flex-direction: column;
  gap: var(--dk-space-2);
}

.dk-rc-field-group {
  min-inline-size: 0;
}

.dk-rc-field-group__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--dk-space-2) var(--dk-space-3);
  margin: var(--dk-space-3) 0 var(--dk-space-2);
  padding-inline-start: var(--dk-space-3);
}

.dk-rc-field-group:first-child .dk-rc-field-group__head {
  margin-top: 0;
}

.dk-rc-field-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: start;
  gap: var(--dk-space-2) var(--dk-space-4);
  padding: var(--dk-space-3);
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

.dk-rc-code {
  overflow-wrap: anywhere;
}

@media (max-width: 980px) {
  .dk-rc-layout {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
