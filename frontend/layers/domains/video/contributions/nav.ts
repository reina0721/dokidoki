import type { NavContribution } from '@dokidoki/contracts'

export const videoNavContributions: readonly NavContribution[] = [
  {
    id: 'video.pending',
    group: 'content',
    labelKey: 'video.nav.pending',
    icon: 'video',
    to: '/video/pending',
    order: 10,
    permissions: {
      allOf: ['admin.videos.moderate'],
    },
  },
  {
    id: 'video.patrol',
    group: 'content',
    labelKey: 'video.nav.patrol',
    icon: 'message-square',
    to: '/video/patrol',
    order: 20,
    permissions: {
      anyOf: ['admin.comments.moderate', 'admin.danmaku.moderate'],
    },
  },
  {
    id: 'video.tags',
    group: 'content',
    labelKey: 'video.nav.tags',
    icon: 'tag',
    to: '/video/tags',
    order: 30,
    permissions: {
      allOf: ['admin.tags.moderate'],
    },
  },
]
