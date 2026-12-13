<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBanner, DkButton } from '@dokidoki/ui'

defineProps<{ fetchedAt: number; busy: boolean }>()
defineEmits<{ retry: [] }>()
const { t, formatDateTime } = useConsoleI18n()
</script>

<template>
  <DkBanner
    tone="warning"
    icon="clock"
    :title="t('overview.report.showingCached')"
  >
    {{ t('overview.report.cachedAt', { time: formatDateTime(fetchedAt) }) }}
    <template #actions>
      <DkButton size="sm" variant="text" :loading="busy" @click="$emit('retry')">
        {{ t('overview.report.retry') }}
      </DkButton>
    </template>
  </DkBanner>
</template>
