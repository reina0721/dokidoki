import type { CommandContribution } from '@dokidoki/contracts'

export const communityCommandContributions: readonly CommandContribution[] = [
  {
    id: 'cmd.community.content',
    titleKey: 'community.cmd.openContent',
    subtitleKey: 'community.nav.content',
    keywords: [
      'community', 'moments', 'articles', 'visual-works', 'qa', 'answers', 'wiki', 'proposals',
      '动态', '专栏', '插画', '漫画', '问答', '百科', '审核',
    ],
    icon: 'file-text',
    to: '/community/content',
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
    id: 'cmd.community.structure',
    titleKey: 'community.cmd.openStructure',
    subtitleKey: 'community.nav.structure',
    keywords: [
      'discovery', 'partitions', 'weekly-picks', 'feed-groups', 'circles', 'topics', 'hosts',
      '分区', '每周必看', '关注分组', '圈子', '话题', '主持人',
    ],
    icon: 'layers',
    to: '/community/structure',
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
    id: 'cmd.community.searchOps',
    titleKey: 'community.cmd.openSearchOps',
    subtitleKey: 'community.nav.searchOps',
    keywords: [
      'search', 'synonyms', 'hot-terms', 'schema', 'translation', 'cache', 'notifications', 'broadcast',
      '搜索', '同义词', '热搜', '翻译缓存', '系统广播', '通知',
    ],
    icon: 'search',
    to: '/community/search-ops',
    permissions: {
      anyOf: [
        'admin.search.manage',
        'admin.translation.manage',
        'admin.notifications.send',
      ],
    },
  },
  {
    id: 'cmd.community.culture',
    titleKey: 'community.cmd.openCulture',
    subtitleKey: 'community.nav.culture',
    keywords: [
      'growth', 'quizzes', 'tasks', 'exp', 'coins', 'annual-reports', 'vanity', 'vault', 'vouchers',
      'achievements', 'airdrops', 'festival-themes',
      '成长', '题库', '任务', '经验', '硬币', '年度报告', '靓号', '成就', '空投', '节日主题',
    ],
    icon: 'sparkles',
    to: '/community/culture',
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
    id: 'cmd.community.openFederation',
    titleKey: 'community.cmd.openFederation',
    subtitleKey: 'community.nav.openFederation',
    keywords: [
      'openplatform', 'bots', 'rss', 'feeds', 'federation', 'activitypub', 'domains', 'defederate',
      '开放平台', '机器人', '订阅源', '联邦', '域名策略',
    ],
    icon: 'globe',
    to: '/community/open-federation',
    permissions: {
      anyOf: [
        'admin.openplatform.manage',
        'admin.federation.manage',
      ],
    },
  },
]
