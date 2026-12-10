<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkWorkPage, DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CommunityCirclesTab from '../../components/CommunityCirclesTab.vue'
import CommunityDiscoveryTab from '../../components/CommunityDiscoveryTab.vue'
import CommunityFeedGroupsTab from '../../components/CommunityFeedGroupsTab.vue'
import CommunityTopicsHostsTab from '../../components/CommunityTopicsHostsTab.vue'

const { t } = useConsoleI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['discovery', 'feed-groups', 'circles', 'topics'])

function readTab(): string {
  const raw = route.query.tab
  const val = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  return VALID_TABS.has(val) ? val : 'discovery'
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
  { id: 'discovery', label: t('community.structure.tabs.discovery'), icon: 'layers' },
  { id: 'feed-groups', label: t('community.structure.tabs.feedGroups'), icon: 'folder' },
  { id: 'circles', label: t('community.structure.tabs.circles'), icon: 'circle-dot' },
  { id: 'topics', label: t('community.structure.tabs.topics'), icon: 'tag' },
])
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.structure.title')" :description="t('community.structure.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunityDiscoveryTab v-if="activeTab === 'discovery'" />
    <CommunityFeedGroupsTab v-else-if="activeTab === 'feed-groups'" />
    <CommunityCirclesTab v-else-if="activeTab === 'circles'" />
    <CommunityTopicsHostsTab v-else />
  </DkWorkPage>
</template>
