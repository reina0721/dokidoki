<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkButton, DkIcon } from '@dokidoki/ui'

defineProps<{ fetchedAt: number; busy: boolean }>()
defineEmits<{ retry: [] }>()
const { t, formatDateTime } = useConsoleI18n()
</script>

<template>
  <aside class="bi-refresh-note" role="status">
    <DkIcon name="clock" :size="18" />
    <div>
      <strong>{{ t('overview.report.showingCached') }}</strong>
      <p>{{ t('overview.report.cachedAt', { time: formatDateTime(fetchedAt) }) }}</p>
    </div>
    <DkButton size="sm" variant="text" :loading="busy" @click="$emit('retry')">{{ t('overview.report.retry') }}</DkButton>
  </aside>
</template>

<style scoped>
.bi-refresh-note { display: flex; align-items: center; flex-wrap: wrap; gap: .65rem; padding: .7rem 1rem; border-radius: var(--dk-radius-md); background: var(--md-sys-color-surface-container); color: var(--md-sys-color-on-surface-variant); }
.bi-refresh-note > div { flex: 1 1 12rem; }
strong { color: var(--md-sys-color-on-surface); font-size: .86rem; }
p { margin: .2rem 0 0; font-size: .78rem; }
</style>
