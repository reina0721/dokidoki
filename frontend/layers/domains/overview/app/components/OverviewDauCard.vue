<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useBiOverviewQuery } from '../composables/useOverviewQueries.ts'

const { t, formatNumber } = useConsoleI18n()
const { data } = useBiOverviewQuery()

const value = computed(() => formatNumber(data.value?.dau ?? 0))
</script>

<template>
  <RouterLink to="/overview/analytics" custom v-slot="{ href, navigate }">
    <DkStatCard
      :label="t('overview.kpi.dau')"
      :value="value"
      icon="users"
      :href="href"
      @click="navigate"
    />
  </RouterLink>
</template>
