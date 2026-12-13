<script setup lang="ts">
import { HighSecSessionBanner, useHighSec } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkBadge,
  DkButton,
  DkEmptyState,
  DkField,
  DkIcon,
  DkSection,
  DkSkeletonKeyValue,
  DkStack,
  DkStageTransition,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
} from '@dokidoki/ui'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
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

let inspection: AbortController | undefined
function clearMemory() {
  inspection?.abort()
  inspection = undefined
  loading.value = false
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
  clearMemory()
  const request = new AbortController()
  inspection = request
  resourceInput.value = name
  loading.value = true
  revealedKeys.value = new Set()
  try {
    const result = await api.readSecretResource(name, request.signal)
    if (!request.signal.aborted && highSec.elevated.value) inspectedSecret.value = result
  } catch (err) {
    if (request.signal.aborted || err instanceof HighSecCancelledError) return
    inspectedSecret.value = null
    reportApiErrorToast(err, t('site.secrets.readFailed'))
  } finally {
    if (inspection === request) loading.value = false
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
  <DkWorkPage class="dk-site-page" :title="t('site.secrets.title')" :description="t('site.secrets.subtitle')">
    <template #actions>
      <DkButton
        v-if="highSec.elevated.value && inspectedSecret"
        variant="tonal"
        size="sm"
        icon="eye-off"
        @click="clearMemory"
      >
        {{ t('site.secrets.clearMemory') }}
      </DkButton>
    </template>

    <HighSecSessionBanner
      :description="t('site.secrets.highSecDesc')"
      @locked="clearMemory"
    />

    <DkSection padding="lg" :busy="loading">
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

      <DkStack direction="row" align="center" gap="sm" wrap>
        <DkText variant="caption" tone="muted">{{ t('site.secrets.quickResources') }}</DkText>
        <DkButton
          v-for="res in PRESET_RESOURCES"
          :key="res"
          variant="tonal"
          size="sm"
          icon="key"
          @click="inspectResource(res)"
        >
          <span>{{ res }}</span>
        </DkButton>
      </DkStack>
    </DkSection>

    <DkSection v-if="loading && !inspectedSecret" padding="lg">
      <DkSkeletonKeyValue :items="4" :columns="2" />
    </DkSection>

    <DkStageTransition
      v-else-if="highSec.elevated.value && inspectedSecret"
      :stage-key="inspectedSecret.resource"
      layout="block"
    >
      <DkSection padding="lg">
        <template #header>
          <DkStack direction="row" align="center" gap="sm" wrap>
            <DkIcon name="shield-check" :size="17" />
            <DkText as="h2" variant="section-title">{{ inspectedSecret.resource }}</DkText>
            <DkBadge tone="warning" icon="eye-off" size="sm">
              {{ t('site.secrets.readOnlyBadge') }}
            </DkBadge>
          </DkStack>
        </template>
        <template #actions>
          <DkText variant="caption" tone="muted">
            {{ t('site.secrets.entryCount', { count: resourceEntries.length }) }}
          </DkText>
        </template>

        <DkStack v-if="resourceEntries.length > 0" gap="sm">
          <DkTonalRow v-for="entry in resourceEntries" :key="entry.key">
            <DkStack gap="xs">
              <DkText as="code" variant="mono">{{ entry.key }}</DkText>
              <DkText as="code" variant="mono" tone="muted" class="dk-secret-val">
                {{ revealedKeys.has(entry.key) ? entry.rawValue : '••••••••••••••••' }}
              </DkText>
            </DkStack>
            <DkStack direction="row" align="center" gap="sm" wrap>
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
            </DkStack>
          </DkTonalRow>
        </DkStack>

        <DkEmptyState v-else icon="key-round" :title="t('site.secrets.emptyResource')" />
      </DkSection>
    </DkStageTransition>

    <DkSection v-else padding="lg">
      <DkEmptyState
        icon="key-round"
        :title="t('site.secrets.emptyTitle')"
        :description="t('site.secrets.emptyDesc')"
      />
    </DkSection>
  </DkWorkPage>
</template>

<style scoped>
.dk-secret-lookup {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--dk-space-3);
}

.dk-secret-lookup > :first-child {
  flex: 1 1 280px;
}

.dk-secret-val {
  word-break: break-all;
}
</style>
