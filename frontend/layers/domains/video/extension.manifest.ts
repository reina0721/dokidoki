import type { ExtensionManifest } from '@dokidoki/contracts'

const manifest: ExtensionManifest = {
  id: 'domain.video',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: ['video.review@1', 'video.tags@1'],
  entityRoutes: [
    {
      kind: 'video',
      resolve: (ref) => {
        if (ref.kind !== 'video') return null
        const token = (
          ref.shortCode
          || ref.videoUuid
          || (typeof ref.videoId === 'number' && Number.isInteger(ref.videoId) && ref.videoId > 0 ? String(ref.videoId) : '')
        ).trim()
        if (!token) return null
        return `/video/pending?q=${encodeURIComponent(token)}`
      },
    },
    {
      kind: 'tag',
      resolve: (ref) => {
        if (ref.kind !== 'tag' || !Number.isInteger(ref.tagId) || ref.tagId <= 0) {
          return null
        }
        return `/video/tags?tagId=${ref.tagId}`
      },
    },
  ],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.videoNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.videoCommandContributions),
    widgets: () => import('./contributions/widgets.ts').then(m => m.videoWidgetContributions),
    slots: () => import('./contributions/slots.ts').then(m => m.videoSlotContributions),
  },
}

export default manifest
