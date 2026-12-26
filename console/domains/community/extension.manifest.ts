import type { ExtensionManifest } from '~/sdk'

const manifest: ExtensionManifest = {
  id: 'domain.community',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: [
    'community.content@1',
    'community.culture@1',
    'community.federation@1',
  ],
  entityRoutes: [
    {
      kind: 'circle',
      resolve: (ref) => {
        if (ref.kind !== 'circle' || !ref.circleId || !ref.circleId.trim()) {
          return null
        }
        return `/community/structure?tab=circles&circleId=${encodeURIComponent(ref.circleId)}`
      },
    },
    {
      kind: 'article',
      resolve: (ref) => {
        if (ref.kind !== 'article' || !ref.articleRef || !ref.articleRef.trim()) {
          return null
        }
        return `/community/content?tab=articles&articleId=${encodeURIComponent(ref.articleRef.trim())}`
      },
    },
  ],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.communityNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.communityCommandContributions),
  },
}

export default manifest
