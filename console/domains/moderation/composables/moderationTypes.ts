import type { PageMeta, components } from '~/sdk'

type ApiSchemas = components['schemas']

export type ModerationCase = ApiSchemas['ModerationCase']
export type ModerationCaseStatus = ModerationCase['status']
export type ModerationCaseDecision = NonNullable<ModerationCase['decision']>
export type ModerationCaseSort = 'priority' | 'latest'
export type ModerationCapabilityRestriction = ApiSchemas['ModerationCapabilityRestriction']
export type ModerationCapability = ModerationCapabilityRestriction['capability']
export type ModerationSensitiveWord = ApiSchemas['ModerationSensitiveWord']
export type SensitiveWordTier = ModerationSensitiveWord['tier']
export type ModerationSensitiveWordDryRun = ApiSchemas['ModerationSensitiveWordDryRun']
export type EffectiveSensitiveTier = ModerationSensitiveWordDryRun['effectiveTier']
export type ModerationQASample = ApiSchemas['ModerationQASample']
export type ModerationQASampleStatus = ModerationQASample['status']
export type ModerationQAVerdict = NonNullable<ModerationQASample['verdict']>
export type ModerationAppeal = ApiSchemas['ModerationAppeal']
export type ModerationAppealStatus = ModerationAppeal['status']
export type ModerationResolveAppealRequest = ApiSchemas['ModerationResolveAppealRequest']
export type ModerationAppealDecision = ModerationResolveAppealRequest['decision']
export type ModerationCreateJuryCaseRequest = ApiSchemas['ModerationCreateJuryCaseRequest']
export type ModerationReasonCategory = NonNullable<ModerationCreateJuryCaseRequest['reasonCategory']>
export type ModerationReopenCaseRequest = ApiSchemas['ModerationReopenCaseRequest']
export type ModerationCreditScoreStatus = ApiSchemas['ModerationCreditScoreStatus']
export type ModerationUserGovernanceSummary = ApiSchemas['ModerationUserGovernanceSummary']
export type ModerationJuryCaseAdmin = ApiSchemas['ModerationJuryCaseAdmin']
export type ModerationJuryCaseStatus = ModerationJuryCaseAdmin['status']
export type ModerationJuryVerdict = NonNullable<ModerationJuryCaseAdmin['finalVerdict']>
export type ModerationOverrideJuryCaseRequest = ApiSchemas['ModerationOverrideJuryCaseRequest']
export type ModerationCommunityNote = ApiSchemas['ModerationCommunityNote']
export type ModerationCommunityNoteStatus = ModerationCommunityNote['status']
export type ModerationOverrideCommunityNoteRequest = ApiSchemas['ModerationOverrideCommunityNoteRequest']

export type RiskControlIncident = ApiSchemas['RiskControlIncident']
export type RiskControlIncidentSummary = ApiSchemas['RiskControlIncidentSummary']
export type RiskIncidentStatus = RiskControlIncident['status']
export type RiskIncidentKind = RiskControlIncident['kind']
export type RiskControlQuarantinedActor = ApiSchemas['RiskControlQuarantinedActor']
export type RiskControlCreateQuarantinedActorRequest = ApiSchemas['RiskControlCreateQuarantinedActorRequest']
export type RiskActorKind = RiskControlQuarantinedActor['actorKind']
export type RiskControlRollbackIncidentResult = ApiSchemas['RiskControlRollbackIncidentResult']

export type StudioDMCAClaim = ApiSchemas['StudioDMCAClaim']
export type DmcaClaimStatus = StudioDMCAClaim['status']
export type StudioResolveDMCAClaimRequest = ApiSchemas['StudioResolveDMCAClaimRequest']
export type DmcaResolutionStatus = StudioResolveDMCAClaimRequest['status']
export type StudioPartSource = ApiSchemas['StudioPartSource']
export type StudioSourceReplacement = ApiSchemas['StudioSourceReplacement']
export type SourceReplacementStatus = StudioSourceReplacement['status']
export type StudioCollisionAlert = ApiSchemas['StudioCollisionAlert']
export type StudioCollisionAlertStatus = StudioCollisionAlert['status']
export type StudioUpdateCollisionAlertRequest = ApiSchemas['StudioUpdateCollisionAlertRequest']
export type TranscodeAdminPlaybackData = ApiSchemas['TranscodeAdminPlaybackData']

export const MODERATION_CAPABILITIES: readonly ModerationCapability[] = [
  'danmaku',
  'profile_edit',
  'dm',
  'comment',
  'post',
  'recommend_demote',
  'upload',
  'report',
] as const

export const SENSITIVE_WORD_TIERS: readonly SensitiveWordTier[] = [
  'reject',
  'mask',
  'post_then_review',
  'silent_queue',
] as const

export const CASE_DECISIONS: readonly ModerationCaseDecision[] = [
  'dismiss',
  'remove_content',
  'restrict_capability',
  'deduct_credit',
] as const

export const MODERATION_REASON_CATEGORIES: readonly ModerationReasonCategory[] = [
  'spam',
  'harassment',
  'hate_speech',
  'violence',
  'pornography',
  'illegal',
  'misinformation',
  'copyright',
  'privacy',
  'impersonation',
  'other',
] as const

export const MODERATION_ADMIN_ENDPOINTS = {
  // 1. Moderation Workbench & QA Samples (10 endpoints)
  listCases: 'GET /api/v1/admin/moderation/cases',
  getCaseDetail: 'GET /api/v1/admin/moderation/cases/{caseId}',
  claimCase: 'POST /api/v1/admin/moderation/cases/{caseId}/claim',
  releaseCase: 'POST /api/v1/admin/moderation/cases/{caseId}/release',
  resolveCase: 'POST /api/v1/admin/moderation/cases/{caseId}/resolve',
  reopenCase: 'POST /api/v1/admin/moderation/cases/{caseId}/reopen',
  batchResolveCases: 'POST /api/v1/admin/moderation/cases/batch-resolve',
  listQaSamples: 'GET /api/v1/admin/moderation/qa-samples',
  drawQaSamples: 'POST /api/v1/admin/moderation/qa-samples/draw',
  reviewQaSample: 'POST /api/v1/admin/moderation/qa-samples/{sampleId}/review',

  // 2. Sensitive Words & Test Sandbox (6 endpoints)
  listSensitiveWords: 'GET /api/v1/admin/moderation/sensitive-words',
  createSensitiveWord: 'POST /api/v1/admin/moderation/sensitive-words',
  updateSensitiveWord: 'PATCH /api/v1/admin/moderation/sensitive-words/{wordId}',
  deleteSensitiveWord: 'DELETE /api/v1/admin/moderation/sensitive-words/{wordId}',
  importSensitiveWords: 'POST /api/v1/admin/moderation/sensitive-words/import',
  testSensitiveWords: 'POST /api/v1/admin/moderation/sensitive-words/test',

  // 3. Appeals, Jury, Community Notes & User Governance (12 endpoints)
  listAppeals: 'GET /api/v1/admin/appeals',
  resolveAppeal: 'POST /api/v1/admin/appeals/{appealId}/resolve',
  listJuryCases: 'GET /api/v1/admin/jury/cases',
  createJuryCase: 'POST /api/v1/admin/jury/cases',
  overrideJuryCase: 'POST /api/v1/admin/jury/cases/{juryCaseId}/override',
  listCommunityNotes: 'GET /api/v1/admin/community-notes',
  overrideCommunityNote: 'PATCH /api/v1/admin/community-notes/{noteId}',
  getUserGovernance: 'GET /api/v1/admin/users/{uid}/governance',
  listUserCapabilityRestrictions: 'GET /api/v1/admin/users/{uid}/capability-restrictions',
  setUserCapabilityRestriction: 'PUT /api/v1/admin/users/{uid}/capability-restrictions',
  revokeUserCapabilityRestriction: 'DELETE /api/v1/admin/users/{uid}/capability-restrictions/{capability}',
  adjustUserCreditScore: 'POST /api/v1/admin/users/{uid}/credit-score/adjust',

  // 4. Risk Control & Quarantine (7 endpoints)
  getRiskSummary: 'GET /api/v1/admin/risk/summary',
  listRiskIncidents: 'GET /api/v1/admin/risk/incidents',
  dismissRiskIncident: 'POST /api/v1/admin/risk/incidents/{incidentId}/dismiss',
  rollbackRiskIncident: 'POST /api/v1/admin/risk/incidents/{incidentId}/rollback',
  listQuarantinedActors: 'GET /api/v1/admin/risk/quarantined',
  createQuarantinedActor: 'POST /api/v1/admin/risk/quarantined',
  releaseQuarantinedActor: 'DELETE /api/v1/admin/risk/quarantined/{actorKey}',

  // 5. Copyright / DMCA, Collision Alerts & Studio Source Replacements (7 endpoints)
  listCopyrightClaims: 'GET /api/v1/admin/copyright/claims',
  resolveCopyrightClaim: 'POST /api/v1/admin/copyright/claims/{claimId}/resolve',
  listCopyrightAlerts: 'GET /api/v1/admin/copyright/alerts',
  updateCopyrightAlert: 'PATCH /api/v1/admin/copyright/alerts/{alertId}',
  listSourceReplacements: 'GET /api/v1/admin/studio/source-replacements',
  approveSourceReplacement: 'POST /api/v1/admin/studio/source-replacements/{replacementId}/approve',
  rejectSourceReplacement: 'POST /api/v1/admin/studio/source-replacements/{replacementId}/reject',
} as const

export type ModerationSnapshot = ApiSchemas['ModerationSnapshot']
export type ModerationUserReport = ApiSchemas['ModerationUserReport']
export type ModerationAction = ApiSchemas['ModerationAction']
export type ModerationCaseDetail = ApiSchemas['ModerationCaseDetail']
export type ModerationResolveCaseRequest = ApiSchemas['ModerationResolveCaseRequest']
export type ModerationBatchResolveCasesRequest = ApiSchemas['ModerationBatchResolveCasesRequest']
export type ModerationBatchResolveFailure = ApiSchemas['ModerationBatchResolveFailure']
export type ModerationBatchResolveResult = ApiSchemas['ModerationBatchResolveResult']
export type ModerationReviewerQAStats = ApiSchemas['ModerationReviewerQAStats']
export type ModerationQASamplesList = ApiSchemas['ModerationQASamplesList']

export type ModerationQASamplesPage = {
  items: ModerationQASample[]
  stats?: ModerationReviewerQAStats
  pageMeta: PageMeta
}

export type ModerationDrawQASamplesRequest = ApiSchemas['ModerationDrawQASamplesRequest']
export type ModerationReviewQASampleRequest = ApiSchemas['ModerationReviewQASampleRequest']
export type ModerationReviewQASampleResult = ApiSchemas['ModerationReviewQASampleResult']
export type ModerationSensitiveWordItemInput = ApiSchemas['ModerationSensitiveWordItemInput']
export type ModerationCreateSensitiveWordRequest = ApiSchemas['ModerationCreateSensitiveWordRequest']
export type ModerationUpdateSensitiveWordRequest = ApiSchemas['ModerationUpdateSensitiveWordRequest']
export type ModerationImportSensitiveWordsRequest = ApiSchemas['ModerationImportSensitiveWordsRequest']
export type ModerationImportSensitiveWordsResult = ApiSchemas['ModerationImportSensitiveWordsResult']
export type ModerationJuryCasePublic = ApiSchemas['ModerationJuryCasePublic']
export type ModerationPenaltyNotice = ApiSchemas['ModerationPenaltyNotice']
export type ModerationSetCapabilityRestrictionRequest = ApiSchemas['ModerationSetCapabilityRestrictionRequest']
export type ModerationSetCapabilityRestrictionResult = ApiSchemas['ModerationSetCapabilityRestrictionResult']
export type ModerationCreditLedgerEntry = ApiSchemas['ModerationCreditLedgerEntry']
export type ModerationAdjustCreditScoreRequest = ApiSchemas['ModerationAdjustCreditScoreRequest']
export type ModerationAdjustCreditScoreResult = ApiSchemas['ModerationAdjustCreditScoreResult']

export interface LeaseCountdownState {
  active: boolean
  remainingSec: number
  label: string
}

export function formatLeaseCountdown(leaseExpiresAt?: number, nowMs = Date.now()): LeaseCountdownState {
  if (!leaseExpiresAt || leaseExpiresAt <= nowMs) {
    return { active: false, remainingSec: 0, label: '00:00' }
  }
  const remainingSec = Math.max(0, Math.ceil((leaseExpiresAt - nowMs) / 1000))
  const mins = Math.floor(remainingSec / 60)
  const secs = remainingSec % 60
  return {
    active: true,
    remainingSec,
    label: `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`,
  }
}

export function isEditableKeyboardTarget(target: EventTarget | null): boolean {
  if (!target || typeof target !== 'object') return false
  const el = target as { tagName?: string; isContentEditable?: boolean; closest?: (sel: string) => unknown }
  const tag = (el.tagName ?? '').toUpperCase()
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || tag.includes('TEXT-FIELD')) return true
  if (el.isContentEditable) return true
  if (typeof el.closest === 'function') {
    if (el.closest('input, textarea, select, [contenteditable="true"], [contenteditable=""], [role="textbox"]')) {
      return true
    }
  }
  return false
}

function escapeHtml(raw: string): string {
  return raw
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;')
}

export function buildSafeSnapshotHtml(
  body?: string | null,
  sanitizer: (rawHtml: string) => string = (raw) => raw,
): string {
  const raw = (body ?? '').trim()
  if (!raw) return ''
  const looksLikeHtml = /<\/?[a-z][\s\S]*>/i.test(raw)
  const candidate = looksLikeHtml ? raw : `<p>${escapeHtml(raw).replaceAll('\n', '<br>')}</p>`
  return sanitizer(candidate)
}

const VALID_TIER_SET = new Set<string>(SENSITIVE_WORD_TIERS)

export function parseSensitiveWordsImport(
  raw: string,
  defaultTier: SensitiveWordTier = 'mask',
  defaultCategory = 'general',
): ModerationSensitiveWordItemInput[] {
  const trimmed = raw.trim()
  if (!trimmed) return []

  if (trimmed.startsWith('[') || trimmed.startsWith('{')) {
    const parsed = JSON.parse(trimmed) as unknown
    const arr = Array.isArray(parsed)
      ? parsed
      : parsed && typeof parsed === 'object' && Array.isArray((parsed as { items?: unknown }).items)
        ? (parsed as { items: unknown[] }).items
        : []

    const out: ModerationSensitiveWordItemInput[] = []
    for (const entry of arr) {
      if (!entry || typeof entry !== 'object') continue
      const rec = entry as Record<string, unknown>
      const word = typeof rec.word === 'string' ? rec.word.trim() : ''
      if (!word) continue
      const tierRaw = typeof rec.tier === 'string' ? rec.tier.trim() : defaultTier
      const tier: SensitiveWordTier = VALID_TIER_SET.has(tierRaw)
        ? (tierRaw as SensitiveWordTier)
        : defaultTier
      const category = typeof rec.category === 'string' && rec.category.trim()
        ? rec.category.trim()
        : defaultCategory
      const replacement = typeof rec.replacement === 'string' ? rec.replacement : undefined
      const enabled = typeof rec.enabled === 'boolean' ? rec.enabled : true
      out.push({ word, tier, category, replacement, enabled })
    }
    return out
  }

  const lines = trimmed.split(/\r?\n/)
  const out: ModerationSensitiveWordItemInput[] = []
  for (const line of lines) {
    const clean = line.trim()
    if (!clean || clean.startsWith('#')) continue
    const parts = clean.split(',').map(p => p.trim())
    const word = parts[0] ?? ''
    if (!word) continue
    const tierPart = parts[1] ?? ''
    const tier: SensitiveWordTier = VALID_TIER_SET.has(tierPart)
      ? (tierPart as SensitiveWordTier)
      : defaultTier
    const category = parts[2] || defaultCategory
    const replacement = parts[3] || undefined
    out.push({ word, tier, category, replacement, enabled: true })
  }
  return out
}
