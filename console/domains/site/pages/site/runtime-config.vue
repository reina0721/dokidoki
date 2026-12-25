<script setup lang="ts">
import type { NormalizedPage } from '~/sdk'
import { useAuth, usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkActorBadge,
  DkAsyncBoundary,
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkEmptyState,
  DkField,
  DkIconButton,
  DkMasterDetailLayout,
  DkQueryError,
  DkSection,
  DkSegmentedControl,
  DkSelect,
  DkSettingGroup,
  DkSettingRow,
  DkSkeletonForm,
  DkStageTransition,
  DkStickyActionBar,
  DkSwitch,
  DkTabs,
  DkText,
  DkVerticalTabs,
  DkWorkPage,
  useToast,
  type DkSegmentOption,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
  type DkVerticalTabItem,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, markRaw, ref, toRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useSiteApi } from '../../composables/useSiteApi.ts'
import type {
  RuntimeConfigClusterStatus,
  RuntimeConfigFieldSpec,
  RuntimeConfigReloadMode,
  RuntimeConfigRevision,
  RuntimeConfigSchema,
} from '../../types/site.ts'
import {
  detectFieldUnit,
  loadRuntimeConfigCatalogLocale,
  resolveFieldTitle,
  resolveGroupLabel,
  resolveNamespaceCategory,
  resolveNamespaceIcon,
  resolveNamespaceSummary,
  resolveNamespaceTitle,
  resolveOwnerLabel,
} from '../../utils/runtimeConfigCatalog.ts'

const { t, te, locale, formatDateTime } = useConsoleI18n()

watch(
  locale,
  (loc) => {
    void loadRuntimeConfigCatalogLocale(loc)
  },
  { immediate: true },
)
const router = useRouter()
const toast = useToast()
const api = useSiteApi()
const auth = useAuth()
const { has } = usePermission()
const canWrite = computed(() => has('admin.runtimeconfig.write'))

const { state: revisionTableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const namespaceSearch = toRef(revisionTableState, 'q')
const selectedNamespace = useRouteQueryState('ns', '')
const activeViewTab = useRouteQueryState('tab', 'editor', {
  allowed: ['editor', 'revisions'] as const,
})
const categoryFilter = useRouteQueryState('cat', 'all', {
  allowed: ['all', 'domains', 'integrations', 'system'] as const,
})

const rawJsonMode = ref(false)
const revisionPage = toRef(revisionTableState, 'page')
const revisionPageSize = toRef(revisionTableState, 'pageSize')

const formValues = ref<Record<string, unknown>>({})
const baselineValues = ref<Record<string, unknown>>({})
const rawJsonText = ref('{}')
const changeNote = ref('')
const saving = ref(false)
const reloading = ref(false)
const lastClusterStatus = ref<RuntimeConfigClusterStatus | null>(null)

const rollbackDialogOpen = ref(false)
const rollbackDiffOpen = ref(false)
const rollbackTarget = ref<RuntimeConfigRevision | null>(null)
const rollingBack = ref(false)

const rollbackDiffRows = computed(() => {
  const current = namespaceQ.data.value?.values ?? {}
  const target = rollbackTarget.value?.values ?? {}
  const keys = Array.from(new Set([...Object.keys(current), ...Object.keys(target)])).toSorted()
  return keys
    .map((key) => {
      const curStr = canonicalValueString(current[key])
      const tgtStr = canonicalValueString(target[key])
      return { key, current: curStr || '—', target: tgtStr || '—', changed: curStr !== tgtStr }
    })
    .filter(row => row.changed)
})

function openRollbackDiff(row: RuntimeConfigRevision) {
  rollbackTarget.value = row
  rollbackDiffOpen.value = true
}

function proceedFromDiffToRollback() {
  rollbackDiffOpen.value = false
  rollbackDialogOpen.value = true
}

const schemasQ = useQuery({
  queryKey: ['site', 'runtime-config', 'schemas'],
  queryFn: async ({ signal }) => markRaw(Object.freeze(await api.listRuntimeConfigSchemas(signal))),
})

const categoryOptions = computed<DkSegmentOption[]>(() => [
  { value: 'all', label: t('site.runtimeConfig.catAll') },
  { value: 'domains', label: t('site.runtimeConfig.catDomains') },
  { value: 'integrations', label: t('site.runtimeConfig.catIntegrations') },
  { value: 'system', label: t('site.runtimeConfig.catSystem') },
])

const filteredSchemas = computed<RuntimeConfigSchema[]>(() => {
  const all = schemasQ.data.value ?? []
  const q = namespaceSearch.value.trim().toLowerCase()
  const cat = categoryFilter.value
  return all.filter((s) => {
    if (cat !== 'all' && resolveNamespaceCategory(s.namespace, s.owner) !== cat) {
      return false
    }
    if (!q) return true
    const locTitle = resolveNamespaceTitle(s.namespace, locale.value).toLowerCase()
    const locSummary = resolveNamespaceSummary(s.namespace, locale.value).toLowerCase()
    const locOwner = resolveOwnerLabel(s.owner, locale.value).toLowerCase()
    if (
      s.namespace.toLowerCase().includes(q)
      || s.owner.toLowerCase().includes(q)
      || locTitle.includes(q)
      || locSummary.includes(q)
      || locOwner.includes(q)
    ) {
      return true
    }
    return s.fields.some(
      f =>
        f.key.toLowerCase().includes(q)
        || resolveFieldTitle(s.namespace, f, locale.value).toLowerCase().includes(q),
    )
  })
})

watch(
  () => schemasQ.data.value,
  (list) => {
    if (!list || list.length === 0) return
    if (!selectedNamespace.value || !list.some(s => s.namespace === selectedNamespace.value)) {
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

function cloneScalarOrStructural(val: unknown): unknown {
  if (val === undefined || val === null) return val
  if (typeof val === 'object') {
    try {
      return JSON.parse(JSON.stringify(val))
    } catch {
      return val
    }
  }
  return val
}

function hydrateFormFromView() {
  const view = namespaceQ.data.value
  if (!view) return
  const next: Record<string, unknown> = {}
  const base: Record<string, unknown> = {}
  for (const field of view.schema.fields) {
    const current = view.values[field.key] ?? view.defaults[field.key] ?? field.default
    next[field.key] = cloneScalarOrStructural(current)
    base[field.key] = cloneScalarOrStructural(current)
  }
  formValues.value = next
  baselineValues.value = base
  rawJsonText.value = JSON.stringify(view.values ?? {}, null, 2)
}

watch(
  () => namespaceQ.data.value,
  (view) => {
    if (!view) return
    hydrateFormFromView()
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

const namespaceTabItems = computed<DkVerticalTabItem[]>(() =>
  filteredSchemas.value.map((schema) => {
    const locked = hasLockedLocalFields(schema)
    return {
      id: schema.namespace,
      label: resolveNamespaceTitle(schema.namespace, locale.value),
      code: schema.namespace,
      subtitle: t('site.runtimeConfig.fieldCount', { count: schema.fields.length }),
      icon: resolveNamespaceIcon(schema.namespace),
      badge: locked ? t('site.runtimeConfig.localReadOnly') : undefined,
      badgeTone: locked ? 'warning' : undefined,
      badgeIcon: locked ? 'lock' : undefined,
    }
  }),
)

const viewTabs = computed<DkTabItem[]>(() => [
  { id: 'editor', label: t('site.runtimeConfig.tabEditor'), icon: 'sliders' },
  { id: 'revisions', label: t('site.runtimeConfig.tabRevisions'), icon: 'clock' },
])

const fieldGroups = computed(() => {
  const groups = new Map<string, RuntimeConfigFieldSpec[]>()
  for (const field of namespaceQ.data.value?.schema?.fields ?? []) {
    const rawGroup = field.group || ''
    const fields = groups.get(rawGroup) ?? []
    fields.push(field)
    groups.set(rawGroup, fields)
  }
  return [...groups].map(([rawGroup, fields]) => ({
    rawGroup,
    title: resolveGroupLabel(rawGroup || undefined, locale.value, t('site.runtimeConfig.generalFields')),
    fields,
  }))
})

function canonicalValueString(val: unknown): string {
  if (val === undefined || val === null) return ''
  if (typeof val === 'object') {
    try {
      return JSON.stringify(val)
    } catch {
      return String(val)
    }
  }
  return String(val)
}

function isFieldDirty(field: RuntimeConfigFieldSpec): boolean {
  if (field.lockedLocal) return false
  return canonicalValueString(formValues.value[field.key]) !== canonicalValueString(baselineValues.value[field.key])
}

const dirtyFieldKeys = computed(() => {
  const fields = namespaceQ.data.value?.schema?.fields ?? []
  return fields.filter(f => isFieldDirty(f)).map(f => f.key)
})

function resetFieldToBaseline(field: RuntimeConfigFieldSpec) {
  formValues.value[field.key] = cloneScalarOrStructural(baselineValues.value[field.key])
}

function discardAllChanges() {
  hydrateFormFromView()
  changeNote.value = ''
  rawJsonMode.value = false
}

const revisionColumns = computed<DkTableColumn<RuntimeConfigRevision>[]>(() => [
  { key: 'version', label: t('site.runtimeConfig.colVersion'), width: '90px' },
  { key: 'action', label: t('site.runtimeConfig.colAction'), width: '120px' },
  { key: 'changeNote', label: t('site.runtimeConfig.colChangeNote'), minWidth: '200px' },
  { key: 'actorAccountId', label: t('site.runtimeConfig.colActor'), width: '165px' },
  { key: 'createdAt', label: t('site.runtimeConfig.colCreatedAt'), width: '175px' },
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

function enumOptionsForField(field: RuntimeConfigFieldSpec): DkSelectOption[] {
  return (field.enum ?? []).map((opt) => {
    const localized = te('site.enums', opt, '')
    const label = localized && localized.toLowerCase() !== opt.toLowerCase() ? `${localized} (${opt})` : (localized || opt)
    return { label, value: opt }
  })
}

function fieldControlWidth(field: RuntimeConfigFieldSpec): 'auto' | 'xs' | 'sm' | 'md' | 'lg' | 'full' {
  if (field.type === 'bool') return 'auto'
  if (field.type === 'int' || field.type === 'float') return 'sm'
  if (field.enum && field.enum.length > 0) return 'md'
  if (field.type === 'string_list' || field.type === 'json') return 'full'
  return 'lg'
}

function formatDefaultDisplay(field: RuntimeConfigFieldSpec, rawDefault: unknown): string {
  if (rawDefault === undefined || rawDefault === null || rawDefault === '') return '—'
  if (field.type === 'bool') {
    return rawDefault ? t('site.runtimeConfig.boolTrue') : t('site.runtimeConfig.boolFalse')
  }
  if (Array.isArray(rawDefault)) {
    return rawDefault.length > 0 ? rawDefault.join(', ') : '[]'
  }
  if (typeof rawDefault === 'object') {
    return '{...}'
  }
  const unit = detectFieldUnit(field, locale.value)
  return unit ? `${String(rawDefault)} ${unit}` : String(rawDefault)
}

function formatFieldMeta(field: RuntimeConfigFieldSpec): string {
  const view = namespaceQ.data.value
  const parts: string[] = []
  const defVal = view?.defaults?.[field.key] ?? field.default
  if (defVal !== undefined && !field.sensitive) {
    parts.push(t('site.runtimeConfig.defaultValue', { value: formatDefaultDisplay(field, defVal) }))
  }
  const unit = detectFieldUnit(field, locale.value)
  if (field.min !== undefined || field.max !== undefined) {
    const minStr = field.min !== undefined ? (unit ? `${field.min} ${unit}` : String(field.min)) : '—'
    const maxStr = field.max !== undefined ? (unit ? `${field.max} ${unit}` : String(field.max)) : '—'
    parts.push(t('site.runtimeConfig.allowedRange', { min: minStr, max: maxStr }))
  }
  if (field.type === 'string_list') {
    parts.push(t('site.runtimeConfig.onePerLineHint'))
  } else if (field.type === 'json') {
    parts.push(t('site.runtimeConfig.jsonFieldHint'))
  }
  return parts.join(' · ')
}

const reloadLabels: Record<RuntimeConfigReloadMode, string> = {
  hot: 'site.runtimeConfig.hotReload',
  hot_reload: 'site.runtimeConfig.hotReload',
  reconnect: 'site.runtimeConfig.reconnect',
  restart_required: 'site.runtimeConfig.restartRequired',
  bootstrap_only: 'site.runtimeConfig.bootstrapOnly',
}

const rawJsonError = computed<string | undefined>(() => {
  if (!rawJsonMode.value) return undefined
  const text = rawJsonText.value.trim()
  if (!text) return t('site.runtimeConfig.invalidJsonObject')
  try {
    const parsed: unknown = JSON.parse(text)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return t('site.runtimeConfig.invalidJsonObject')
    }
    return undefined
  } catch (err) {
    return t('site.runtimeConfig.jsonSyntaxError', {
      detail: err instanceof Error ? err.message : 'Invalid JSON',
    })
  }
})

function getJsonFieldError(field: RuntimeConfigFieldSpec): string | undefined {
  if (field.type !== 'json' || field.lockedLocal) return undefined
  const val = formValues.value[field.key]
  if (typeof val !== 'string') return undefined
  const trimmed = val.trim()
  if (!trimmed) return undefined
  try {
    JSON.parse(trimmed)
    return undefined
  } catch (err) {
    return t('site.runtimeConfig.jsonSyntaxError', {
      detail: err instanceof Error ? err.message : 'Invalid JSON',
    })
  }
}

const hasAnyJsonError = computed(() => {
  if (rawJsonMode.value) return Boolean(rawJsonError.value)
  const fields = namespaceQ.data.value?.schema?.fields ?? []
  return fields.some(f => Boolean(getJsonFieldError(f)))
})

function toggleJsonMode() {
  if (!rawJsonMode.value) {
    if (hasAnyJsonError.value) {
      toast.error(t('site.runtimeConfig.invalidJson'))
      return
    }
    rawJsonText.value = JSON.stringify(buildEditableValuesPayload(), null, 2)
    rawJsonMode.value = true
  } else {
    if (rawJsonError.value) {
      toast.error(rawJsonError.value)
      return
    }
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
  if (!canWrite.value || !view || isTopologyManaged.value || hasAnyJsonError.value) return
  saving.value = true
  try {
    let payloadValues: Record<string, unknown>
    if (rawJsonMode.value) {
      const parsed: unknown = JSON.parse(rawJsonText.value)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error(t('site.runtimeConfig.invalidJson'))
      }
      payloadValues = buildEditableValuesPayload(parsed as Record<string, unknown>)
    } else {
      payloadValues = buildEditableValuesPayload()
    }
    await api.putRuntimeConfigNamespace(view.namespace, {
      expectedVersion: view.version,
      values: payloadValues,
      changeNote: changeNote.value.trim() || undefined,
    })
    toast.success(
      t('site.runtimeConfig.saveSuccess', {
        namespace: resolveNamespaceTitle(view.namespace, locale.value),
      }),
    )
    changeNote.value = ''
    rawJsonMode.value = false
    if (view.namespace === 'accounts') {
      void auth.refreshGovernancePolicy(true)
    }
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
        namespace: resolveNamespaceTitle(selectedNamespace.value, locale.value),
        version: rollbackTarget.value.version,
      }),
    )
    const rolledNamespace = selectedNamespace.value
    rollbackDialogOpen.value = false
    rollbackTarget.value = null
    if (rolledNamespace === 'accounts') {
      void auth.refreshGovernancePolicy(true)
    }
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
    void auth.refreshGovernancePolicy(true)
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
  <DkWorkPage
    class="dk-site-page"
    :title="t('site.runtimeConfig.title')"
    :description="t('site.runtimeConfig.subtitle')"
  >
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
        v-if="canWrite"
        variant="maintenance"
        size="sm"
        icon="zap"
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
          driver: te(null, lastClusterStatus.driver),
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

    <DkMasterDetailLayout
      master-width="320px"
      :master-aria-label="t('site.runtimeConfig.title')"
      :master-title="t('site.runtimeConfig.namespacesCount', { count: filteredSchemas.length })"
      :master-busy="schemasQ.isFetching.value && schemasQ.isFetched.value"
    >
      <!-- Sticky Left Namespace Rail -->
      <template #master-actions>
        <DkIconButton
          icon="refresh"
          size="sm"
          :label="t('site.common.refresh')"
          :loading="schemasQ.isFetching.value"
          @click="schemasQ.refetch()"
        />
      </template>

      <template #master-header>
        <DkField
          v-model="namespaceSearch"
          data-dk-search
          type="search"
          :placeholder="t('site.runtimeConfig.searchNamespace')"
        />

        <DkSegmentedControl
          name="rc-category-filter"
          hide-label
          :label="t('site.runtimeConfig.title')"
          :options="categoryOptions"
          :model-value="categoryFilter"
          @update:model-value="val => (categoryFilter = val as typeof categoryFilter)"
        />
      </template>

      <template #master>
        <DkAsyncBoundary
          :loading="schemasQ.isFetching.value"
          :failed="schemasQ.isError.value"
          :has-data="(schemasQ.data.value?.length ?? 0) > 0"
          :resolved="schemasQ.isSuccess.value"
          :empty="filteredSchemas.length === 0"
          skeleton-variant="queue"
          :skeleton-lines="7"
          empty-icon="search"
          :empty-title="t('site.runtimeConfig.noNamespaces')"
          :show-progress="false"
          @retry="schemasQ.refetch()"
        >
          <DkVerticalTabs
            v-model="selectedNamespace"
            :items="namespaceTabItems"
            :label="t('site.runtimeConfig.title')"
          />
        </DkAsyncBoundary>
      </template>

      <!-- Active Namespace Detail Workspace -->
      <template #detail>
        <DkSkeletonForm
          v-if="schemasQ.isPending.value && !schemasQ.isFetched.value"
          :fields="5"
          :columns="1"
        />
        <DkStageTransition
          v-else
          :stage-key="selectedNamespace || 'empty'"
          :order="filteredSchemas.map(s => s.namespace)"
        >
          <DkQueryError v-if="namespaceQ.isError.value && !namespaceQ.data.value" @retry="namespaceQ.refetch()" />
          <DkSkeletonForm
            v-else-if="Boolean(selectedNamespace) && namespaceQ.isPending.value && !namespaceQ.isFetched.value"
            :fields="5"
            :columns="1"
          />
          <div v-else-if="namespaceQ.data.value" class="dk-rc-workspace">
            <!-- Namespace Hero Header Card -->
            <DkSection
              padding="lg"
              gap="md"
              :busy="namespaceQ.isFetching.value && namespaceQ.isFetched.value"
            >
              <div class="dk-rc-main__header">
                <div class="dk-rc-main__intro">
                  <div class="dk-rc-main__title-row">
                    <h2 class="dk-rc-main__title">
                      {{ resolveNamespaceTitle(namespaceQ.data.value.namespace, locale) }}
                    </h2>
                    <code class="dk-rc-main__code">{{ namespaceQ.data.value.namespace }}</code>
                    <DkBadge tone="primary" size="sm">
                      v{{ namespaceQ.data.value.version }}
                    </DkBadge>
                    <DkBadge tone="neutral" size="sm">
                      {{ resolveOwnerLabel(namespaceQ.data.value.schema.owner, locale) }}
                    </DkBadge>
                  </div>

                  <p
                    v-if="resolveNamespaceSummary(namespaceQ.data.value.namespace, locale)"
                    class="dk-rc-main__summary"
                  >
                    {{ resolveNamespaceSummary(namespaceQ.data.value.namespace, locale) }}
                  </p>

                  <div v-if="namespaceQ.data.value.updatedAt" class="dk-rc-main__updated">
                    <span>
                      {{
                        t('site.runtimeConfig.lastUpdatedLabel', {
                          time: formatDateTime(namespaceQ.data.value.updatedAt),
                        })
                      }}
                    </span>
                    <span class="dk-rc-main__sep">·</span>
                    <span>{{ t('site.runtimeConfig.operatorLabel') }}</span>
                    <DkActorBadge
                      :actor="namespaceQ.data.value.updatedBy"
                      :system-label="t('site.runtimeConfig.systemActor')"
                      :copy-label="t('site.common.copy')"
                      :copied-toast="t('site.common.copied')"
                    />
                  </div>
                </div>

                <div class="dk-rc-main__tools">
                  <DkTabs
                    v-model="activeViewTab"
                    :items="viewTabs"
                  />
                </div>
              </div>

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
            </DkSection>

            <DkStageTransition :stage-key="activeViewTab" :order="viewTabs.map(v => v.id)" layout="block">
              <!-- Schema-driven Editor / JSON Editor -->
              <div v-if="activeViewTab === 'editor'" class="dk-rc-editor-stack">
                <div v-if="canWrite && !isTopologyManaged" class="dk-rc-editor-bar">
                  <DkButton
                    variant="tonal"
                    size="sm"
                    :icon="rawJsonMode ? 'sliders' : 'terminal'"
                    :disabled="Boolean(rawJsonMode && rawJsonError)"
                    @click="toggleJsonMode"
                  >
                    {{ rawJsonMode ? t('site.runtimeConfig.formMode') : t('site.runtimeConfig.jsonMode') }}
                  </DkButton>
                  <DkIconButton
                    icon="refresh"
                    size="sm"
                    variant="tonal"
                    :label="t('site.common.refresh')"
                    :loading="namespaceQ.isFetching.value"
                    @click="namespaceQ.refetch()"
                  />
                </div>
                <DkSettingGroup
                  v-if="rawJsonMode && !isTopologyManaged"
                  icon="terminal"
                  :title="t('site.runtimeConfig.rawJsonLabel')"
                >
                  <DkField
                    v-model="rawJsonText"
                    type="textarea"
                    :rows="15"
                    :aria-label="t('site.runtimeConfig.rawJsonLabel')"
                    :error="rawJsonError"
                  />
                </DkSettingGroup>

                <template v-else>
                  <DkSettingGroup
                    v-for="group in fieldGroups"
                    :key="group.rawGroup || '__general__'"
                    icon="sliders"
                    :title="group.title"
                  >
                    <DkSettingRow
                      v-for="field in group.fields"
                      :key="field.key"
                      :title="resolveFieldTitle(namespaceQ.data.value.namespace, field, locale)"
                      :code="field.key"
                      :meta="formatFieldMeta(field)"
                      :layout="field.type === 'string_list' || field.type === 'json' ? 'stacked' : 'horizontal'"
                      :control-width="fieldControlWidth(field)"
                      :dirty="isFieldDirty(field)"
                      :reset-label="t('site.runtimeConfig.resetField')"
                      :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                      @reset="resetFieldToBaseline(field)"
                    >
                      <template #badges>
                        <DkBadge tone="neutral" size="sm">{{ te(null, field.type) }}</DkBadge>
                        <DkBadge
                          v-if="field.reloadMode"
                          :tone="
                            field.reloadMode === 'restart_required' || field.reloadMode === 'bootstrap_only'
                              ? 'warning'
                              : 'success'
                          "
                          size="sm"
                        >
                          {{ t(reloadLabels[field.reloadMode] ?? 'site.runtimeConfig.hotReload') }}
                        </DkBadge>
                        <DkBadge
                          v-else-if="field.hotReload !== undefined"
                          :tone="field.hotReload ? 'success' : 'warning'"
                          size="sm"
                        >
                          {{
                            field.hotReload
                              ? t('site.runtimeConfig.hotReload')
                              : t('site.runtimeConfig.restartRequired')
                          }}
                        </DkBadge>
                        <DkBadge v-if="field.lockedLocal" tone="warning" icon="lock" size="sm">
                          {{ t('site.runtimeConfig.localReadOnly') }}
                        </DkBadge>
                        <DkBadge v-if="field.sensitive" tone="danger" icon="lock" size="sm">
                          {{ t('site.runtimeConfig.sensitive') }}
                        </DkBadge>
                      </template>

                      <!-- Control aligned to field data type -->
                      <DkSwitch
                        v-if="field.type === 'bool'"
                        :aria-label="resolveFieldTitle(namespaceQ.data.value.namespace, field, locale)"
                        :model-value="Boolean(formValues[field.key])"
                        :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                        @update:model-value="v => (formValues[field.key] = v)"
                      />

                      <DkSelect
                        v-else-if="field.enum && field.enum.length > 0"
                        :label="resolveFieldTitle(namespaceQ.data.value.namespace, field, locale)"
                        :model-value="String(formValues[field.key] ?? '')"
                        :options="enumOptionsForField(field)"
                        :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                        @update:model-value="v => (formValues[field.key] = v)"
                      />

                      <DkField
                        v-else-if="field.type === 'string_list' || field.type === 'json'"
                        type="textarea"
                        :aria-label="resolveFieldTitle(namespaceQ.data.value.namespace, field, locale)"
                        :rows="4"
                        :model-value="formatFieldString(field)"
                        :error="field.type === 'json' ? getJsonFieldError(field) : undefined"
                        :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                        @update:model-value="v => updateFieldFromInput(field, v)"
                      />

                      <DkField
                        v-else
                        :aria-label="resolveFieldTitle(namespaceQ.data.value.namespace, field, locale)"
                        :min="field.min"
                        :max="field.max"
                        :step="field.type === 'float' ? 'any' : field.type === 'int' ? 1 : undefined"
                        :type="
                          field.sensitive
                            ? 'password'
                            : field.type === 'int' || field.type === 'float'
                              ? 'number'
                              : 'text'
                        "
                        :placeholder="field.sensitive ? '••••••••' : undefined"
                        :model-value="formatFieldString(field)"
                        :disabled="!canWrite || Boolean(field.lockedLocal) || isTopologyManaged"
                        @update:model-value="v => updateFieldFromInput(field, v)"
                      >
                        <template v-if="detectFieldUnit(field, locale)" #trailing>
                          <span class="dk-rc-unit">{{ detectFieldUnit(field, locale) }}</span>
                        </template>
                      </DkField>
                    </DkSettingRow>
                  </DkSettingGroup>
                </template>

                <!-- Sticky Unsaved Changes Bar -->
                <DkStickyActionBar
                  :visible="canWrite && !isTopologyManaged && (dirtyFieldKeys.length > 0 || rawJsonMode)"
                  :summary="
                    rawJsonMode
                      ? t('site.runtimeConfig.jsonDirtySummary')
                      : t('site.runtimeConfig.dirtySummary', { count: dirtyFieldKeys.length })
                  "
                >
                  <template #input>
                    <DkField
                      v-model="changeNote"
                      inline
                      :aria-label="t('site.runtimeConfig.changeNoteLabel')"
                      :placeholder="t('site.runtimeConfig.changeNotePlaceholder')"
                      :maxlength="300"
                    />
                  </template>
                  <template #actions>
                    <DkButton
                      variant="tonal"
                      size="sm"
                      icon="rotate-ccw"
                      :disabled="saving"
                      @click="discardAllChanges"
                    >
                      {{ t('site.runtimeConfig.discardChanges') }}
                    </DkButton>
                    <DkButton
                      variant="filled"
                      size="sm"
                      icon="check"
                      :disabled="hasAnyJsonError"
                      :loading="saving"
                      @click="saveNamespace"
                    >
                      {{ t('site.runtimeConfig.saveChanges') }}
                    </DkButton>
                  </template>
                </DkStickyActionBar>
              </div>

              <!-- Immutable Revision History -->
              <DkSection v-else padding="lg">
                <DkDataTable
                  :rows="revisionsQ.data.value?.items ?? []"
                  :columns="revisionColumns"
                  row-key="version"
                  :failed="revisionsQ.isError.value"
                  :loading="revisionsQ.isFetching.value"
                  :page-meta="revisionsQ.data.value ?? null"
                  :page="revisionPage"
                  :page-size="revisionPageSize"
                  :empty-title="t('site.runtimeConfig.noRevisions')"
                  @update:page="p => (revisionPage = p)"
                  @update:page-size="ps => { revisionPageSize = ps; revisionPage = 1 }"
                  @retry="revisionsQ.refetch()"
                >
                  <template #cell-version="{ row }">
                    <DkText variant="mono">v{{ row.version }}</DkText>
                  </template>
                  <template #cell-action="{ row }">
                    <DkBadge :tone="row.action === 'rollback' ? 'warning' : 'primary'" size="sm">
                      {{ te(null, row.action) }}
                    </DkBadge>
                  </template>
                  <template #cell-changeNote="{ row }">
                    {{ row.changeNote || '—' }}
                  </template>
                  <template #cell-actorAccountId="{ row }">
                    <DkActorBadge
                      :actor="row.actorAccountId"
                      :system-label="t('site.runtimeConfig.systemActor')"
                      :copy-label="t('site.common.copy')"
                      :copied-toast="t('site.common.copied')"
                    />
                  </template>
                  <template #cell-createdAt="{ row }">
                    <DkText variant="caption" tone="muted" tabular>
                      {{ formatDateTime(row.createdAt) }}
                    </DkText>
                  </template>
                  <template #cell-actions="{ row }">
                    <DkButton
                      v-if="canWrite && !isTopologyManaged && row.version !== namespaceQ.data.value.version"
                      variant="tonal"
                      size="sm"
                      icon="rotate-ccw"
                      @click="openRollbackDiff(row)"
                    >
                      {{ t('site.runtimeConfig.rollback') }}
                    </DkButton>
                  </template>
                </DkDataTable>
              </DkSection>
            </DkStageTransition>
          </div>
          <DkSection v-else padding="lg">
            <DkEmptyState icon="sliders" :title="t('site.runtimeConfig.selectNamespace')" />
          </DkSection>
        </DkStageTransition>
      </template>
    </DkMasterDetailLayout>

    <!-- Current vs Target Revision Diff Preview Dialog -->
    <DkDialog
      v-model:open="rollbackDiffOpen"
      :title="t('site.runtimeConfig.diffPreviewTitle', { version: rollbackTarget?.version ?? 0 })"
      :description="t('site.runtimeConfig.diffPreviewDesc')"
      size="lg"
    >
      <DkStack v-if="rollbackDiffRows.length > 0" gap="xs">
        <DkTonalRow v-for="diff in rollbackDiffRows" :key="diff.key">
          <DkText as="code" variant="mono">{{ diff.key }}</DkText>
          <DkStack align="end" gap="xs">
            <DkText variant="caption" tone="muted">{{ t('site.runtimeConfig.diffCurrent') }}: {{ diff.current }}</DkText>
            <DkText as="strong" variant="body-strong">{{ t('site.runtimeConfig.diffTarget') }}: {{ diff.target }}</DkText>
          </DkStack>
        </DkTonalRow>
      </DkStack>
      <DkText v-else variant="caption" tone="muted">{{ t('site.runtimeConfig.diffNoChanges') }}</DkText>
      <template #footer>
        <DkButton variant="text" @click="rollbackDiffOpen = false">{{ t('site.common.cancel') }}</DkButton>
        <DkButton variant="danger" icon="rotate-ccw" @click="proceedFromDiffToRollback">
          {{ t('site.runtimeConfig.proceedRollback') }}
        </DkButton>
      </template>
    </DkDialog>

    <DkConfirmDangerDialog
      v-model:open="rollbackDialogOpen"
      :title="t('site.runtimeConfig.rollbackConfirmTitle')"
      :impact-summary="
        t('site.runtimeConfig.rollbackConfirmImpact', {
          namespace: resolveNamespaceTitle(selectedNamespace, locale),
          version: rollbackTarget?.version ?? 0,
        })
      "
      :confirm-label="t('site.runtimeConfig.rollback')"
      :cancel-label="t('site.common.cancel')"
      :reason-label="t('site.common.auditReason')"
      :loading="rollingBack"
      require-reason
      @confirm="confirmRollback"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-rc-workspace,
.dk-rc-editor-stack {
  display: flex;
  flex-direction: column;
  gap: var(--dk-layout-gap, 18px);
  min-inline-size: 0;
}

.dk-rc-main__header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px 20px;
}

.dk-rc-main__intro {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1 1 280px;
  min-inline-size: 0;
}

.dk-rc-main__title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-rc-main__title {
  margin: 0;
  font-size: var(--dk-text-lg);
  font-weight: var(--dk-weight-bold);
  letter-spacing: var(--dk-tracking-tight);
}

.dk-rc-main__code {
  font-family: var(--dk-font-mono);
  font-size: var(--dk-text-xs);
  padding: 2px 7px;
  border-radius: var(--dk-radius-xs);
  background: var(--dk-surface-inset);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-rc-main__summary {
  margin: 0;
  font-size: var(--dk-text-body);
  color: var(--md-sys-color-on-surface-variant);
  line-height: var(--dk-leading-normal);
}

.dk-rc-main__updated {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-rc-main__sep {
  opacity: 0.55;
}

.dk-rc-main__tools {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-rc-editor-bar {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}

.dk-rc-unit {
  padding-inline: 8px 10px;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
  white-space: nowrap;
  user-select: none;
}
</style>
