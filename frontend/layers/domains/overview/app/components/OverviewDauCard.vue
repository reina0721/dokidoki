<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useBiOverviewQuery } from '../composables/useOverviewQueries.ts'

const { t, formatNumber } = useConsoleI18n()
const router = useRouter()
const { data } = useBiOverviewQuery()

const value = computed(() => formatNumber(data.value?.dau ?? 0))
</script>

<template>
  <DkStatCard
    :label="t('overview.kpi.dau')"
    :value="value"
    icon="users"
    interactive
    @click="router.push('/overview/analytics')"
  />
</template>
