<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkField,
  DkGrid,
  DkQueryError,
  DkSection,
  DkSelect,
  DkStack,
  DkStatCard,
  DkText,
  DkTonalRow,
  useToast,
  type DkSelectOption,
} from '~/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import type { TranslationPurgeScope, TranslationTranslateResponse } from '../api/communityApi.ts'
import { useCommunityApi } from '../composables/useCommunityApi.ts'

const { t, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommunityApi()

const canManage = computed(() => can({ allOf: ['admin.translation.manage'] }))

const statsQ = useQuery({
  queryKey: ['community', 'translation', 'cache-stats'],
  queryFn: ({ signal }) => api.getTranslationCacheStats(signal),
})

const langsQ = useQuery({
  queryKey: ['community', 'translation', 'languages'],
  queryFn: ({ signal }) => api.getTranslationLanguages(signal),
})

const supportedLanguages = computed(() => langsQ.data.value?.supportedLanguages ?? [])
const sourceLangOptions = computed<DkSelectOption[]>(() => [
  { value: 'auto', label: t('community.translation.autoDetect') },
  ...supportedLanguages.value.map(code => ({ value: code, label: code })),
])
const targetLangOptions = computed<DkSelectOption[]>(() =>
  supportedLanguages.value.map(code => ({ value: code, label: code })),
)

const sandboxForm = reactive({
  sourceLang: 'auto',
  targetLang: 'en',
  text: '',
})
const translating = ref(false)
const sandboxOutput = ref<TranslationTranslateResponse | null>(null)

watch(
  supportedLanguages,
  (langs) => {
    if (langs.length > 0 && !langs.includes(sandboxForm.targetLang)) {
      sandboxForm.targetLang = langs[0]!
    }
  },
  { immediate: true },
)

async function runTestTranslation() {
  if (!sandboxForm.text.trim() || !sandboxForm.targetLang) return
  translating.value = true
  try {
    sandboxOutput.value = await api.translateText({
      text: sandboxForm.text.trim(),
      sourceLang: sandboxForm.sourceLang || 'auto',
      targetLang: sandboxForm.targetLang,
    })
    await statsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.translation.sandboxFailed'))
  } finally {
    translating.value = false
  }
}

const purgeConfirmOpen = ref(false)
const purgeScope = ref<TranslationPurgeScope>('expired')
const purging = ref(false)

function openPurge(scope: TranslationPurgeScope) {
  purgeScope.value = scope
  purgeConfirmOpen.value = true
}

async function confirmPurge() {
  purging.value = true
  try {
    const res = await api.purgeTranslationCache(purgeScope.value)
    toast.success(t('community.translation.purgeSuccess', { count: res.deletedCount, scope: res.scope }))
    purgeConfirmOpen.value = false
    await statsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('community.translation.purgeFailed'))
  } finally {
    purging.value = false
  }
}
</script>

<template>
  <DkStack gap="lg">
    <DkGrid min-item-width="200px" gap="md">
      <DkStatCard
        :label="t('community.translation.totalEntries')"
        :value="statsQ.data.value ? formatNumber(statsQ.data.value.totalEntries) : '—'"
        :loading="statsQ.isLoading.value"
        :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
        icon="database"
      />
      <DkStatCard
        :label="t('community.translation.activeEntries')"
        :value="statsQ.data.value ? formatNumber(statsQ.data.value.activeEntries) : '—'"
        :loading="statsQ.isLoading.value"
        :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
        icon="check-circle"
        tone="success"
      />
      <DkStatCard
        :label="t('community.translation.expiredEntries')"
        :value="statsQ.data.value ? formatNumber(statsQ.data.value.expiredEntries) : '—'"
        :loading="statsQ.isLoading.value"
        :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
        icon="clock"
        tone="warning"
      />
      <DkStatCard
        :label="t('community.translation.totalHits')"
        :value="statsQ.data.value ? formatNumber(statsQ.data.value.totalHits) : '—'"
        :loading="statsQ.isLoading.value"
        :refreshing="statsQ.isFetching.value && !statsQ.isLoading.value"
        icon="zap"
        tone="primary"
      />
    </DkGrid>

    <DkQueryError v-if="statsQ.isError.value && !statsQ.isLoading.value" @retry="statsQ.refetch()" />

    <!-- Runtime Capabilities & Supported Languages Matrix -->
    <DkSection
      :title="t('community.translation.runtimeTitle')"
      :description="t('community.translation.runtimeDesc')"
    >
      <template #actions>
        <DkBadge :tone="langsQ.data.value?.enabled ? 'success' : 'warning'" size="sm">
          {{ langsQ.data.value?.enabled ? t('community.common.enabled') : t('community.common.disabled') }}
        </DkBadge>
        <DkBadge v-if="langsQ.data.value" tone="neutral" size="sm">
          {{ t('community.translation.maxCharsBadge', { max: formatNumber(langsQ.data.value.maxTextLength) }) }}
        </DkBadge>
      </template>

      <DkStack direction="row" gap="xs" align="center" wrap>
        <DkBadge v-for="code in supportedLanguages" :key="code" tone="info" size="sm">{{ code }}</DkBadge>
        <DkText v-if="!langsQ.isFetching.value && supportedLanguages.length === 0" variant="caption" tone="muted">
          {{ t('community.translation.noLanguages') }}
        </DkText>
      </DkStack>
    </DkSection>

    <!-- Live Translation Test Sandbox -->
    <DkSection
      :title="t('community.translation.sandboxTitle')"
      :description="t('community.translation.sandboxDesc')"
    >
      <DkStack gap="md">
        <DkGrid min-item-width="180px" gap="md">
          <DkSelect
            v-model="sandboxForm.sourceLang"
            :label="t('community.translation.sourceLangLabel')"
            :options="sourceLangOptions"
          />
          <DkSelect
            v-model="sandboxForm.targetLang"
            :label="t('community.translation.targetLangLabel')"
            :options="targetLangOptions"
          />
        </DkGrid>

        <DkField
          v-model="sandboxForm.text"
          type="textarea"
          :rows="3"
          :label="t('community.translation.sampleTextLabel')"
          :placeholder="t('community.translation.sampleTextPlaceholder')"
        />

        <DkStack direction="row" justify="end">
          <DkButton
            variant="filled"
            size="sm"
            icon="globe"
            :loading="translating"
            :disabled="!sandboxForm.text.trim() || !sandboxForm.targetLang || !langsQ.data.value?.enabled"
            @click="runTestTranslation"
          >
            {{ t('community.translation.runTranslateBtn') }}
          </DkButton>
        </DkStack>

        <DkStack v-if="sandboxOutput" gap="xs">
          <DkTonalRow>
            <DkStack direction="row" gap="xs" align="center" wrap>
              <DkBadge tone="info" size="sm">{{ sandboxOutput.detectedSourceLang }} → {{ sandboxOutput.targetLang }}</DkBadge>
              <DkBadge tone="neutral" size="sm">{{ sandboxOutput.provider }}</DkBadge>
              <DkBadge :tone="sandboxOutput.cached ? 'success' : 'warning'" size="sm">
                {{ sandboxOutput.cached ? t('community.translation.cacheHit') : t('community.translation.cacheMiss') }}
              </DkBadge>
            </DkStack>
          </DkTonalRow>
          <DkTonalRow>
            <DkText as="p" variant="body" class="dk-prose-pre">{{ sandboxOutput.translatedText }}</DkText>
          </DkTonalRow>
        </DkStack>
      </DkStack>
    </DkSection>

    <!-- Cache Maintenance -->
    <DkSection
      :title="t('community.translation.maintenanceTitle')"
      :description="t('community.translation.maintenanceDesc')"
    >
      <template #actions>
        <DkButton variant="tonal" size="sm" icon="refresh" :loading="statsQ.isFetching.value" @click="statsQ.refetch()">
          {{ t('community.common.refresh') }}
        </DkButton>
        <template v-if="canManage">
          <DkButton variant="tonal" size="sm" icon="trash" @click="openPurge('expired')">
            {{ t('community.translation.purgeExpired') }}
          </DkButton>
          <DkButton variant="danger" size="sm" icon="alert-triangle" @click="openPurge('all')">
            {{ t('community.translation.purgeAll') }}
          </DkButton>
        </template>
      </template>
    </DkSection>

    <DkConfirmDangerDialog
      v-model:open="purgeConfirmOpen"
      :title="purgeScope === 'all' ? t('community.translation.purgeAll') : t('community.translation.purgeExpired')"
      :impact-summary="
        purgeScope === 'all'
          ? t('community.translation.purgeAllImpact')
          : t('community.translation.purgeExpiredImpact')
      "
      :confirm-keyword="purgeScope === 'all' ? 'PURGE' : undefined"
      :require-reason="false"
      :confirm-label="t('community.translation.confirmPurge')"
      :cancel-label="t('community.common.cancel')"
      :loading="purging"
      @confirm="confirmPurge"
    />
  </DkStack>
</template>

<style scoped>
.dk-prose-pre {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
