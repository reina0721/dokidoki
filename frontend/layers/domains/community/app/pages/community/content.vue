<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkTabs, type DkTabItem } from '@dokidoki/ui'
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
  <div class="dk-community-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('community.content.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('community.content.subtitle') }}</p>
      </div>
    </header>

    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunityMomentsTab v-if="activeTab === 'moments'" />
    <CommunityArticlesTab v-else-if="activeTab === 'articles'" />
    <CommunityVisualWorksTab v-else-if="activeTab === 'visual-works'" />
    <CommunityQaAnswersTab v-else-if="activeTab === 'qa'" />
    <CommunityWikiTab v-else />
  </div>
</template>

<style scoped>
.dk-community-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.dk-page-header {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.dk-page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.dk-page-subtitle {
  margin: 4px 0 0;
  font-size: 13px;
  color: var(--md-sys-color-on-surface-variant);
}
</style>
