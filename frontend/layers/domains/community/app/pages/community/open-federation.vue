<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkWorkPage, DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CommunityBotsFeedsTab from '../../components/CommunityBotsFeedsTab.vue'
import CommunityFederationTab from '../../components/CommunityFederationTab.vue'

const { t } = useConsoleI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['bots-feeds', 'federation'])

function readTab(): string {
  const raw = route.query.tab
  const val = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  return VALID_TABS.has(val) ? val : 'bots-feeds'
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
  { id: 'bots-feeds', label: t('community.openFederation.tabs.botsFeeds'), icon: 'bot' },
  { id: 'federation', label: t('community.openFederation.tabs.federation'), icon: 'globe' },
])
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.openFederation.title')" :description="t('community.openFederation.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunityBotsFeedsTab v-if="activeTab === 'bots-feeds'" />
    <CommunityFederationTab v-else />
  </DkWorkPage>
</template>
