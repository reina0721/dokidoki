<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStageTransition, DkTabs, DkWorkPage, type DkTabItem } from '@dokidoki/ui'
import { computed } from 'vue'
import { usePermittedTabs } from '@dokidoki/platform-shell'
import CommunityBotsFeedsTab from '../../components/CommunityBotsFeedsTab.vue'
import CommunityFederationTab from '../../components/CommunityFederationTab.vue'

const { t } = useConsoleI18n()
const { activeTab, allowed } = usePermittedTabs({
  'bots-feeds': ['admin.openplatform.manage'],
  'federation': ['admin.federation.manage'],
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'bots-feeds', label: t('community.openFederation.tabs.botsFeeds'), icon: 'bot' },
  { id: 'federation', label: t('community.openFederation.tabs.federation'), icon: 'globe' },
].filter(tab => allowed(tab.id)))
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.openFederation.title')" :description="t('community.openFederation.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" :label="t('community.openFederation.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(tab => tab.id)">
      <CommunityBotsFeedsTab v-if="activeTab === 'bots-feeds'" />
      <CommunityFederationTab v-else-if="activeTab === 'federation'" />
    </DkStageTransition>
  </DkWorkPage>
</template>
