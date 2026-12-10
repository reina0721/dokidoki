<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useBiOverviewQuery } from '../composables/useOverviewQueries.ts'

const { t } = useConsoleI18n()
const { data } = useBiOverviewQuery()

const value = computed(() => {
  const ratio = data.value?.stickiness ?? data.value?.dauMauRatio ?? 0
  return `${(ratio * 100).toFixed(1)}%`
})
</script>

<template>
  <RouterLink to="/overview/analytics" custom v-slot="{ href, navigate }">
    <DkStatCard
      :label="t('overview.kpi.stickiness')"
      :value="value"
      icon="trending-up"
      :href="href"
      @click="navigate"
    />
  </RouterLink>
</template>
