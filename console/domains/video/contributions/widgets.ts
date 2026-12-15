import type { DashboardWidgetContribution } from '~/sdk'

export const videoWidgetContributions: readonly DashboardWidgetContribution[] = [
  {
    id: 'video.kpi.pending',
    slot: 'overview.kpi.cards@1',
    order: 60,
    permissions: {
      allOf: ['admin.videos.moderate'],
    },
    component: () => import('../components/VideoPendingKpiCard.vue'),
  },
]
