import type { DashboardWidgetContribution } from '@dokidoki/contracts'

export const siteWidgetContributions: readonly DashboardWidgetContribution[] = [
  {
    id: 'site.health.topology',
    slot: 'overview.health.probes@1',
    order: 40,
    permissions: {
      anyOf: ['admin.runtimeconfig.read', 'admin.runtimeconfig.write'],
    },
    component: () => import('../app/components/SiteTopologyProbeRow.vue'),
  },
]
