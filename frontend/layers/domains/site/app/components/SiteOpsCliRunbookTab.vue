<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkBadge, DkBanner, DkCodeBlock, DkIcon, DkSection, DkStack, DkText } from '@dokidoki/ui'

const { t } = useConsoleI18n()

const CLI_TOOLS = [
  {
    id: 'account-ops',
    titleKey: 'site.ops.cli.accountOpsTitle',
    descKey: 'site.ops.cli.accountOpsDesc',
    command: 'ACCOUNTS_OPS_ACTION=recover ACCOUNTS_OPS_UID=1 ACCOUNTS_OPS_GRANT_SUPER_ADMIN=true ACCOUNTS_OPS_NOTE="emergency break-glass recovery" ./tools/go --fast run ./cmd/account-ops',
    workdir: 'backend/',
  },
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
</script>

<template>
  <DkStack gap="md">
    <DkBanner tone="info" icon="terminal">
      {{ t('site.ops.cli.readOnlyNotice') }}
      <template #actions>
        <DkBadge tone="info" size="sm">CLI-only</DkBadge>
      </template>
    </DkBanner>

    <DkSection
      v-for="tool in CLI_TOOLS"
      :key="tool.id"
      padding="lg"
      :description="t(tool.descKey)"
    >
      <template #header>
        <DkStack direction="row" align="center" gap="sm">
          <DkIcon name="terminal" :size="17" />
          <DkText as="h3" variant="section-title">{{ t(tool.titleKey) }}</DkText>
        </DkStack>
      </template>
      <template #actions>
        <DkBadge tone="neutral" size="sm">{{ tool.workdir }}</DkBadge>
      </template>

      <DkCodeBlock :code="tool.command" :copy-label="t('site.common.copy')" />
    </DkSection>
  </DkStack>
</template>
