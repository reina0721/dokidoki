<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkField,
  DkSegmentedControl,
  DkSelect,
  DkStack,
  DkSwitch,
  DkText,
} from '@dokidoki/ui'
import { computed } from 'vue'
import {
  SETUP_DRIVER_OPTIONS,
  composeUriFromStructured,
  defaultPortForDriver,
  hydrateStructuredFromUri,
  isInProcessMemoryDriver,
  isLocalOrEmbeddedDriver,
  isLoopbackRemoteDraft,
  shouldDefaultS3PathStyle,
  supportsStructuredHostFields,
  type SetupEndpointCategory,
  type SetupInputMode,
  type SetupSlotDraft,
  type SetupSlotProbeState,
} from '../composables/setupTopology.ts'

const props = defineProps<{
  modelValue: SetupSlotDraft
  title: string
  subtitle: string
  roleTag: string
  category: SetupEndpointCategory
  probeState?: SetupSlotProbeState
}>()

const emit = defineEmits<{
  'update:modelValue': [value: SetupSlotDraft]
  probe: []
}>()

const { t } = useConsoleI18n()

const driverOptions = computed(() => SETUP_DRIVER_OPTIONS[props.category])

const inputModeOptions = computed(() => [
  { value: 'structured', label: t('auth.setup.inputModeStructured'), icon: 'sliders' },
  { value: 'uri', label: t('auth.setup.inputModeUri'), icon: 'link' },
])

const sslModeOptions = computed(() => [
  { value: 'prefer', label: t('auth.setup.sslAuto') },
  { value: 'disable', label: t('auth.setup.sslDisable') },
  { value: 'insecure', label: t('auth.setup.sslInsecure') },
  { value: 'verify-full', label: t('auth.setup.sslVerifyFull') },
])

const uploadModeOptions = computed(() => [
  { value: 'auto', label: t('auth.setup.uploadModeAuto') },
  { value: 'proxy', label: t('auth.setup.uploadModeProxy') },
  { value: 'direct', label: t('auth.setup.uploadModeDirect') },
])

const sseOptions = computed(() => [
  { value: '', label: t('auth.setup.sseNone') },
  { value: 'AES256', label: 'SSE-S3 (AES256)' },
  { value: 'aws:kms', label: 'AWS KMS (aws:kms)' },
])

function updateField<K extends keyof SetupSlotDraft>(field: K, value: SetupSlotDraft[K]) {
  let next: SetupSlotDraft = { ...props.modelValue, [field]: value }
  if (field === 'driver') {
    const drv = String(value)
    next.port = defaultPortForDriver(drv)
    if (drv === 'postgres') {
      if (!next.host) next.host = 'postgres'
      if (!next.username) next.username = 'dokidoki'
      if (!next.database) next.database = 'dokidoki'
      next.uri = composeUriFromStructured(next)
    } else if (drv === 'mongodb') {
      if (!next.host) next.host = 'mongodb'
      if (!next.database) next.database = 'dokidoki'
      next.uri = composeUriFromStructured(next)
    } else if (drv === 'redis' || drv === 'valkey') {
      if (!next.host) next.host = 'redis'
      if (!next.database) next.database = '0'
      next.uri = composeUriFromStructured(next)
    } else if (drv === 'nats') {
      if (!next.host) next.host = 'nats'
      next.uri = composeUriFromStructured(next)
    } else if (drv === 'meilisearch') {
      if (!next.host) next.host = 'meilisearch'
      next.uri = composeUriFromStructured(next)
    } else if (drv === 'opensearch') {
      if (!next.host) next.host = 'opensearch'
      next.uri = composeUriFromStructured(next)
    } else if (drv === 'minio' || drv === 's3' || drv === 'r2') {
      if (drv === 'minio' && !next.uri) {
        next.uri = 'http://minio:9000'
      }
      if (!next.region) {
        next.region = 'auto'
      }
      if (!next.pathStyleTouched) {
        next.pathStyle = shouldDefaultS3PathStyle(drv, next.uri)
      }
    }
  } else if (field === 'pathStyle') {
    next.pathStyleTouched = true
  } else if (field === 'uri' && (next.driver === 's3' || next.driver === 'r2' || next.driver === 'minio')) {
    if (!next.pathStyleTouched) {
      next.pathStyle = shouldDefaultS3PathStyle(next.driver, String(value))
    }
  } else if (field === 'inputMode') {
    const mode = value as SetupInputMode
    if (mode === 'uri' && supportsStructuredHostFields(next.driver)) {
      next.uri = composeUriFromStructured(next)
    } else if (mode === 'structured' && supportsStructuredHostFields(next.driver)) {
      next = hydrateStructuredFromUri(next)
    }
  } else if (
    next.inputMode === 'structured'
    && supportsStructuredHostFields(next.driver)
    && ['host', 'port', 'database', 'username', 'password', 'sslMode'].includes(String(field))
  ) {
    next.uri = composeUriFromStructured(next)
  }
  emit('update:modelValue', next)
}

const isLocalPath = computed(() => isLocalOrEmbeddedDriver(props.modelValue.driver))
const isMemory = computed(() => isInProcessMemoryDriver(props.modelValue.driver))
const canSplitFields = computed(() => supportsStructuredHostFields(props.modelValue.driver))
const isS3Family = computed(() =>
  props.modelValue.driver === 's3' || props.modelValue.driver === 'r2' || props.modelValue.driver === 'minio',
)
const isRelationalOrDoc = computed(() =>
  props.modelValue.driver === 'postgres' || props.modelValue.driver === 'mongodb',
)
const isRedisLike = computed(() =>
  props.modelValue.driver === 'redis' || props.modelValue.driver === 'valkey',
)
const isSearchRemote = computed(() =>
  props.modelValue.driver === 'meilisearch' || props.modelValue.driver === 'opensearch',
)
const showLoopbackHint = computed(() => isLoopbackRemoteDraft(props.modelValue))
const showAdvancedTlsAndPool = computed(() => !isLocalPath.value && !isMemory.value)

const uriPlaceholder = computed(() => {
  switch (props.modelValue.driver) {
    case 'postgres':
      return 'postgres://dokidoki:password@postgres:5432/dokidoki?sslmode=disable'
    case 'mongodb':
      return 'mongodb://mongodb:27017/dokidoki'
    case 's3':
      return 'https://s3.amazonaws.com'
    case 'r2':
      return 'https://<account-id>.r2.cloudflarestorage.com'
    case 'minio':
      return 'http://minio:9000'
    case 'nats':
      return 'nats://nats:4222'
    case 'meilisearch':
      return 'http://meilisearch:7700'
    case 'opensearch':
      return 'https://opensearch:9200'
    default:
      return 'redis://redis:6379/0'
  }
})

const localPathPlaceholder = computed(() => {
  if (props.category === 'blob') return './data/blobs'
  if (props.category === 'search') return './data/search'
  if (props.roleTag === 'config') return './data/control.db'
  return './data/data.db'
})
</script>

<template>
  <div class="dk-endpoint-editor">
    <div class="dk-endpoint-editor__head">
      <div>
        <div class="dk-endpoint-editor__title-row">
          <h3 class="dk-endpoint-editor__title">{{ title }}</h3>
          <DkBadge tone="neutral" size="sm">{{ roleTag }}</DkBadge>
        </div>
        <p class="dk-endpoint-editor__sub">{{ subtitle }}</p>
      </div>
      <div class="dk-endpoint-editor__actions">
        <DkBadge
          v-if="probeState?.result?.reachable"
          tone="success"
          icon="check-circle"
          size="sm"
        >
          {{ t('auth.setup.probeOk', { ms: probeState.result.latencyMs }) }}
        </DkBadge>
        <DkBadge
          v-else-if="probeState?.result && !probeState.result.reachable"
          tone="danger"
          icon="alert-triangle"
          size="sm"
        >
          {{ probeState.result.error || t('auth.setup.probeFailed') }}
        </DkBadge>
        <DkBadge
          v-else-if="probeState?.error"
          tone="danger"
          icon="alert-triangle"
          size="sm"
        >
          {{ probeState.error }}
        </DkBadge>
        <DkButton
          variant="tonal"
          icon="activity"
          :loading="Boolean(probeState?.loading)"
          @click="emit('probe')"
        >
          {{ t('auth.setup.testConnection') }}
        </DkButton>
      </div>
    </div>

    <div class="dk-endpoint-editor__grid">
      <DkSelect
        :model-value="modelValue.driver"
        :label="t('auth.setup.driverLabel')"
        :options="driverOptions"
        @update:model-value="val => updateField('driver', val)"
      />

      <DkField
        v-if="isLocalPath"
        :model-value="modelValue.path"
        :label="t('auth.setup.pathLabel')"
        :placeholder="localPathPlaceholder"
        @update:model-value="val => updateField('path', val)"
      />

      <div v-else-if="isMemory" class="dk-endpoint-editor__memory-note">
        <DkBadge tone="info" icon="zap" size="sm">{{ t('auth.setup.inProcessHint') }}</DkBadge>
      </div>

      <DkSegmentedControl
        v-else-if="canSplitFields"
        :model-value="modelValue.inputMode"
        :label="t('auth.setup.connectionModeLabel')"
        :options="inputModeOptions"
        @update:model-value="val => updateField('inputMode', val === 'uri' ? 'uri' : 'structured')"
      />

      <DkField
        v-else
        :model-value="modelValue.uri"
        :label="isS3Family ? t('auth.setup.endpointUrlLabel') : t('auth.setup.uriLabel')"
        :placeholder="uriPlaceholder"
        @update:model-value="val => updateField('uri', val)"
      />
    </div>

    <!-- Structured Split Form (Host / Port / DB / User / Password) -->
    <template v-if="canSplitFields && modelValue.inputMode === 'structured'">
      <div class="dk-endpoint-editor__grid">
        <DkField
          :model-value="modelValue.host"
          :label="t('auth.setup.hostLabel')"
          placeholder="db.example.internal"
          @update:model-value="val => updateField('host', val)"
        />
        <DkField
          :model-value="modelValue.port"
          :label="t('auth.setup.portLabel')"
          :placeholder="defaultPortForDriver(modelValue.driver)"
          @update:model-value="val => updateField('port', val)"
        />
        <DkField
          v-if="isRelationalOrDoc || isRedisLike"
          :model-value="modelValue.database"
          :label="isRedisLike ? t('auth.setup.redisDbIndexLabel') : t('auth.setup.databaseNameLabel')"
          :placeholder="isRedisLike ? '0' : 'dokidoki'"
          @update:model-value="val => updateField('database', val)"
        />
      </div>

      <div class="dk-endpoint-editor__grid">
        <DkField
          v-if="modelValue.driver !== 'meilisearch'"
          :model-value="modelValue.username"
          :label="t('auth.setup.usernameLabel')"
          :placeholder="isRelationalOrDoc ? 'dokidoki' : ''"
          @update:model-value="val => updateField('username', val)"
        />
        <DkField
          :model-value="modelValue.password"
          type="password"
          :label="isSearchRemote ? t('auth.setup.apiKeyOptionalLabel') : t('auth.setup.passwordOptionalLabel')"
          @update:model-value="val => updateField('password', val)"
        />
        <DkSelect
          :model-value="modelValue.sslMode"
          :label="t('auth.setup.sslModeLabel')"
          :options="sslModeOptions"
          @update:model-value="val => updateField('sslMode', val)"
        />
      </div>
    </template>

    <!-- Direct URI Form -->
    <template v-else-if="canSplitFields && modelValue.inputMode === 'uri'">
      <div class="dk-endpoint-editor__grid">
        <DkField
          :model-value="modelValue.uri"
          :label="t('auth.setup.uriLabel')"
          :placeholder="uriPlaceholder"
          @update:model-value="val => updateField('uri', val)"
        />
        <DkField
          v-if="modelValue.driver === 'mongodb'"
          :model-value="modelValue.database"
          :label="t('auth.setup.databaseNameLabel')"
          placeholder="dokidoki"
          @update:model-value="val => updateField('database', val)"
        />
        <DkField
          v-if="isRedisLike || modelValue.driver === 'nats' || isSearchRemote"
          :model-value="modelValue.password"
          type="password"
          :label="isSearchRemote ? t('auth.setup.apiKeyOptionalLabel') : t('auth.setup.passwordOptionalLabel')"
          @update:model-value="val => updateField('password', val)"
        />
        <DkSelect
          :model-value="modelValue.sslMode"
          :label="t('auth.setup.sslModeLabel')"
          :options="sslModeOptions"
          @update:model-value="val => updateField('sslMode', val)"
        />
      </div>
    </template>

    <!-- S3 / R2 / MinIO / RustFS Credentials & Smart Routing -->
    <template v-if="isS3Family">
      <div class="dk-endpoint-editor__grid">
        <DkField
          :model-value="modelValue.database"
          :label="t('auth.setup.bucketLabel')"
          placeholder="dokidoki"
          @update:model-value="val => updateField('database', val)"
        />
        <DkField
          :model-value="modelValue.region"
          :label="t('auth.setup.regionLabel')"
          placeholder="auto"
          @update:model-value="val => updateField('region', val)"
        />
        <DkField
          :model-value="modelValue.username"
          :label="t('auth.setup.accessKeyLabel')"
          @update:model-value="val => updateField('username', val)"
        />
        <DkField
          :model-value="modelValue.password"
          type="password"
          :label="t('auth.setup.secretKeyLabel')"
          @update:model-value="val => updateField('password', val)"
        />
      </div>

      <div class="dk-endpoint-editor__grid">
        <DkSelect
          :model-value="modelValue.uploadMode"
          :label="t('auth.setup.uploadModeLabel')"
          :options="uploadModeOptions"
          @update:model-value="val => updateField('uploadMode', (val === 'proxy' || val === 'direct' ? val : 'auto'))"
        />
        <DkSelect
          :model-value="modelValue.sslMode"
          :label="t('auth.setup.sslModeLabel')"
          :options="sslModeOptions"
          @update:model-value="val => updateField('sslMode', val)"
        />
        <DkField
          :model-value="modelValue.publicBaseUrl"
          :label="t('auth.setup.publicBaseUrlLabel')"
          placeholder="https://cdn.example.com"
          @update:model-value="val => updateField('publicBaseUrl', val)"
        />
        <DkSelect
          :model-value="modelValue.sse"
          :label="t('auth.setup.sseLabel')"
          :options="sseOptions"
          @update:model-value="val => updateField('sse', (val === 'AES256' || val === 'aws:kms' ? val : ''))"
        />
      </div>

      <div class="dk-endpoint-editor__switches">
        <DkSwitch
          :model-value="modelValue.pathStyle"
          :label="t('auth.setup.pathStyleLabel')"
          @update:model-value="val => updateField('pathStyle', val)"
        />
        <DkSwitch
          :model-value="modelValue.autoCreateBucket"
          :label="t('auth.setup.autoCreateBucketLabel')"
          @update:model-value="val => updateField('autoCreateBucket', val)"
        />
      </div>
      <DkText as="p" variant="caption" tone="muted">
        {{ t('auth.setup.uploadModeHint') }}
      </DkText>
    </template>

    <!-- 5-Stage Diagnostic Probe Banner -->
    <DkBanner
      v-if="probeState?.result && !probeState.result.reachable && (probeState.result.hint || probeState.result.error)"
      tone="danger"
      icon="alert-triangle"
      :title="probeState.result.error || t('auth.setup.probeFailed')"
    >
      {{ probeState.result.hint || probeState.result.error }}
    </DkBanner>

    <!-- Container Loopback Hint Banner -->
    <DkBanner
      v-if="showLoopbackHint"
      tone="warning"
      icon="alert-triangle"
      :title="t('auth.setup.loopbackWarningTitle')"
    >
      {{ t('auth.setup.loopbackWarningDesc') }}
    </DkBanner>

    <!-- Collapsible TLS Certificates & Connection Pool Options -->
    <details v-if="showAdvancedTlsAndPool" class="dk-endpoint-editor__advanced">
      <summary class="dk-endpoint-editor__advanced-summary">
        {{ t('auth.setup.advancedTlsAndPool') }}
      </summary>
      <DkStack gap="sm" class="dk-endpoint-editor__advanced-body">
        <div class="dk-endpoint-editor__grid">
          <DkField
            :model-value="modelValue.maxPoolSize"
            type="number"
            :label="t('auth.setup.maxPoolSizeLabel')"
            placeholder="32"
            @update:model-value="val => updateField('maxPoolSize', val)"
          />
          <DkField
            :model-value="modelValue.timeout"
            :label="t('auth.setup.timeoutLabel')"
            placeholder="5s"
            @update:model-value="val => updateField('timeout', val)"
          />
        </div>
        <DkField
          :model-value="modelValue.tlsCa"
          type="textarea"
          :rows="2"
          :label="t('auth.setup.tlsCaLabel')"
          @update:model-value="val => updateField('tlsCa', val)"
        />
        <div class="dk-endpoint-editor__grid">
          <DkField
            :model-value="modelValue.tlsCert"
            type="textarea"
            :rows="2"
            :label="t('auth.setup.tlsCertLabel')"
            @update:model-value="val => updateField('tlsCert', val)"
          />
          <DkField
            :model-value="modelValue.tlsKey"
            type="password"
            :label="t('auth.setup.tlsKeyLabel')"
            autocomplete="off"
            @update:model-value="val => updateField('tlsKey', val)"
          />
        </div>
      </DkStack>
    </details>
  </div>
</template>

<style scoped>
.dk-endpoint-editor {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
  border-radius: var(--dk-radius-md);
  background: var(--dk-surface-subtle);
  border: none;
}

.dk-endpoint-editor__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-endpoint-editor__title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-endpoint-editor__title {
  margin: 0;
  font-size: var(--dk-text-subhead);
  font-weight: 600;
  color: var(--md-sys-color-on-surface);
}

.dk-endpoint-editor__sub {
  margin: 2px 0 0;
  font-size: var(--dk-text-xs);
  color: var(--md-sys-color-on-surface-variant);
}

.dk-endpoint-editor__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-endpoint-editor__grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: 12px;
  align-items: end;
}

.dk-endpoint-editor__switches {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 18px;
  padding-top: 2px;
}

.dk-endpoint-editor__memory-note {
  display: flex;
  align-items: center;
  min-height: var(--dk-control-height);
}

.dk-endpoint-editor__advanced {
  padding-top: 4px;
}

.dk-endpoint-editor__advanced-summary {
  cursor: pointer;
  font-size: var(--dk-text-xs);
  font-weight: var(--dk-weight-medium);
  color: var(--md-sys-color-on-surface-variant);
  user-select: none;
}

.dk-endpoint-editor__advanced-body {
  margin-top: 10px;
}
</style>
