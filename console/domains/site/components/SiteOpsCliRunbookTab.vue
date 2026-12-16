<script setup lang="ts">
import { useConsoleI18n } from '~/platform/i18n'
import { DkBadge, DkBanner, DkCodeBlock, DkIcon, DkSection, DkStack, DkText } from '~/ui'

const { t } = useConsoleI18n()

const CLI_TOOLS = [
  {
    id: 'dokidoki-ops-account',
    titleKey: 'site.ops.cli.accountOpsTitle',
    descKey: 'site.ops.cli.accountOpsDesc',
    command: './tools/go --fast run ./cmd/dokidoki-ops account --action recover --uid 1 --grant-super-admin --note "emergency break-glass recovery"',
    workdir: 'backend/',
  },
  {
    id: 'dokidoki-ops-search-index',
    titleKey: 'site.ops.cli.videoIndexTitle',
    descKey: 'site.ops.cli.videoIndexDesc',
    command: './tools/go --fast run ./cmd/dokidoki-ops search-index --action status',
    workdir: 'backend/',
  },
  {
    id: 'dokidoki-ops-mail-delivery',
    titleKey: 'site.ops.cli.mailDeliveryTitle',
    descKey: 'site.ops.cli.mailDeliveryDesc',
    command: './tools/go --fast run ./cmd/dokidoki-ops mail-delivery --action list',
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
