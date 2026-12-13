<script setup lang="ts">
import { HighSecSessionBanner, usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useRouteQueryState } from '@dokidoki/platform-data'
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
  DkGrid,
  DkQueryError,
  DkSection,
  DkSelect,
  DkSkeleton,
  DkStack,
  DkStageTransition,
  DkStatCard,
  DkTabs,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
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

const { t, te, formatDateTime, formatNumber, formatBytes } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()
const { has } = usePermission()
const canWrite = computed(() => has('admin.system_update.manage'))

const activeTab = useRouteQueryState('tab', 'releases', {
  allowed: ['releases', 'source', 'operations'] as const,
})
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

    <DkQueryError v-if="statusQ.isError.value && !statusQ.data.value" @retry="statusQ.refetch()" />
    <DkGrid v-else cols="auto" min-item-width="210px" gap="md">
      <DkStatCard
        :label="t('site.systemUpdate.statMode')"
        :value="statusQ.data.value?.mode ? te(null, statusQ.data.value.mode) : '—'"
        icon="server"
        :tone="statusQ.data.value?.mode === 'managed' ? 'success' : 'default'"
        :loading="statusQ.isPending.value && !statusQ.isFetched.value"
        :refreshing="statusQ.isFetching.value && statusQ.isFetched.value"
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
        :loading="statusQ.isPending.value && !statusQ.isFetched.value"
        :refreshing="statusQ.isFetching.value && statusQ.isFetched.value"
      />
      <DkStatCard
        :label="t('site.systemUpdate.statPhase')"
        :value="statusQ.data.value?.phase ? te(null, statusQ.data.value.phase) : '—'"
        icon="activity"
        :hint="statusQ.data.value?.pendingVersion ? `pending: ${statusQ.data.value.pendingVersion}` : undefined"
        :loading="statusQ.isPending.value && !statusQ.isFetched.value"
        :refreshing="statusQ.isFetching.value && statusQ.isFetched.value"
      />
      <DkStatCard
        :label="t('site.systemUpdate.statCached')"
        :value="statusQ.data.value?.cachedVersions ? formatNumber(statusQ.data.value.cachedVersions.length) : '—'"
        icon="hard-drive"
        :hint="statusQ.data.value?.previousVersion ? `prev: ${statusQ.data.value.previousVersion}` : undefined"
        :loading="statusQ.isPending.value && !statusQ.isFetched.value"
        :refreshing="statusQ.isFetching.value && statusQ.isFetched.value"
      />
    </DkGrid>

    <DkTabs v-model="activeTab" :items="tabs" :label="t('site.systemUpdate.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- Tab 1: Compatibility Matrix + Stage + Apply -->
      <template v-if="activeTab === 'releases'">
        <DkBanner
          v-if="lastStaged"
          tone="success"
          :title="t('site.systemUpdate.stagedBannerTitle', { version: lastStaged.version })"
        >
          <DkText as="code" variant="mono">
            sha256: {{ lastStaged.archiveSha256 }} · {{ formatBytes(lastStaged.archiveBytes) }} · {{ lastStaged.binaryCount }} binaries
          </DkText>
          <template #actions>
            <DkBadge tone="success" icon="check-circle">{{ lastStaged.targetPlatform }}</DkBadge>
          </template>
        </DkBanner>

        <DkSection
          padding="lg"
          :title="t('site.systemUpdate.candidatesTitle')"
          :description="
            checkResult
              ? t('site.systemUpdate.candidatesMeta', {
                channel: checkResult.channel,
                platform: checkResult.targetPlatform,
                latest: checkResult.latestVersion,
              })
              : t('site.systemUpdate.candidatesPrompt')
          "
          :busy="checking && Boolean(checkResult)"
        >
          <template #actions>
            <DkButton variant="tonal" size="sm" icon="refresh" :loading="checking" @click="runCheckReleases">
              {{ t('site.systemUpdate.checkReleases') }}
            </DkButton>
          </template>

          <DkSkeleton v-if="checking && !checkResult" variant="queue" :lines="3" />
          <DkStack v-else-if="checkResult && checkResult.releases.length > 0" gap="sm">
            <DkTonalRow v-for="rel in checkResult.releases" :key="rel.version">
              <DkStack gap="xs">
                <DkStack direction="row" align="center" gap="sm" wrap>
                  <DkText as="code" variant="mono">{{ rel.version }}</DkText>
                  <DkBadge
                    :tone="rel.action === 'upgrade' ? 'primary' : rel.action === 'rollback' ? 'warning' : 'neutral'"
                    size="sm"
                  >
                    {{ te(null, rel.action) }}
                  </DkBadge>
                  <DkBadge v-if="rel.locallyCached" tone="success" size="sm">
                    {{ t('site.systemUpdate.cachedBadge') }}
                  </DkBadge>
                  <DkBadge v-if="!rel.allowed && rel.blockReason" tone="danger" size="sm">
                    {{ rel.blockReason }}
                  </DkBadge>
                </DkStack>
                <DkText variant="caption" tone="muted">
                  {{ formatDateTime(rel.publishedAt) }}
                  <template v-if="rel.releaseNote"> · {{ rel.releaseNote }}</template>
                  <template v-if="rel.migrationNotice"> · {{ rel.migrationNotice }}</template>
                </DkText>
              </DkStack>

              <DkStack direction="row" align="center" gap="sm" wrap>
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
              </DkStack>
            </DkTonalRow>
          </DkStack>

          <DkEmptyState
            v-else
            icon="package"
            :title="t('site.systemUpdate.noCheckYetTitle')"
            :description="t('site.systemUpdate.noCheckYetDesc')"
            :action-label="t('site.systemUpdate.checkReleases')"
            @action="runCheckReleases"
          />
        </DkSection>
      </template>

      <!-- Tab 2: High-Sec Update Feed Source Configuration -->
      <template v-else-if="activeTab === 'source'">
        <DkAsyncBoundary
          :loading="sourceQ.isFetching.value"
          :failed="sourceQ.isError.value"
          :has-data="Boolean(sourceQ.data.value?.mode)"
          :resolved="sourceQ.isSuccess.value"
          skeleton-variant="detail"
          :skeleton-lines="5"
          :show-progress="false"
          @retry="sourceQ.refetch()"
        >
          <DkSection
            v-if="sourceQ.data.value?.mode"
            padding="lg"
            :title="t('site.systemUpdate.sourceTitle')"
            :description="
              sourceQ.data.value?.effectiveUrl
                ? t('site.systemUpdate.effectiveUrl', { url: sourceQ.data.value.effectiveUrl })
                : t('site.systemUpdate.sourceSubtitle')
            "
            :busy="sourceQ.isFetching.value && sourceQ.isFetched.value"
          >
            <template #actions>
              <DkBadge tone="info" size="sm">
                seq #{{ sourceQ.data.value.lastSequence }}
              </DkBadge>
            </template>

            <DkGrid cols="auto" min-item-width="170px" gap="md">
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
            </DkGrid>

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
              <DkText variant="caption" tone="muted">{{ t('site.systemUpdate.trustedKeys') }}</DkText>
              <DkStack direction="row" align="center" gap="xs" wrap>
                <DkBadge v-for="kid in sourceQ.data.value.trustedKeyIds" :key="kid" tone="neutral" size="sm">
                  {{ kid }}
                </DkBadge>
              </DkStack>
            </DkTonalRow>

            <DkBanner
              v-if="verificationResult"
              tone="success"
              :title="t('site.systemUpdate.verifyPassedTitle', { keyId: verificationResult.matchedKeyId })"
            >
              {{ verificationResult.channel }} · seq #{{ verificationResult.sequence }} · latest {{ verificationResult.latestVersion }} · {{ verificationResult.releaseCount }} releases
              <template #actions>
                <DkBadge :tone="verificationResult.targetPresent ? 'success' : 'warning'" size="sm">
                  {{ verificationResult.targetPlatform }}
                </DkBadge>
              </template>
            </DkBanner>

            <template v-if="canWrite" #footer>
              <DkButton
                variant="tonal"
                icon="shield-check"
                :loading="verifyingSource"
                @click="runVerifySource"
              >
                {{ t('site.systemUpdate.verifySourceButton') }}
              </DkButton>
              <DkButton
                variant="filled"
                icon="check"
                :loading="savingSource"
                @click="runSaveSource"
              >
                {{ t('site.systemUpdate.saveSourceButton') }}
              </DkButton>
            </template>
          </DkSection>
        </DkAsyncBoundary>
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
            <DkText as="code" variant="mono">{{ row.operationId }}</DkText>
          </template>
          <template #cell-action="{ row }">
            <DkBadge :tone="row.action === 'rollback' ? 'warning' : 'primary'" size="sm">
              {{ te(null, row.action) }}
            </DkBadge>
          </template>
          <template #cell-fromVersion="{ row }">
            <DkText as="code" variant="mono">{{ row.fromVersion }} → {{ row.targetVersion }}</DkText>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="opTone(row.status)" size="sm">{{ te(null, row.status) }}</DkBadge>
          </template>
          <template #cell-createdAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.createdAt) }}</DkText>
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
