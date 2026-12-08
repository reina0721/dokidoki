import type { CommandContribution } from '@dokidoki/contracts'

export const moderationCommandContributions: readonly CommandContribution[] = [
  {
    id: 'cmd.moderation.workbench',
    titleKey: 'moderation.cmd.openWorkbench',
    subtitleKey: 'moderation.nav.workbench',
    keywords: ['moderation', 'workbench', 'cases', 'review', 'qa', 'queue', '审核', '工单', '质检'],
    icon: 'shield-check',
    to: '/moderation/workbench',
    permissions: {
      anyOf: ['admin.moderation.cases.review', 'admin.moderation.qa.manage'],
    },
  },
  {
    id: 'cmd.moderation.sensitiveWords',
    titleKey: 'moderation.cmd.openSensitiveWords',
    subtitleKey: 'moderation.nav.sensitiveWords',
    keywords: ['sensitive', 'words', 'filter', 'lexicon', 'sandbox', '敏感词', '违禁词'],
    icon: 'filter',
    to: '/moderation/sensitive-words',
    permissions: {
      anyOf: ['admin.moderation.words.manage'],
    },
  },
  {
    id: 'cmd.moderation.appealsJury',
    titleKey: 'moderation.cmd.openAppealsJury',
    subtitleKey: 'moderation.nav.appealsJury',
    keywords: ['appeals', 'jury', 'credit', 'restriction', 'governance', '申诉', '风纪', '信用分', '封禁'],
    icon: 'scale',
    to: '/moderation/appeals-jury',
    permissions: {
      anyOf: [
        'admin.moderation.appeals.review',
        'admin.moderation.users.restrict',
        'admin.moderation.cases.review',
      ],
    },
  },
  {
    id: 'cmd.moderation.riskControl',
    titleKey: 'moderation.cmd.openRiskControl',
    subtitleKey: 'moderation.nav.riskControl',
    keywords: ['risk', 'fraud', 'quarantine', 'rollback', 'bot', '风控', '反作弊', '隔离'],
    icon: 'shield-alert',
    to: '/moderation/risk-control',
    permissions: {
      anyOf: ['admin.risk.read', 'admin.risk.manage'],
    },
  },
  {
    id: 'cmd.moderation.copyright',
    titleKey: 'moderation.cmd.openCopyright',
    subtitleKey: 'moderation.nav.copyright',
    keywords: ['copyright', 'dmca', 'takedown', 'source', 'replacement', 'studio', '版权', '换源'],
    icon: 'file-text',
    to: '/moderation/copyright',
    permissions: {
      anyOf: ['admin.copyright.moderate', 'admin.videos.moderate'],
    },
  },
]
