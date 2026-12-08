import type { NavContribution } from '@dokidoki/contracts'

export const identityNavContributions: readonly NavContribution[] = [
  {
    id: 'identity.users',
    group: 'identity',
    labelKey: 'identity.nav.users',
    icon: 'users',
    to: '/identity/users',
    order: 10,
    permissions: {
      anyOf: ['admin.users.read', 'admin.users.write', 'admin.accounts.moderate'],
    },
  },
  {
    id: 'identity.rbac',
    group: 'identity',
    labelKey: 'identity.nav.rbac',
    icon: 'shield',
    to: '/identity/rbac',
    order: 20,
    permissions: {
      anyOf: ['admin.rbac.roles.read', 'admin.rbac.permissions.read', 'admin.rbac.users.read'],
    },
  },
  {
    id: 'identity.admission',
    group: 'identity',
    labelKey: 'identity.nav.admission',
    icon: 'key-round',
    to: '/identity/admission',
    order: 30,
    permissions: {
      allOf: ['admin.accounts.moderate'],
    },
  },
  {
    id: 'identity.badges',
    group: 'identity',
    labelKey: 'identity.nav.badges',
    icon: 'award',
    to: '/identity/badges',
    order: 40,
    permissions: {
      anyOf: ['admin.verifications.read', 'admin.verifications.write'],
    },
  },
  {
    id: 'identity.decorations',
    group: 'identity',
    labelKey: 'identity.nav.decorations',
    icon: 'sparkles',
    to: '/identity/decorations',
    order: 50,
    permissions: {
      allOf: ['admin.decorations.write'],
    },
  },
  {
    id: 'identity.invitations',
    group: 'identity',
    labelKey: 'identity.nav.invitations',
    icon: 'ticket',
    to: '/identity/invitations',
    order: 60,
    permissions: {
      anyOf: ['admin.invitations.read', 'admin.invitations.write'],
    },
  },
]
