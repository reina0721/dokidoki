<script setup lang="ts">
import type { NavContribution } from '~/sdk'
import { useConsoleI18n } from '~/platform/i18n'
import { DkNavItem } from '~/ui'
import { useRouter } from 'vue-router'

defineProps<{ item: NavContribution; current: boolean; compact?: boolean }>()
const { t } = useConsoleI18n()
const router = useRouter()
</script>

<template>
  <DkNavItem
    tone="sidebar"
    :href="router.resolve(item.to).href"
    :label="t(item.labelKey)"
    :icon="item.icon"
    :trailing-icon="item.permissions?.requiresHighSec ? 'lock' : undefined"
    :current="current"
    :compact="compact"
    @navigate="() => router.push(item.to)"
  />
</template>
