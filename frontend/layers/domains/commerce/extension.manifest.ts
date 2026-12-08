import type { ExtensionManifest } from '@dokidoki/contracts'

const manifest: ExtensionManifest = {
  id: 'domain.commerce',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: ['commerce.storefront@1', 'commerce.settlement@1'],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.commerceNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.commerceCommandContributions),
  },
}

export default manifest
