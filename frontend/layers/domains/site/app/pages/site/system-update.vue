<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkElevatedCard,
  DkEmptyState,
  DkQueryError,
  DkField,
  DkLinearProgress,
  DkSelect,
  DkSkeleton,
  DkStageTransition,
  DkStatCard,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { HighSecSessionBanner } from '@dokidoki/platform-auth'
import { HighSecCancelledError, useSiteApi } from '../../composables/useSiteApi.ts'
import type {
  SystemUpdateAuthMode,
  SystemUpdateCandidate,
  SystemUpdateCheckResult,
  SystemUpdateOperation,
  SystemUpdateSourceMode,
  SystemUpdateSourceVerification,
  SystemUpdateStagedRelease,
} from '../../types/site.ts'

const { t, formatDateTime, formatNumber, formatBytes } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()
const { has } = usePermission()
const canWrite = computed(() => has('admin.system_update.manage'))

const activeTab = ref('releases')
const opsPage = ref(1)
const opsPageSize = ref(20)

const statusQ = useQuery({
  queryKey: ['site', 'system-update', 'status'],
  queryFn: ({ signal }) => api.getSystemUpdateStatus(signal),
})

const sourceQ = useQuery({
  queryKey: ['site', 'system-update', 'source'],
  queryFn: ({ signal }) => api.getSystemUpdateSource(signal),
})

const operationsQ = useQuery({
  queryKey: ['site', 'system-update', 'operations', opsPage, opsPageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listSystemUpdateOperations({ page: opsPage.value, pageSize: opsPageSize.value }, signal),
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'releases', label: t('site.systemUpdate.tabReleases'), icon: 'package' },
  { id: 'source', label: t('site.systemUpdate.tabSource'), icon: 'globe' },
  {
    id: 'operations',
    label: t('site.systemUpdate.tabOperations'),
    icon: 'clock',
    badge: operationsQ.data.value?.total ?? undefined,
  },
])

// Check releases
const checking = ref(false)
const checkResult = ref<SystemUpdateCheckResult | null>(null)
const stagingVersion = ref<string | null>(null)
const lastStaged = ref<SystemUpdateStagedRelease | null>(null)

async function runCheckReleases() {
  checking.value = true
  try {
    checkResult.value = await api.checkSystemUpdateReleases()
    toast.success(
      t('site.systemUpdate.checkSuccess', {
        latest: checkResult.value.latestVersion,
        count: checkResult.value.releases.length,
      }),
    )
  } catch (err) {
    reportApiErrorToast(err, t('site.systemUpdate.checkFailed'))
  } finally {
    checking.value = false
  }
}

async function stageRelease(version: string) {
  if (!canWrite.value) return
  stagingVersion.value = version
  try {
    const res = await api.stageSystemUpdateRelease({ version })
    lastStaged.value = res
    toast.success(t('site.systemUpdate.stageSuccess', { version: res.version }))
    await statusQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.stageFailed'))
  } finally {
    stagingVersion.value = null
  }
}

// High-Sec Apply / Rollback with keyword "APPLY"
const applyDialogOpen = ref(false)
const applyTarget = ref<{ action: 'upgrade' | 'rollback'; version: string } | null>(null)
const applying = ref(false)

function openApply(candidate: SystemUpdateCandidate) {
  if (candidate.action !== 'upgrade' && candidate.action !== 'rollback') return
  applyTarget.value = { action: candidate.action, version: candidate.version }
  applyDialogOpen.value = true
}

async function confirmApply() {
  if (!canWrite.value) return
  if (!applyTarget.value) return
  applying.value = true
  try {
    const op = await api.applySystemUpdateRelease({
      action: applyTarget.value.action,
      version: applyTarget.value.version,
    })
    toast.success(
      t('site.systemUpdate.applyScheduled', {
        version: op.targetVersion,
        opId: op.operationId,
      }),
    )
    applyDialogOpen.value = false
    applyTarget.value = null
    await Promise.all([statusQ.refetch(), operationsQ.refetch()])
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.applyFailed'))
  } finally {
    applying.value = false
  }
}

// Feed Source configuration (High-Sec verify & save)
const sourceForm = reactive({
  mode: 'default' as SystemUpdateSourceMode,
  customFeedUrl: '',
  channel: 'stable',
  authMode: 'none' as SystemUpdateAuthMode,
  bearerToken: '',
  secretResource: '',
})
const verifyingSource = ref(false)
const savingSource = ref(false)
const verificationResult = ref<SystemUpdateSourceVerification | null>(null)

watch(
  () => sourceQ.data.value,
  (src) => {
    if (!src) return
    sourceForm.mode = src.mode
    sourceForm.customFeedUrl = src.customFeedUrl ?? ''
    sourceForm.channel = src.channel || 'stable'
    sourceForm.authMode = src.authMode
    sourceForm.secretResource = src.secretResource ?? ''
    sourceForm.bearerToken = ''
  },
  { immediate: true },
)

const sourceModeOptions: readonly DkSelectOption[] = [
  { label: 'default', value: 'default' },
  { label: 'custom', value: 'custom' },
  { label: 'disabled', value: 'disabled' },
]

const authModeOptions: readonly DkSelectOption[] = [
  { label: 'none', value: 'none' },
  { label: 'bearer', value: 'bearer' },
  { label: 'secret_ref', value: 'secret_ref' },
]

function buildSourcePayload() {
  return {
    mode: sourceForm.mode,
    customFeedUrl: sourceForm.customFeedUrl.trim() || undefined,
    channel: sourceForm.channel.trim() || 'stable',
    authMode: sourceForm.authMode,
    bearerToken: sourceForm.authMode === 'bearer' && sourceForm.bearerToken ? sourceForm.bearerToken : undefined,
    secretResource:
      sourceForm.authMode === 'secret_ref' && sourceForm.secretResource.trim()
        ? sourceForm.secretResource.trim()
        : undefined,
  }
}

async function runVerifySource() {
  if (!canWrite.value) return
  verifyingSource.value = true
  verificationResult.value = null
  try {
    const res = await api.verifySystemUpdateSource(buildSourcePayload())
    verificationResult.value = res
    toast.success(
      t('site.systemUpdate.verifySuccess', {
        latest: res.latestVersion,
        keyId: res.matchedKeyId,
      }),
    )
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.verifyFailed'))
  } finally {
    verifyingSource.value = false
  }
}

async function runSaveSource() {
  if (!canWrite.value) return
  savingSource.value = true
  try {
    await api.saveSystemUpdateSource(buildSourcePayload())
    toast.success(t('site.systemUpdate.sourceSaved'))
    sourceForm.bearerToken = ''
    await sourceQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.sourceSaveFailed'))
  } finally {
    savingSource.value = false
  }
}

const operationColumns = computed<DkTableColumn<SystemUpdateOperation>[]>(() => [
  { key: 'operationId', label: t('site.systemUpdate.colOpId'), width: '160px' },
  { key: 'action', label: t('site.systemUpdate.colAction'), width: '110px' },
  { key: 'fromVersion', label: t('site.systemUpdate.colTransition'), minWidth: '180px' },
  { key: 'status', label: t('site.systemUpdate.colStatus'), width: '130px' },
  { key: 'createdAt', label: t('site.systemUpdate.colCreatedAt'), width: '165px' },
  { key: 'failureReason', label: t('site.systemUpdate.colNotes'), minWidth: '160px' },
])

function opTone(status: string): 'success' | 'danger' | 'warning' | 'info' {
  if (status === 'completed' || status === 'succeeded') return 'success'
  if (status === 'failed' || status === 'rolled_back') return 'danger'
  if (status === 'pending' || status === 'applying') return 'warning'
  return 'info'
}
</script>

<template>
  <DkWorkPage class="dk-site-page" :title="t('site.systemUpdate.title')" :description="t('site.systemUpdate.subtitle')">
    <template #actions>
      <DkButton
        variant="tonal"
        size="sm"
        icon="refresh"
        :loading="statusQ.isFetching.value || sourceQ.isFetching.value"
        @click="() => { void statusQ.refetch(); void sourceQ.refetch(); void operationsQ.refetch() }"
      >
        {{ t('site.common.refresh') }}
      </DkButton>
      <DkButton
        variant="filled"
        size="sm"
        icon="search"
        :loading="checking"
        @click="runCheckReleases"
      >
        {{ t('site.systemUpdate.checkReleases') }}
      </DkButton>
    </template>

    <HighSecSessionBanner :description="t('site.systemUpdate.highSecDesc')" />

    <DkQueryError v-if="statusQ.isError.value" @retry="statusQ.refetch()" />
    <div v-else class="dk-kpi-grid">
      <DkStatCard
        :label="t('site.systemUpdate.statMode')"
        :value="statusQ.data.value?.mode ?? '—'"
        icon="server"
        :tone="statusQ.data.value?.mode === 'managed' ? 'success' : 'default'"
        :loading="statusQ.isPending.value && !statusQ.data.value"
        :refreshing="statusQ.isFetching.value && Boolean(statusQ.data.value)"
      />
      <DkStatCard
        :label="t('site.systemUpdate.statActiveVersion')"
        :value="statusQ.data.value?.activeVersion ?? '—'"
        icon="package"
        :hint="
          statusQ.data.value?.stamp
            ? `${statusQ.data.value.stamp.os}/${statusQ.data.value.stamp.arch} · ${statusQ.data.value.stamp.goVersion}`
            : undefined
        "
        :loading="statusQ.isPending.value && !statusQ.data.value"
        :refreshing="statusQ.isFetching.value && Boolean(statusQ.data.value)"
      />
      <DkStatCard
        :label="t('site.systemUpdate.statPhase')"
        :value="statusQ.data.value?.phase ?? '—'"
        icon="activity"
        :hint="statusQ.data.value?.pendingVersion ? `pending: ${statusQ.data.value.pendingVersion}` : undefined"
        :loading="statusQ.isPending.value && !statusQ.data.value"
        :refreshing="statusQ.isFetching.value && Boolean(statusQ.data.value)"
      />
      <DkStatCard
        :label="t('site.systemUpdate.statCached')"
        :value="statusQ.data.value?.cachedVersions ? formatNumber(statusQ.data.value.cachedVersions.length) : '—'"
        icon="hard-drive"
        :hint="statusQ.data.value?.previousVersion ? `prev: ${statusQ.data.value.previousVersion}` : undefined"
        :loading="statusQ.isPending.value && !statusQ.data.value"
        :refreshing="statusQ.isFetching.value && Boolean(statusQ.data.value)"
      />
    </div>

    <DkTabs v-model="activeTab" :items="tabs" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: Compatibility Matrix + Stage + Apply -->
      <template v-if="activeTab === 'releases'">
        <DkElevatedCard v-if="lastStaged" padding="md">
          <DkTonalRow>
            <div class="dk-col">
              <span class="dk-strong">
                {{ t('site.systemUpdate.stagedBannerTitle', { version: lastStaged.version }) }}
              </span>
              <code class="dk-code-sm">
                sha256: {{ lastStaged.archiveSha256 }} · {{ formatBytes(lastStaged.archiveBytes) }} · {{ lastStaged.binaryCount }} binaries
              </code>
            </div>
            <DkBadge tone="success" icon="check-circle">{{ lastStaged.targetPlatform }}</DkBadge>
          </DkTonalRow>
        </DkElevatedCard>

        <DkElevatedCard padding="lg">
          <div class="dk-section-head">
            <div>
              <h2 class="dk-section-title">{{ t('site.systemUpdate.candidatesTitle') }}</h2>
              <p class="dk-section-desc">
                <template v-if="checkResult">
                  {{
                    t('site.systemUpdate.candidatesMeta', {
                      channel: checkResult.channel,
                      platform: checkResult.targetPlatform,
                      latest: checkResult.latestVersion,
                    })
                  }}
                </template>
                <template v-else>
                  {{ t('site.systemUpdate.candidatesPrompt') }}
                </template>
              </p>
            </div>
            <DkButton variant="tonal" size="sm" icon="refresh" :loading="checking" @click="runCheckReleases">
              {{ t('site.systemUpdate.checkReleases') }}
            </DkButton>
          </div>

          <DkSkeleton v-if="checking && !checkResult" variant="queue" :lines="3" />
          <div v-else-if="checkResult && checkResult.releases.length > 0" class="dk-stack-sm">
            <DkTonalRow v-for="rel in checkResult.releases" :key="rel.version">
              <div class="dk-col">
                <div class="dk-inline">
                  <code class="dk-code">{{ rel.version }}</code>
                  <DkBadge
                    :tone="rel.action === 'upgrade' ? 'primary' : rel.action === 'rollback' ? 'warning' : 'neutral'"
                    size="sm"
                  >
                    {{ rel.action }}
                  </DkBadge>
                  <DkBadge v-if="rel.locallyCached" tone="success" size="sm">
                    {{ t('site.systemUpdate.cachedBadge') }}
                  </DkBadge>
                  <DkBadge v-if="!rel.allowed && rel.blockReason" tone="danger" size="sm">
                    {{ rel.blockReason }}
                  </DkBadge>
                </div>
                <span class="dk-muted">
                  {{ formatDateTime(rel.publishedAt) }}
                  <template v-if="rel.releaseNote"> · {{ rel.releaseNote }}</template>
                  <template v-if="rel.migrationNotice"> · {{ rel.migrationNotice }}</template>
                </span>
              </div>

              <div class="dk-inline">
                <DkButton
                  v-if="canWrite && rel.targetAvailable && !rel.locallyCached"
                  variant="tonal"
                  size="sm"
                  icon="download"
                  :loading="stagingVersion === rel.version"
                  @click="stageRelease(rel.version)"
                >
                  {{ t('site.systemUpdate.stageButton') }}
                </DkButton>
                <DkButton
                  v-if="canWrite && rel.allowed && (rel.action === 'upgrade' || rel.action === 'rollback')"
                  :variant="rel.action === 'rollback' ? 'danger' : 'filled'"
                  size="sm"
                  icon="zap"
                  @click="openApply(rel)"
                >
                  {{
                    rel.action === 'rollback'
                      ? t('site.systemUpdate.rollbackButton')
                      : t('site.systemUpdate.applyButton')
                  }}
                </DkButton>
              </div>
            </DkTonalRow>
          </div>

          <DkEmptyState
            v-else
            icon="package"
            :title="t('site.systemUpdate.noCheckYetTitle')"
            :description="t('site.systemUpdate.noCheckYetDesc')"
            :action-label="t('site.systemUpdate.checkReleases')"
            @action="runCheckReleases"
          />
        </DkElevatedCard>
      </template>

      <!-- Tab 2: High-Sec Update Feed Source Configuration -->
      <template v-else-if="activeTab === 'source'">
        <DkQueryError v-if="sourceQ.isError.value" @retry="sourceQ.refetch()" />
        <DkSkeleton v-else-if="sourceQ.isPending.value && !sourceQ.data.value" variant="detail" :lines="5" />
        <DkElevatedCard v-else-if="sourceQ.data.value?.mode" padding="lg" class="dk-progress-card">
          <DkLinearProgress v-if="sourceQ.isFetching.value" attached="top" />
          <div class="dk-section-head">
            <div>
              <h2 class="dk-section-title">{{ t('site.systemUpdate.sourceTitle') }}</h2>
              <p class="dk-section-desc">
                {{
                  sourceQ.data.value?.effectiveUrl
                    ? t('site.systemUpdate.effectiveUrl', { url: sourceQ.data.value.effectiveUrl })
                    : t('site.systemUpdate.sourceSubtitle')
                }}
              </p>
            </div>
            <DkBadge v-if="sourceQ.data.value" tone="info" size="sm">
              seq #{{ sourceQ.data.value.lastSequence }}
            </DkBadge>
          </div>

          <div class="dk-form-stack">
            <div class="dk-form-row">
              <DkSelect
                :disabled="!canWrite"
                v-model="sourceForm.mode"
                :label="t('site.systemUpdate.fieldSourceMode')"
                :options="sourceModeOptions"
              />
              <DkField
                :disabled="!canWrite"
                v-model="sourceForm.channel"
                :label="t('site.systemUpdate.fieldChannel')"
                placeholder="stable"
              />
              <DkSelect
                :disabled="!canWrite"
                v-model="sourceForm.authMode"
                :label="t('site.systemUpdate.fieldAuthMode')"
                :options="authModeOptions"
              />
            </div>

            <DkField
              v-if="sourceForm.mode === 'custom'"
              v-model="sourceForm.customFeedUrl"
              type="url"
              :label="t('site.systemUpdate.fieldCustomFeedUrl')"
              placeholder="https://updates.example.com/feed.json"
            />

            <DkField
              v-if="sourceForm.authMode === 'bearer'"
              v-model="sourceForm.bearerToken"
              type="password"
              :label="t('site.systemUpdate.fieldBearerToken')"
              :supporting-text="
                sourceQ.data.value?.hasCredentials
                  ? t('site.systemUpdate.credentialsStoredHint')
                  : undefined
              "
            />

            <DkField
              v-if="sourceForm.authMode === 'secret_ref'"
              v-model="sourceForm.secretResource"
              :label="t('site.systemUpdate.fieldSecretResource')"
              placeholder="system_update_feed_token"
            />

            <DkTonalRow v-if="sourceQ.data.value?.trustedKeyIds?.length">
              <span class="dk-muted">{{ t('site.systemUpdate.trustedKeys') }}</span>
              <div class="dk-inline">
                <DkBadge v-for="kid in sourceQ.data.value.trustedKeyIds" :key="kid" tone="neutral" size="sm">
                  {{ kid }}
                </DkBadge>
              </div>
            </DkTonalRow>

            <DkTonalRow v-if="verificationResult">
              <div class="dk-col">
                <span class="dk-strong">
                  {{ t('site.systemUpdate.verifyPassedTitle', { keyId: verificationResult.matchedKeyId }) }}
                </span>
                <span class="dk-muted">
                  {{ verificationResult.channel }} · seq #{{ verificationResult.sequence }} · latest {{ verificationResult.latestVersion }} · {{ verificationResult.releaseCount }} releases
                </span>
              </div>
              <DkBadge :tone="verificationResult.targetPresent ? 'success' : 'warning'" size="sm">
                {{ verificationResult.targetPlatform }}
              </DkBadge>
            </DkTonalRow>

            <div class="dk-form-actions">
              <DkButton
                variant="tonal"
                icon="shield-check"
                v-if="canWrite"
                :loading="verifyingSource"
                @click="runVerifySource"
              >
                {{ t('site.systemUpdate.verifySourceButton') }}
              </DkButton>
              <DkButton
                variant="filled"
                icon="check"
                v-if="canWrite"
                :loading="savingSource"
                @click="runSaveSource"
              >
                {{ t('site.systemUpdate.saveSourceButton') }}
              </DkButton>
            </div>
          </div>
        </DkElevatedCard>
      </template>

      <!-- Tab 3: Operations History -->
      <template v-else>
        <DkDataTable
          :rows="[...(operationsQ.data.value?.items ?? [])]"
          :columns="operationColumns"
          row-key="operationId"
          :loading="operationsQ.isFetching.value"
          :stale="operationsQ.isPlaceholderData.value"
          :failed="operationsQ.isError.value"
          @retry="operationsQ.refetch()"
          :page="opsPage"
          :page-size="opsPageSize"
          :page-meta="
            operationsQ.data.value
              ? {
                page: operationsQ.data.value.page,
                pageSize: operationsQ.data.value.pageSize,
                total: operationsQ.data.value.total,
                hasMore: operationsQ.data.value.hasMore,
              }
              : null
          "
          :empty-title="t('site.systemUpdate.noOperations')"
          @update:page="p => { opsPage = p }"
          @update:page-size="s => { opsPageSize = s; opsPage = 1 }"
        >
          <template #cell-operationId="{ row }">
            <code class="dk-code-sm">{{ row.operationId }}</code>
          </template>
          <template #cell-action="{ row }">
            <DkBadge :tone="row.action === 'rollback' ? 'warning' : 'primary'" size="sm">
              {{ row.action }}
            </DkBadge>
          </template>
          <template #cell-fromVersion="{ row }">
            <code class="dk-code-sm">{{ row.fromVersion }} → {{ row.targetVersion }}</code>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="opTone(row.status)" size="sm">{{ row.status }}</DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <span class="dk-tabular">{{ formatDateTime(row.createdAt) }}</span>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- High-Sec Apply Confirm Dialog requiring keyword APPLY -->
    <DkConfirmDangerDialog
      v-model:open="applyDialogOpen"
      :title="t('site.systemUpdate.applyConfirmTitle')"
      :impact-summary="
        applyTarget
          ? t('site.systemUpdate.applyConfirmImpact', {
            action: applyTarget.action,
            version: applyTarget.version,
          })
          : undefined
      "
      confirm-keyword="APPLY"
      :require-reason="false"
      :confirm-label="t('site.systemUpdate.applyConfirmButton')"
      :cancel-label="t('site.common.cancel')"
      :keyword-label="t('site.systemUpdate.applyKeywordLabel')"
      :loading="applying"
      @confirm="confirmApply"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-progress-card {
  position: relative;
  overflow: hidden;
}

.dk-kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.dk-section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.dk-section-desc {
  margin: 3px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-stack-sm {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dk-col {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.dk-inline {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-form-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: 12px;
}

.dk-form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.dk-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 600;
}

.dk-code-sm {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-strong {
  font-weight: 600;
}

@media (max-width: 1080px) {
  .dk-kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
