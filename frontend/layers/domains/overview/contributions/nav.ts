import { biRead } from '../access.ts'
import type { NavContribution } from '@dokidoki/contracts'

export const overviewNavContributions: readonly NavContribution[] = [
  {
    id: 'overview.dashboard',
    group: 'workspace',
    labelKey: 'overview.nav.dashboard',
    icon: 'dashboard',
    to: '/',
    order: 10,
  },
  {
    id: 'overview.analytics',
    group: 'workspace',
    labelKey: 'overview.nav.analytics',
    icon: 'trending-up',
    to: '/overview/analytics',
    permissions: biRead,
    order: 20,
  },
]
