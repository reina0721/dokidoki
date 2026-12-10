<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { usePendingVideosCountQuery } from '../composables/useVideoQueries.ts'

const { t, formatNumber } = useConsoleI18n()

const pendingCountQuery = usePendingVideosCountQuery()

const count = computed(() => pendingCountQuery.data.value ?? 0)

const displayValue = computed(() => {
  if (pendingCountQuery.isLoading.value && pendingCountQuery.data.value === undefined) {
    return '—'
  }
  if (pendingCountQuery.isError.value) {
    return '—'
  }
  return formatNumber(count.value)
})

const cardTone = computed<'default' | 'warning' | 'success'>(() => {
  if (pendingCountQuery.isLoading.value || pendingCountQuery.isError.value) {
    return 'default'
  }
  return count.value > 0 ? 'warning' : 'success'
})

const hintText = computed(() => {
  if (pendingCountQuery.isError.value) {
    return t('video.widget.pendingUnavailable')
  }
  if (count.value > 0) {
    return t('video.widget.pendingActionHint')
  }
  return t('video.widget.pendingClearHint')
})
</script>

<template>
  <RouterLink to="/video/pending" custom v-slot="{ href, navigate }">
    <DkStatCard
      :label="t('video.widget.pendingKpiLabel')"
      :value="displayValue"
      :hint="hintText"
      :tone="cardTone"
      icon="video"
      :href="href"
      @click="navigate"
    />
  </RouterLink>
</template>
