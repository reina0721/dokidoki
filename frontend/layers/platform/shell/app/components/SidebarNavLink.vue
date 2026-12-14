<script setup lang="ts">
import type { NavContribution } from '@dokidoki/contracts'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkNavItem } from '@dokidoki/ui'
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
