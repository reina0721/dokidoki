<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkButton, DkField, DkSelect } from '@dokidoki/ui'
import { computed } from 'vue'
import {
  SETUP_DRIVER_OPTIONS,
  type SetupEndpointCategory,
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

function updateField<K extends keyof SetupSlotDraft>(field: K, value: SetupSlotDraft[K]) {
  const next: SetupSlotDraft = { ...props.modelValue, [field]: value }
  if (field === 'driver') {
    const drv = String(value)
    if (drv === 'postgres' && !next.uri) {
      next.uri = 'postgres://postgres:postgres@127.0.0.1:5432/dokidoki?sslmode=disable'
    } else if (drv === 'mongodb' && !next.uri) {
      next.uri = 'mongodb://127.0.0.1:27017'
    } else if ((drv === 'redis' || drv === 'valkey') && !next.uri) {
      next.uri = 'redis://127.0.0.1:6379/0'
    } else if (drv === 'nats' && !next.uri) {
      next.uri = 'nats://127.0.0.1:4222'
    } else if (drv === 'minio' && !next.uri) {
      next.uri = 'http://127.0.0.1:9000'
    } else if (drv === 'r2' && !next.region) {
      next.region = 'auto'
    }
  }
  emit('update:modelValue', next)
}

const isLocalPath = computed(() => props.modelValue.driver === 'sqlite' || props.modelValue.driver === 'local')
const isMemory = computed(() => props.modelValue.driver === 'memory')
const isS3Family = computed(() =>
  props.modelValue.driver === 's3' || props.modelValue.driver === 'r2' || props.modelValue.driver === 'minio',
)
const isMongo = computed(() => props.modelValue.driver === 'mongodb')
const isBrokerOrCache = computed(() =>
  props.modelValue.driver === 'redis' || props.modelValue.driver === 'valkey' || props.modelValue.driver === 'nats',
)

const uriPlaceholder = computed(() => {
  switch (props.modelValue.driver) {
    case 'postgres':
      return 'postgres://user:pass@127.0.0.1:5432/dokidoki?sslmode=disable'
    case 'mongodb':
      return 'mongodb://127.0.0.1:27017'
    case 's3':
      return 'https://s3.amazonaws.com'
    case 'r2':
      return 'https://<account-id>.r2.cloudflarestorage.com'
    case 'minio':
      return 'http://127.0.0.1:9000'
    case 'nats':
      return 'nats://127.0.0.1:4222'
    default:
      return 'redis://127.0.0.1:6379/0'
  }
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
        :placeholder="category === 'blob' ? './data/blobs' : './data/data.db'"
        @update:model-value="val => updateField('path', val)"
      />

      <div v-else-if="isMemory" class="dk-endpoint-editor__memory-note">
        <DkBadge tone="info" icon="zap" size="sm">{{ t('auth.setup.inProcessHint') }}</DkBadge>
      </div>

      <DkField
        v-else
        :model-value="modelValue.uri"
        :label="isS3Family ? t('auth.setup.endpointUrlLabel') : t('auth.setup.uriLabel')"
        :placeholder="uriPlaceholder"
        @update:model-value="val => updateField('uri', val)"
      />
    </div>

    <div v-if="isMongo" class="dk-endpoint-editor__grid">
      <DkField
        :model-value="modelValue.database"
        :label="t('auth.setup.databaseNameLabel')"
        placeholder="dokidoki"
        @update:model-value="val => updateField('database', val)"
      />
    </div>

    <div v-if="isBrokerOrCache" class="dk-endpoint-editor__grid">
      <DkField
        :model-value="modelValue.password"
        type="password"
        :label="t('auth.setup.passwordOptionalLabel')"
        @update:model-value="val => updateField('password', val)"
      />
    </div>

    <div v-if="isS3Family" class="dk-endpoint-editor__grid">
      <DkField
        :model-value="modelValue.database"
        :label="t('auth.setup.bucketLabel')"
        placeholder="dokidoki-media"
        @update:model-value="val => updateField('database', val)"
      />
      <DkField
        :model-value="modelValue.region"
        :label="t('auth.setup.regionLabel')"
        :placeholder="modelValue.driver === 'r2' ? 'auto' : 'us-east-1'"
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
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
  align-items: end;
}

.dk-endpoint-editor__memory-note {
  display: flex;
  align-items: center;
  min-height: var(--dk-control-height);
}
</style>
