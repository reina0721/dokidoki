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

export interface OperatorProfile {
  readonly accountId: string
  readonly uid: number
  readonly username: string
  readonly nickname?: string
  readonly avatar?: string
  readonly roles: readonly string[]
}
