import { biRead } from '../access.ts'
import type { CommandContribution } from '@dokidoki/contracts'

export const overviewCommandContributions: readonly CommandContribution[] = [
  {
    id: 'cmd.overview.dashboard',
    titleKey: 'overview.cmd.openDashboard',
    subtitleKey: 'overview.nav.dashboard',
    keywords: ['home', 'overview', 'health', 'dashboard', '总览'],
    icon: 'dashboard',
    to: '/',
  },
  {
    id: 'cmd.overview.analytics',
    titleKey: 'overview.cmd.openAnalytics',
    subtitleKey: 'overview.nav.analytics',
    keywords: ['bi', 'analytics', 'retention', 'dau', 'mau', 'rollup', '报表'],
    icon: 'trending-up',
    to: '/overview/analytics',
    permissions: biRead,
  },
]
