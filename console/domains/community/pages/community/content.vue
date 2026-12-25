<script setup lang="ts">
import { useConsoleI18n } from '~/platform/i18n'
import { DkStageTransition, DkTabs, DkWorkPage, type DkTabItem } from '~/ui'
import { computed } from 'vue'
import { usePermittedTabs } from '~/platform/shell'
import CommunityArticlesTab from '../../components/CommunityArticlesTab.vue'
import CommunityCocreateTab from '../../components/CommunityCocreateTab.vue'
import CommunityMomentsTab from '../../components/CommunityMomentsTab.vue'
import CommunityQaAnswersTab from '../../components/CommunityQaAnswersTab.vue'
import CommunityVisualWorksTab from '../../components/CommunityVisualWorksTab.vue'
import CommunityWikiTab from '../../components/CommunityWikiTab.vue'

const { t } = useConsoleI18n()
const { activeTab, allowed } = usePermittedTabs({
  'moments': ['admin.moments.moderate'],
  'articles': ['admin.articles.moderate'],
  'visual-works': ['admin.visualworks.moderate'],
  'qa': ['admin.qa.moderate'],
  'wiki': ['admin.wiki.moderate'],
  'cocreate': ['admin.moderation.cases.review'],
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'moments', label: t('community.content.tabs.moments'), icon: 'message-square' },
  { id: 'articles', label: t('community.content.tabs.articles'), icon: 'file-text' },
  { id: 'visual-works', label: t('community.content.tabs.visualWorks'), icon: 'image' },
  { id: 'qa', label: t('community.content.tabs.qa'), icon: 'info' },
  { id: 'wiki', label: t('community.content.tabs.wiki'), icon: 'book-open' },
  { id: 'cocreate', label: t('community.content.tabs.cocreate'), icon: 'layers' },
].filter(tab => allowed(tab.id)))
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.content.title')" :description="t('community.content.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" :label="t('community.content.title')" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(tab => tab.id)">
      <CommunityMomentsTab v-if="activeTab === 'moments'" />
      <CommunityArticlesTab v-else-if="activeTab === 'articles'" />
      <CommunityVisualWorksTab v-else-if="activeTab === 'visual-works'" />
      <CommunityQaAnswersTab v-else-if="activeTab === 'qa'" />
      <CommunityWikiTab v-else-if="activeTab === 'wiki'" />
      <CommunityCocreateTab v-else-if="activeTab === 'cocreate'" />
    </DkStageTransition>
  </DkWorkPage>
</template>
