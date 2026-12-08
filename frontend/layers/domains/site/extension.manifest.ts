import type { ExtensionManifest } from '@dokidoki/contracts'

const manifest: ExtensionManifest = {
  id: 'domain.site',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: ['site.runtimeconfig@1', 'site.audit@1', 'site.operations@1'],
  entityRoutes: [
    {
      kind: 'audit_log',
      resolve: (ref) => {
        if (ref.kind !== 'audit_log' || !ref.id) return null
        return `/site/audit-logs?id=${encodeURIComponent(ref.id)}`
      },
    },
  ],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.siteNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.siteCommandContributions),
    widgets: () => import('./contributions/widgets.ts').then(m => m.siteWidgetContributions),
  },
}

export default manifest
