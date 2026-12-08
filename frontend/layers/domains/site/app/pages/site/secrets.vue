<script setup lang="ts">
import { useHighSec } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkElevatedCard,
  DkEmptyState,
  DkField,
  DkIcon,
  DkTonalRow,
  useToast,
  vRipple,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import SiteHighSecBanner from '../../components/SiteHighSecBanner.vue'
import { HighSecCancelledError, useSiteApi } from '../../composables/useSiteApi.ts'
import type { AdminSecretResource } from '../../types/site.ts'

const { t } = useConsoleI18n()
const highSec = useHighSec()
const toast = useToast()
const api = useSiteApi()

const RESOURCE_PATTERN = /^[a-z0-9][a-z0-9._-]{0,127}$/

const PRESET_RESOURCES = [
  'smtp',
  'storage_s3',
  'oauth',
  'jwt_signing',
  'system_update_feed',
  'webhook_signing',
] as const

const resourceInput = ref('')
const loading = ref(false)
// Ephemeral in-memory only — NEVER persisted to localStorage or sessionStorage
const inspectedSecret = ref<AdminSecretResource | null>(null)
const revealedKeys = ref<Set<string>>(new Set())

const resourceEntries = computed(() => {
  if (!inspectedSecret.value) return []
  return Object.entries(inspectedSecret.value.values).map(([key, value]) => ({
    key,
    rawValue: typeof value === 'string' ? value : JSON.stringify(value, null, 2),
  }))
})

const resourceValid = computed(() => RESOURCE_PATTERN.test(resourceInput.value.trim()))

function clearMemory() {
  inspectedSecret.value = null
  revealedKeys.value = new Set()
}

// Immediately purge secret values from RAM whenever High-Sec locks or page unmounts
watch(
  () => highSec.elevated.value,
  (elevated) => {
    if (!elevated) {
      clearMemory()
    }
  },
)

onBeforeUnmount(() => {
  clearMemory()
})

async function inspectResource(target?: string) {
  const name = (target ?? resourceInput.value).trim()
  if (!RESOURCE_PATTERN.test(name)) {
    toast.warning(t('site.secrets.invalidResource'))
    return
  }
  resourceInput.value = name
  loading.value = true
  revealedKeys.value = new Set()
  try {
    inspectedSecret.value = await api.readSecretResource(name)
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    inspectedSecret.value = null
    reportApiErrorToast(err, t('site.secrets.readFailed'))
  } finally {
    loading.value = false
  }
}

function toggleReveal(key: string) {
  const next = new Set(revealedKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  revealedKeys.value = next
}

async function copySecretValue(val: string) {
  try {
    await navigator.clipboard.writeText(val)
    toast.success(t('site.common.copied'))
  } catch {
    toast.warning(t('site.common.copyFailed'))
  }
}
</script>

<template>
  <div class="dk-site-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('site.secrets.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('site.secrets.subtitle') }}</p>
      </div>
      <div class="dk-page-actions">
        <DkButton
          v-if="inspectedSecret"
          variant="tonal"
          size="sm"
          icon="eye-off"
          @click="clearMemory"
        >
          {{ t('site.secrets.clearMemory') }}
        </DkButton>
      </div>
    </header>

    <SiteHighSecBanner
      :description="t('site.secrets.highSecDesc')"
      @locked="clearMemory"
    />

    <DkElevatedCard padding="lg">
      <div class="dk-secret-lookup">
        <DkField
          v-model="resourceInput"
          :label="t('site.secrets.resourceLabel')"
          :placeholder="t('site.secrets.resourcePlaceholder')"
          :supporting-text="t('site.secrets.ephemeralNotice')"
          @enter="inspectResource()"
        />
        <DkButton
          variant="filled"
          icon="key-round"
          :loading="loading"
          :disabled="!resourceValid"
          @click="inspectResource()"
        >
          {{ t('site.secrets.inspectButton') }}
        </DkButton>
      </div>

      <div class="dk-preset-pills">
        <span class="dk-muted">{{ t('site.secrets.quickResources') }}</span>
        <button
          v-for="res in PRESET_RESOURCES"
          :key="res"
          v-ripple
          type="button"
          class="dk-preset-pill"
          @click="inspectResource(res)"
        >
          <DkIcon name="key" :size="13" />
          <span>{{ res }}</span>
        </button>
      </div>
    </DkElevatedCard>

    <DkElevatedCard v-if="inspectedSecret" padding="lg">
      <div class="dk-section-head">
        <div class="dk-inline">
          <DkIcon name="shield-check" :size="17" />
          <h2 class="dk-section-title">{{ inspectedSecret.resource }}</h2>
          <DkBadge tone="warning" icon="eye-off" size="sm">
            {{ t('site.secrets.readOnlyBadge') }}
          </DkBadge>
        </div>
        <span class="dk-muted">
          {{ t('site.secrets.entryCount', { count: resourceEntries.length }) }}
        </span>
      </div>

      <div v-if="resourceEntries.length > 0" class="dk-stack-sm">
        <DkTonalRow v-for="entry in resourceEntries" :key="entry.key">
          <div class="dk-secret-kv">
            <code class="dk-code">{{ entry.key }}</code>
            <code class="dk-secret-val">
              {{ revealedKeys.has(entry.key) ? entry.rawValue : '••••••••••••••••' }}
            </code>
          </div>
          <div class="dk-inline">
            <DkButton
              variant="text"
              size="sm"
              :icon="revealedKeys.has(entry.key) ? 'eye-off' : 'eye'"
              @click="toggleReveal(entry.key)"
            >
              {{ revealedKeys.has(entry.key) ? t('site.secrets.hide') : t('site.secrets.reveal') }}
            </DkButton>
            <DkButton
              variant="tonal"
              size="sm"
              icon="copy"
              @click="copySecretValue(entry.rawValue)"
            >
              {{ t('site.common.copy') }}
            </DkButton>
          </div>
        </DkTonalRow>
      </div>

      <DkEmptyState v-else icon="key-round" :title="t('site.secrets.emptyResource')" />
    </DkElevatedCard>

    <DkElevatedCard v-else padding="lg">
      <DkEmptyState
        icon="key-round"
        :title="t('site.secrets.emptyTitle')"
        :description="t('site.secrets.emptyDesc')"
      />
    </DkElevatedCard>
  </div>
</template>

<style scoped>
.dk-site-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-page-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dk-secret-lookup {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 12px;
}

.dk-secret-lookup > :first-child {
  flex: 1 1 280px;
}

.dk-preset-pills {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 14px;
}

.dk-preset-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 30px;
  padding: 0 11px;
  border: none;
  border-radius: var(--dk-radius-pill);
  background: var(--md-sys-color-surface-container-low);
  color: var(--md-sys-color-on-surface);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  cursor: pointer;
  transition: background-color 150ms var(--dk-ease-out-smooth);
}

.dk-preset-pill:hover {
  background: var(--md-sys-color-surface-container);
}

.dk-section-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.dk-section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
}

.dk-inline {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.dk-stack-sm {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-secret-kv {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.dk-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  font-weight: 600;
}

.dk-secret-val {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
  word-break: break-all;
}

.dk-muted {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
