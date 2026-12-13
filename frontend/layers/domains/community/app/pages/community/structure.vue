<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStageTransition, DkTabs, DkWorkPage, type DkTabItem } from '@dokidoki/ui'
import { computed } from 'vue'
import { usePermittedTabs } from '@dokidoki/platform-shell'
import CommunityCirclesTab from '../../components/CommunityCirclesTab.vue'
import CommunityDiscoveryTab from '../../components/CommunityDiscoveryTab.vue'
import CommunityFeedGroupsTab from '../../components/CommunityFeedGroupsTab.vue'
import CommunityTopicsHostsTab from '../../components/CommunityTopicsHostsTab.vue'

const { t } = useConsoleI18n()
const { activeTab, allowed } = usePermittedTabs({
  'discovery': ['admin.partitions.write', 'admin.discovery.curate'],
  'feed-groups': ['admin.feed_groups.write'],
  'circles': ['admin.circles.moderate'],
  'topics': ['admin.topics.manage'],
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'discovery', label: t('community.structure.tabs.discovery'), icon: 'layers' },
  { id: 'feed-groups', label: t('community.structure.tabs.feedGroups'), icon: 'folder' },
  { id: 'circles', label: t('community.structure.tabs.circles'), icon: 'circle-dot' },
  { id: 'topics', label: t('community.structure.tabs.topics'), icon: 'tag' },
].filter(tab => allowed(tab.id)))
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.structure.title')" :description="t('community.structure.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" :label="t('community.structure.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(tab => tab.id)">
      <CommunityDiscoveryTab v-if="activeTab === 'discovery'" />
      <CommunityFeedGroupsTab v-else-if="activeTab === 'feed-groups'" />
      <CommunityCirclesTab v-else-if="activeTab === 'circles'" />
      <CommunityTopicsHostsTab v-else-if="activeTab === 'topics'" />
    </DkStageTransition>
  </DkWorkPage>
</template>
