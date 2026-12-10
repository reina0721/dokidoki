import type { PageMeta } from '@dokidoki/contracts'

export type ModerationCaseStatus = 'open' | 'in_review' | 'resolved' | 'dismissed'
export type ModerationCaseDecision = 'dismiss' | 'remove_content' | 'restrict_capability' | 'deduct_credit'
export type ModerationCaseSort = 'priority' | 'latest'
export type ModerationCapability =
  | 'danmaku'
  | 'profile_edit'
  | 'dm'
  | 'comment'
  | 'post'
  | 'recommend_demote'
  | 'upload'
  | 'report'
export type SensitiveWordTier = 'reject' | 'mask' | 'post_then_review' | 'silent_queue'
export type EffectiveSensitiveTier = 'allow' | SensitiveWordTier
export type ModerationQASampleStatus = 'pending' | 'reviewed'
export type ModerationQAVerdict = 'accurate' | 'overturned'
export type ModerationAppealStatus = 'pending' | 'approved' | 'rejected'
export type ModerationAppealDecision = 'approve' | 'reject'
export type ModerationReasonCategory =
  | 'spam'
  | 'harassment'
  | 'hate_speech'
  | 'violence'
  | 'pornography'
  | 'illegal'
  | 'misinformation'
  | 'copyright'
  | 'privacy'
  | 'impersonation'
  | 'other'
export type RiskIncidentStatus = 'detected' | 'rolled_back' | 'dismissed'
export type RiskIncidentKind = 'fake_views' | 'fake_likes' | 'fake_follows'
export type RiskActorKind = 'account' | 'peer' | 'prefix'
export type DmcaClaimStatus = 'open' | 'upheld' | 'rejected' | 'counter_noticed'
export type DmcaResolutionStatus = 'upheld' | 'rejected' | 'counter_noticed'
export type SourceReplacementStatus = 'pending' | 'approved' | 'rejected'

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
  // 1. Moderation Workbench & QA Samples (9 endpoints)
  listCases: 'GET /api/v1/admin/moderation/cases',
  getCaseDetail: 'GET /api/v1/admin/moderation/cases/{caseId}',
  claimCase: 'POST /api/v1/admin/moderation/cases/{caseId}/claim',
  releaseCase: 'POST /api/v1/admin/moderation/cases/{caseId}/release',
  resolveCase: 'POST /api/v1/admin/moderation/cases/{caseId}/resolve',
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

  // 3. Appeals, Jury & User Governance (7 endpoints)
  listAppeals: 'GET /api/v1/admin/appeals',
  resolveAppeal: 'POST /api/v1/admin/appeals/{appealId}/resolve',
  createJuryCase: 'POST /api/v1/admin/jury/cases',
  listUserCapabilityRestrictions: 'GET /api/v1/admin/users/{uid}/capability-restrictions',
  setUserCapabilityRestriction: 'PUT /api/v1/admin/users/{uid}/capability-restrictions',
  revokeUserCapabilityRestriction: 'DELETE /api/v1/admin/users/{uid}/capability-restrictions/{capability}',
  adjustUserCreditScore: 'POST /api/v1/admin/users/{uid}/credit-score/adjust',

  // 4. Risk Control & Quarantine (5 endpoints)
  listRiskIncidents: 'GET /api/v1/admin/risk/incidents',
  dismissRiskIncident: 'POST /api/v1/admin/risk/incidents/{incidentId}/dismiss',
  rollbackRiskIncident: 'POST /api/v1/admin/risk/incidents/{incidentId}/rollback',
  listQuarantinedActors: 'GET /api/v1/admin/risk/quarantined',
  releaseQuarantinedActor: 'DELETE /api/v1/admin/risk/quarantined/{actorKey}',

  // 5. Copyright / DMCA & Studio Source Replacements (5 endpoints)
  listCopyrightClaims: 'GET /api/v1/admin/copyright/claims',
  resolveCopyrightClaim: 'POST /api/v1/admin/copyright/claims/{claimId}/resolve',
  listSourceReplacements: 'GET /api/v1/admin/studio/source-replacements',
  approveSourceReplacement: 'POST /api/v1/admin/studio/source-replacements/{replacementId}/approve',
  rejectSourceReplacement: 'POST /api/v1/admin/studio/source-replacements/{replacementId}/reject',
} as const

export type ModerationSnapshot = {
  targetType: string
  targetId: string
  authorAccountId?: string
  authorUid?: number
  title?: string
  body?: string
  mediaKeys: string[]
  status?: string
  createdAt?: number
}

export type ModerationCase = {
  caseId: string
  targetType: string
  targetId: string
  subjectAccountId?: string
  subjectUid?: number
  status: ModerationCaseStatus
  priorityScore: number
  escalated: boolean
  escalatedAt?: number
  reportCount: number
  reasonCounts: Record<string, number>
  snapshot: ModerationSnapshot
  leasedBy?: string
  leasedAt?: number
  leaseExpiresAt?: number
  decision?: ModerationCaseDecision
  resolutionNote?: string
  violationClause?: string
  resolvedBy?: string
  resolvedAt?: number
  createdAt: number
  updatedAt: number
}

export type ModerationUserReport = {
  reportId: string
  caseId: string
  reporterAccountId?: string
  reporterUid?: number
  targetType: string
  targetId: string
  reasonCategory: string
  description: string
  evidenceKeys: string[]
  createdAt: number
}

export type ModerationAction = {
  actionId: string
  caseId: string
  targetType: string
  targetId: string
  subjectAccountId?: string
  actorAccountId: string
  decision: string
  reason: string
  violationClause?: string
  capability?: string
  durationSeconds?: number
  creditDelta?: number
  createdAt: number
}

export type ModerationCaseDetail = {
  case: ModerationCase
  reports: ModerationUserReport[]
  actions: ModerationAction[]
}

export type ModerationResolveCaseRequest = {
  decision: ModerationCaseDecision
  reason?: string
  violationClause?: string
  capability?: ModerationCapability
  durationSeconds?: number
  creditDelta?: number
}

export type ModerationBatchResolveCasesRequest = {
  caseIds: string[]
  decision: ModerationCaseDecision
  reason?: string
  violationClause?: string
  capability?: ModerationCapability
  durationSeconds?: number
  creditDelta?: number
}

export type ModerationBatchResolveFailure = {
  caseId: string
  code: string
}

export type ModerationBatchResolveResult = {
  succeeded: ModerationCase[]
  failed: ModerationBatchResolveFailure[]
}

export type ModerationQASample = {
  sampleId: string
  caseId: string
  originalReviewer: string
  originalDecision: string
  targetType: string
  targetId: string
  status: ModerationQASampleStatus
  verdict?: ModerationQAVerdict
  qaReviewerId?: string
  note?: string
  drawnAt: number
  reviewedAt?: number
}

export type ModerationReviewerQAStats = {
  reviewerAccountId?: string
  totalSamples: number
  reviewedCount: number
  accurateCount: number
  overturnedCount: number
  accuracyRate: number
}

export type ModerationQASamplesList = {
  items: ModerationQASample[]
  stats: ModerationReviewerQAStats
}

export type ModerationQASamplesPage = {
  items: ModerationQASample[]
  stats?: ModerationReviewerQAStats
  pageMeta: PageMeta
}

export type ModerationDrawQASamplesRequest = {
  reviewerAccountId?: string
  rate?: number
  limit?: number
}

export type ModerationReviewQASampleRequest = {
  verdict: ModerationQAVerdict
  note?: string
}

export type ModerationReviewQASampleResult = {
  sample: ModerationQASample
  stats: ModerationReviewerQAStats
}

export type ModerationSensitiveWord = {
  wordId: string
  word: string
  tier: SensitiveWordTier
  category: string
  replacement: string
  enabled: boolean
  createdBy: string
  updatedBy: string
  createdAt: number
  updatedAt: number
}

export type ModerationSensitiveWordItemInput = {
  word: string
  tier: SensitiveWordTier
  category?: string
  replacement?: string
  enabled?: boolean
}

export type ModerationCreateSensitiveWordRequest = {
  word?: string
  tier?: SensitiveWordTier
  category?: string
  replacement?: string
  enabled?: boolean
  items?: ModerationSensitiveWordItemInput[]
}

export type ModerationUpdateSensitiveWordRequest = {
  word?: string
  tier?: SensitiveWordTier
  category?: string
  replacement?: string
  enabled?: boolean
}

export type ModerationImportSensitiveWordsRequest = {
  items: ModerationSensitiveWordItemInput[]
}

export type ModerationImportSensitiveWordsResult = {
  created: number
  updated: number
}

export type ModerationSensitiveWordDryRun = {
  original: string
  normalized: string
  effectiveTier: EffectiveSensitiveTier
  sanitized: string
  matchedWords: string[]
  categories: string[]
}

export type ModerationAppeal = {
  appealId: string
  penaltyId: string
  accountId?: string
  uid?: number
  statement: string
  evidenceAssetKeys: string[]
  status: ModerationAppealStatus
  reviewerId?: string
  resolutionNote?: string
  createdAt: number
  reviewedAt?: number
}

export type ModerationResolveAppealRequest = {
  decision: ModerationAppealDecision
  resolutionNote?: string
}

export type ModerationCreateJuryCaseRequest = {
  caseId?: string
  targetType?: string
  targetId?: string
  title?: string
  body?: string
  contextText?: string
  reasonCategory?: ModerationReasonCategory
}

export type ModerationJuryCasePublic = {
  juryCaseId: string
  targetType: string
  reasonCategory: string
  scrubbedTitle?: string
  scrubbedBody: string
  scrubbedContext?: string
  status: 'open' | 'settled'
  finalVerdict?: 'violation' | 'no_violation' | 'inconclusive'
  violationVotes: number
  noViolationVotes: number
  abstainVotes: number
  totalVotes: number
  createdAt: number
  settledAt?: number
}

export type ModerationCapabilityRestriction = {
  restrictionId: string
  accountId?: string
  uid?: number
  capability: ModerationCapability
  reason: string
  violationClause?: string
  issuedBy?: string
  issuedAt: number
  expiresAt?: number
  revokedAt?: number
  permanent: boolean
}

export type ModerationPenaltyNotice = {
  penaltyId: string
  caseId?: string
  targetType?: string
  targetId?: string
  violationClause?: string
  reason: string
  capability?: string
  restrictionExpiresAt?: number
  creditDelta?: number
  appealDeadline: number
  status: 'active' | 'overturned' | 'expired'
  createdAt: number
}

export type ModerationSetCapabilityRestrictionRequest = {
  accountId?: string
  capability: ModerationCapability
  reason: string
  violationClause?: string
  durationSeconds?: number
  creditDelta?: number
}

export type ModerationSetCapabilityRestrictionResult = {
  restriction: ModerationCapabilityRestriction
  penalty?: ModerationPenaltyNotice
}

export type ModerationCreditLedgerEntry = {
  ledgerId: string
  delta: number
  balanceAfter: number
  reason: string
  refType: 'case' | 'restriction' | 'admin_adjust' | 'appeal' | 'clean_recovery'
  refId?: string
  actorAccountId?: string
  createdAt: number
}

export type ModerationAdjustCreditScoreRequest = {
  accountId?: string
  delta: number
  reason: string
  violationClause?: string
  issuePenaltyNotice?: boolean
}

export type ModerationAdjustCreditScoreResult = {
  accountId: string
  uid: number
  score: number
  ledger: ModerationCreditLedgerEntry
  penalty?: ModerationPenaltyNotice
}

export type RiskControlIncident = {
  incidentId: string
  kind: RiskIncidentKind
  targetKind: string
  targetId: string
  estimatedFakeDelta: number
  suspectAccountIds: string[]
  suspectPeerPrefixes: string[]
  confidence: number
  reason?: string
  status: RiskIncidentStatus
  windowStart: string
  windowEnd: string
  detectedAt: string
  updatedAt: string
  resolvedAt?: string
  resolvedBy?: string
  resolutionNote?: string
  rollbackApplied: boolean
  rollbackDelta?: number
  rollbackHookKind?: string
}

export type RiskControlRollbackIncidentResult = {
  incident: RiskControlIncident
  applied: boolean
  alreadyRolledBack: boolean
}

export type RiskControlQuarantinedActor = {
  actorKey: string
  actorKind: RiskActorKind
  accountId?: string
  remotePeer?: string
  reason?: string
  incidentId?: string
  riskScore: number
  quarantinedAt: string
  expiresAt?: string
  updatedAt: string
}

export type StudioDMCAClaim = {
  claimId: string
  claimantUid: number
  claimantName: string
  claimantContact: string
  targetWorkKind: string
  targetWorkRef: string
  claimBasis: string
  evidenceSnapshot: string
  attachmentKeys: string[]
  status: DmcaClaimStatus
  resolutionNote?: string
  createdAt: string
  resolvedAt?: string
}

export type StudioResolveDMCAClaimRequest = {
  status: DmcaResolutionStatus
  note?: string
}

export type StudioPartSource = {
  partId?: number
  title?: string
  link: string
  duration?: number
}

export type StudioSourceReplacement = {
  replacementId: string
  videoUuid: string
  videoId?: number
  shortCode?: string
  authorUid: number
  parts: StudioPartSource[]
  reason?: string
  status: SourceReplacementStatus
  reviewNote?: string
  createdAt: string
  reviewedAt?: string
}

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
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (tag.startsWith('MD-') && (tag.includes('TEXT-FIELD') || tag.includes('SELECT'))) return true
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

/**
 * Formats frozen moderation snapshots or DMCA evidence into an HTML candidate
 * ready for `@dokidoki/ui`'s `sanitizePreviewHtml` (DOMPurify).
 */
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

/**
 * Parses either JSON (`[{ word, tier, category, replacement, enabled }]` or `{ items: [...] }`)
 * or line-delimited plain text (`word` or `word,tier,category,replacement`) for bulk sensitive word import.
 */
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
