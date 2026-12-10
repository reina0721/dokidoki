<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkWorkPage, DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import CommunityBroadcastsTab from '../../components/CommunityBroadcastsTab.vue'
import CommunitySearchOpsTab from '../../components/CommunitySearchOpsTab.vue'
import CommunityTranslationTab from '../../components/CommunityTranslationTab.vue'

const { t } = useConsoleI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['search', 'translation', 'broadcasts'])

function readTab(): string {
  const raw = route.query.tab
  const val = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  return VALID_TABS.has(val) ? val : 'search'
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
  { id: 'search', label: t('community.searchOps.tabs.search'), icon: 'search' },
  { id: 'translation', label: t('community.searchOps.tabs.translation'), icon: 'globe' },
  { id: 'broadcasts', label: t('community.searchOps.tabs.broadcasts'), icon: 'bell' },
])
</script>

<template>
  <DkWorkPage class="dk-community-page" :title="t('community.searchOps.title')" :description="t('community.searchOps.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" />

    <CommunitySearchOpsTab v-if="activeTab === 'search'" />
    <CommunityTranslationTab v-else-if="activeTab === 'translation'" />
    <CommunityBroadcastsTab v-else />
  </DkWorkPage>
</template>
