import type { SupportedLocale } from './extension.ts'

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

export interface UserVisualSettings {
  readonly locale: SupportedLocale | string
  readonly timezone: string
  readonly unitSystem: 'metric' | 'imperial'
  readonly reducedMotion: boolean
  readonly themeType: 'system' | 'light' | 'dark'
  readonly themeColor: string
  readonly themeColorCustom: string
  readonly coloredSidebar: boolean
  readonly dataSaverMode: boolean
  readonly sharpAppearanceMode: boolean
  readonly flatAppearanceMode: boolean
}

export type VisualSettingKey = keyof UserVisualSettings

export interface AccountSettingsPayload extends Partial<UserVisualSettings> {
  readonly explicitFields?: readonly VisualSettingKey[]
  readonly updatedAt?: string
}

export interface PendingPreferenceSync {
  readonly accountId: string
  readonly patch: Partial<UserVisualSettings>
  readonly updatedAt: number
}

export interface WorkbenchDevicePreferences {
  readonly sidebarCollapsed: boolean
  readonly tablePageSizes: Readonly<Record<string, number>>
}

export interface BootPreferenceSnapshot extends UserVisualSettings {
  readonly ownerAccountId: string | null
  readonly sidebarCollapsed: boolean
  readonly seed: string
  readonly paletteVersion: 2
  readonly light: Readonly<Record<string, string>>
  readonly dark: Readonly<Record<string, string>>
}

export interface GuestPreferenceSlot {
  readonly values: Partial<UserVisualSettings>
  readonly explicitFields: readonly VisualSettingKey[]
  readonly updatedAt: number
}

export interface AccountPreferenceMirror {
  readonly values: Partial<UserVisualSettings>
  readonly updatedAt: number
}

export interface ConsolePreferenceStorageV2 {
  readonly schemaVersion: 2
  readonly active: Partial<BootPreferenceSnapshot>
  readonly guest: GuestPreferenceSlot
  readonly accounts: Readonly<Record<string, AccountPreferenceMirror>>
  readonly workbench: WorkbenchDevicePreferences
  readonly pendingSync?: PendingPreferenceSync | null
}

export interface OperatorProfile {
  readonly accountId: string
  readonly uid: number
  readonly username: string
  readonly nickname?: string
  readonly avatar?: string
  readonly roles: readonly string[]
}
