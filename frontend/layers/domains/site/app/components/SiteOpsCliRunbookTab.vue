<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkButton, DkElevatedCard, DkIcon, DkTonalRow, useToast } from '@dokidoki/ui'

const { t } = useConsoleI18n()
const toast = useToast()

const CLI_TOOLS = [
  {
    id: 'video-index-ops',
    titleKey: 'site.ops.cli.videoIndexTitle',
    descKey: 'site.ops.cli.videoIndexDesc',
    command: 'go run ./cmd/video-index-ops',
    workdir: 'backend/',
  },
  {
    id: 'mail-delivery-ops',
    titleKey: 'site.ops.cli.mailDeliveryTitle',
    descKey: 'site.ops.cli.mailDeliveryDesc',
    command: 'go run ./cmd/mail-delivery-ops',
    workdir: 'backend/',
  },
] as const

async function copyCommand(cmd: string) {
  try {
    await navigator.clipboard.writeText(cmd)
    toast.success(t('site.common.copied'))
  } catch {
    toast.warning(t('site.common.copyFailed'))
  }
}
</script>

<template>
  <div class="dk-cli-grid">
    <DkTonalRow class="dk-cli-notice">
      <div class="dk-inline">
        <DkIcon name="terminal" :size="16" />
        <span>{{ t('site.ops.cli.readOnlyNotice') }}</span>
      </div>
      <DkBadge tone="info" size="sm">CLI-only</DkBadge>
    </DkTonalRow>

    <DkElevatedCard v-for="tool in CLI_TOOLS" :key="tool.id" padding="lg">
      <div class="dk-cli-card__head">
        <div class="dk-inline">
          <DkIcon name="terminal" :size="17" />
          <h3 class="dk-cli-card__title">{{ t(tool.titleKey) }}</h3>
        </div>
        <DkBadge tone="neutral" size="sm">{{ tool.workdir }}</DkBadge>
      </div>

      <p class="dk-cli-card__desc">{{ t(tool.descKey) }}</p>

      <DkTonalRow>
        <code class="dk-code">{{ tool.command }}</code>
        <DkButton variant="tonal" size="sm" icon="copy" @click="copyCommand(tool.command)">
          {{ t('site.common.copy') }}
        </DkButton>
      </DkTonalRow>
    </DkElevatedCard>
  </div>
</template>

<style scoped>
.dk-cli-grid {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.dk-cli-notice {
  font-size: 13px;
}

.dk-cli-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 8px;
}

.dk-cli-card__title {
  margin: 0;
  font-size: 15.5px;
  font-weight: 600;
}

.dk-cli-card__desc {
  margin: 0 0 14px;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
  line-height: 1.5;
}

.dk-inline {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.dk-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 600;
}
</style>
