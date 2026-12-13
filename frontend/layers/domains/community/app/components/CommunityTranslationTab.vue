<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkButton,
  DkConfirmDangerDialog,
  DkGrid,
  DkQueryError,
  DkSection,
  DkStack,
  DkStatCard,
  useToast,
} from '@dokidoki/ui'
import { useQuery } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import type { TranslationPurgeScope } from '../api/communityApi.ts'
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
