import type { DashboardWidgetContribution } from '~/sdk'

export const moderationWidgetContributions: readonly DashboardWidgetContribution[] = [
  {
    id: 'moderation.kpi.pending-cases',
    slot: 'overview.kpi.cards@1',
    order: 50,
    permissions: {
      anyOf: ['admin.moderation.cases.review'],
    },
    component: () => import('../components/ModerationPendingKpiCard.vue'),
  },
]
