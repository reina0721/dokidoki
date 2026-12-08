import type { NavContribution } from '@dokidoki/contracts'

export const communityNavContributions: readonly NavContribution[] = [
  {
    id: 'community.content',
    group: 'community',
    labelKey: 'community.nav.content',
    icon: 'file-text',
    to: '/community/content',
    order: 10,
    permissions: {
      anyOf: [
        'admin.moments.moderate',
        'admin.articles.moderate',
        'admin.visualworks.moderate',
        'admin.qa.moderate',
        'admin.wiki.moderate',
      ],
    },
  },
  {
    id: 'community.structure',
    group: 'community',
    labelKey: 'community.nav.structure',
    icon: 'layers',
    to: '/community/structure',
    order: 20,
    permissions: {
      anyOf: [
        'admin.partitions.write',
        'admin.discovery.curate',
        'admin.feed_groups.write',
        'admin.circles.moderate',
        'admin.topics.manage',
      ],
    },
  },
  {
    id: 'community.searchOps',
    group: 'community',
    labelKey: 'community.nav.searchOps',
    icon: 'search',
    to: '/community/search-ops',
    order: 30,
    permissions: {
      anyOf: [
        'admin.search.manage',
        'admin.translation.manage',
        'admin.notifications.send',
      ],
    },
  },
  {
    id: 'community.culture',
    group: 'community',
    labelKey: 'community.nav.culture',
    icon: 'sparkles',
    to: '/community/culture',
    order: 40,
    permissions: {
      anyOf: [
        'admin.growth.manage',
        'admin.users.write',
        'admin.vanity.manage',
        'admin.playgrounds.manage',
      ],
    },
  },
  {
    id: 'community.openFederation',
    group: 'community',
    labelKey: 'community.nav.openFederation',
    icon: 'globe',
    to: '/community/open-federation',
    order: 50,
    permissions: {
      anyOf: [
        'admin.openplatform.manage',
        'admin.federation.manage',
      ],
    },
  },
]
