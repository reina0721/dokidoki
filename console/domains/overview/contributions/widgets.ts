import type { DashboardWidgetContribution } from '~/sdk'

const biRead = { allOf: ['admin.bi.read'] } as const

export const overviewWidgetContributions: readonly DashboardWidgetContribution[] = [
  {
    id: 'overview.kpi.dau',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 10,
    component: () => import('../components/OverviewDauCard.vue'),
  },
  {
    id: 'overview.kpi.mau',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 20,
    component: () => import('../components/OverviewMauCard.vue'),
  },
  {
    id: 'overview.kpi.new-users',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 30,
    component: () => import('../components/OverviewNewUsersCard.vue'),
  },
  {
    id: 'overview.kpi.stickiness',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 40,
    component: () => import('../components/OverviewStickinessCard.vue'),
  },
]
