import type { NavContribution } from '@dokidoki/contracts'

export const moderationNavContributions: readonly NavContribution[] = [
  {
    id: 'moderation.workbench',
    group: 'content',
    labelKey: 'moderation.nav.workbench',
    icon: 'shield-check',
    to: '/moderation/workbench',
    order: 40,
    permissions: {
      anyOf: ['admin.moderation.cases.review', 'admin.moderation.qa.manage'],
    },
  },
  {
    id: 'moderation.sensitive-words',
    group: 'content',
    labelKey: 'moderation.nav.sensitiveWords',
    icon: 'filter',
    to: '/moderation/sensitive-words',
    order: 45,
    permissions: {
      anyOf: ['admin.moderation.words.manage'],
    },
  },
  {
    id: 'moderation.appeals-jury',
    group: 'content',
    labelKey: 'moderation.nav.appealsJury',
    icon: 'scale',
    to: '/moderation/appeals-jury',
    order: 50,
    permissions: {
      anyOf: [
        'admin.moderation.appeals.review',
        'admin.moderation.users.restrict',
        'admin.moderation.cases.review',
      ],
    },
  },
  {
    id: 'moderation.risk-control',
    group: 'content',
    labelKey: 'moderation.nav.riskControl',
    icon: 'shield-alert',
    to: '/moderation/risk-control',
    order: 55,
    permissions: {
      anyOf: ['admin.risk.read', 'admin.risk.manage'],
    },
  },
  {
    id: 'moderation.copyright',
    group: 'content',
    labelKey: 'moderation.nav.copyright',
    icon: 'file-text',
    to: '/moderation/copyright',
    order: 60,
    permissions: {
      anyOf: ['admin.copyright.moderate', 'admin.videos.moderate'],
    },
  },
]
