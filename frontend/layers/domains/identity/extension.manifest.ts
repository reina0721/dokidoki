import type { ExtensionManifest } from '@dokidoki/contracts'

const manifest: ExtensionManifest = {
  id: 'domain.identity',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: ['identity.users@1', 'identity.rbac@1'],
  entityRoutes: [
    {
      kind: 'account',
      resolve: (ref) => {
        if (ref.kind !== 'account' || !Number.isInteger(ref.uid) || ref.uid <= 0) {
          return null
        }
        return `/identity/users?uid=${ref.uid}`
      },
    },
  ],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.identityNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.identityCommandContributions),
  },
}

export default manifest
