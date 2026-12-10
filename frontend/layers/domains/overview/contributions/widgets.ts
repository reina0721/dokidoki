import { biRead } from '../access.ts'
import type { DashboardWidgetContribution } from '@dokidoki/contracts'

export const overviewWidgetContributions: readonly DashboardWidgetContribution[] = [
  {
    id: 'overview.kpi.dau',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 10,
    component: () => import('../app/components/OverviewDauCard.vue'),
  },
  {
    id: 'overview.kpi.mau',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 20,
    component: () => import('../app/components/OverviewMauCard.vue'),
  },
  {
    id: 'overview.kpi.new-users',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 30,
    component: () => import('../app/components/OverviewNewUsersCard.vue'),
  },
  {
    id: 'overview.kpi.stickiness',
    slot: 'overview.kpi.cards@1',
    permissions: biRead,
    order: 40,
    component: () => import('../app/components/OverviewStickinessCard.vue'),
  },
]
