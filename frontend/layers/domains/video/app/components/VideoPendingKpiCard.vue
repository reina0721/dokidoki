<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStatCard } from '@dokidoki/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { usePendingVideosCountQuery } from '../composables/useVideoQueries.ts'

const { t, formatNumber } = useConsoleI18n()

const pendingCountQuery = usePendingVideosCountQuery()

const count = computed(() => pendingCountQuery.isError.value ? null : pendingCountQuery.data.value)
const displayValue = computed(() => formatNumber(count.value))
const cardTone = computed(() => count.value == null ? 'default' : count.value > 0 ? 'warning' : 'success')
const hintText = computed(() => {
  if (pendingCountQuery.isPending.value) return t('video.widget.pendingLoading')
  if (count.value == null) return t('video.widget.pendingUnavailable')
  return t(count.value > 0 ? 'video.widget.pendingActionHint' : 'video.widget.pendingClearHint')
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
