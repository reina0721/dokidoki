<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkWorkPage, DkStageTransition, DkTabs, type DkTabItem } from '@dokidoki/ui'
import { computed, watch } from 'vue'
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

const { has } = usePermission()
function allowed(id: string) {
  return has(id === 'tickets' ? 'admin.support.manage' : 'admin.operations.manage')
}

const tabs = computed<DkTabItem[]>(() => [
  { id: 'placements', label: t('site.ops.tabs.placements'), icon: 'image' },
  { id: 'docs', label: t('site.ops.tabs.docs'), icon: 'book-open' },
  { id: 'contests', label: t('site.ops.tabs.contests'), icon: 'award' },
  { id: 'tickets', label: t('site.ops.tabs.tickets'), icon: 'ticket' },
  { id: 'status', label: t('site.ops.tabs.status'), icon: 'activity' },
  { id: 'cli-runbook', label: t('site.ops.tabs.cliRunbook'), icon: 'terminal' },
].filter(item => allowed(item.id)))

const activeTab = computed({
  get() {
    const requested = route.query.tab
    return tabs.value.find(tab => tab.id === requested)?.id ?? tabs.value[0]?.id ?? ''
  },
  set(tab: string) {
    if (allowed(tab)) void router.replace({ query: { ...route.query, tab } })
  },
})
watch([() => route.query.tab, activeTab], ([requested, available]) => {
  if (requested && available && requested !== available) {
    void router.replace({ query: { ...route.query, tab: available } })
  }
}, { immediate: true })
</script>

<template>
  <DkWorkPage class="dk-site-page" :title="t('site.ops.title')" :description="t('site.ops.subtitle')">
    <DkTabs v-model="activeTab" :items="tabs" />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <SiteOpsPlacementsTab v-if="activeTab === 'placements'" />
      <SiteOpsDocsTab v-else-if="activeTab === 'docs'" />
      <SiteOpsContestsTab v-else-if="activeTab === 'contests'" />
      <SiteOpsTicketsTab v-else-if="activeTab === 'tickets'" />
      <SiteOpsStatusTab v-else-if="activeTab === 'status'" />
      <SiteOpsCliRunbookTab v-else-if="activeTab === 'cli-runbook'" />
    </DkStageTransition>
  </DkWorkPage>
</template>
