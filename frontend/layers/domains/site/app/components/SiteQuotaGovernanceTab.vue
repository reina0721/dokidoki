<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkButton,
  DkField,
  DkGrid,
  DkSection,
  DkSegmentedControl,
  DkSelect,
  DkSimpleTable,
  DkStack,
  DkSwitch,
  DkText,
  useToast,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useSiteApi } from '../composables/useSiteApi.ts'
import type { QuotaCacheNamespaceRule, QuotaPurposeUploadRule } from '../types/site.ts'

const props = defineProps<{
  canWrite: boolean
}>()

const { t } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()

const MIB = 1024 * 1024

const subSection = ref<'upload' | 'cache' | 'async'>('upload')

const subSectionOptions = computed(() => [
  { value: 'upload', label: t('site.quotas.tabUpload'), icon: 'upload' },
  { value: 'cache', label: t('site.quotas.tabCache'), icon: 'zap' },
  { value: 'async', label: t('site.quotas.tabAsync'), icon: 'activity' },
])

const uploadQ = useQuery({
  queryKey: ['site', 'runtime-config', 'platform.upload.policy'],
  queryFn: ({ signal }) => api.getRuntimeConfigNamespace('platform.upload.policy', signal),
})

const cacheQ = useQuery({
  queryKey: ['site', 'runtime-config', 'system.cache.policy'],
  queryFn: ({ signal }) => api.getRuntimeConfigNamespace('system.cache.policy', signal),
})

const asyncQ = useQuery({
  queryKey: ['site', 'runtime-config', 'system.async.policy'],
  queryFn: ({ signal }) => api.getRuntimeConfigNamespace('system.async.policy', signal),
})

function numVal(obj: Record<string, unknown>, key: string, fallback: number): number {
  const v = obj[key]
  return typeof v === 'number' && Number.isFinite(v) ? v : fallback
}

function boolVal(obj: Record<string, unknown>, key: string, fallback: boolean): boolean {
  const v = obj[key]
  return typeof v === 'boolean' ? v : fallback
}

function toMiBStr(bytes: number | undefined): string {
  if (!bytes || bytes <= 0) return ''
  return String(Math.max(1, Math.round((bytes / MIB) * 100) / 100))
}

function parseMiBToBytes(raw: string, fallbackBytes = 0): number {
  const trimmed = raw.trim()
  if (!trimmed) return fallbackBytes
  const num = Number.parseFloat(trimmed)
  return Number.isFinite(num) && num > 0 ? Math.round(num * MIB) : fallbackBytes
}

// --- Upload Policy State ---
const purposeFilter = ref('')
const savingUpload = ref(false)
const uploadChangeNote = ref('')
const uploadForm = reactive({
  uploadTransportMode: 'auto' as 'auto' | 'proxy' | 'direct',
  defaultJsonMiB: '1',
  richJsonMiB: '8',
  defaultPartMiB: '8',
  streamIdleTimeoutSeconds: '60',
  maxBatchSignParts: '100',
  backgroundBandwidthMiBps: '64',
  peakBandwidthMiBps: '16',
  purposes: {} as Record<
    string,
    {
      memberMiB: string
      creatorMiB: string
      vipMiB: string
      adminMiB: string
      mimesCsv: string
    }
  >,
})

watch(
  () => uploadQ.data.value,
  (view) => {
    if (!view) return
    const vals = { ...view.defaults, ...view.values }
    const rawTransport = typeof vals.uploadTransportMode === 'string' ? vals.uploadTransportMode : 'auto'
    uploadForm.uploadTransportMode = rawTransport === 'proxy' || rawTransport === 'direct' ? rawTransport : 'auto'
    uploadForm.defaultJsonMiB = toMiBStr(numVal(vals, 'defaultJsonMaxBytes', MIB))
    uploadForm.richJsonMiB = toMiBStr(numVal(vals, 'richJsonMaxBytes', 8 * MIB))
    uploadForm.defaultPartMiB = toMiBStr(numVal(vals, 'defaultPartSizeBytes', 8 * MIB))
    uploadForm.streamIdleTimeoutSeconds = String(numVal(vals, 'streamIdleTimeoutSeconds', 60))
    uploadForm.maxBatchSignParts = String(numVal(vals, 'maxBatchSignParts', 100))
    uploadForm.backgroundBandwidthMiBps = toMiBStr(numVal(vals, 'backgroundBandwidthBps', 64 * MIB))
    uploadForm.peakBandwidthMiBps = toMiBStr(numVal(vals, 'peakBandwidthBps', 16 * MIB))

    const rawPurposes = (vals.purposes ?? view.defaults.purposes ?? {}) as Record<string, QuotaPurposeUploadRule>
    const nextPurposes: typeof uploadForm.purposes = {}
    for (const [purpose, rule] of Object.entries(rawPurposes)) {
      if (!rule || typeof rule !== 'object') continue
      nextPurposes[purpose] = {
        memberMiB: toMiBStr(rule.maxFileBytes),
        creatorMiB: toMiBStr(rule.creatorMaxFileBytes || rule.maxFileBytes),
        vipMiB: toMiBStr(rule.vipMaxFileBytes || rule.creatorMaxFileBytes || rule.maxFileBytes),
        adminMiB: toMiBStr(rule.adminMaxFileBytes || rule.vipMaxFileBytes || rule.maxFileBytes),
        mimesCsv: (rule.allowedMimes ?? []).join(', '),
      }
    }
    uploadForm.purposes = nextPurposes
  },
  { immediate: true },
)

const filteredPurposeKeys = computed(() => {
  const q = purposeFilter.value.trim().toLowerCase()
  return Object.keys(uploadForm.purposes)
    .toSorted()
    .filter(k => !q || k.toLowerCase().includes(q) || (uploadForm.purposes[k]?.mimesCsv ?? '').toLowerCase().includes(q))
})

async function saveUploadPolicy() {
  const view = uploadQ.data.value
  if (!props.canWrite || !view) return
  savingUpload.value = true
  try {
    const baseVals = { ...view.defaults, ...view.values }
    const origPurposes = (baseVals.purposes ?? {}) as Record<string, QuotaPurposeUploadRule>
    const purposesPayload: Record<string, QuotaPurposeUploadRule> = {}
    for (const [purpose, draft] of Object.entries(uploadForm.purposes)) {
      const orig = origPurposes[purpose] ?? { maxFileBytes: 10 * MIB }
      const memberBytes = parseMiBToBytes(draft.memberMiB, orig.maxFileBytes)
      const creatorBytes = parseMiBToBytes(draft.creatorMiB, memberBytes)
      const vipBytes = parseMiBToBytes(draft.vipMiB, creatorBytes)
      const adminBytes = parseMiBToBytes(draft.adminMiB, vipBytes)
      const mimes = draft.mimesCsv
        .split(',')
        .map(m => m.trim())
        .filter(Boolean)
      purposesPayload[purpose] = {
        ...orig,
        maxFileBytes: memberBytes,
        creatorMaxFileBytes: creatorBytes,
        vipMaxFileBytes: vipBytes,
        adminMaxFileBytes: adminBytes,
        allowedMimes: mimes,
      }
    }

    await api.putRuntimeConfigNamespace('platform.upload.policy', {
      expectedVersion: view.version,
      changeNote: uploadChangeNote.value.trim() || 'update upload quota matrix',
      values: {
        ...baseVals,
        uploadTransportMode: uploadForm.uploadTransportMode,
        defaultJsonMaxBytes: parseMiBToBytes(uploadForm.defaultJsonMiB, MIB),
        richJsonMaxBytes: parseMiBToBytes(uploadForm.richJsonMiB, 8 * MIB),
        defaultPartSizeBytes: parseMiBToBytes(uploadForm.defaultPartMiB, 8 * MIB),
        streamIdleTimeoutSeconds: Number.parseInt(uploadForm.streamIdleTimeoutSeconds, 10) || 60,
        maxBatchSignParts: Number.parseInt(uploadForm.maxBatchSignParts, 10) || 100,
        backgroundBandwidthBps: parseMiBToBytes(uploadForm.backgroundBandwidthMiBps, 0),
        peakBandwidthBps: parseMiBToBytes(uploadForm.peakBandwidthMiBps, 0),
        purposes: purposesPayload,
      },
    })
    toast.success(t('site.quotas.savedToast'))
    uploadChangeNote.value = ''
    await uploadQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.quotas.saveFailedToast'))
  } finally {
    savingUpload.value = false
  }
}

// --- Cache Policy State ---
const savingCache = ref(false)
const cacheChangeNote = ref('')
const cacheForm = reactive({
  enabled: true,
  maxTotalMiB: '512',
  defaultLoadTimeoutMs: '5000',
  l2CircuitFailures: '5',
  l2CircuitOpenSeconds: '15',
  l2AsyncQueueSize: '2048',
  namespaces: {} as Record<string, { maxEntries: string; defaultTtlSeconds: string }>,
})

watch(
  () => cacheQ.data.value,
  (view) => {
    if (!view) return
    const vals = { ...view.defaults, ...view.values }
    cacheForm.enabled = boolVal(vals, 'enabled', true)
    cacheForm.maxTotalMiB = toMiBStr(numVal(vals, 'maxTotalBytes', 512 * MIB))
    cacheForm.defaultLoadTimeoutMs = String(numVal(vals, 'defaultLoadTimeoutMs', 5000))
    cacheForm.l2CircuitFailures = String(numVal(vals, 'l2CircuitFailures', 5))
    cacheForm.l2CircuitOpenSeconds = String(numVal(vals, 'l2CircuitOpenSeconds', 15))
    cacheForm.l2AsyncQueueSize = String(numVal(vals, 'l2AsyncQueueSize', 2048))

    const rawNs = (vals.namespaces ?? view.defaults.namespaces ?? {}) as Record<string, QuotaCacheNamespaceRule>
    const nextNs: typeof cacheForm.namespaces = {}
    for (const [ns, rule] of Object.entries(rawNs)) {
      if (!rule || typeof rule !== 'object') continue
      nextNs[ns] = {
        maxEntries: String(rule.maxEntries ?? 8192),
        defaultTtlSeconds: String(rule.defaultTtlSeconds ?? 60),
      }
    }
    cacheForm.namespaces = nextNs
  },
  { immediate: true },
)

async function saveCachePolicy() {
  const view = cacheQ.data.value
  if (!props.canWrite || !view) return
  savingCache.value = true
  try {
    const baseVals = { ...view.defaults, ...view.values }
    const origNs = (baseVals.namespaces ?? {}) as Record<string, QuotaCacheNamespaceRule>
    const nsPayload: Record<string, QuotaCacheNamespaceRule> = {}
    for (const [ns, draft] of Object.entries(cacheForm.namespaces)) {
      nsPayload[ns] = {
        ...origNs[ns],
        maxEntries: Number.parseInt(draft.maxEntries, 10) || 8192,
        defaultTtlSeconds: Number.parseInt(draft.defaultTtlSeconds, 10) || 60,
      }
    }
    await api.putRuntimeConfigNamespace('system.cache.policy', {
      expectedVersion: view.version,
      changeNote: cacheChangeNote.value.trim() || 'update cache budget policy',
      values: {
        ...baseVals,
        enabled: cacheForm.enabled,
        maxTotalBytes: parseMiBToBytes(cacheForm.maxTotalMiB, 512 * MIB),
        defaultLoadTimeoutMs: Number.parseInt(cacheForm.defaultLoadTimeoutMs, 10) || 5000,
        l2CircuitFailures: Number.parseInt(cacheForm.l2CircuitFailures, 10) || 5,
        l2CircuitOpenSeconds: Number.parseInt(cacheForm.l2CircuitOpenSeconds, 10) || 15,
        l2AsyncQueueSize: Number.parseInt(cacheForm.l2AsyncQueueSize, 10) || 2048,
        namespaces: nsPayload,
      },
    })
    toast.success(t('site.quotas.savedToast'))
    cacheChangeNote.value = ''
    await cacheQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.quotas.saveFailedToast'))
  } finally {
    savingCache.value = false
  }
}

// --- Async & ILM Policy State ---
const savingAsync = ref(false)
const asyncChangeNote = ref('')
const asyncForm = reactive({
  outboxActivePollMs: '200',
  outboxIdleMaxPollMs: '5000',
  outboxBatchLimit: '100',
  outboxMaxRetries: '10',
  jobFinishedRetentionDays: '14',
  jobMaxAttempts: '5',
  auditHotRetentionDays: '90',
  auditColdArchiveEnabled: true,
  blobAutoTierThresholdPct: '85',
  blobColdAgeDays: '180',
})

watch(
  () => asyncQ.data.value,
  (view) => {
    if (!view) return
    const vals = { ...view.defaults, ...view.values }
    asyncForm.outboxActivePollMs = String(numVal(vals, 'outboxActivePollMs', 200))
    asyncForm.outboxIdleMaxPollMs = String(numVal(vals, 'outboxIdleMaxPollMs', 5000))
    asyncForm.outboxBatchLimit = String(numVal(vals, 'outboxBatchLimit', 100))
    asyncForm.outboxMaxRetries = String(numVal(vals, 'outboxMaxRetries', 10))
    asyncForm.jobFinishedRetentionDays = String(numVal(vals, 'jobFinishedRetentionDays', 14))
    asyncForm.jobMaxAttempts = String(numVal(vals, 'jobMaxAttempts', 5))
    asyncForm.auditHotRetentionDays = String(numVal(vals, 'auditHotRetentionDays', 90))
    asyncForm.auditColdArchiveEnabled = boolVal(vals, 'auditColdArchiveEnabled', true)
    asyncForm.blobAutoTierThresholdPct = String(numVal(vals, 'blobAutoTierThresholdPct', 85))
    asyncForm.blobColdAgeDays = String(numVal(vals, 'blobColdAgeDays', 180))
  },
  { immediate: true },
)

async function saveAsyncPolicy() {
  const view = asyncQ.data.value
  if (!props.canWrite || !view) return
  savingAsync.value = true
  try {
    const baseVals = { ...view.defaults, ...view.values }
    await api.putRuntimeConfigNamespace('system.async.policy', {
      expectedVersion: view.version,
      changeNote: asyncChangeNote.value.trim() || 'update async outbox and cold archive policy',
      values: {
        ...baseVals,
        outboxActivePollMs: Number.parseInt(asyncForm.outboxActivePollMs, 10) || 200,
        outboxIdleMaxPollMs: Number.parseInt(asyncForm.outboxIdleMaxPollMs, 10) || 5000,
        outboxBatchLimit: Number.parseInt(asyncForm.outboxBatchLimit, 10) || 100,
        outboxMaxRetries: Number.parseInt(asyncForm.outboxMaxRetries, 10) || 10,
        jobFinishedRetentionDays: Number.parseInt(asyncForm.jobFinishedRetentionDays, 10) || 14,
        jobMaxAttempts: Number.parseInt(asyncForm.jobMaxAttempts, 10) || 5,
        auditHotRetentionDays: Number.parseInt(asyncForm.auditHotRetentionDays, 10) || 90,
        auditColdArchiveEnabled: asyncForm.auditColdArchiveEnabled,
        blobAutoTierThresholdPct: Number.parseInt(asyncForm.blobAutoTierThresholdPct, 10) || 85,
        blobColdAgeDays: Number.parseInt(asyncForm.blobColdAgeDays, 10) || 180,
      },
    })
    toast.success(t('site.quotas.savedToast'))
    asyncChangeNote.value = ''
    await asyncQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('site.quotas.saveFailedToast'))
  } finally {
    savingAsync.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <DkSegmentedControl
      :model-value="subSection"
      :options="subSectionOptions"
      :label="t('site.quotas.sectionSwitchLabel')"
      hide-label
      @update:model-value="v => { subSection = v === 'cache' || v === 'async' ? v : 'upload' }"
    />

    <!-- 1. Upload, Multipart & Request Body Quota Matrix -->
    <template v-if="subSection === 'upload'">
      <DkAsyncBoundary
        :loading="uploadQ.isFetching.value"
        :failed="uploadQ.isError.value"
        :has-data="Boolean(uploadQ.data.value)"
        :resolved="uploadQ.isSuccess.value"
        :empty="!uploadQ.data.value"
        @retry="uploadQ.refetch()"
      >
        <DkStack v-if="uploadQ.data.value" gap="lg">
          <DkSection
            padding="lg"
            :title="t('site.quotas.uploadGlobalTitle')"
            :description="t('site.quotas.uploadGlobalDesc')"
          >
            <DkGrid cols="auto" min-item-width="200px" gap="md">
              <DkSelect
                :model-value="uploadForm.uploadTransportMode"
                :label="t('site.quotas.uploadTransportMode')"
                :disabled="!canWrite"
                :options="[
                  { value: 'auto', label: t('site.quotas.transportAuto') },
                  { value: 'proxy', label: t('site.quotas.transportProxy') },
                  { value: 'direct', label: t('site.quotas.transportDirect') },
                ]"
                @update:model-value="v => { uploadForm.uploadTransportMode = v === 'proxy' || v === 'direct' ? v : 'auto' }"
              />
              <DkField v-model="uploadForm.defaultJsonMiB" type="number" :label="t('site.quotas.defaultJsonMiB')" :disabled="!canWrite" />
              <DkField v-model="uploadForm.richJsonMiB" type="number" :label="t('site.quotas.richJsonMiB')" :disabled="!canWrite" />
              <DkField v-model="uploadForm.defaultPartMiB" type="number" :label="t('site.quotas.defaultPartMiB')" :disabled="!canWrite" />
              <DkField v-model="uploadForm.maxBatchSignParts" type="number" :label="t('site.quotas.maxBatchSignParts')" :disabled="!canWrite" />
              <DkField v-model="uploadForm.streamIdleTimeoutSeconds" type="number" :label="t('site.quotas.streamIdleSec')" :disabled="!canWrite" />
              <DkField v-model="uploadForm.backgroundBandwidthMiBps" type="number" :label="t('site.quotas.bgBandwidthMiB')" :disabled="!canWrite" />
              <DkField v-model="uploadForm.peakBandwidthMiBps" type="number" :label="t('site.quotas.peakBandwidthMiB')" :disabled="!canWrite" />
            </DkGrid>
          </DkSection>

          <DkSection
            padding="lg"
            :title="t('site.quotas.matrixTitle')"
            :description="t('site.quotas.matrixDesc')"
          >
            <template #actions>
              <DkBadge tone="primary" size="sm">
                {{ filteredPurposeKeys.length }} / {{ Object.keys(uploadForm.purposes).length }}
              </DkBadge>
            </template>

            <DkStack gap="md">
              <DkField
                v-model="purposeFilter"
                icon="search"
                :label="t('site.quotas.filterPurposeLabel')"
                :placeholder="t('site.quotas.filterPurposePlaceholder')"
              />

              <DkSimpleTable :label="t('site.quotas.matrixTitle')" max-height="30rem" sticky-first-column>
                <thead>
                  <tr>
                    <th>{{ t('site.quotas.colPurpose') }}</th>
                    <th>{{ t('site.quotas.colTierMember') }}</th>
                    <th>{{ t('site.quotas.colTierCreator') }}</th>
                    <th>{{ t('site.quotas.colTierVip') }}</th>
                    <th>{{ t('site.quotas.colTierAdmin') }}</th>
                    <th>{{ t('site.quotas.colAllowedMimes') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="purpose in filteredPurposeKeys" :key="purpose">
                    <td>
                      <DkText as="code" variant="mono">{{ purpose }}</DkText>
                    </td>
                    <td>
                      <DkField
                        v-model="uploadForm.purposes[purpose]!.memberMiB"
                        type="number"
                        :aria-label="`${purpose} member MiB`"
                        :disabled="!canWrite"
                      />
                    </td>
                    <td>
                      <DkField
                        v-model="uploadForm.purposes[purpose]!.creatorMiB"
                        type="number"
                        :aria-label="`${purpose} creator MiB`"
                        :disabled="!canWrite"
                      />
                    </td>
                    <td>
                      <DkField
                        v-model="uploadForm.purposes[purpose]!.vipMiB"
                        type="number"
                        :aria-label="`${purpose} vip MiB`"
                        :disabled="!canWrite"
                      />
                    </td>
                    <td>
                      <DkField
                        v-model="uploadForm.purposes[purpose]!.adminMiB"
                        type="number"
                        :aria-label="`${purpose} admin MiB`"
                        :disabled="!canWrite"
                      />
                    </td>
                    <td>
                      <DkField
                        v-model="uploadForm.purposes[purpose]!.mimesCsv"
                        :aria-label="`${purpose} allowed MIMEs`"
                        :disabled="!canWrite"
                      />
                    </td>
                  </tr>
                </tbody>
              </DkSimpleTable>

              <DkStack v-if="canWrite" direction="row" align="end" justify="between" gap="md" wrap>
                <DkField
                  v-model="uploadChangeNote"
                  :label="t('site.common.auditReason')"
                  :maxlength="300"
                />
                <DkButton variant="filled" icon="check" :loading="savingUpload" @click="saveUploadPolicy">
                  {{ t('site.common.save') }}
                </DkButton>
              </DkStack>
            </DkStack>
          </DkSection>
        </DkStack>
      </DkAsyncBoundary>
    </template>

    <!-- 2. Multi-Tier Cache Memory Budget & L2 Circuit Bypass -->
    <template v-else-if="subSection === 'cache'">
      <DkAsyncBoundary
        :loading="cacheQ.isFetching.value"
        :failed="cacheQ.isError.value"
        :has-data="Boolean(cacheQ.data.value)"
        :resolved="cacheQ.isSuccess.value"
        :empty="!cacheQ.data.value"
        @retry="cacheQ.refetch()"
      >
        <DkSection
          v-if="cacheQ.data.value"
          padding="lg"
          :title="t('site.quotas.cacheTitle')"
          :description="t('site.quotas.cacheDesc')"
        >
          <DkStack gap="lg">
            <DkSwitch v-model="cacheForm.enabled" :label="t('site.quotas.cacheEnabledLabel')" :disabled="!canWrite" />

            <DkGrid cols="auto" min-item-width="200px" gap="md">
              <DkField v-model="cacheForm.maxTotalMiB" type="number" :label="t('site.quotas.cacheMaxTotalMiB')" :disabled="!canWrite" />
              <DkField v-model="cacheForm.defaultLoadTimeoutMs" type="number" :label="t('site.quotas.cacheLoadTimeoutMs')" :disabled="!canWrite" />
              <DkField v-model="cacheForm.l2CircuitFailures" type="number" :label="t('site.quotas.l2CircuitFailures')" :disabled="!canWrite" />
              <DkField v-model="cacheForm.l2CircuitOpenSeconds" type="number" :label="t('site.quotas.l2CircuitOpenSec')" :disabled="!canWrite" />
              <DkField v-model="cacheForm.l2AsyncQueueSize" type="number" :label="t('site.quotas.l2AsyncQueueSize')" :disabled="!canWrite" />
            </DkGrid>

            <DkSimpleTable :label="t('site.quotas.cacheNamespacesTitle')" max-height="22rem">
              <thead>
                <tr>
                  <th>{{ t('site.quotas.colCacheNamespace') }}</th>
                  <th>{{ t('site.quotas.colMaxEntries') }}</th>
                  <th>{{ t('site.quotas.colDefaultTtlSec') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="ns in Object.keys(cacheForm.namespaces).toSorted()" :key="ns">
                  <td><DkText as="code" variant="mono">{{ ns }}</DkText></td>
                  <td>
                    <DkField
                      v-model="cacheForm.namespaces[ns]!.maxEntries"
                      type="number"
                      :aria-label="`${ns} max entries`"
                      :disabled="!canWrite"
                    />
                  </td>
                  <td>
                    <DkField
                      v-model="cacheForm.namespaces[ns]!.defaultTtlSeconds"
                      type="number"
                      :aria-label="`${ns} TTL seconds`"
                      :disabled="!canWrite"
                    />
                  </td>
                </tr>
              </tbody>
            </DkSimpleTable>

            <DkStack v-if="canWrite" direction="row" align="end" justify="between" gap="md" wrap>
              <DkField v-model="cacheChangeNote" :label="t('site.common.auditReason')" :maxlength="300" />
              <DkButton variant="filled" icon="check" :loading="savingCache" @click="saveCachePolicy">
                {{ t('site.common.save') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>
      </DkAsyncBoundary>
    </template>

    <!-- 3. Async Outbox Poll Backoff & Cold Archive ILM -->
    <template v-else>
      <DkAsyncBoundary
        :loading="asyncQ.isFetching.value"
        :failed="asyncQ.isError.value"
        :has-data="Boolean(asyncQ.data.value)"
        :resolved="asyncQ.isSuccess.value"
        :empty="!asyncQ.data.value"
        @retry="asyncQ.refetch()"
      >
        <DkSection
          v-if="asyncQ.data.value"
          padding="lg"
          :title="t('site.quotas.asyncTitle')"
          :description="t('site.quotas.asyncDesc')"
        >
          <DkStack gap="lg">
            <DkGrid cols="auto" min-item-width="210px" gap="md">
              <DkField v-model="asyncForm.outboxActivePollMs" type="number" :label="t('site.quotas.outboxActivePollMs')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.outboxIdleMaxPollMs" type="number" :label="t('site.quotas.outboxIdleMaxPollMs')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.outboxBatchLimit" type="number" :label="t('site.quotas.outboxBatchLimit')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.outboxMaxRetries" type="number" :label="t('site.quotas.outboxMaxRetries')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.jobFinishedRetentionDays" type="number" :label="t('site.quotas.jobRetentionDays')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.jobMaxAttempts" type="number" :label="t('site.quotas.jobMaxAttempts')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.auditHotRetentionDays" type="number" :label="t('site.quotas.auditHotDays')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.blobAutoTierThresholdPct" type="number" :label="t('site.quotas.blobTierPct')" :disabled="!canWrite" />
              <DkField v-model="asyncForm.blobColdAgeDays" type="number" :label="t('site.quotas.blobColdAgeDays')" :disabled="!canWrite" />
            </DkGrid>

            <DkSwitch
              v-model="asyncForm.auditColdArchiveEnabled"
              :label="t('site.quotas.auditColdArchiveLabel')"
              :disabled="!canWrite"
            />

            <DkStack v-if="canWrite" direction="row" align="end" justify="between" gap="md" wrap>
              <DkField v-model="asyncChangeNote" :label="t('site.common.auditReason')" :maxlength="300" />
              <DkButton variant="filled" icon="check" :loading="savingAsync" @click="saveAsyncPolicy">
                {{ t('site.common.save') }}
              </DkButton>
            </DkStack>
          </DkStack>
        </DkSection>
      </DkAsyncBoundary>
    </template>
  </DkStack>
</template>
