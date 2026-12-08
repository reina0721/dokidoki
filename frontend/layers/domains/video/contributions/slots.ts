import type { SlotContribution } from '@dokidoki/contracts'

export const videoSlotContributions: readonly SlotContribution<'identity.user-detail.tabs@1'>[] = [
  {
    id: 'video.user-detail.uploads',
    pointId: 'identity.user-detail.tabs@1',
    order: 10,
    titleKey: 'video.slot.userUploadsTitle',
    when: ctx => typeof ctx.uid === 'number' && Number.isInteger(ctx.uid) && ctx.uid > 0,
    component: () => import('../app/components/VideoUserUploadsTab.vue'),
  },
]
