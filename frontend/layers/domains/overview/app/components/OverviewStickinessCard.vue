<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useBiOverviewQuery } from '../composables/useOverviewQueries.ts'

const { t } = useConsoleI18n()
const router = useRouter()
const { data } = useBiOverviewQuery()

const value = computed(() => {
  const ratio = data.value?.stickiness ?? data.value?.dauMauRatio ?? 0
  return `${(ratio * 100).toFixed(1)}%`
})
</script>

<template>
  <DkStatCard
    :label="t('overview.kpi.stickiness')"
    :value="value"
    icon="trending-up"
    interactive
    @click="router.push('/overview/analytics')"
  />
</template>
