<script setup lang="ts">
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkRadio,
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkField,
  DkIcon,
  DkIconButton,
  DkSelect,
  DkSkeleton,
  DkStageTransition,
  useToast,
} from '@dokidoki/ui'
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import SetupEndpointEditor from '../components/SetupEndpointEditor.vue'
import {
  buildSetupEndpointInput,
  createDefaultDrafts,
  describeDraftTarget,
  resolveStoreForRole,
  type SetupEndpointCategory,
  type SetupSlotProbeState,
} from '../composables/setupTopology.ts'
import {
  applySetupTopology,
  fetchSetupStatus,
  fetchSetupTopology,
  initializeFirstAdmin,
  probeSetupEndpoint,
  type SetupEndpointInput,
  type SetupTopologyResponse,
  useAuth,
} from '../composables/useAuth.ts'

definePageMeta({
  layout: false,
})

const auth = useAuth()
const { t, locale, supportedLocales, localeLabels } = useConsoleI18n()
const toast = useToast()
const router = useRouter()

const loadingStatus = ref(true)
const backendUnreachable = ref(false)
const unreachableError = ref('')
const currentStep = ref(0)
const maxVisitedStep = ref(0)
const topologyMode = ref<'recommended' | 'custom'>('recommended')
const topology = ref<SetupTopologyResponse | null>(null)
const submitting = ref(false)
const probingAllDb = ref(false)
const probingAllAux = ref(false)

const drafts = reactive(createDefaultDrafts())
const probes = reactive<Record<string, SetupSlotProbeState>>({})

const adminForm = reactive({
  email: '',
  username: 'admin',
  nickname: '',
  password: '',
  confirmPassword: '',
  registrationMode: 'invite_only' as 'invite_only' | 'open' | 'quiz_pass',
})
const adminTouched = ref(false)

const themeIcon = computed(() => {
  const mode = auth.visualSettings.value.themeType
  if (mode === 'system') return 'monitor'
  return mode === 'dark' ? 'moon' : 'sun'
})

const localeOptions = computed(() =>
  supportedLocales.map(code => ({
    value: code,
    label: localeLabels[code] ?? code,
  })),
)

const registrationPolicyOptions = computed(() => [
  { value: 'invite_only', label: t('auth.setup.policyInviteOnly') },
  { value: 'open', label: t('auth.setup.policyOpen') },
  { value: 'quiz_pass', label: t('auth.setup.policyQuizPass') },
])

const steps = computed(() => [
  { key: 'database', icon: 'database', label: t('auth.setup.stepDatabase') },
  { key: 'aux', icon: 'hard-drive', label: t('auth.setup.stepCacheStorage') },
  { key: 'admin', icon: 'user-cog', label: t('auth.setup.stepAdmin') },
  { key: 'confirm', icon: 'sparkles', label: t('auth.setup.stepConfirm') },
])

const configStore = computed(() => resolveStoreForRole(topology.value, 'config'))
const defaultDbStore = computed(() => resolveStoreForRole(topology.value, 'default'))
const jobsDbStore = computed(() => resolveStoreForRole(topology.value, 'jobs'))
const auditDbStore = computed(() => resolveStoreForRole(topology.value, 'audit'))
const blobStore = computed(() => resolveStoreForRole(topology.value, 'blob'))
const cacheStore = computed(() => resolveStoreForRole(topology.value, 'cache'))
const pubsubStore = computed(() => resolveStoreForRole(topology.value, 'pubsub'))

const recommendedDbCards = computed(() => [
  {
    key: 'config',
    title: t('auth.setup.roleConfigTitle'),
    badge: t('auth.setup.roleConfigBadge'),
    target: configStore.value?.target || './data/control.db',
    endpoint: {
      driver: configStore.value?.driver || 'sqlite',
      kind: configStore.value?.kind || 'relational',
      locality: configStore.value?.locality || 'embedded_local',
      path: configStore.value?.target || './data/control.db',
    } as SetupEndpointInput,
  },
  {
    key: 'default',
    title: t('auth.setup.roleDefaultTitle'),
    badge: 'SQLite (Embedded)',
    target: defaultDbStore.value?.target || './data/data.db',
    endpoint: {
      driver: defaultDbStore.value?.driver || 'sqlite',
      kind: defaultDbStore.value?.kind || 'relational',
      locality: defaultDbStore.value?.locality || 'embedded_local',
      path: defaultDbStore.value?.target || './data/data.db',
    } as SetupEndpointInput,
  },
  {
    key: 'jobs',
    title: t('auth.setup.roleJobsTitle'),
    badge: 'SQLite (Embedded)',
    target: jobsDbStore.value?.target || './data/jobs.db',
    endpoint: {
      driver: jobsDbStore.value?.driver || 'sqlite',
      kind: jobsDbStore.value?.kind || 'relational',
      locality: jobsDbStore.value?.locality || 'embedded_local',
      path: jobsDbStore.value?.target || './data/jobs.db',
    } as SetupEndpointInput,
  },
  {
    key: 'audit',
    title: t('auth.setup.roleAuditTitle'),
    badge: 'SQLite (Embedded)',
    target: auditDbStore.value?.target || './data/audit.db',
    endpoint: {
      driver: auditDbStore.value?.driver || 'sqlite',
      kind: auditDbStore.value?.kind || 'relational',
      locality: auditDbStore.value?.locality || 'embedded_local',
      path: auditDbStore.value?.target || './data/audit.db',
    } as SetupEndpointInput,
  },
])

const recommendedAuxCards = computed(() => [
  {
    key: 'blob',
    title: t('auth.setup.roleBlobTitle'),
    badge: blobStore.value?.driver === 'local' || !blobStore.value ? 'Local Filesystem' : blobStore.value.driver,
    target: blobStore.value?.target || './data/blobs',
    endpoint: {
      driver: blobStore.value?.driver || 'local',
      kind: blobStore.value?.kind || 'blob',
      locality: blobStore.value?.locality || 'embedded_local',
      path: blobStore.value?.target || './data/blobs',
    } as SetupEndpointInput,
  },
  {
    key: 'cache',
    title: t('auth.setup.roleCacheTitle'),
    badge: cacheStore.value?.driver === 'memory' || !cacheStore.value ? 'Memory (In-Process)' : cacheStore.value.driver,
    target: cacheStore.value?.target || 'in-process',
    endpoint: {
      driver: cacheStore.value?.driver || 'memory',
      kind: cacheStore.value?.kind || 'ephemeral',
      locality: cacheStore.value?.locality || 'embedded_local',
    } as SetupEndpointInput,
  },
  {
    key: 'pubsub',
    title: t('auth.setup.rolePubsubTitle'),
    badge: pubsubStore.value?.driver === 'memory' || !pubsubStore.value ? 'Memory (In-Process)' : pubsubStore.value.driver,
    target: pubsubStore.value?.target || 'in-process',
    endpoint: {
      driver: pubsubStore.value?.driver || 'memory',
      kind: pubsubStore.value?.kind || 'ephemeral',
      locality: pubsubStore.value?.locality || 'embedded_local',
    } as SetupEndpointInput,
  },
])

const emailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(adminForm.email.trim()))
const usernameValid = computed(() => /^[a-zA-Z0-9][a-zA-Z0-9_-]{2,31}$/.test(adminForm.username.trim()))
const passwordValid = computed(() => adminForm.password.length >= 8)
const confirmMatches = computed(() => adminForm.password === adminForm.confirmPassword && adminForm.confirmPassword.length > 0)
const adminFormValid = computed(() => emailValid.value && usernameValid.value && passwordValid.value && confirmMatches.value)

function hydrateDraftsFromTopology(topo: SetupTopologyResponse | null) {
  if (!topo?.topology) return
  const roles: Array<{ key: keyof typeof drafts; role: 'default' | 'jobs' | 'audit' | 'blob' | 'cache' | 'pubsub' }> = [
    { key: 'default', role: 'default' },
    { key: 'jobs', role: 'jobs' },
    { key: 'audit', role: 'audit' },
    { key: 'blob', role: 'blob' },
    { key: 'cache', role: 'cache' },
    { key: 'pubsub', role: 'pubsub' },
  ]
  for (const { key, role } of roles) {
    const store = resolveStoreForRole(topo, role)
    if (!store) continue
    drafts[key].driver = store.driver || drafts[key].driver
    if (store.driver === 'sqlite' || store.driver === 'local') {
      if (store.target) drafts[key].path = store.target
    } else if (store.target) {
      drafts[key].uri = store.target
    }
    if (store.database) {
      drafts[key].database = store.database
    }
  }
}

async function loadInitialState() {
  loadingStatus.value = true
  backendUnreachable.value = false
  unreachableError.value = ''
  try {
    const status = await fetchSetupStatus(true)
    if (status.unreachable) {
      backendUnreachable.value = true
      unreachableError.value = status.error || ''
      return
    }
    if (status.initialized) {
      toast.info(t('auth.setup.alreadyInitializedToast'))
      await router.replace('/login')
      return
    }
    try {
      const topo = await fetchSetupTopology()
      topology.value = topo
      hydrateDraftsFromTopology(topo)
    } catch {
      // Non-blocking: defaults remain usable even if topology read degrades
    }
  } finally {
    loadingStatus.value = false
  }
}

onMounted(() => {
  void loadInitialState()
})

function nextThemeMode(): 'system' | 'light' | 'dark' {
  const current = auth.visualSettings.value.themeType
  const osDark = auth.systemDark.value
  if (current === 'system') return osDark ? 'light' : 'dark'
  if (current === (osDark ? 'light' : 'dark')) return osDark ? 'dark' : 'light'
  return 'system'
}

async function toggleTheme() {
  try {
    await auth.updateVisualSettings({ themeType: nextThemeMode() })
  } catch (err) {
    reportApiErrorToast(err)
  }
}

async function onLocaleChange(next: string) {
  try {
    await auth.updateVisualSettings({ locale: next })
  } catch (err) {
    reportApiErrorToast(err)
  }
}

async function probeEndpointKey(key: string, endpoint: SetupEndpointInput) {
  probes[key] = { loading: true }
  try {
    const res = await probeSetupEndpoint(endpoint)
    probes[key] = { loading: false, result: res }
    return res.reachable
  } catch (err) {
    const msg = err instanceof Error ? err.message : t('auth.setup.probeFailed')
    probes[key] = { loading: false, error: msg }
    return false
  }
}

async function probeRecommendedDbAll() {
  probingAllDb.value = true
  try {
    const outcomes = await Promise.all(
      recommendedDbCards.value.map(card => probeEndpointKey(card.key, card.endpoint)),
    )
    if (outcomes.every(Boolean)) {
      toast.success(t('auth.setup.probeAllSuccess'))
    } else {
      toast.warning(t('auth.setup.probePartialFailed'))
    }
  } finally {
    probingAllDb.value = false
  }
}

async function probeRecommendedAuxAll() {
  probingAllAux.value = true
  try {
    const outcomes = await Promise.all(
      recommendedAuxCards.value.map(card => probeEndpointKey(card.key, card.endpoint)),
    )
    if (outcomes.every(Boolean)) {
      toast.success(t('auth.setup.probeAllSuccess'))
    } else {
      toast.warning(t('auth.setup.probePartialFailed'))
    }
  } finally {
    probingAllAux.value = false
  }
}

async function probeCustomSlot(key: keyof typeof drafts, category: SetupEndpointCategory) {
  const payload = buildSetupEndpointInput(drafts[key], category, false)
  await probeEndpointKey(`custom_${key}`, payload)
}

function goToStep(index: number) {
  if (index <= maxVisitedStep.value && index >= 0 && index < steps.value.length) {
    currentStep.value = index
  }
}

function handleNext() {
  if (currentStep.value === 2) {
    adminTouched.value = true
    if (!adminFormValid.value) return
  }
  if (currentStep.value < steps.value.length - 1) {
    currentStep.value += 1
    if (currentStep.value > maxVisitedStep.value) {
      maxVisitedStep.value = currentStep.value
    }
  }
}

function handlePrev() {
  if (currentStep.value > 0) {
    currentStep.value -= 1
  }
}

function buildCustomTopologyChanges(): { stores: SetupEndpointInput[]; bindings: Record<string, string> } {
  const stores: SetupEndpointInput[] = []
  const bindings: Record<string, string> = {}
  const entries: Array<{
    role: 'default' | 'jobs' | 'audit' | 'blob' | 'cache' | 'pubsub'
    category: SetupEndpointCategory
  }> = [
    { role: 'default', category: 'datastore' },
    { role: 'jobs', category: 'datastore' },
    { role: 'audit', category: 'datastore' },
    { role: 'blob', category: 'blob' },
    { role: 'cache', category: 'cache' },
    { role: 'pubsub', category: 'pubsub' },
  ]
  for (const { role, category } of entries) {
    const draft = drafts[role]
    const current = resolveStoreForRole(topology.value, role)
    const currentDriver = current?.driver ?? ''
    const currentTarget = current?.target ?? ''
    const nextTarget = draft.driver === 'sqlite' || draft.driver === 'local'
      ? draft.path.trim()
      : draft.driver === 'memory'
        ? ''
        : draft.uri.trim()
    const unchanged = current
      && currentDriver === draft.driver
      && (draft.driver === 'memory' || currentTarget === nextTarget)
      && !draft.password
    if (unchanged) continue

    const ep = buildSetupEndpointInput(draft, category, true)
    stores.push(ep)
    bindings[role] = draft.storeId
  }
  return { stores, bindings }
}

async function handleFinish() {
  adminTouched.value = true
  if (!adminFormValid.value) {
    currentStep.value = 2
    return
  }
  submitting.value = true
  try {
    if (topologyMode.value === 'custom') {
      const { stores, bindings } = buildCustomTopologyChanges()
      if (stores.length > 0) {
        await applySetupTopology({
          stores,
          bindings,
          forceNonEmpty: true,
          changeNote: 'first-run setup wizard topology',
        })
      }
    }
    await initializeFirstAdmin({
      email: adminForm.email,
      username: adminForm.username,
      password: adminForm.password,
      nickname: adminForm.nickname || undefined,
      registrationMode: adminForm.registrationMode,
    })
    toast.success(t('auth.setup.successToast'))
    await router.replace('/')
  } catch (err) {
    reportApiErrorToast(err, t('auth.setup.failedToast'))
  } finally {
    submitting.value = false
  }
}

const summaryDbRows = computed(() => {
  if (topologyMode.value === 'recommended') {
    return recommendedDbCards.value.map(c => ({
      role: c.title,
      driver: c.badge,
      target: c.target,
    }))
  }
  return [
    {
      role: t('auth.setup.roleConfigTitle'),
      driver: t('auth.setup.roleConfigBadge'),
      target: configStore.value?.target || './data/control.db',
    },
    {
      role: t('auth.setup.roleDefaultTitle'),
      driver: drafts.default.driver,
      target: describeDraftTarget(drafts.default, 'datastore'),
    },
    {
      role: t('auth.setup.roleJobsTitle'),
      driver: drafts.jobs.driver,
      target: describeDraftTarget(drafts.jobs, 'datastore'),
    },
    {
      role: t('auth.setup.roleAuditTitle'),
      driver: drafts.audit.driver,
      target: describeDraftTarget(drafts.audit, 'datastore'),
    },
  ]
})

const summaryAuxRows = computed(() => {
  if (topologyMode.value === 'recommended') {
    return recommendedAuxCards.value.map(c => ({
      role: c.title,
      driver: c.badge,
      target: c.target,
    }))
  }
  return [
    {
      role: t('auth.setup.roleBlobTitle'),
      driver: drafts.blob.driver,
      target: describeDraftTarget(drafts.blob, 'blob'),
    },
    {
      role: t('auth.setup.roleCacheTitle'),
      driver: drafts.cache.driver,
      target: describeDraftTarget(drafts.cache, 'cache'),
    },
    {
      role: t('auth.setup.rolePubsubTitle'),
      driver: drafts.pubsub.driver,
      target: describeDraftTarget(drafts.pubsub, 'pubsub'),
    },
  ]
})

const registrationPolicyLabel = computed(() =>
  registrationPolicyOptions.value.find(o => o.value === adminForm.registrationMode)?.label ?? adminForm.registrationMode,
)
</script>

<template>
  <main class="dk-setup-page">
    <header class="dk-setup-topbar">
      <div class="dk-setup-topbar__tools">
        <div class="dk-setup-locale-wrap">
          <DkSelect
            icon="globe"
            appearance="compact"
            :model-value="locale"
            :options="localeOptions"
            :label="t('i18n.switchLanguage')"
            class="dk-setup-locale-select"
            @update:model-value="onLocaleChange"
          />
        </div>
        <DkIconButton
          :icon="themeIcon"
          :label="t('auth.setup.toggleTheme')"
          @click="toggleTheme"
        />
      </div>
    </header>

    <div class="dk-setup-shell">
      <div class="dk-setup-hero">
        <div class="dk-setup-hero__mark">
          <DkIcon name="shield-check" :size="26" />
        </div>
        <h1 class="dk-setup-hero__title">{{ t('auth.setup.title') }}</h1>
        <p class="dk-setup-hero__sub">{{ t('auth.setup.subtitle') }}</p>
      </div>

      <!-- Loading state -->
      <DkElevatedCard v-if="loadingStatus" padding="lg" :level="2" class="dk-setup-state-card" aria-busy="true">
        <DkSkeleton variant="detail" :lines="4" />
      </DkElevatedCard>

      <!-- Backend unreachable fallback -->
      <DkElevatedCard v-else-if="backendUnreachable" padding="lg" :level="2" class="dk-setup-state-card">
        <div class="dk-setup-unreachable">
          <DkBadge tone="warning" icon="alert-triangle">{{ t('auth.setup.unreachableTitle') }}</DkBadge>
          <p class="dk-setup-unreachable__desc">{{ t('auth.setup.unreachableDesc') }}</p>
          <p v-if="unreachableError" class="dk-setup-unreachable__detail">
            <code>{{ unreachableError }}</code>
          </p>
          <div class="dk-setup-cmd-box">
            <DkIcon name="terminal" :size="15" />
            <code>cd backend &amp;&amp; go run ./tools/devgo run ./cmd/server</code>
          </div>
          <p class="dk-setup-unreachable__hint">{{ t('auth.setup.unreachableHint') }}</p>
          <DkButton variant="filled" icon="refresh" @click="loadInitialState">
            {{ t('auth.setup.retryConnect') }}
          </DkButton>
        </div>
      </DkElevatedCard>

      <!-- 4-Step Setup Wizard -->
      <template v-else>
        <nav class="dk-setup-stepper" :aria-label="t('auth.setup.title')">
          <DkButton
            v-for="(step, idx) in steps"
            :key="step.key"
            :variant="idx === currentStep ? 'filled' : 'tonal'"
            :icon="idx < currentStep ? 'check-circle' : step.icon"
            :aria-current="idx === currentStep ? 'step' : undefined"
            :disabled="idx > maxVisitedStep"
            @click="goToStep(idx)"
          >
            {{ step.label }}
          </DkButton>
        </nav>

        <DkElevatedCard padding="lg" :level="2" class="dk-setup-card">
          <DkStageTransition :stage-key="currentStep" :order="[0, 1, 2, 3]">
          <!-- Step 0: Database -->
          <section v-if="currentStep === 0" class="dk-setup-step-body">
            <div class="dk-setup-section-head">
              <h2 class="dk-setup-section-title">{{ t('auth.setup.dbHeading') }}</h2>
              <p class="dk-setup-section-desc">{{ t('auth.setup.dbDesc') }}</p>
            </div>

            <div class="dk-setup-mode-grid" role="radiogroup" :aria-label="t('auth.setup.dbHeading')">
              <DkRadio
                name="setup-topology-mode"
                value="recommended"
                :model-value="topologyMode"
                @update:model-value="topologyMode = 'recommended'"
              >
                <span class="dk-setup-mode-copy">
                  <span class="dk-setup-mode-card__head">
                    <span class="dk-setup-mode-card__label">
                      <DkIcon name="database" :size="17" />
                      <strong>{{ t('auth.setup.modeRecommendedTitle') }}</strong>
                    </span>
                    <DkBadge :tone="topologyMode === 'recommended' ? 'primary' : 'neutral'" size="sm">
                      {{ t('auth.setup.modeRecommendedBadge') }}
                    </DkBadge>
                  </span>
                  <span class="dk-setup-mode-card__desc">{{ t('auth.setup.modeRecommendedDesc') }}</span>
                </span>
              </DkRadio>

              <DkRadio
                name="setup-topology-mode"
                value="custom"
                :model-value="topologyMode"
                @update:model-value="topologyMode = 'custom'"
              >
                <span class="dk-setup-mode-copy">
                  <span class="dk-setup-mode-card__head">
                    <span class="dk-setup-mode-card__label">
                      <DkIcon name="sliders" :size="17" />
                      <strong>{{ t('auth.setup.modeCustomTitle') }}</strong>
                    </span>
                    <DkBadge :tone="topologyMode === 'custom' ? 'primary' : 'neutral'" size="sm">
                      {{ t('auth.setup.modeCustomBadge') }}
                    </DkBadge>
                  </span>
                  <span class="dk-setup-mode-card__desc">{{ t('auth.setup.modeCustomDesc') }}</span>
                </span>
              </DkRadio>
            </div>

            <!-- Recommended 4-SQLite Topology Preview -->
            <div v-if="topologyMode === 'recommended'" class="dk-setup-inset-panel">
              <div class="dk-setup-inset-panel__head">
                <h3 class="dk-setup-inset-panel__title">{{ t('auth.setup.defaultLayoutTitle') }}</h3>
                <DkButton
                  variant="tonal"
                  icon="activity"
                  :loading="probingAllDb"
                  @click="probeRecommendedDbAll"
                >
                  {{ t('auth.setup.checkDataDir') }}
                </DkButton>
              </div>

              <div class="dk-setup-store-grid">
                <div
                  v-for="card in recommendedDbCards"
                  :key="card.key"
                  class="dk-setup-store-tile"
                >
                  <div class="dk-setup-store-tile__top">
                    <strong class="dk-setup-store-tile__name">{{ card.title }}</strong>
                    <DkBadge tone="neutral" size="sm">{{ card.badge }}</DkBadge>
                  </div>
                  <code class="dk-setup-store-tile__path">{{ card.target }}</code>
                  <div v-if="probes[card.key]?.result || probes[card.key]?.error" class="dk-setup-store-tile__probe">
                    <DkBadge
                      v-if="probes[card.key]?.result?.reachable"
                      tone="success"
                      icon="check-circle"
                      size="sm"
                    >
                      {{ t('auth.setup.probeOk', { ms: probes[card.key]?.result?.latencyMs ?? 0 }) }}
                    </DkBadge>
                    <DkBadge v-else tone="danger" icon="alert-triangle" size="sm">
                      {{ probes[card.key]?.result?.error || probes[card.key]?.error || t('auth.setup.probeFailed') }}
                    </DkBadge>
                  </div>
                </div>
              </div>
            </div>

            <!-- Custom Multi-Engine Topology Editors -->
            <div v-else class="dk-setup-editors">
              <div class="dk-setup-tier0-banner">
                <DkIcon name="lock" :size="16" />
                <div>
                  <div class="dk-setup-tier0-banner__top">
                    <strong>{{ t('auth.setup.roleConfigTitle') }}</strong>
                    <DkBadge tone="neutral" size="sm">{{ t('auth.setup.roleConfigBadge') }}</DkBadge>
                    <code>{{ configStore?.target || './data/control.db' }}</code>
                  </div>
                  <p class="dk-setup-tier0-banner__desc">{{ t('auth.setup.tier0Notice') }}</p>
                </div>
              </div>

              <SetupEndpointEditor
                v-model="drafts.default"
                :title="t('auth.setup.roleDefaultTitle')"
                :subtitle="t('auth.setup.roleDefaultSub')"
                role-tag="default"
                category="datastore"
                :probe-state="probes.custom_default"
                @probe="probeCustomSlot('default', 'datastore')"
              />
              <SetupEndpointEditor
                v-model="drafts.jobs"
                :title="t('auth.setup.roleJobsTitle')"
                :subtitle="t('auth.setup.roleJobsSub')"
                role-tag="jobs"
                category="datastore"
                :probe-state="probes.custom_jobs"
                @probe="probeCustomSlot('jobs', 'datastore')"
              />
              <SetupEndpointEditor
                v-model="drafts.audit"
                :title="t('auth.setup.roleAuditTitle')"
                :subtitle="t('auth.setup.roleAuditSub')"
                role-tag="audit"
                category="datastore"
                :probe-state="probes.custom_audit"
                @probe="probeCustomSlot('audit', 'datastore')"
              />
            </div>
          </section>

          <!-- Step 1: Cache & Object Storage -->
          <section v-else-if="currentStep === 1" class="dk-setup-step-body">
            <div class="dk-setup-section-head">
              <h2 class="dk-setup-section-title">{{ t('auth.setup.auxHeading') }}</h2>
              <p class="dk-setup-section-desc">{{ t('auth.setup.auxDesc') }}</p>
            </div>

            <div v-if="topologyMode === 'recommended'" class="dk-setup-inset-panel">
              <div class="dk-setup-inset-panel__head">
                <h3 class="dk-setup-inset-panel__title">{{ t('auth.setup.defaultAuxTitle') }}</h3>
                <DkButton
                  variant="tonal"
                  icon="activity"
                  :loading="probingAllAux"
                  @click="probeRecommendedAuxAll"
                >
                  {{ t('auth.setup.probeDefaultServices') }}
                </DkButton>
              </div>

              <div class="dk-setup-store-grid dk-setup-store-grid--three">
                <div
                  v-for="card in recommendedAuxCards"
                  :key="card.key"
                  class="dk-setup-store-tile"
                >
                  <div class="dk-setup-store-tile__top">
                    <strong class="dk-setup-store-tile__name">{{ card.title }}</strong>
                    <DkBadge tone="neutral" size="sm">{{ card.badge }}</DkBadge>
                  </div>
                  <code class="dk-setup-store-tile__path">{{ card.target }}</code>
                  <div v-if="probes[card.key]?.result || probes[card.key]?.error" class="dk-setup-store-tile__probe">
                    <DkBadge
                      v-if="probes[card.key]?.result?.reachable"
                      tone="success"
                      icon="check-circle"
                      size="sm"
                    >
                      {{ t('auth.setup.probeOk', { ms: probes[card.key]?.result?.latencyMs ?? 0 }) }}
                    </DkBadge>
                    <DkBadge v-else tone="danger" icon="alert-triangle" size="sm">
                      {{ probes[card.key]?.result?.error || probes[card.key]?.error || t('auth.setup.probeFailed') }}
                    </DkBadge>
                  </div>
                </div>
              </div>
            </div>

            <div v-else class="dk-setup-editors">
              <SetupEndpointEditor
                v-model="drafts.blob"
                :title="t('auth.setup.roleBlobTitle')"
                :subtitle="t('auth.setup.roleBlobSub')"
                role-tag="blob"
                category="blob"
                :probe-state="probes.custom_blob"
                @probe="probeCustomSlot('blob', 'blob')"
              />
              <SetupEndpointEditor
                v-model="drafts.cache"
                :title="t('auth.setup.roleCacheTitle')"
                :subtitle="t('auth.setup.roleCacheSub')"
                role-tag="cache"
                category="cache"
                :probe-state="probes.custom_cache"
                @probe="probeCustomSlot('cache', 'cache')"
              />
              <SetupEndpointEditor
                v-model="drafts.pubsub"
                :title="t('auth.setup.rolePubsubTitle')"
                :subtitle="t('auth.setup.rolePubsubSub')"
                role-tag="pubsub"
                category="pubsub"
                :probe-state="probes.custom_pubsub"
                @probe="probeCustomSlot('pubsub', 'pubsub')"
              />
            </div>
          </section>

          <!-- Step 2: Super Admin -->
          <section v-else-if="currentStep === 2" class="dk-setup-step-body">
            <div class="dk-setup-section-head">
              <h2 class="dk-setup-section-title">{{ t('auth.setup.adminHeading') }}</h2>
              <p class="dk-setup-section-desc">{{ t('auth.setup.adminDesc') }}</p>
            </div>

            <div class="dk-setup-admin-grid">
              <DkField
                v-model="adminForm.email"
                type="email"
                :label="t('auth.setup.adminEmail')"
                placeholder="admin@example.com"
                autocomplete="email"
                required
                :error="adminTouched && !emailValid ? t('auth.setup.errEmailInvalid') : undefined"
              />
              <DkField
                v-model="adminForm.username"
                :label="t('auth.setup.adminUsername')"
                placeholder="admin"
                autocomplete="username"
                required
                :error="adminTouched && !usernameValid ? t('auth.setup.errUsernameInvalid') : undefined"
              />
              <DkField
                v-model="adminForm.nickname"
                :label="t('auth.setup.adminNickname')"
                :placeholder="t('auth.setup.adminNicknamePlaceholder')"
              />
              <DkSelect
                :model-value="adminForm.registrationMode"
                :label="t('auth.setup.registrationPolicy')"
                :options="registrationPolicyOptions"
                @update:model-value="val => { adminForm.registrationMode = val === 'open' || val === 'quiz_pass' ? val : 'invite_only' }"
              />
              <DkField
                v-model="adminForm.password"
                type="password"
                :label="t('auth.setup.adminPassword')"
                autocomplete="new-password"
                required
                :error="adminTouched && !passwordValid ? t('auth.setup.errPasswordShort') : undefined"
              />
              <DkField
                v-model="adminForm.confirmPassword"
                type="password"
                :label="t('auth.setup.adminConfirmPassword')"
                autocomplete="new-password"
                required
                :error="adminTouched && !confirmMatches ? t('auth.setup.errPasswordMismatch') : undefined"
                @enter="handleNext"
              />
            </div>
          </section>

          <!-- Step 3: Confirm & Launch -->
          <section v-else class="dk-setup-step-body">
            <div class="dk-setup-section-head">
              <h2 class="dk-setup-section-title">{{ t('auth.setup.confirmHeading') }}</h2>
              <p class="dk-setup-section-desc">{{ t('auth.setup.confirmDesc') }}</p>
            </div>

            <div class="dk-setup-summary-stack">
              <div class="dk-setup-summary-block">
                <div class="dk-setup-summary-block__head">
                  <div class="dk-setup-summary-block__title">
                    <DkIcon name="database" :size="16" />
                    <strong>{{ t('auth.setup.summaryDbTitle') }}</strong>
                  </div>
                  <DkBadge tone="primary" size="sm">
                    {{ topologyMode === 'recommended' ? t('auth.setup.modeRecommendedTitle') : t('auth.setup.modeCustomTitle') }}
                  </DkBadge>
                </div>
                <div class="dk-setup-summary-rows">
                  <div v-for="row in summaryDbRows" :key="row.role" class="dk-setup-summary-row">
                    <span>{{ row.role }}</span>
                    <div class="dk-setup-summary-row__val">
                      <DkBadge tone="neutral" size="sm">{{ row.driver }}</DkBadge>
                      <code>{{ row.target }}</code>
                    </div>
                  </div>
                </div>
              </div>

              <div class="dk-setup-summary-block">
                <div class="dk-setup-summary-block__head">
                  <div class="dk-setup-summary-block__title">
                    <DkIcon name="hard-drive" :size="16" />
                    <strong>{{ t('auth.setup.summaryAuxTitle') }}</strong>
                  </div>
                </div>
                <div class="dk-setup-summary-rows">
                  <div v-for="row in summaryAuxRows" :key="row.role" class="dk-setup-summary-row">
                    <span>{{ row.role }}</span>
                    <div class="dk-setup-summary-row__val">
                      <DkBadge tone="neutral" size="sm">{{ row.driver }}</DkBadge>
                      <code>{{ row.target }}</code>
                    </div>
                  </div>
                </div>
              </div>

              <div class="dk-setup-summary-block">
                <div class="dk-setup-summary-block__head">
                  <div class="dk-setup-summary-block__title">
                    <DkIcon name="user-cog" :size="16" />
                    <strong>{{ t('auth.setup.summaryAdminTitle') }}</strong>
                  </div>
                  <DkBadge tone="success" icon="shield-check" size="sm">
                    {{ t('auth.setup.summarySuperAdminBadge') }}
                  </DkBadge>
                </div>
                <div class="dk-setup-summary-rows">
                  <div class="dk-setup-summary-row">
                    <span>{{ t('auth.setup.adminEmail') }}</span>
                    <code>{{ adminForm.email.trim() }}</code>
                  </div>
                  <div class="dk-setup-summary-row">
                    <span>{{ t('auth.setup.adminUsername') }}</span>
                    <code>{{ adminForm.username.trim() }}</code>
                  </div>
                  <div v-if="adminForm.nickname.trim()" class="dk-setup-summary-row">
                    <span>{{ t('auth.setup.adminNickname') }}</span>
                    <span>{{ adminForm.nickname.trim() }}</span>
                  </div>
                  <div class="dk-setup-summary-row">
                    <span>{{ t('auth.setup.registrationPolicy') }}</span>
                    <DkBadge tone="info" size="sm">{{ registrationPolicyLabel }}</DkBadge>
                  </div>
                </div>
              </div>

              <div class="dk-setup-lock-notice">
                <DkIcon name="lock" :size="15" />
                <span>{{ t('auth.setup.lockNotice') }}</span>
              </div>
            </div>
          </section>
          </DkStageTransition>

          <!-- Footer navigation -->
          <footer class="dk-setup-footer">
            <DkButton
              variant="tonal"
              icon="arrow-left"
              :disabled="currentStep === 0 || submitting"
              @click="handlePrev"
            >
              {{ t('auth.setup.prevStep') }}
            </DkButton>

            <DkButton
              v-if="currentStep < steps.length - 1"
              variant="filled"
              icon="arrow-right"
              @click="handleNext"
            >
              {{ t('auth.setup.nextStep') }}
            </DkButton>

            <DkButton
              v-else
              variant="filled"
              icon="sparkles"
              :loading="submitting"
              @click="handleFinish"
            >
              {{ submitting ? t('auth.setup.launching') : t('auth.setup.finishAndLaunch') }}
            </DkButton>
          </footer>
        </DkElevatedCard>
      </template>
    </div>
  </main>
</template>

<style scoped>
.dk-setup-page {
  min-height: 100vh;
  display: flex;
  flex-direction: column;
  padding: 16px 24px 48px;
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
}

.dk-setup-topbar {
  display: flex;
  justify-content: flex-end;
  max-width: 1120px;
  width: 100%;
  margin: 0 auto 8px;
}

.dk-setup-topbar__tools {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px 4px 12px;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-lowest);
  box-shadow: var(--dk-shadow-card);
}

.dk-setup-locale-wrap {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-setup-locale-select {
  max-inline-size: 11rem;
}

.dk-setup-shell {
  width: min(820px, 100%);
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.dk-setup-hero {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
  gap: 8px;
}

.dk-setup-hero__mark {
  width: 52px;
  height: 52px;
  border-radius: var(--dk-radius-lg);
  display: grid;
  place-items: center;
  background: var(--md-sys-color-primary-container);
  color: var(--md-sys-color-on-primary-container);
  box-shadow: var(--dk-shadow-card);
}

.dk-setup-hero__title {
  margin: 4px 0 0;
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.015em;
}

.dk-setup-hero__sub {
  margin: 0;
  font-size: 13.5px;
  color: var(--md-sys-color-on-surface-variant);
  max-width: 600px;
}

.dk-setup-stepper {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 10px;
}

.dk-setup-card {
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.dk-setup-step-body {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-setup-section-head {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.dk-setup-section-title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
}

.dk-setup-section-desc {
  margin: 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-setup-mode-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.dk-setup-mode-copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.dk-setup-mode-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-setup-mode-card__label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
}

.dk-setup-mode-card__desc {
  margin: 0;
  font-size: 12.5px;
  line-height: 1.55;
  opacity: 0.88;
}

.dk-setup-inset-panel {
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 16px 18px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-setup-inset-panel__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-setup-inset-panel__title {
  margin: 0;
  font-size: 13.5px;
  font-weight: 600;
}

.dk-setup-store-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.dk-setup-store-grid--three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.dk-setup-store-tile {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-lowest);
  box-shadow: var(--dk-shadow-card);
}

.dk-setup-store-tile__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-setup-store-tile__name {
  font-size: 13px;
  font-weight: 600;
}

.dk-setup-store-tile__path {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-all;
}

.dk-setup-store-tile__probe {
  margin-top: 2px;
}

.dk-setup-editors {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-setup-tier0-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 14px 16px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-setup-tier0-banner__top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  color: var(--md-sys-color-on-surface);
  font-size: 13.5px;
}

.dk-setup-tier0-banner__desc {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.5;
}

.dk-setup-admin-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.dk-setup-summary-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-setup-summary-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container-low);
}

.dk-setup-summary-block__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.dk-setup-summary-block__title {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
}

.dk-setup-summary-rows {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-setup-summary-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12.5px;
  padding: 6px 10px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-lowest);
}

.dk-setup-summary-row__val {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.dk-setup-lock-notice {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-color-info-container);
  color: var(--dk-color-info);
  font-size: 12.5px;
}

.dk-setup-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 8px;
}

.dk-setup-state-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  text-align: center;
}

.dk-setup-loading {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  font-size: 14px;
  color: var(--md-sys-color-on-surface-variant);
  padding: 20px 0;
}

.dk-setup-spin {
  animation: dk-setup-spin 1.1s linear infinite;
}

@keyframes dk-setup-spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

.dk-setup-unreachable {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  max-width: 540px;
  padding: 12px 0;
}

.dk-setup-unreachable__desc,
.dk-setup-unreachable__hint {
  margin: 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-setup-unreachable__detail {
  margin: 0;
  padding: 8px 12px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-error-container);
  color: var(--md-sys-color-on-error-container);
  font-size: 12px;
  word-break: break-all;
}

.dk-setup-cmd-box {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 10px 16px;
  border-radius: var(--dk-radius-md);
  background: var(--md-sys-color-surface-container);
  font-size: 13px;
  word-break: break-all;
}

@media (max-width: 720px) {
  .dk-setup-stepper {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .dk-setup-mode-grid,
  .dk-setup-store-grid,
  .dk-setup-store-grid--three,
  .dk-setup-admin-grid {
    grid-template-columns: 1fr;
  }
}
</style>
