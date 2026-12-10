<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkWorkPage, DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CommunityAchievementsTab from '../../components/CommunityAchievementsTab.vue'
import CommunityCampaignsTab from '../../components/CommunityCampaignsTab.vue'
import CommunityEconomyTab from '../../components/CommunityEconomyTab.vue'
import CommunityQuizzesTab from '../../components/CommunityQuizzesTab.vue'
import CommunityTasksTab from '../../components/CommunityTasksTab.vue'
import CommunityVanityTab from '../../components/CommunityVanityTab.vue'

const { t } = useConsoleI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['quizzes', 'tasks', 'economy', 'vanity', 'achievements', 'campaigns'])

function readTab(): string {
  const raw = route.query.tab
  const val = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  return VALID_TABS.has(val) ? val : 'quizzes'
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
  { id: 'quizzes', label: t('community.culture.tabs.quizzes'), icon: 'list-checks' },
  { id: 'tasks', label: t('community.culture.tabs.tasks'), icon: 'check-circle' },
  { id: 'economy', label: t('community.culture.tabs.economy'), icon: 'coins' },
  { id: 'vanity', label: t('community.culture.tabs.vanity'), icon: 'key-round' },
  { id: 'achievements', label: t('community.culture.tabs.achievements'), icon: 'award' },
  { id: 'campaigns', label: t('community.culture.tabs.campaigns'), icon: 'sparkles' },
])
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.culture.title')" :description="t('community.culture.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunityQuizzesTab v-if="activeTab === 'quizzes'" />
    <CommunityTasksTab v-else-if="activeTab === 'tasks'" />
    <CommunityEconomyTab v-else-if="activeTab === 'economy'" />
    <CommunityVanityTab v-else-if="activeTab === 'vanity'" />
    <CommunityAchievementsTab v-else-if="activeTab === 'achievements'" />
    <CommunityCampaignsTab v-else />
  </DkWorkPage>
</template>
