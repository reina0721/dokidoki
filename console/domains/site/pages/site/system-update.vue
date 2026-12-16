<script setup lang="ts">
import { HighSecSessionBanner, usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkAsyncBoundary,
  DkBadge,
  DkBanner,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDrawer,
  DkEmptyState,
  DkField,
  DkGrid,
  DkMeter,
  DkQueryError,
  DkSection,
  DkSelect,
  DkSettingGroup,
  DkSkeleton,
  DkStack,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, reactive, ref, toRef, watch } from 'vue'
import { HighSecCancelledError, useSiteApi } from '../../composables/useSiteApi.ts'
import type {
  SystemUpdateAuthMode,
  SystemUpdateCandidate,
  SystemUpdateCheckResult,
  SystemUpdateHookBinding,
  SystemUpdateLifecycleHooks,
  SystemUpdateOperation,
  SystemUpdatePhaseReceipt,
  SystemUpdateReloadHint,
  SystemUpdateSourceMode,
  SystemUpdateSourceVerification,
  SystemUpdateStagedRelease,
  SystemUpdateStreamFrame,
  SystemUpdateTarget,
  SystemUpdateTargetDriver,
  SystemUpdateTargetInput,
} from '../../types/site.ts'

const { t, te, formatDateTime, formatNumber, formatBytes } = useConsoleI18n()
const toast = useToast()
const api = useSiteApi()
const { has } = usePermission()
const canWrite = computed(() => has('admin.system_update.manage'))

const activeTab = useRouteQueryState('tab', 'releases', {
  allowed: ['releases', 'targets', 'source', 'operations'] as const,
})
const { state: opsTableState } = useUrlTableState({
  pageSize: 20,
  filters: {},
})
const opsPage = toRef(opsTableState, 'page')
const opsPageSize = toRef(opsTableState, 'pageSize')

const statusQ = useQuery({
  queryKey: ['site', 'system-update', 'status'],
  queryFn: ({ signal }) => api.getSystemUpdateStatus(signal),
})

const sourceQ = useQuery({
  queryKey: ['site', 'system-update', 'source'],
  queryFn: ({ signal }) => api.getSystemUpdateSource(signal),
})

const targetsQ = useQuery({
  queryKey: ['site', 'system-update', 'targets'],
  queryFn: ({ signal }) => api.listSystemUpdateTargets(signal),
})

const scriptsQ = useQuery({
  queryKey: ['site', 'system-update', 'scripts'],
  queryFn: ({ signal }) => api.listSystemUpdateScripts(signal),
})

const operationsQ = useQuery({
  queryKey: ['site', 'system-update', 'operations', opsPage, opsPageSize],
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listSystemUpdateOperations({ page: opsPage.value, pageSize: opsPageSize.value }, signal),
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'releases', label: t('site.systemUpdate.tabReleases'), icon: 'package' },
  {
    id: 'targets',
    label: t('site.systemUpdate.tabTargets'),
    icon: 'sliders',
    badge: targetsQ.data.value?.length ?? undefined,
  },
  { id: 'source', label: t('site.systemUpdate.tabSource'), icon: 'globe' },
  {
    id: 'operations',
    label: t('site.systemUpdate.tabOperations'),
    icon: 'clock',
    badge: operationsQ.data.value?.total ?? undefined,
  },
])

// =========================================================================
// Live 8-Stage Lifecycle SSE Stream & Operation Inspector
// =========================================================================
const inspectedOperation = ref<SystemUpdateOperation | null>(null)
const streamReconnecting = ref(false)
const cancellingOp = ref(false)
let activeEventSource: EventSource | null = null
let reconnectTimer: ReturnType<typeof setTimeout> | null = null

function closeLiveStream() {
  if (reconnectTimer !== null) {
    clearTimeout(reconnectTimer)
    reconnectTimer = null
  }
  if (activeEventSource) {
    activeEventSource.close()
    activeEventSource = null
  }
  streamReconnecting.value = false
}

onBeforeUnmount(() => {
  closeLiveStream()
})

function isTerminalStatus(status: string): boolean {
  return (
    status === 'succeeded'
    || status === 'rolled_back'
    || status === 'failed'
    || status === 'cancelled'
  )
}

function connectOperationStream(operationId: string, afterSeq = 0) {
  closeLiveStream()
  if (typeof window === 'undefined' || typeof EventSource === 'undefined') return

  const url = api.getSystemUpdateOperationEventsUrl(operationId, afterSeq)
  const es = new EventSource(url, { withCredentials: true })
  activeEventSource = es

  const handleFrame = (rawEvent: MessageEvent<string>) => {
    try {
      const frame = JSON.parse(rawEvent.data) as SystemUpdateStreamFrame
      streamReconnecting.value = frame.event === 'handover_restarting'
      inspectedOperation.value = frame.operation

      if (frame.event === 'handover_restarting') {
        const resumeSeq = frame.seq
        es.close()
        activeEventSource = null
        reconnectTimer = setTimeout(() => {
          void pollOrReconnectAfterHandover(operationId, resumeSeq)
        }, 1600)
        return
      }

      if (frame.event === 'completed' || isTerminalStatus(frame.operation.status)) {
        closeLiveStream()
        void Promise.all([statusQ.refetch(), targetsQ.refetch(), operationsQ.refetch()])
      }
    } catch {
      // Ignore malformed comment or keep-alive payloads
    }
  }

  es.addEventListener('snapshot', handleFrame)
  es.addEventListener('phase_receipt', handleFrame)
  es.addEventListener('handover_restarting', handleFrame)
  es.addEventListener('completed', handleFrame)

  es.addEventListener('error', () => {
    const cur = inspectedOperation.value
    es.close()
    activeEventSource = null
    if (cur && cur.operationId === operationId && !isTerminalStatus(cur.status)) {
      streamReconnecting.value = true
      reconnectTimer = setTimeout(() => {
        void pollOrReconnectAfterHandover(operationId, cur.lastReceiptSeq)
      }, 2000)
    }
  })
}

async function pollOrReconnectAfterHandover(operationId: string, afterSeq: number) {
  try {
    const fresh = await api.getSystemUpdateOperation(operationId)
    inspectedOperation.value = fresh
    if (isTerminalStatus(fresh.status)) {
      streamReconnecting.value = false
      await Promise.all([statusQ.refetch(), targetsQ.refetch(), operationsQ.refetch()])
      return
    }
    connectOperationStream(operationId, Math.max(afterSeq, fresh.lastReceiptSeq))
  } catch {
    reconnectTimer = setTimeout(() => {
      void pollOrReconnectAfterHandover(operationId, afterSeq)
    }, 2000)
  }
}

async function inspectOperation(op: SystemUpdateOperation) {
  inspectedOperation.value = op
  try {
    const detail = await api.getSystemUpdateOperation(op.operationId)
    inspectedOperation.value = detail
    if (!isTerminalStatus(detail.status)) {
      connectOperationStream(detail.operationId, detail.lastReceiptSeq)
    } else {
      closeLiveStream()
    }
  } catch (err) {
    reportApiErrorToast(err)
  }
}

async function requestCancelInspected() {
  if (!canWrite.value || !inspectedOperation.value) return
  cancellingOp.value = true
  try {
    const updated = await api.cancelSystemUpdateOperation(inspectedOperation.value.operationId)
    inspectedOperation.value = updated
    toast.success(t('site.systemUpdate.cancelSuccess', { opId: updated.operationId }))
    await operationsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.cancelFailed'))
  } finally {
    cancellingOp.value = false
  }
}

const canCancelInspected = computed(() => {
  const op = inspectedOperation.value
  if (!op || !canWrite.value || op.cancelRequested) return false
  return op.status === 'running' || op.status === 'waiting_remote'
})

// Auto-attach live panel if an operation is currently active when loading the page
watch(
  () => operationsQ.data.value?.items,
  (items) => {
    if (inspectedOperation.value || !items?.length) return
    const active = items.find(op => !isTerminalStatus(op.status))
    if (active) {
      void inspectOperation(active)
    }
  },
  { immediate: true },
)

// =========================================================================
// Tab 1: Check Releases, Stage & Apply
// =========================================================================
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
    await Promise.all([statusQ.refetch(), targetsQ.refetch()])
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.stageFailed'))
  } finally {
    stagingVersion.value = null
  }
}

const applyDialogOpen = ref(false)
const applyTarget = ref<{
  action: 'upgrade' | 'rollback'
  version: string
  canBypassRollout: boolean
} | null>(null)
const bypassRollout = ref(false)
const applying = ref(false)

function canTriggerApply(rel: SystemUpdateCandidate): boolean {
  if (rel.action !== 'upgrade' && rel.action !== 'rollback') return false
  if (rel.allowed) return true
  return rel.blockReason === 'rollout_ineligible' && rel.allowManualBypass
}

function openApply(candidate: SystemUpdateCandidate) {
  if (candidate.action !== 'upgrade' && candidate.action !== 'rollback') return
  const needsBypass = !candidate.allowed && candidate.blockReason === 'rollout_ineligible'
  bypassRollout.value = needsBypass
  applyTarget.value = {
    action: candidate.action,
    version: candidate.version,
    canBypassRollout: candidate.rolloutPercentage < 100 && candidate.allowManualBypass,
  }
  applyDialogOpen.value = true
}

async function confirmApply() {
  if (!canWrite.value || !applyTarget.value) return
  applying.value = true
  try {
    const op = await api.applySystemUpdateRelease({
      action: applyTarget.value.action,
      version: applyTarget.value.version,
      bypassRollout: bypassRollout.value || undefined,
    })
    toast.success(
      t('site.systemUpdate.applyScheduled', {
        version: op.targetVersion,
        opId: op.operationId,
      }),
    )
    applyDialogOpen.value = false
    applyTarget.value = null
    inspectedOperation.value = op
    connectOperationStream(op.operationId, op.lastReceiptSeq)
    await Promise.all([statusQ.refetch(), targetsQ.refetch(), operationsQ.refetch()])
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.applyFailed'))
  } finally {
    applying.value = false
  }
}

function countMatchedTargets(rel: SystemUpdateCandidate): { matched: number; total: number } {
  const exec = rel.matchedTargets.filter(m => m.driver !== 'disabled' && m.driver !== 'observe_only')
  const matched = exec.filter(m => m.matched).length
  return { matched, total: exec.length }
}

// =========================================================================
// Tab 2: Dynamic Targets & Custom Lifecycle Script Hooks
// =========================================================================
const targetDrawerOpen = ref(false)
const editingExistingTarget = ref(false)
const savingTarget = ref(false)
const deleteTargetDialogOpen = ref(false)
const deletingTargetId = ref<string | null>(null)
const deletingTargetBusy = ref(false)

const targetForm = reactive({
  targetId: '',
  displayName: '',
  component: 'dokidoki-server',
  driver: 'managed_daemon' as SystemUpdateTargetDriver,
  batchOrder: '0',
  currentVersion: '',
  matchProfile: '',
  matchOs: '',
  matchArch: '',
  managedDaemons: '',
  serveStatic: false,
  spaFallback: true,
  reloadHint: 'none' as SystemUpdateReloadHint,
  retainGenerations: '3',
  applyWebhookUrl: '',
  rollbackWebhookUrl: '',
  statusProbeUrl: '',
  versionProbeUrl: '',
  versionJsonPath: '',
  remoteAuthMode: 'hmac_secret' as 'none' | 'hmac_secret' | 'secret_ref',
  hmacSecret: '',
  remoteSecretResource: '',
  hasStoredHmac: false,
  hookBeforeSwitch: '',
  hookApply: '',
  hookValidate: '',
  hookAfterSwitch: '',
  hookRollback: '',
})

const driverOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.systemUpdate.driver_managed_daemon'), value: 'managed_daemon' },
  { label: t('site.systemUpdate.driver_hosted_directory'), value: 'hosted_directory' },
  { label: t('site.systemUpdate.driver_custom_script'), value: 'custom_script' },
  { label: t('site.systemUpdate.driver_remote_webhook'), value: 'remote_webhook' },
  { label: t('site.systemUpdate.driver_observe_only'), value: 'observe_only' },
  { label: t('site.systemUpdate.driver_disabled'), value: 'disabled' },
])

const reloadHintOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.systemUpdate.reload_none'), value: 'none' },
  { label: t('site.systemUpdate.reload_soft_navigation'), value: 'soft_navigation' },
  { label: t('site.systemUpdate.reload_hard_reload'), value: 'hard_reload' },
  { label: t('site.systemUpdate.reload_maintenance_curtain'), value: 'maintenance_curtain' },
])

const remoteAuthOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.systemUpdate.auth_hmac_secret'), value: 'hmac_secret' },
  { label: t('site.systemUpdate.auth_secret_ref'), value: 'secret_ref' },
  { label: t('site.systemUpdate.auth_none'), value: 'none' },
])

const scriptSelectOptions = computed<DkSelectOption[]>(() => {
  const opts: DkSelectOption[] = [{ label: t('site.systemUpdate.hookNoneOption'), value: '' }]
  for (const sc of scriptsQ.data.value ?? []) {
    opts.push({ label: `${sc.filename} (${formatBytes(sc.sizeBytes)})`, value: sc.id })
  }
  return opts
})

function countBoundHooks(hooks?: SystemUpdateLifecycleHooks): number {
  if (!hooks) return 0
  let n = 0
  if (hooks.beforeSwitch?.scriptId) n++
  if (hooks.apply?.scriptId) n++
  if (hooks.validateService?.scriptId) n++
  if (hooks.afterSwitch?.scriptId) n++
  if (hooks.rollback?.scriptId) n++
  return n
}

function openCreateTarget() {
  editingExistingTarget.value = false
  targetForm.targetId = 'web-frontend'
  targetForm.displayName = 'Web SPA Bundle'
  targetForm.component = 'dokidoki-web'
  targetForm.driver = 'hosted_directory'
  targetForm.batchOrder = '10'
  targetForm.currentVersion = ''
  targetForm.matchProfile = ''
  targetForm.matchOs = '*'
  targetForm.matchArch = '*'
  targetForm.managedDaemons = ''
  targetForm.serveStatic = true
  targetForm.spaFallback = true
  targetForm.reloadHint = 'soft_navigation'
  targetForm.retainGenerations = '3'
  targetForm.applyWebhookUrl = ''
  targetForm.rollbackWebhookUrl = ''
  targetForm.statusProbeUrl = ''
  targetForm.versionProbeUrl = ''
  targetForm.versionJsonPath = ''
  targetForm.remoteAuthMode = 'hmac_secret'
  targetForm.hmacSecret = ''
  targetForm.remoteSecretResource = ''
  targetForm.hasStoredHmac = false
  targetForm.hookBeforeSwitch = ''
  targetForm.hookApply = ''
  targetForm.hookValidate = ''
  targetForm.hookAfterSwitch = ''
  targetForm.hookRollback = ''
  targetDrawerOpen.value = true
}

function openEditTarget(target: SystemUpdateTarget) {
  editingExistingTarget.value = true
  targetForm.targetId = target.targetId
  targetForm.displayName = target.displayName
  targetForm.component = target.component
  targetForm.driver = target.driver
  targetForm.batchOrder = String(target.batchOrder)
  targetForm.currentVersion = target.currentVersion ?? ''
  targetForm.matchProfile = target.matchProfile ?? ''
  targetForm.matchOs = target.matchOs ?? ''
  targetForm.matchArch = target.matchArch ?? ''
  targetForm.managedDaemons = (target.managedDaemons ?? []).join(', ')
  targetForm.serveStatic = target.serveStatic
  targetForm.spaFallback = target.spaFallback
  targetForm.reloadHint = target.reloadHint || 'none'
  targetForm.retainGenerations = String(target.retainGenerations || 3)
  targetForm.applyWebhookUrl = target.remote?.applyWebhookUrl ?? ''
  targetForm.rollbackWebhookUrl = target.remote?.rollbackWebhookUrl ?? ''
  targetForm.statusProbeUrl = target.remote?.statusProbeUrl ?? ''
  targetForm.versionProbeUrl = target.remote?.versionProbeUrl ?? ''
  targetForm.versionJsonPath = target.remote?.versionJsonPath ?? ''
  targetForm.remoteAuthMode = target.remote?.authMode ?? 'hmac_secret'
  targetForm.hmacSecret = ''
  targetForm.remoteSecretResource = target.remote?.secretResource ?? ''
  targetForm.hasStoredHmac = Boolean(target.remote?.hasHmacSecret)
  targetForm.hookBeforeSwitch = target.hooks?.beforeSwitch?.scriptId ?? ''
  targetForm.hookApply = target.hooks?.apply?.scriptId ?? ''
  targetForm.hookValidate = target.hooks?.validateService?.scriptId ?? ''
  targetForm.hookAfterSwitch = target.hooks?.afterSwitch?.scriptId ?? ''
  targetForm.hookRollback = target.hooks?.rollback?.scriptId ?? ''
  targetDrawerOpen.value = true
}

function toHookBinding(scriptId: string): SystemUpdateHookBinding | undefined {
  const id = scriptId.trim()
  if (!id) return undefined
  return { scriptId: id, onFailure: 'abort_and_rollback' }
}

function buildTargetPayload(): SystemUpdateTargetInput {
  const hooks: SystemUpdateLifecycleHooks = {
    beforeSwitch: toHookBinding(targetForm.hookBeforeSwitch),
    apply: toHookBinding(targetForm.hookApply),
    validateService: toHookBinding(targetForm.hookValidate),
    afterSwitch: toHookBinding(targetForm.hookAfterSwitch),
    rollback: toHookBinding(targetForm.hookRollback),
  }
  const hasAnyHook = countBoundHooks(hooks) > 0
  const daemons = targetForm.managedDaemons
    .split(',')
    .map(s => s.trim())
    .filter(Boolean)

  const payload: SystemUpdateTargetInput = {
    displayName: targetForm.displayName.trim() || targetForm.targetId.trim(),
    component: targetForm.component.trim(),
    driver: targetForm.driver,
    batchOrder: Number.parseInt(targetForm.batchOrder, 10) || 0,
    currentVersion: targetForm.currentVersion.trim() || undefined,
    matchProfile: targetForm.matchProfile.trim() || undefined,
    matchOs: targetForm.matchOs.trim() || undefined,
    matchArch: targetForm.matchArch.trim() || undefined,
    managedDaemons: daemons.length > 0 ? daemons : undefined,
    serveStatic: targetForm.driver === 'hosted_directory' ? targetForm.serveStatic : false,
    spaFallback: targetForm.driver === 'hosted_directory' ? targetForm.spaFallback : false,
    reloadHint: targetForm.reloadHint,
    retainGenerations: Number.parseInt(targetForm.retainGenerations, 10) || 3,
    hooks: hasAnyHook ? hooks : undefined,
  }

  if (targetForm.driver === 'remote_webhook') {
    payload.remote = {
      applyWebhookUrl: targetForm.applyWebhookUrl.trim(),
      rollbackWebhookUrl: targetForm.rollbackWebhookUrl.trim() || undefined,
      statusProbeUrl: targetForm.statusProbeUrl.trim() || undefined,
      versionProbeUrl: targetForm.versionProbeUrl.trim() || undefined,
      versionJsonPath: targetForm.versionJsonPath.trim() || undefined,
      authMode: targetForm.remoteAuthMode,
      hmacSecret:
        targetForm.remoteAuthMode === 'hmac_secret' && targetForm.hmacSecret
          ? targetForm.hmacSecret
          : undefined,
      secretResource:
        targetForm.remoteAuthMode === 'secret_ref' && targetForm.remoteSecretResource.trim()
          ? targetForm.remoteSecretResource.trim()
          : undefined,
    }
  }
  return payload
}

async function runSaveTarget() {
  if (!canWrite.value) return
  const tid = targetForm.targetId.trim()
  if (!tid) return
  savingTarget.value = true
  try {
    await api.upsertSystemUpdateTarget(tid, buildTargetPayload())
    toast.success(t('site.systemUpdate.targetSaved', { id: tid }))
    targetDrawerOpen.value = false
    await Promise.all([targetsQ.refetch(), statusQ.refetch()])
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.targetSaveFailed'))
  } finally {
    savingTarget.value = false
  }
}

function promptDeleteTarget(targetId: string) {
  deletingTargetId.value = targetId
  deleteTargetDialogOpen.value = true
}

async function confirmDeleteTarget() {
  if (!canWrite.value || !deletingTargetId.value) return
  const tid = deletingTargetId.value
  deletingTargetBusy.value = true
  try {
    await api.deleteSystemUpdateTarget(tid)
    toast.success(t('site.systemUpdate.targetDeleted', { id: tid }))
    deleteTargetDialogOpen.value = false
    deletingTargetId.value = null
    await targetsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('site.systemUpdate.targetDeleteFailed'))
  } finally {
    deletingTargetBusy.value = false
  }
}

// =========================================================================
// Tab 3: Universal Update Source Configuration (High-Sec)
// =========================================================================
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

const sourceModeOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.systemUpdate.sourceMode_default'), value: 'default' },
  { label: t('site.systemUpdate.sourceMode_custom'), value: 'custom' },
  { label: t('site.systemUpdate.sourceMode_disabled'), value: 'disabled' },
])

const authModeOptions = computed<DkSelectOption[]>(() => [
  { label: t('site.systemUpdate.auth_none'), value: 'none' },
  { label: t('site.systemUpdate.auth_bearer'), value: 'bearer' },
  { label: t('site.systemUpdate.auth_secret_ref'), value: 'secret_ref' },
])

function buildSourcePayload() {
  return {
    mode: sourceForm.mode,
    customFeedUrl: sourceForm.customFeedUrl.trim() || undefined,
    channel: sourceForm.channel.trim() || 'stable',
    authMode: sourceForm.authMode,
    bearerToken:
      sourceForm.authMode === 'bearer' && sourceForm.bearerToken
        ? sourceForm.bearerToken
        : undefined,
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

// =========================================================================
// Tab 4: Operations Ledger
// =========================================================================
const operationColumns = computed<DkTableColumn<SystemUpdateOperation>[]>(() => [
  { key: 'operationId', label: t('site.systemUpdate.colOpId'), width: '165px' },
  { key: 'action', label: t('site.systemUpdate.colAction'), width: '105px' },
  { key: 'fromVersion', label: t('site.systemUpdate.colTransition'), minWidth: '170px' },
  { key: 'percent', label: t('site.systemUpdate.colProgress'), width: '110px', align: 'right' },
  { key: 'status', label: t('site.systemUpdate.colStatus'), width: '145px' },
  { key: 'createdAt', label: t('site.systemUpdate.colCreatedAt'), width: '165px' },
  { key: 'failureReason', label: t('site.systemUpdate.colNotes'), minWidth: '160px' },
])

function opTone(status: string): 'success' | 'danger' | 'warning' | 'info' {
  if (status === 'completed' || status === 'succeeded') return 'success'
  if (status === 'failed' || status === 'rolled_back') return 'danger'
  if (status === 'cancelled' || status === 'handover_restarting' || status === 'switching') {
    return 'warning'
  }
  return 'info'
}

function receiptTone(rc: SystemUpdatePhaseReceipt): 'success' | 'danger' | 'warning' | 'info' {
  if (rc.status === 'succeeded') return 'success'
  if (rc.status === 'failed') return 'danger'
  if (rc.status === 'warning') return 'warning'
  return 'info'
}

function driverTone(driver: string): 'primary' | 'success' | 'warning' | 'info' | 'neutral' {
  switch (driver) {
    case 'managed_daemon':
      return 'primary'
    case 'hosted_directory':
      return 'success'
    case 'custom_script':
      return 'warning'
    case 'remote_webhook':
      return 'info'
    default:
      return 'neutral'
  }
}
</script>

<template>
  <DkWorkPage
    class="dk-site-page"
    :title="t('site.systemUpdate.title')"
    :description="t('site.systemUpdate.subtitle')"
  >
    <template #actions>
      <DkButton
        variant="tonal"
        size="sm"
        icon="refresh"
        :loading="statusQ.isFetching.value || sourceQ.isFetching.value || targetsQ.isFetching.value"
        @click="
          () => {
            void statusQ.refetch()
            void sourceQ.refetch()
            void targetsQ.refetch()
            void scriptsQ.refetch()
            void operationsQ.refetch()
          }
        "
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
    <DkGrid v-else cols="auto" min-item-width="200px" gap="md">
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
        :label="t('site.systemUpdate.statCached')"
        :value="
          statusQ.data.value?.cachedVersions
            ? formatNumber(statusQ.data.value.cachedVersions.length)
            : '—'
        "
        icon="hard-drive"
        :hint="
          statusQ.data.value?.previousVersion
            ? `prev: ${statusQ.data.value.previousVersion}`
            : undefined
        "
        :loading="statusQ.isPending.value && !statusQ.isFetched.value"
        :refreshing="statusQ.isFetching.value && statusQ.isFetched.value"
      />
      <DkStatCard
        :label="t('site.systemUpdate.statScripts')"
        :value="
          statusQ.data.value !== undefined
            ? formatNumber(statusQ.data.value.scriptsAvailable)
            : '—'
        "
        icon="terminal"
        :tone="(statusQ.data.value?.scriptsAvailable ?? 0) > 0 ? 'success' : 'default'"
        :loading="statusQ.isPending.value && !statusQ.isFetched.value"
        :refreshing="statusQ.isFetching.value && statusQ.isFetched.value"
      />
    </DkGrid>

    <!-- Primary Live 8-Stage Lifecycle & Receipt Panel -->
    <DkSection
      v-if="inspectedOperation"
      padding="lg"
      :title="t('site.systemUpdate.livePanelTitle', { opId: inspectedOperation.operationId.slice(0, 13) })"
      :description="
        t('site.systemUpdate.livePanelSubtitle', {
          action: inspectedOperation.action,
          from: inspectedOperation.fromVersion,
          to: inspectedOperation.targetVersion,
          batch: Math.min(inspectedOperation.currentBatch + 1, Math.max(inspectedOperation.totalBatches, 1)),
          total: Math.max(inspectedOperation.totalBatches, 1),
        })
      "
    >
      <template #actions>
        <DkBadge :tone="opTone(inspectedOperation.status)" size="sm">
          {{ te(null, inspectedOperation.status) }}
        </DkBadge>
        <DkButton
          v-if="canCancelInspected"
          variant="danger"
          size="sm"
          icon="x-circle"
          :loading="cancellingOp"
          @click="requestCancelInspected"
        >
          {{ t('site.systemUpdate.cancelOperationButton') }}
        </DkButton>
        <DkButton
          v-if="isTerminalStatus(inspectedOperation.status)"
          variant="tonal"
          size="sm"
          @click="
            () => {
              closeLiveStream()
              inspectedOperation = null
            }
          "
        >
          {{ t('site.systemUpdate.liveCloseInspector') }}
        </DkButton>
      </template>

      <DkStack gap="md">
        <DkBanner
          v-if="streamReconnecting || inspectedOperation.status === 'handover_restarting'"
          tone="warning"
          :title="t('site.systemUpdate.liveReconnecting')"
        />

        <DkMeter
          :value="inspectedOperation.percent"
          :max="100"
          :value-text="`${inspectedOperation.percent}%`"
          :tone="
            inspectedOperation.status === 'failed' || inspectedOperation.status === 'rolled_back'
              ? 'danger'
              : inspectedOperation.status === 'succeeded'
                ? 'success'
                : 'primary'
          "
        />

        <DkStack v-if="inspectedOperation.targets?.length" gap="xs">
          <DkTonalRow v-for="tp in inspectedOperation.targets" :key="tp.targetId">
            <DkStack gap="xs">
              <DkStack direction="row" align="center" gap="sm" wrap>
                <DkText as="code" variant="mono">{{ tp.targetId }}</DkText>
                <DkBadge :tone="driverTone(tp.driver)" size="sm">{{ te(null, tp.driver) }}</DkBadge>
                <DkBadge tone="neutral" size="sm">{{ te(null, tp.phase) }}</DkBadge>
                <DkBadge :tone="opTone(tp.status)" size="sm">{{ te(null, tp.status) }}</DkBadge>
              </DkStack>
              <DkText variant="caption" tone="muted" tabular>
                {{ tp.component }} · {{ tp.fromVersion || '—' }} → {{ tp.targetVersion || '—' }}
                <template v-if="tp.downloadedBytes && tp.totalBytes">
                  · {{ formatBytes(tp.downloadedBytes) }} / {{ formatBytes(tp.totalBytes) }}
                </template>
                <template v-if="tp.speedBytesPerSec">
                  ({{ formatBytes(tp.speedBytesPerSec) }}/s)
                </template>
                <template v-if="tp.observedVersion"> · observed {{ tp.observedVersion }}</template>
                <template v-if="tp.summary"> · {{ tp.summary }}</template>
                <template v-if="tp.reasonCode"> · {{ tp.reasonCode }}</template>
              </DkText>
            </DkStack>
            <DkText variant="caption" tabular>{{ tp.percent }}%</DkText>
          </DkTonalRow>
        </DkStack>

        <DkStack gap="xs">
          <DkText variant="label" tone="muted">
            {{ t('site.systemUpdate.receiptTimelineTitle') }}
          </DkText>
          <DkStack v-if="inspectedOperation.receipts?.length" gap="xs">
            <DkTonalRow
              v-for="rc in inspectedOperation.receipts.slice(-10).toReversed()"
              :key="`${rc.seq}-${rc.targetId}-${rc.phase}`"
            >
              <DkStack direction="row" align="center" gap="sm" wrap>
                <DkText as="code" variant="mono" tabular>#{{ rc.seq }}</DkText>
                <DkBadge tone="neutral" size="sm">{{ rc.targetId }}</DkBadge>
                <DkBadge :tone="receiptTone(rc)" size="sm">
                  {{ te(null, rc.phase) }} · {{ te(null, rc.status) }}
                </DkBadge>
                <DkText v-if="rc.summary || rc.reasonCode" variant="caption" tone="muted">
                  {{ rc.summary || rc.reasonCode }}
                </DkText>
              </DkStack>
              <DkText variant="caption" tone="muted" tabular>
                <template v-if="rc.durationMs">{{ rc.durationMs }}ms · </template>
                {{ formatDateTime(rc.timestamp) }}
              </DkText>
            </DkTonalRow>
          </DkStack>
          <DkText v-else variant="caption" tone="muted">
            {{ t('site.systemUpdate.noReceiptsYet') }}
          </DkText>
        </DkStack>
      </DkStack>
    </DkSection>

    <DkTabs v-model="activeTab" :items="tabs" :label="t('site.systemUpdate.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(item => item.id)">
      <!-- Tab 1: Compatibility Matrix + Multi-Target Stage + Apply -->
      <template v-if="activeTab === 'releases'">
        <DkBanner
          v-if="lastStaged"
          tone="success"
          :title="t('site.systemUpdate.stagedBannerTitle', { version: lastStaged.version })"
        >
          <DkText as="code" variant="mono" tabular>
            sha256: {{ lastStaged.archiveSha256 || '—' }} · {{ formatBytes(lastStaged.archiveBytes) }} · {{ lastStaged.targets.length }} targets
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
            <DkButton
              variant="tonal"
              size="sm"
              icon="refresh"
              :loading="checking"
              @click="runCheckReleases"
            >
              {{ t('site.systemUpdate.checkReleases') }}
            </DkButton>
          </template>

          <DkSkeleton v-if="checking && !checkResult" variant="queue" :lines="3" />
          <DkStack v-else-if="checkResult && checkResult.releases.length > 0" gap="sm">
            <DkTonalRow v-for="rel in checkResult.releases" :key="rel.version">
              <DkStack gap="xs">
                <DkStack direction="row" align="center" gap="sm" wrap>
                  <DkText as="code" variant="mono" tabular>{{ rel.version }}</DkText>
                  <DkBadge
                    :tone="
                      rel.action === 'upgrade'
                        ? 'primary'
                        : rel.action === 'rollback'
                          ? 'warning'
                          : 'neutral'
                    "
                    size="sm"
                  >
                    {{ te(null, rel.action) }}
                  </DkBadge>
                  <DkBadge v-if="rel.locallyCached" tone="success" size="sm">
                    {{ t('site.systemUpdate.cachedBadge') }}
                  </DkBadge>
                  <DkBadge v-if="rel.rolloutPercentage < 100" tone="info" size="sm">
                    {{ t('site.systemUpdate.rolloutBadge', { percent: rel.rolloutPercentage }) }}
                  </DkBadge>
                  <DkBadge v-if="rel.breaking" tone="warning" size="sm">
                    {{ t('site.systemUpdate.breakingBadge') }}
                  </DkBadge>
                  <DkBadge v-if="rel.retracted" tone="danger" size="sm">
                    {{ t('site.systemUpdate.retractedBadge') }}
                  </DkBadge>
                  <DkBadge v-if="!rel.allowed && rel.blockReason" tone="danger" size="sm">
                    {{ te(null, rel.blockReason) }}
                  </DkBadge>
                </DkStack>
                <DkText variant="caption" tone="muted" tabular>
                  {{ formatDateTime(rel.publishedAt) }} ·
                  {{
                    t('site.systemUpdate.matchedTargetsSummary', countMatchedTargets(rel))
                  }}
                  <template v-if="rel.releaseNote"> · {{ rel.releaseNote }}</template>
                  <template v-if="rel.migrationNotice"> · {{ rel.migrationNotice }}</template>
                  <template v-if="rel.retractReason"> · {{ rel.retractReason }}</template>
                </DkText>
              </DkStack>

              <DkStack direction="row" align="center" gap="sm" wrap>
                <DkButton
                  v-if="canWrite && rel.targetAvailable && !rel.locallyCached && !rel.retracted"
                  variant="tonal"
                  size="sm"
                  icon="download"
                  :loading="stagingVersion === rel.version"
                  @click="stageRelease(rel.version)"
                >
                  {{ t('site.systemUpdate.stageButton') }}
                </DkButton>
                <DkButton
                  v-if="canWrite && canTriggerApply(rel)"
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

      <!-- Tab 2: Service Update Targets & Custom Lifecycle Scripts -->
      <template v-else-if="activeTab === 'targets'">
        <DkAsyncBoundary
          :loading="targetsQ.isFetching.value"
          :failed="targetsQ.isError.value"
          :has-data="Boolean(targetsQ.data.value?.length)"
          :resolved="targetsQ.isSuccess.value"
          skeleton-variant="queue"
          :skeleton-lines="4"
          :show-progress="false"
          @retry="targetsQ.refetch()"
        >
          <DkSection
            padding="lg"
            :title="t('site.systemUpdate.targetsTitle')"
            :description="t('site.systemUpdate.targetsSubtitle')"
            :busy="targetsQ.isFetching.value && targetsQ.isFetched.value"
          >
            <template v-if="canWrite" #actions>
              <DkButton variant="filled" size="sm" icon="plus" @click="openCreateTarget">
                {{ t('site.systemUpdate.addTargetButton') }}
              </DkButton>
            </template>

            <DkStack v-if="targetsQ.data.value?.length" gap="sm">
              <DkTonalRow v-for="tg in targetsQ.data.value" :key="tg.targetId">
                <DkStack gap="xs">
                  <DkStack direction="row" align="center" gap="sm" wrap>
                    <DkText weight="semibold">{{ tg.displayName }}</DkText>
                    <DkText as="code" variant="mono">{{ tg.targetId }}</DkText>
                    <DkBadge :tone="driverTone(tg.driver)" size="sm">{{ te(null, tg.driver) }}</DkBadge>
                    <DkBadge tone="neutral" size="sm">
                      {{ t('site.systemUpdate.targetBatchBadge', { order: tg.batchOrder }) }}
                    </DkBadge>
                    <DkBadge
                      v-if="tg.driver === 'hosted_directory' && tg.serveStatic"
                      tone="success"
                      size="sm"
                    >
                      {{ t('site.systemUpdate.targetHostedBadge', { id: tg.targetId }) }}
                    </DkBadge>
                    <DkBadge v-if="countBoundHooks(tg.hooks) > 0" tone="warning" size="sm">
                      {{ t('site.systemUpdate.targetHooksBadge', { count: countBoundHooks(tg.hooks) }) }}
                    </DkBadge>
                  </DkStack>
                  <DkText variant="caption" tone="muted" tabular>
                    component: {{ tg.component }}
                    <template v-if="tg.currentVersion"> · active {{ tg.currentVersion }}</template>
                    <template v-if="tg.matchOs || tg.matchArch">
                      · match {{ tg.matchOs || '*' }}/{{ tg.matchArch || '*' }}
                    </template>
                    <template v-if="tg.remote?.applyWebhookUrl">
                      · {{ tg.remote.applyWebhookUrl }}
                    </template>
                  </DkText>
                </DkStack>

                <DkStack v-if="canWrite" direction="row" align="center" gap="sm" wrap>
                  <DkButton
                    variant="tonal"
                    size="sm"
                    icon="sliders"
                    @click="openEditTarget(tg)"
                  >
                    {{ t('site.systemUpdate.editTargetButton') }}
                  </DkButton>
                  <DkButton
                    v-if="tg.persisted"
                    variant="danger"
                    size="sm"
                    icon="trash"
                    @click="promptDeleteTarget(tg.targetId)"
                  >
                    {{ t('site.systemUpdate.deleteTargetButton') }}
                  </DkButton>
                </DkStack>
              </DkTonalRow>
            </DkStack>
          </DkSection>
        </DkAsyncBoundary>
      </template>

      <!-- Tab 3: Universal Update Source Configuration (High-Sec) -->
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
              <DkBadge v-if="sourceQ.data.value.nodeId" tone="neutral" size="sm">
                {{ t('site.systemUpdate.nodeIdBadge', { id: sourceQ.data.value.nodeId.slice(0, 8) }) }}
              </DkBadge>
              <DkBadge tone="info" size="sm">
                seq #{{ sourceQ.data.value.lastSequence }}
              </DkBadge>
            </template>

            <DkGrid cols="auto" min-item-width="170px" gap="md">
              <DkSelect
                v-model="sourceForm.mode"
                :disabled="!canWrite"
                :label="t('site.systemUpdate.fieldSourceMode')"
                :options="sourceModeOptions"
              />
              <DkField
                v-model="sourceForm.channel"
                :disabled="!canWrite"
                :label="t('site.systemUpdate.fieldChannel')"
                placeholder="stable"
              />
              <DkSelect
                v-model="sourceForm.authMode"
                :disabled="!canWrite"
                :label="t('site.systemUpdate.fieldAuthMode')"
                :options="authModeOptions"
              />
            </DkGrid>

            <DkField
              v-if="sourceForm.mode === 'custom'"
              v-model="sourceForm.customFeedUrl"
              :disabled="!canWrite"
              type="url"
              :label="t('site.systemUpdate.fieldCustomFeedUrl')"
              placeholder="https://ota.example.com"
            />

            <DkField
              v-if="sourceForm.authMode === 'bearer'"
              v-model="sourceForm.bearerToken"
              :disabled="!canWrite"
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
              :disabled="!canWrite"
              :label="t('site.systemUpdate.fieldSecretResource')"
              placeholder="release.mirror"
            />

            <DkTonalRow v-if="sourceQ.data.value?.trustedKeyIds?.length">
              <DkText variant="caption" tone="muted">{{ t('site.systemUpdate.trustedKeys') }}</DkText>
              <DkStack direction="row" align="center" gap="xs" wrap>
                <DkBadge
                  v-for="kid in sourceQ.data.value.trustedKeyIds"
                  :key="kid"
                  tone="neutral"
                  size="sm"
                >
                  {{ kid }}
                </DkBadge>
              </DkStack>
            </DkTonalRow>

            <DkBanner
              v-if="verificationResult"
              tone="success"
              :title="t('site.systemUpdate.verifyPassedTitle', { keyId: verificationResult.matchedKeyId })"
            >
              {{ verificationResult.channel }} · seq #{{ verificationResult.sequence }} · latest {{ verificationResult.latestVersion }} · {{ verificationResult.matchedTargetCount }}/{{ verificationResult.activeTargetCount }} targets · {{ verificationResult.releaseCount }} releases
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

      <!-- Tab 4: Operations History & Phase Receipt Inspection -->
      <template v-else>
        <DkDataTable
          :rows="operationsQ.data.value?.items ?? []"
          :columns="operationColumns"
          row-key="operationId"
          :row-action-label="t('site.systemUpdate.inspectOpAction')"
          :loading="operationsQ.isFetching.value"
          :stale="operationsQ.isPlaceholderData.value"
          :failed="operationsQ.isError.value"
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
          @retry="operationsQ.refetch()"
          @row-click="row => inspectOperation(row)"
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
            <DkText as="code" variant="mono" tabular>
              {{ row.fromVersion }} → {{ row.targetVersion }}
            </DkText>
          </template>
          <template #cell-percent="{ row }">
            <DkText variant="caption" tabular>{{ row.percent }}%</DkText>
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

    <!-- Target & Script/Hook Orchestration Drawer -->
    <DkDrawer
      v-model:open="targetDrawerOpen"
      width="xl"
      :title="
        editingExistingTarget
          ? t('site.systemUpdate.drawerEditTarget', { id: targetForm.targetId })
          : t('site.systemUpdate.drawerCreateTarget')
      "
      :subtitle="t('site.systemUpdate.drawerTargetSubtitle')"
    >
      <DkStack gap="lg">
        <DkGrid cols="auto" min-item-width="210px" gap="md">
          <DkField
            v-model="targetForm.targetId"
            :disabled="editingExistingTarget"
            :label="t('site.systemUpdate.fieldTargetId')"
            placeholder="web-frontend"
          />
          <DkField
            v-model="targetForm.displayName"
            :label="t('site.systemUpdate.fieldDisplayName')"
            placeholder="Web SPA Bundle"
          />
          <DkField
            v-model="targetForm.component"
            :label="t('site.systemUpdate.fieldComponent')"
            placeholder="dokidoki-web"
          />
          <DkSelect
            v-model="targetForm.driver"
            :label="t('site.systemUpdate.fieldDriver')"
            :options="driverOptions"
          />
          <DkField
            v-model="targetForm.batchOrder"
            type="number"
            :label="t('site.systemUpdate.fieldBatchOrder')"
          />
          <DkField
            v-model="targetForm.currentVersion"
            :label="t('site.systemUpdate.fieldCurrentVersion')"
            placeholder="1.4.0"
          />
        </DkGrid>

        <DkGrid cols="auto" min-item-width="190px" gap="md">
          <DkField
            v-model="targetForm.matchProfile"
            :label="t('site.systemUpdate.fieldMatchProfile')"
            placeholder="serverfull"
          />
          <DkField
            v-model="targetForm.matchOs"
            :label="t('site.systemUpdate.fieldMatchOs')"
            placeholder="*"
          />
          <DkField
            v-model="targetForm.matchArch"
            :label="t('site.systemUpdate.fieldMatchArch')"
            placeholder="*"
          />
          <DkSelect
            v-model="targetForm.reloadHint"
            :label="t('site.systemUpdate.fieldReloadHint')"
            :options="reloadHintOptions"
          />
        </DkGrid>

        <DkField
          v-if="targetForm.driver === 'managed_daemon'"
          v-model="targetForm.managedDaemons"
          :label="t('site.systemUpdate.fieldManagedDaemons')"
          placeholder="dokidoki, dokidoki-async-worker"
        />

        <DkSettingGroup v-if="targetForm.driver === 'hosted_directory'">
          <DkField
            v-model="targetForm.retainGenerations"
            type="number"
            :label="t('site.systemUpdate.fieldRetainGenerations')"
          />
          <DkSwitch
            v-model="targetForm.serveStatic"
            justify="between"
            :label="t('site.systemUpdate.fieldServeStatic', { id: targetForm.targetId || 'target' })"
          />
          <DkSwitch
            v-model="targetForm.spaFallback"
            justify="between"
            :label="t('site.systemUpdate.fieldSpaFallback')"
          />
        </DkSettingGroup>

        <DkSettingGroup
          v-if="targetForm.driver === 'remote_webhook'"
          :title="t('site.systemUpdate.remoteSectionTitle')"
        >
          <DkField
            v-model="targetForm.applyWebhookUrl"
            type="url"
            :label="t('site.systemUpdate.fieldApplyWebhookUrl')"
            placeholder="https://deploy-agent.example.com/hooks/apply"
          />
          <DkField
            v-model="targetForm.rollbackWebhookUrl"
            type="url"
            :label="t('site.systemUpdate.fieldRollbackWebhookUrl')"
            placeholder="https://deploy-agent.example.com/hooks/rollback"
          />
          <DkGrid cols="auto" min-item-width="210px" gap="md">
            <DkField
              v-model="targetForm.statusProbeUrl"
              type="url"
              :label="t('site.systemUpdate.fieldStatusProbeUrl')"
              placeholder="https://app.example.com/readyz"
            />
            <DkField
              v-model="targetForm.versionProbeUrl"
              type="url"
              :label="t('site.systemUpdate.fieldVersionProbeUrl')"
              placeholder="https://app.example.com/version.json"
            />
            <DkField
              v-model="targetForm.versionJsonPath"
              :label="t('site.systemUpdate.fieldVersionJsonPath')"
              placeholder="data.version"
            />
            <DkSelect
              v-model="targetForm.remoteAuthMode"
              :label="t('site.systemUpdate.fieldRemoteAuthMode')"
              :options="remoteAuthOptions"
            />
          </DkGrid>
          <DkField
            v-if="targetForm.remoteAuthMode === 'hmac_secret'"
            v-model="targetForm.hmacSecret"
            type="password"
            :label="t('site.systemUpdate.fieldHmacSecret')"
            :supporting-text="
              targetForm.hasStoredHmac ? t('site.systemUpdate.credentialsStoredHint') : undefined
            "
          />
          <DkField
            v-if="targetForm.remoteAuthMode === 'secret_ref'"
            v-model="targetForm.remoteSecretResource"
            :label="t('site.systemUpdate.fieldSecretResource')"
            placeholder="system_update.remote_hmac"
          />
        </DkSettingGroup>

        <DkSettingGroup :title="t('site.systemUpdate.hooksSectionTitle')">
          <DkBanner
            v-if="!(scriptsQ.data.value?.length)"
            tone="info"
            :title="t('site.systemUpdate.hooksEmptyScripts')"
          />
          <DkGrid cols="auto" min-item-width="230px" gap="md">
            <DkSelect
              v-model="targetForm.hookBeforeSwitch"
              :label="t('site.systemUpdate.fieldHookBeforeSwitch')"
              :options="scriptSelectOptions"
            />
            <DkSelect
              v-model="targetForm.hookApply"
              :label="t('site.systemUpdate.fieldHookApply')"
              :options="scriptSelectOptions"
            />
            <DkSelect
              v-model="targetForm.hookValidate"
              :label="t('site.systemUpdate.fieldHookValidate')"
              :options="scriptSelectOptions"
            />
            <DkSelect
              v-model="targetForm.hookAfterSwitch"
              :label="t('site.systemUpdate.fieldHookAfterSwitch')"
              :options="scriptSelectOptions"
            />
            <DkSelect
              v-model="targetForm.hookRollback"
              :label="t('site.systemUpdate.fieldHookRollback')"
              :options="scriptSelectOptions"
            />
          </DkGrid>
        </DkSettingGroup>
      </DkStack>

      <template #footer>
        <DkButton variant="tonal" @click="targetDrawerOpen = false">
          {{ t('site.common.cancel') }}
        </DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="savingTarget"
          @click="runSaveTarget"
        >
          {{ t('site.systemUpdate.saveTargetButton') }}
        </DkButton>
      </template>
    </DkDrawer>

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
    >
      <DkSwitch
        v-if="applyTarget?.canBypassRollout"
        v-model="bypassRollout"
        justify="between"
        :label="t('site.systemUpdate.bypassRolloutLabel')"
      />
    </DkConfirmDangerDialog>

    <!-- High-Sec Delete Target Confirm Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteTargetDialogOpen"
      :title="t('site.systemUpdate.deleteTargetConfirmTitle')"
      :impact-summary="
        deletingTargetId
          ? t('site.systemUpdate.deleteTargetConfirmImpact', { id: deletingTargetId })
          : undefined
      "
      confirm-keyword="DELETE"
      :require-reason="false"
      :confirm-label="t('site.systemUpdate.deleteTargetButton')"
      :cancel-label="t('site.common.cancel')"
      :keyword-label="t('site.systemUpdate.applyKeywordLabel')"
      :loading="deletingTargetBusy"
      @confirm="confirmDeleteTarget"
    />
  </DkWorkPage>
</template>
