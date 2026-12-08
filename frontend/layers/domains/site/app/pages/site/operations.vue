<script setup lang="ts">
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import SiteOpsCliRunbookTab from '../../components/SiteOpsCliRunbookTab.vue'
import SiteOpsContestsTab from '../../components/SiteOpsContestsTab.vue'
import SiteOpsDocsTab from '../../components/SiteOpsDocsTab.vue'
import SiteOpsPlacementsTab from '../../components/SiteOpsPlacementsTab.vue'
import SiteOpsStatusTab from '../../components/SiteOpsStatusTab.vue'
import SiteOpsTicketsTab from '../../components/SiteOpsTicketsTab.vue'

const { t } = useConsoleI18n()
const route = useRoute()
const router = useRouter()

const VALID_TABS = new Set(['placements', 'docs', 'contests', 'tickets', 'status', 'cli-runbook'])

function readTabFromQuery(): string {
  const raw = route.query.tab
  const val = Array.isArray(raw) ? String(raw[0] ?? '') : String(raw ?? '')
  return VALID_TABS.has(val) ? val : 'placements'
}

const activeTab = ref(readTabFromQuery())

watch(
  () => route.query.tab,
  () => {
    const next = readTabFromQuery()
    if (next !== activeTab.value) activeTab.value = next
  },
)

watch(activeTab, (tab) => {
  if (route.query.tab !== tab) {
    void router.replace({ query: { ...route.query, tab } })
  }
})

const tabs = computed<DkTabItem[]>(() => [
  { id: 'placements', label: t('site.ops.tabs.placements'), icon: 'image' },
  { id: 'docs', label: t('site.ops.tabs.docs'), icon: 'book-open' },
  { id: 'contests', label: t('site.ops.tabs.contests'), icon: 'award' },
  { id: 'tickets', label: t('site.ops.tabs.tickets'), icon: 'ticket' },
  { id: 'status', label: t('site.ops.tabs.status'), icon: 'activity' },
  { id: 'cli-runbook', label: t('site.ops.tabs.cliRunbook'), icon: 'terminal' },
])
</script>

<template>
  <div class="dk-site-page">
    <header class="dk-page-header">
      <div>
        <h1 class="dk-page-title">{{ t('site.ops.title') }}</h1>
        <p class="dk-page-subtitle">{{ t('site.ops.subtitle') }}</p>
      </div>
    </header>

    <DkTabs v-model="activeTab" :items="tabs" />

    <SiteOpsPlacementsTab v-if="activeTab === 'placements'" />
    <SiteOpsDocsTab v-else-if="activeTab === 'docs'" />
    <SiteOpsContestsTab v-else-if="activeTab === 'contests'" />
    <SiteOpsTicketsTab v-else-if="activeTab === 'tickets'" />
    <SiteOpsStatusTab v-else-if="activeTab === 'status'" />
    <SiteOpsCliRunbookTab v-else />
  </div>
</template>

<style scoped>
.dk-site-page {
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
