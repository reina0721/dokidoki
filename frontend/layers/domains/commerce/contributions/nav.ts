import type { NavContribution } from '@dokidoki/contracts'

export const commerceNavContributions: readonly NavContribution[] = [
  {
    id: 'commerce.storefront',
    group: 'operations',
    labelKey: 'commerce.nav.storefront',
    icon: 'shopping-bag',
    to: '/commerce/storefront',
    order: 20,
    permissions: {
      anyOf: ['admin.commerce.vip.write', 'admin.commerce.mall.write'],
    },
  },
  {
    id: 'commerce.promotions',
    group: 'operations',
    labelKey: 'commerce.nav.promotions',
    icon: 'zap',
    to: '/commerce/promotions',
    order: 30,
    permissions: {
      allOf: ['admin.commerce.promotions.write'],
    },
  },
  {
    id: 'commerce.settlement',
    group: 'operations',
    labelKey: 'commerce.nav.settlement',
    icon: 'wallet',
    to: '/commerce/settlement',
    order: 40,
    permissions: {
      anyOf: [
        'admin.commerce.wallet.write',
        'admin.commerce.incentives.read',
        'admin.commerce.incentives.write',
      ],
      requiresHighSec: true,
    },
  },
]
