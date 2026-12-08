import type { ExtensionManifest } from '@dokidoki/contracts'

const manifest: ExtensionManifest = {
  id: 'domain.overview',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: ['overview.dashboard@1', 'overview.analytics@1'],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.overviewNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.overviewCommandContributions),
    widgets: () => import('./contributions/widgets.ts').then(m => m.overviewWidgetContributions),
  },
}

export default manifest
