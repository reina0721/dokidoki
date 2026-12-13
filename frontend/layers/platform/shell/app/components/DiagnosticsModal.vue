<script setup lang="ts">
import { useBatchTasksStore } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkButton, DkDialog, DkStageTransition, DkTabs, DkTonalRow } from '@dokidoki/ui'
import { computed, ref } from 'vue'
import { useConsoleKernel } from '../composables/useConsoleKernel.ts'
import { useShellUiStore } from '../stores/shellUi.ts'

const shellUi = useShellUiStore()
const batchStore = useBatchTasksStore()
const { getDiagnostics } = useConsoleKernel()
const { t } = useConsoleI18n()

const activeTab = ref('extensions')
const snapshot = computed(() => {
  void shellUi.diagnosticsOpen
  return getDiagnostics()
})

const tabs = computed(() => [
  { id: 'extensions', label: t('shell.diagExtensions'), badge: snapshot.value.extensions.length },
  { id: 'slots', label: t('shell.diagSlots'), badge: snapshot.value.extensionPoints.length },
  { id: 'errors', label: t('shell.diagErrors'), badge: batchStore.recentErrors.length },
])
</script>

<template>
  <DkDialog
    v-model:open="shellUi.diagnosticsOpen"
    :title="t('shell.diagTitle')"
    :description="t('shell.diagDesc')"
    size="lg"
  >
    <div class="dk-diag">
      <div class="dk-diag__summary">
        <DkBadge tone="primary">profile: {{ snapshot.hostProfile }}</DkBadge>
        <DkBadge :tone="snapshot.state === 'ready' ? 'success' : 'warning'">
          state: {{ snapshot.state }}
        </DkBadge>
        <DkBadge v-if="snapshot.degradedSlots.length > 0" tone="warning">
          degraded slots: {{ snapshot.degradedSlots.length }}
        </DkBadge>
      </div>

      <DkTabs v-model="activeTab" :items="tabs" />

      <DkStageTransition :stage-key="activeTab" :order="['extensions', 'slots', 'errors']">
      <div v-if="activeTab === 'extensions'" class="dk-diag__list">
        <DkTonalRow
          v-for="ext in snapshot.extensions"
          :key="ext.id"
          :label="`${ext.id} (${ext.version})`"
          :description="ext.errorSummary || `provides: ${ext.provides.join(', ') || '—'}`"
          icon="layers"
        >
          <DkBadge :tone="ext.state === 'ready' ? 'success' : ext.state === 'degraded' ? 'danger' : 'neutral'">
            {{ ext.state }}
          </DkBadge>
        </DkTonalRow>
      </div>

      <div v-else-if="activeTab === 'slots'" class="dk-diag__list">
        <DkTonalRow
          v-for="pt in snapshot.extensionPoints"
          :key="pt.id"
          :label="pt.id"
          :description="`owner: ${pt.owner}`"
          icon="zap"
        >
          <DkBadge tone="info">{{ pt.contributionCount }} contributions</DkBadge>
        </DkTonalRow>
      </div>

      <div v-else class="dk-diag__list">
        <div v-if="batchStore.recentErrors.length === 0" class="dk-diag__empty">
          {{ t('shell.diagNoErrors') }}
        </div>
        <DkTonalRow
          v-for="err in batchStore.recentErrors"
          :key="err.id"
          :label="`[${err.status}] ${err.code}`"
          :description="`${err.message}${err.requestId ? ` · req:${err.requestId}` : ''}`"
          icon="shield-alert"
        >
          <span class="dk-diag__time dk-tabular">{{ err.timestamp.slice(11, 19) }}</span>
        </DkTonalRow>
      </div>
      </DkStageTransition>
    </div>

    <template #footer>
      <DkButton v-if="activeTab === 'errors' && batchStore.recentErrors.length > 0" variant="text" @click="batchStore.clearErrors()">
        {{ t('shell.diagClearErrors') }}
      </DkButton>
      <DkButton variant="tonal" @click="shellUi.setDiagnosticsOpen(false)">
        {{ t('shell.close') }}
      </DkButton>
    </template>
  </DkDialog>
</template>

<style scoped>
.dk-diag {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-diag__summary {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dk-diag__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 360px;
  overflow-y: auto;
}

.dk-diag__empty {
  padding: 24px;
  text-align: center;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-diag__time {
  font-size: 11.5px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
