<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkTabs, type DkTabItem } from '@dokidoki/ui'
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
  <div class="dk-community-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('community.structure.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('community.structure.subtitle') }}</p>
      </div>
    </header>

    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunityDiscoveryTab v-if="activeTab === 'discovery'" />
    <CommunityFeedGroupsTab v-else-if="activeTab === 'feed-groups'" />
    <CommunityCirclesTab v-else-if="activeTab === 'circles'" />
    <CommunityTopicsHostsTab v-else />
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
