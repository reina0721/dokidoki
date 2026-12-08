import type { DashboardWidgetContribution } from '@dokidoki/contracts'

export const videoWidgetContributions: readonly DashboardWidgetContribution[] = [
  {
    id: 'video.kpi.pending',
    slot: 'overview.kpi.cards@1',
    order: 60,
    permissions: {
      allOf: ['admin.videos.moderate'],
    },
    component: () => import('../app/components/VideoPendingKpiCard.vue'),
  },
]
