<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkStageTransition, DkTabs, DkWorkPage, type DkTabItem } from '@dokidoki/ui'
import { computed } from 'vue'
import { usePermittedTabs } from '@dokidoki/platform-shell'
import CommunityAchievementsTab from '../../components/CommunityAchievementsTab.vue'
import CommunityCampaignsTab from '../../components/CommunityCampaignsTab.vue'
import CommunityEconomyTab from '../../components/CommunityEconomyTab.vue'
import CommunityQuizzesTab from '../../components/CommunityQuizzesTab.vue'
import CommunityTasksTab from '../../components/CommunityTasksTab.vue'
import CommunityVanityTab from '../../components/CommunityVanityTab.vue'

const { t } = useConsoleI18n()
const { activeTab, allowed } = usePermittedTabs({
  'quizzes': ['admin.growth.manage'],
  'tasks': ['admin.growth.manage'],
  'economy': ['admin.growth.manage', 'admin.users.write'],
  'vanity': ['admin.vanity.manage'],
  'achievements': ['admin.playgrounds.manage'],
  'campaigns': ['admin.playgrounds.manage'],
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'quizzes', label: t('community.culture.tabs.quizzes'), icon: 'list-checks' },
  { id: 'tasks', label: t('community.culture.tabs.tasks'), icon: 'check-circle' },
  { id: 'economy', label: t('community.culture.tabs.economy'), icon: 'coins' },
  { id: 'vanity', label: t('community.culture.tabs.vanity'), icon: 'key-round' },
  { id: 'achievements', label: t('community.culture.tabs.achievements'), icon: 'award' },
  { id: 'campaigns', label: t('community.culture.tabs.campaigns'), icon: 'sparkles' },
].filter(tab => allowed(tab.id)))
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.culture.title')" :description="t('community.culture.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" :label="t('community.culture.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(tab => tab.id)">
      <CommunityQuizzesTab v-if="activeTab === 'quizzes'" />
      <CommunityTasksTab v-else-if="activeTab === 'tasks'" />
      <CommunityEconomyTab v-else-if="activeTab === 'economy'" />
      <CommunityVanityTab v-else-if="activeTab === 'vanity'" />
      <CommunityAchievementsTab v-else-if="activeTab === 'achievements'" />
      <CommunityCampaignsTab v-else-if="activeTab === 'campaigns'" />
    </DkStageTransition>
  </DkWorkPage>
</template>
