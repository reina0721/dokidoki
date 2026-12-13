<script setup lang="ts">
import type { UserDetailSlotContext } from '@dokidoki/contracts'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { DkEmptyState, DkStageTransition } from '@dokidoki/ui'
import { computed } from 'vue'
import UserGovernancePanel from './UserGovernancePanel.vue'

const props = defineProps<{
  slotContext?: Partial<UserDetailSlotContext>
  contributionId?: string
}>()

const { t } = useConsoleI18n()

const resolvedUid = computed(() => {
  const raw = props.slotContext?.uid
  return typeof raw === 'number' && Number.isSafeInteger(raw) && raw > 0 ? raw : 0
})

const resolvedAccountId = computed(() =>
  typeof props.slotContext?.accountId === 'string' ? props.slotContext.accountId : undefined,
)
</script>

<template>
  <div class="dk-mod-user-tab">
    <DkStageTransition
      v-if="resolvedUid > 0"
      :stage-key="`${resolvedUid}/${resolvedAccountId ?? ''}`"
      layout="block"
    >
      <UserGovernancePanel
        :uid="resolvedUid"
        :account-id="resolvedAccountId"
        compact
      />
    </DkStageTransition>
    <DkEmptyState
      v-else
      icon="user"
      :title="t('moderation.slot.missingUidTitle')"
      :description="t('moderation.slot.missingUidDesc')"
    />
  </div>
</template>

<style scoped>
.dk-mod-user-tab {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
</style>
