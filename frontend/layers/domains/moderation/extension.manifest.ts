import type { ExtensionManifest } from '@dokidoki/contracts'

const manifest: ExtensionManifest = {
  id: 'domain.moderation',
  version: '1.0.0',
  hosts: ['console'],
  providesCapabilities: ['moderation.workbench@1', 'moderation.riskcontrol@1'],
  entityRoutes: [
    {
      kind: 'moderation_case',
      resolve: (ref) =>
        ref.kind === 'moderation_case' && ref.caseId
          ? `/moderation/workbench?caseId=${encodeURIComponent(ref.caseId)}`
          : null,
    },
  ],
  contributions: {
    nav: () => import('./contributions/nav.ts').then(m => m.moderationNavContributions),
    commands: () => import('./contributions/commands.ts').then(m => m.moderationCommandContributions),
    widgets: () => import('./contributions/widgets.ts').then(m => m.moderationWidgetContributions),
    slots: () => import('./contributions/slots.ts').then(m => m.moderationSlotContributions),
  },
}

export default manifest
