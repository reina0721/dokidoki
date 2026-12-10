<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useBiOverviewQuery } from '../composables/useOverviewQueries.ts'

const { t, formatNumber } = useConsoleI18n()
const { data } = useBiOverviewQuery()

const value = computed(() => formatNumber(data.value?.mau ?? 0))
</script>

<template>
  <RouterLink to="/overview/analytics" custom v-slot="{ href, navigate }">
    <DkStatCard
      :label="t('overview.kpi.mau')"
      :value="value"
      icon="activity"
      :href="href"
      @click="navigate"
    />
  </RouterLink>
</template>
