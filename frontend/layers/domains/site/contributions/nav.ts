import type { NavContribution } from '@dokidoki/contracts'

export const siteNavContributions: readonly NavContribution[] = [
  {
    id: 'site.operations',
    group: 'operations',
    labelKey: 'site.nav.operations',
    icon: 'globe',
    to: '/site/operations',
    order: 10,
    permissions: {
      anyOf: ['admin.operations.manage', 'admin.support.manage'],
    },
  },
  {
    id: 'site.runtime-config',
    group: 'system',
    labelKey: 'site.nav.runtimeConfig',
    icon: 'sliders',
    to: '/site/runtime-config',
    order: 10,
    permissions: {
      anyOf: ['admin.runtimeconfig.read', 'admin.runtimeconfig.write'],
    },
  },
  {
    id: 'site.storage-topology',
    group: 'system',
    labelKey: 'site.nav.storageTopology',
    icon: 'database',
    to: '/site/storage-topology',
    order: 20,
    permissions: {
      anyOf: ['admin.runtimeconfig.read', 'admin.runtimeconfig.write'],
    },
  },
  {
    id: 'site.feature-flags',
    group: 'system',
    labelKey: 'site.nav.featureFlags',
    icon: 'flag',
    to: '/site/feature-flags',
    order: 30,
    permissions: {
      anyOf: ['admin.featureflags.read', 'admin.featureflags.write'],
    },
  },
  {
    id: 'site.system-update',
    group: 'system',
    labelKey: 'site.nav.systemUpdate',
    icon: 'package',
    to: '/site/system-update',
    order: 40,
    permissions: {
      anyOf: ['admin.system_update.read', 'admin.system_update.manage'],
      requiresHighSec: true,
    },
  },
  {
    id: 'site.audit-logs',
    group: 'system',
    labelKey: 'site.nav.auditLogs',
    icon: 'shield-check',
    to: '/site/audit-logs',
    order: 50,
    permissions: {
      allOf: ['admin.audit.read'],
      requiresHighSec: true,
    },
  },
  {
    id: 'site.secrets',
    group: 'system',
    labelKey: 'site.nav.secrets',
    icon: 'key-round',
    to: '/site/secrets',
    order: 60,
    permissions: {
      allOf: ['admin.secrets.read'],
      requiresHighSec: true,
    },
  },
]
