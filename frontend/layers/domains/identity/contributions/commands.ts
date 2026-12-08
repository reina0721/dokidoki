import type { CommandContribution } from '@dokidoki/contracts'

export const identityCommandContributions: readonly CommandContribution[] = [
  {
    id: 'cmd.identity.users',
    titleKey: 'identity.cmd.openUsers',
    subtitleKey: 'identity.nav.users',
    keywords: ['users', 'profiles', 'accounts', 'uid', 'ban', 'mute', 'memorialize', '用户', '账号', '封禁'],
    icon: 'users',
    to: '/identity/users',
    permissions: {
      anyOf: ['admin.users.read', 'admin.users.write', 'admin.accounts.moderate'],
    },
  },
  {
    id: 'cmd.identity.rbac',
    titleKey: 'identity.cmd.openRbac',
    subtitleKey: 'identity.nav.rbac',
    keywords: ['rbac', 'roles', 'permissions', 'matrix', 'access', '角色', '权限'],
    icon: 'shield',
    to: '/identity/rbac',
    permissions: {
      anyOf: ['admin.rbac.roles.read', 'admin.rbac.permissions.read', 'admin.rbac.users.read'],
    },
  },
  {
    id: 'cmd.identity.admission',
    titleKey: 'identity.cmd.openAdmission',
    subtitleKey: 'identity.nav.admission',
    keywords: ['admission', 'registration', 'policy', 'quiz', 'entrance', '注册', '准入', '答题'],
    icon: 'key-round',
    to: '/identity/admission',
    permissions: {
      allOf: ['admin.accounts.moderate'],
    },
  },
  {
    id: 'cmd.identity.badges',
    titleKey: 'identity.cmd.openBadges',
    subtitleKey: 'identity.nav.badges',
    keywords: ['badges', 'verification', 'official', 'creator', '认证', '徽章'],
    icon: 'award',
    to: '/identity/badges',
    permissions: {
      anyOf: ['admin.verifications.read', 'admin.verifications.write'],
    },
  },
  {
    id: 'cmd.identity.decorations',
    titleKey: 'identity.cmd.openDecorations',
    subtitleKey: 'identity.nav.decorations',
    keywords: ['decorations', 'avatar', 'frame', 'sticker', 'catalog', '装扮', '贴纸'],
    icon: 'sparkles',
    to: '/identity/decorations',
    permissions: {
      allOf: ['admin.decorations.write'],
    },
  },
  {
    id: 'cmd.identity.invitations',
    titleKey: 'identity.cmd.openInvitations',
    subtitleKey: 'identity.nav.invitations',
    keywords: ['invitations', 'invite', 'code', 'revoke', '邀请码'],
    icon: 'ticket',
    to: '/identity/invitations',
    permissions: {
      anyOf: ['admin.invitations.read', 'admin.invitations.write'],
    },
  },
]
