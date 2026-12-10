<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkWorkPage, DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CommunityArticlesTab from '../../components/CommunityArticlesTab.vue'
import CommunityMomentsTab from '../../components/CommunityMomentsTab.vue'
import CommunityQaAnswersTab from '../../components/CommunityQaAnswersTab.vue'
import CommunityVisualWorksTab from '../../components/CommunityVisualWorksTab.vue'
import CommunityWikiTab from '../../components/CommunityWikiTab.vue'

const { t } = useConsoleI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['moments', 'articles', 'visual-works', 'qa', 'wiki'])

function readTab(): string {
  const raw = route.query.tab
  const val = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  return VALID_TABS.has(val) ? val : 'moments'
}

const activeTab = ref(readTab())

watch(
  () => route.query.tab,
  () => {
    const next = readTab()
    if (next !== activeTab.value) activeTab.value = next
  },
)

watch(activeTab, (tab) => {
  if (route.query.tab !== tab) {
    void router.replace({ query: { ...route.query, tab } })
  }
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'moments', label: t('community.content.tabs.moments'), icon: 'message-square' },
  { id: 'articles', label: t('community.content.tabs.articles'), icon: 'file-text' },
  { id: 'visual-works', label: t('community.content.tabs.visualWorks'), icon: 'image' },
  { id: 'qa', label: t('community.content.tabs.qa'), icon: 'info' },
  { id: 'wiki', label: t('community.content.tabs.wiki'), icon: 'book-open' },
])
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.content.title')" :description="t('community.content.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunityMomentsTab v-if="activeTab === 'moments'" />
    <CommunityArticlesTab v-else-if="activeTab === 'articles'" />
    <CommunityVisualWorksTab v-else-if="activeTab === 'visual-works'" />
    <CommunityQaAnswersTab v-else-if="activeTab === 'qa'" />
    <CommunityWikiTab v-else />
  </DkWorkPage>
</template>
