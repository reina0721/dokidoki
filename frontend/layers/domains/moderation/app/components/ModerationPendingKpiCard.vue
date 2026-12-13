<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useModerationCasesQuery } from '../composables/useModerationApi.ts'

const { t, formatNumber } = useConsoleI18n()

const openCasesQ = useModerationCasesQuery({
  status: 'open',
  page: 1,
  pageSize: 1,
})

const pendingCount = computed(() => openCasesQ.data.value?.total)
const displayValue = computed(() => pendingCount.value == null || openCasesQ.isError.value ? '—' : formatNumber(pendingCount.value))
const cardTone = computed<'default' | 'warning' | 'danger'>(() => {
  if (pendingCount.value == null || openCasesQ.isError.value) return 'default'
  if (pendingCount.value >= 50) return 'danger'
  if (pendingCount.value > 0) return 'warning'
  return 'default'
})
</script>

<template>
  <RouterLink to="/moderation/workbench?status=open" custom v-slot="{ href, navigate }">
    <DkStatCard
      :label="t('moderation.widget.pendingCasesLabel')"
      :value="displayValue"
      :hint="t('moderation.widget.pendingCasesHint')"
      :tone="cardTone"
      :loading="openCasesQ.isPending.value && openCasesQ.data.value === undefined"
      :refreshing="openCasesQ.isFetching.value && openCasesQ.data.value !== undefined"
      icon="shield-check"
      :href="href"
      @click="navigate"
    />
  </RouterLink>
</template>
