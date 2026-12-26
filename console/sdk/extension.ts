export { SUPPORTED_LOCALES, type SupportedLocale } from '~/ui/tokens/types.ts'

export type EntityRef =
  | { readonly kind: 'account'; readonly accountId?: string; readonly uid: number }
  | { readonly kind: 'video'; readonly videoUuid: string; readonly videoId?: number; readonly shortCode?: string }
  | { readonly kind: 'comment'; readonly commentId: string; readonly targetType?: string; readonly targetRef?: string }
  | { readonly kind: 'moderation_case'; readonly caseId: string; readonly targetType?: string; readonly targetRef?: string }
  | { readonly kind: 'audit_log'; readonly id: string; readonly correlationId?: string }
  | { readonly kind: 'tag'; readonly tagId: number }
  | { readonly kind: 'circle'; readonly circleId: string }
  | { readonly kind: 'article'; readonly articleRef: string }

export function parseEntityQuickJump(input: string): EntityRef | null {
  const value = input.trim()
  const account = /^uid:(\d+)$/i.exec(value)
  if (account) {
    const uid = Number(account[1])
    return Number.isSafeInteger(uid) && uid > 0 ? { kind: 'account', uid } : null
  }
  if (/^DK[1-9A-HJ-NP-Za-km-z]+$/i.test(value) || /^DK\d+$/i.test(value)) {
    return { kind: 'video', videoUuid: '', shortCode: value }
  }
  const cvMatch = /^cv(\d+)$/i.exec(value)
  if (cvMatch?.[1]) {
    const no = Number(cvMatch[1])
    return Number.isSafeInteger(no) && no > 0 ? { kind: 'article', articleRef: `cv${no}` } : null
  }
  if (/^DA1[1-9A-HJ-NP-Za-km-z]{9}$/.test(value)) {
    return { kind: 'article', articleRef: value }
  }
  const moderationCase = /^case:([a-zA-Z0-9_-]+)$/i.exec(value)
  return moderationCase?.[1] ? { kind: 'moderation_case', caseId: moderationCase[1] } : null
}

export type HostProfile = 'console'
export type CapabilityRef = `${string}@${number}`

export interface ExtensionPointSpec {
  readonly id: `${string}@${number}`
  readonly owner: string
  readonly description: string
}

export type NavGroup = 'workspace' | 'content' | 'identity' | 'community' | 'operations' | 'system'

export interface PermissionRequirement {
  readonly allOf?: readonly string[]
  readonly anyOf?: readonly string[]
  readonly requiresHighSec?: boolean
}

export interface NavContribution {
  readonly id: string
  readonly group: NavGroup
  readonly labelKey: string
  readonly icon: string
  readonly to: string
  readonly order: number
  readonly permissions?: PermissionRequirement
  readonly badgeSource?: () => Promise<{ count: number; tone?: 'neutral' | 'warning' | 'danger' }>
}

export interface CommandContribution {
  readonly id: string
  readonly titleKey: string
  readonly subtitleKey?: string
  readonly keywords?: readonly string[]
  readonly icon?: string
  readonly to?: string
  readonly shortcut?: string
  readonly permissions?: PermissionRequirement
  readonly run?: () => void | Promise<void>
}

export interface DashboardWidgetContribution {
  readonly id: string
  readonly slot: 'overview.kpi.cards@1' | 'overview.health.probes@1' | 'overview.quick-actions@1'
  readonly order: number
  readonly permissions?: PermissionRequirement
  readonly component: () => Promise<{ default: unknown }>
}

export interface SlotContribution<TPointId extends `${string}@${number}` = `${string}@${number}`> {
  readonly id: string
  readonly pointId: TPointId
  readonly order: number
  readonly titleKey?: string
  readonly permissions?: PermissionRequirement
  readonly component: () => Promise<{ default: unknown }>
  readonly when?: (context: Readonly<Record<string, unknown>>) => boolean
}

export interface EntityRouteContribution {
  readonly kind: EntityRef['kind']
  readonly resolve: (ref: EntityRef) => string | null
}

export interface ExtensionManifest {
  readonly id: string
  readonly version: string
  readonly hosts: readonly HostProfile[]
  readonly permissions?: PermissionRequirement
  readonly requiresCapabilities?: readonly CapabilityRef[]
  readonly providesCapabilities?: readonly CapabilityRef[]
  readonly entityRoutes?: readonly EntityRouteContribution[]
  readonly contributions?: {
    readonly nav?: () => Promise<readonly NavContribution[]>
    readonly commands?: () => Promise<readonly CommandContribution[]>
    readonly widgets?: () => Promise<readonly DashboardWidgetContribution[]>
    readonly slots?: () => Promise<readonly SlotContribution[]>
  }
}

export interface UserDetailSlotContext extends Record<string, unknown> {
  readonly accountId: string
  readonly uid: number
  readonly username?: string
  readonly roles?: readonly string[]
}

export const CONSOLE_EXTENSION_POINTS = {
  OVERVIEW_KPI_CARDS: {
    id: 'overview.kpi.cards@1',
    owner: 'domain.overview',
    description: '4-column elevated KPI summary cards on the Overview dashboard',
  },
  OVERVIEW_HEALTH_PROBES: {
    id: 'overview.health.probes@1',
    owner: 'domain.overview',
    description: 'Service health & storage readiness rows inside the probe card',
  },
  OVERVIEW_QUICK_ACTIONS: {
    id: 'overview.quick-actions@1',
    owner: 'domain.overview',
    description: 'Tonal governance action pills inside the quick-actions elevated card',
  },
  IDENTITY_USER_DETAIL_TABS: {
    id: 'identity.user-detail.tabs@1',
    owner: 'domain.identity',
    description: 'Cross-domain lazy tabs mounted inside the user detail drawer',
  },
  SHELL_TOPBAR_ACTIONS: {
    id: 'shell.topbar.actions@1',
    owner: 'platform.shell',
    description: 'Lightweight contextual actions mounted in the top toolbar',
  },
} as const satisfies Record<string, ExtensionPointSpec>
