import type { UserVisualSettings, VisualSettingKey } from '~/ui/tokens/types.ts'

export type {
  AccountPreferenceMirror,
  BootPreferenceSnapshot,
  ConsolePreferenceStorageV2,
  CornerRadiusPreset,
  DefaultPageSizePreset,
  FontScalePreset,
  GuestPreferenceSlot,
  InterfaceDensity,
  LoadingFeedbackStyle,
  MotionScalePreset,
  PageTransitionStyle,
  SkeletonAnimationStyle,
  UserVisualSettings,
  VisualSettingKey,
  WorkbenchDevicePreferences,
} from '~/ui/tokens/types.ts'

export interface AccountSettingsPayload extends Partial<UserVisualSettings> {
  readonly explicitFields?: readonly VisualSettingKey[]
  readonly updatedAt?: string
}

export interface PendingPreferenceSync {
  readonly accountId: string
  readonly patch: Partial<UserVisualSettings>
  readonly updatedAt: number
}

export interface SessionStatus {
  readonly authenticated: boolean
  readonly accountId?: string
  readonly uid?: number
  readonly sessionId?: string
  readonly authMethod?: string
}

export interface MyPermissions {
  readonly accountId: string
  readonly uid: number
  readonly roles: readonly string[]
  readonly permissions: readonly string[]
}

export interface HighSecStatus {
  readonly elevated: boolean
  readonly expiresAt?: string
  readonly ttlSeconds?: number
  readonly nonce?: string
}

export interface OperatorProfile {
  readonly accountId: string
  readonly uid: number
  readonly username: string
  readonly nickname?: string
  readonly avatar?: string
  readonly roles: readonly string[]
}

export type AdminTargetActionPolicy = 'require_role_unassign' | 'allow_super_admin_direct'

export interface AccountGovernancePolicy {
  readonly preventSelfLockout: boolean
  readonly minActiveSuperAdmins: number
  readonly protectSystemRoles: boolean
  readonly enforcePrivilegeHierarchy: boolean
  readonly adminTargetActionPolicy: AdminTargetActionPolicy
  readonly requireMemorialReason: boolean
}

export const DEFAULT_ACCOUNT_GOVERNANCE_POLICY: AccountGovernancePolicy = {
  preventSelfLockout: true,
  minActiveSuperAdmins: 1,
  protectSystemRoles: true,
  enforcePrivilegeHierarchy: true,
  adminTargetActionPolicy: 'require_role_unassign',
  requireMemorialReason: true,
}

export interface ForcedLogoutNotice {
  readonly code: string
  readonly message: string
  readonly requestId?: string
}
