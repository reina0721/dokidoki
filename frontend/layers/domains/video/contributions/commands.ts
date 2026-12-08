import type { CommandContribution } from '@dokidoki/contracts'

export const videoCommandContributions: readonly CommandContribution[] = [
  {
    id: 'cmd.video.pending',
    titleKey: 'video.cmd.openPending',
    subtitleKey: 'video.nav.pending',
    keywords: ['video', 'videos', 'pending', 'review', 'approve', 'reject', 'archive', '视频', '审核', '投稿'],
    icon: 'video',
    to: '/video/pending',
    permissions: {
      allOf: ['admin.videos.moderate'],
    },
  },
  {
    id: 'cmd.video.patrol',
    titleKey: 'video.cmd.openPatrol',
    subtitleKey: 'video.nav.patrol',
    keywords: ['comment', 'comments', 'danmaku', 'patrol', 'migrate', 'parts', '评论', '弹幕', '巡查'],
    icon: 'message-square',
    to: '/video/patrol',
    permissions: {
      anyOf: ['admin.comments.moderate', 'admin.danmaku.moderate'],
    },
  },
  {
    id: 'cmd.video.tags',
    titleKey: 'video.cmd.openTags',
    subtitleKey: 'video.nav.tags',
    keywords: ['tag', 'tags', 'taxonomy', 'merge', 'parent', 'lock', 'featured', '标签', '合并', '精选'],
    icon: 'tag',
    to: '/video/tags',
    permissions: {
      allOf: ['admin.tags.moderate'],
    },
  },
]
