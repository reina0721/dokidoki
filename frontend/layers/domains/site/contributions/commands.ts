import type { CommandContribution } from '@dokidoki/contracts'

export const siteCommandContributions: readonly CommandContribution[] = [
  {
    id: 'cmd.site.runtime-config',
    titleKey: 'site.cmd.openRuntimeConfig',
    subtitleKey: 'site.nav.runtimeConfig',
    keywords: ['config', 'runtime', 'namespace', 'reload', 'rollback', '配置', '运行时'],
    icon: 'sliders',
    to: '/site/runtime-config',
    permissions: {
      anyOf: ['admin.runtimeconfig.read', 'admin.runtimeconfig.write'],
    },
  },
  {
    id: 'cmd.site.storage-topology',
    titleKey: 'site.cmd.openStorageTopology',
    subtitleKey: 'site.nav.storageTopology',
    keywords: ['storage', 'topology', 'sqlite', 'postgres', 'mongo', 's3', 'redis', 'migration', '存储', '拓扑', '迁移'],
    icon: 'database',
    to: '/site/storage-topology',
    permissions: {
      anyOf: ['admin.runtimeconfig.read', 'admin.runtimeconfig.write'],
    },
  },
  {
    id: 'cmd.site.feature-flags',
    titleKey: 'site.cmd.openFeatureFlags',
    subtitleKey: 'site.nav.featureFlags',
    keywords: ['feature', 'flags', 'kill-switch', 'rollout', '开关', '灰度'],
    icon: 'flag',
    to: '/site/feature-flags',
    permissions: {
      anyOf: ['admin.featureflags.read', 'admin.featureflags.write'],
    },
  },
  {
    id: 'cmd.site.audit-logs',
    titleKey: 'site.cmd.openAuditLogs',
    subtitleKey: 'site.nav.auditLogs',
    keywords: ['audit', 'logs', 'export', 'sha256', 'compliance', '审计', '日志'],
    icon: 'shield-check',
    to: '/site/audit-logs',
    permissions: {
      allOf: ['admin.audit.read'],
      requiresHighSec: true,
    },
  },
  {
    id: 'cmd.site.system-update',
    titleKey: 'site.cmd.openSystemUpdate',
    subtitleKey: 'site.nav.systemUpdate',
    keywords: ['update', 'release', 'upgrade', 'rollback', 'feed', 'stage', 'apply', '更新', '升级'],
    icon: 'package',
    to: '/site/system-update',
    permissions: {
      anyOf: ['admin.system_update.read', 'admin.system_update.manage'],
      requiresHighSec: true,
    },
  },
  {
    id: 'cmd.site.secrets',
    titleKey: 'site.cmd.openSecrets',
    subtitleKey: 'site.nav.secrets',
    keywords: ['secrets', 'vault', 'credentials', 'bearer', '密钥', '机密'],
    icon: 'key-round',
    to: '/site/secrets',
    permissions: {
      allOf: ['admin.secrets.read'],
      requiresHighSec: true,
    },
  },
  {
    id: 'cmd.site.operations',
    titleKey: 'site.cmd.openOperations',
    subtitleKey: 'site.nav.operations',
    keywords: ['operations', 'placements', 'docs', 'contests', 'tickets', 'incidents', 'status', '运营', '工单', '活动', '公告'],
    icon: 'globe',
    to: '/site/operations',
    permissions: {
      anyOf: ['admin.operations.manage', 'admin.support.manage'],
    },
  },
]
