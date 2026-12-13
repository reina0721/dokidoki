<script setup lang="ts">
import { useBatchTasksStore } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkButton, DkDialog, DkStack, DkStageTransition, DkTabs, DkText, DkTonalRow } from '@dokidoki/ui'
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
    <DkStack gap="md">
      <DkStack direction="row" gap="sm" wrap>
        <DkBadge tone="primary">profile: {{ snapshot.hostProfile }}</DkBadge>
        <DkBadge :tone="snapshot.state === 'ready' ? 'success' : 'warning'">
          state: {{ snapshot.state }}
        </DkBadge>
        <DkBadge v-if="snapshot.degradedSlots.length > 0" tone="warning">
          degraded slots: {{ snapshot.degradedSlots.length }}
        </DkBadge>
      </DkStack>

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
            <DkText tone="muted">{{ t('shell.diagNoErrors') }}</DkText>
          </div>
          <DkTonalRow
            v-for="err in batchStore.recentErrors"
            :key="err.id"
            :label="`[${err.status}] ${err.code}`"
            :description="`${err.message}${err.requestId ? ` · req:${err.requestId}` : ''}`"
            icon="shield-alert"
          >
            <DkText variant="caption" tone="muted" tabular>{{ err.timestamp.slice(11, 19) }}</DkText>
          </DkTonalRow>
        </div>
      </DkStageTransition>
    </DkStack>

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
.dk-diag__list {
  display: flex;
  flex-direction: column;
  gap: var(--dk-space-2, 8px);
  max-height: 360px;
  overflow-y: auto;
}

.dk-diag__empty {
  padding: 24px;
  text-align: center;
}
</style>
