<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStageTransition, DkTabs, DkWorkPage, type DkTabItem } from '@dokidoki/ui'
import { computed } from 'vue'
import { usePermittedTabs } from '@dokidoki/platform-shell'
import CommunityBroadcastsTab from '../../components/CommunityBroadcastsTab.vue'
import CommunitySearchOpsTab from '../../components/CommunitySearchOpsTab.vue'
import CommunityTranslationTab from '../../components/CommunityTranslationTab.vue'

const { t } = useConsoleI18n()
const { activeTab, allowed } = usePermittedTabs({
  'search': ['admin.search.manage'],
  'translation': ['admin.translation.manage'],
  'broadcasts': ['admin.notifications.send'],
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'search', label: t('community.searchOps.tabs.search'), icon: 'search' },
  { id: 'translation', label: t('community.searchOps.tabs.translation'), icon: 'globe' },
  { id: 'broadcasts', label: t('community.searchOps.tabs.broadcasts'), icon: 'bell' },
].filter(tab => allowed(tab.id)))
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.searchOps.title')" :description="t('community.searchOps.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" :label="t('community.searchOps.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(tab => tab.id)">
      <CommunitySearchOpsTab v-if="activeTab === 'search'" />
      <CommunityTranslationTab v-else-if="activeTab === 'translation'" />
      <CommunityBroadcastsTab v-else-if="activeTab === 'broadcasts'" />
    </DkStageTransition>
  </DkWorkPage>
</template>
