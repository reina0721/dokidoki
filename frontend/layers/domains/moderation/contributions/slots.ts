import type { SlotContribution } from '@dokidoki/contracts'

export const moderationSlotContributions: readonly SlotContribution[] = [
  {
    id: 'moderation.identity.user-governance',
    pointId: 'identity.user-detail.tabs@1',
    order: 20,
    titleKey: 'moderation.slot.userGovernanceTitle',
    permissions: {
      anyOf: ['admin.moderation.users.restrict'],
    },
    when: (context) => {
      const uid = context.uid
      return typeof uid === 'number' && Number.isFinite(uid) && uid > 0
    },
    component: () => import('../app/components/ModerationUserTab.vue'),
  },
]
