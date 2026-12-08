export type CommerceHttpMethod = 'GET' | 'POST' | 'PATCH' | 'DELETE'

export type CommercePagePath =
  | '/commerce/storefront'
  | '/commerce/promotions'
  | '/commerce/settlement'

export type CommerceAdminRouteSpec = {
  readonly id: string
  readonly method: CommerceHttpMethod
  readonly path: string
  readonly permission: string
  /** True when the backend handler enforces RequireBearerOnly (High-Sec BFF Bearer tunnel) */
  readonly highSec: boolean
  readonly page: CommercePagePath
}

/**
 * Complete registry of all 18 backend admin endpoints owned by domain.commerce.
 *
 * Verified directly against backend OpenAPI contracts and HTTP route handlers:
 * - storefront (8): RequirePermission (standard admin session)
 * - promotions (4): RequirePermission (standard admin session)
 * - monetization (6): ALL 6 handlers enforce RequireBearerOnly (security: [bearerAuth])
 *   in backend/extensions/domains/commerce/monetization/internal/http/handler.go:94-96,118-120
 */
export const COMMERCE_ADMIN_ROUTES = [
  // 1. Storefront Catalog — VIP Plans (4)
  {
    id: 'storefront.vip.list',
    method: 'GET',
    path: '/api/v1/admin/vip/plans',
    permission: 'admin.commerce.vip.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.vip.create',
    method: 'POST',
    path: '/api/v1/admin/vip/plans',
    permission: 'admin.commerce.vip.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.vip.update',
    method: 'PATCH',
    path: '/api/v1/admin/vip/plans/{planId}',
    permission: 'admin.commerce.vip.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.vip.delete',
    method: 'DELETE',
    path: '/api/v1/admin/vip/plans/{planId}',
    permission: 'admin.commerce.vip.write',
    highSec: false,
    page: '/commerce/storefront',
  },

  // 2. Storefront Catalog — Mall Decorations SKUs (4)
  {
    id: 'storefront.mall.list',
    method: 'GET',
    path: '/api/v1/admin/mall/decorations',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.mall.create',
    method: 'POST',
    path: '/api/v1/admin/mall/decorations',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.mall.update',
    method: 'PATCH',
    path: '/api/v1/admin/mall/decorations/{skuId}',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.mall.delete',
    method: 'DELETE',
    path: '/api/v1/admin/mall/decorations/{skuId}',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },

  // 3. Promotions & Brand Deals (4)
  {
    id: 'promotions.campaigns.list',
    method: 'GET',
    path: '/api/v1/admin/promotions/campaigns',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.campaigns.approve',
    method: 'POST',
    path: '/api/v1/admin/promotions/campaigns/{campaignId}/approve',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.campaigns.reject',
    method: 'POST',
    path: '/api/v1/admin/promotions/campaigns/{campaignId}/reject',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.brandDeals.resolve',
    method: 'POST',
    path: '/api/v1/admin/brand-deals/{dealId}/resolve',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },

  // 4. Settlement, Refunds, Wallet & Creator Incentives (6 — ALL RequireBearerOnly High-Sec)
  {
    id: 'monetization.refundDisputes.list',
    method: 'GET',
    path: '/api/v1/admin/commerce/refund-disputes',
    permission: 'admin.commerce.wallet.write',
    highSec: true,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.refundDisputes.resolve',
    method: 'POST',
    path: '/api/v1/admin/commerce/orders/{orderId}/resolve-refund-dispute',
    permission: 'admin.commerce.wallet.write',
    highSec: true,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.wallet.credit',
    method: 'POST',
    path: '/api/v1/admin/commerce/wallets/{uid}/credit',
    permission: 'admin.commerce.wallet.write',
    highSec: true,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.incentives.telemetry',
    method: 'POST',
    path: '/api/v1/admin/monetization/incentives/telemetry',
    permission: 'admin.commerce.incentives.write',
    highSec: true,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.incentives.runs.list',
    method: 'GET',
    path: '/api/v1/admin/monetization/incentives/runs',
    permission: 'admin.commerce.incentives.read',
    highSec: true,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.incentives.runs.trigger',
    method: 'POST',
    path: '/api/v1/admin/monetization/incentives/runs',
    permission: 'admin.commerce.incentives.write',
    highSec: true,
    page: '/commerce/settlement',
  },
] as const satisfies readonly CommerceAdminRouteSpec[]

// ============================================================================
// 1. Storefront — VIP Plans & Mall Decorations SKUs
// ============================================================================

export type StorefrontDeleteOutcome = {
  deleted: boolean
  archived: boolean
}

export type StorefrontVIPPlan = {
  planId: string
  name: string
  billingMonths: number
  priceCents: number
  currency: string
  monthlyCoins: number
  monthlyCouponCents: number
  active: boolean
  createdAt: number
  updatedAt: number
}

export type StorefrontCreateVIPPlanRequest = {
  planId?: string
  name: string
  billingMonths: number
  priceCents: number
  currency: string
  monthlyCoins?: number
  monthlyCouponCents?: number
  active?: boolean
}

export type StorefrontUpdateVIPPlanRequest = {
  name?: string
  billingMonths?: number
  priceCents?: number
  currency?: string
  monthlyCoins?: number
  monthlyCouponCents?: number
  active?: boolean
}

export type MallBundleType = 'set' | 'avatar_frame' | 'sticker_pack' | 'single'

export const MALL_BUNDLE_TYPES: readonly MallBundleType[] = [
  'set',
  'avatar_frame',
  'sticker_pack',
  'single',
] as const

export type StorefrontMallSKU = {
  skuId: string
  title: string
  description: string
  coverKey: string
  bundleType: MallBundleType
  decorationItemIds: string[]
  grantDurationDays: number
  priceCents: number
  vipPriceCents: number
  effectivePriceCents: number
  vipDiscountApplied: boolean
  currency: string
  stockLimit: number
  stockSold: number
  stockRemaining: number
  soldOut: boolean
  coBrandCreatorAccountId: string
  coBrandSplitBps: number
  active: boolean
  createdAt: number
  updatedAt: number
}

export type StorefrontCreateMallSKURequest = {
  skuId?: string
  title: string
  description?: string
  coverKey?: string
  bundleType: MallBundleType
  decorationItemIds: string[]
  grantDurationDays?: number
  priceCents: number
  vipPriceCents?: number
  currency: string
  stockLimit?: number
  coBrandCreatorAccountId?: string
  coBrandSplitBps?: number
  active?: boolean
}

export type StorefrontUpdateMallSKURequest = {
  title?: string
  description?: string
  coverKey?: string
  bundleType?: MallBundleType
  decorationItemIds?: string[]
  grantDurationDays?: number
  priceCents?: number
  vipPriceCents?: number
  currency?: string
  stockLimit?: number
  coBrandCreatorAccountId?: string
  coBrandSplitBps?: number
  active?: boolean
}

// ============================================================================
// 2. Promotions — Native Feed Campaigns & Brand Deals
// ============================================================================

export type PromotionCampaignStatus =
  | 'pending_review'
  | 'active'
  | 'paused'
  | 'exhausted'
  | 'rejected'
  | 'completed'

export const PROMOTION_CAMPAIGN_STATUSES: readonly PromotionCampaignStatus[] = [
  'pending_review',
  'active',
  'paused',
  'exhausted',
  'rejected',
  'completed',
] as const

export type PromotionBillingModel = 'cpm' | 'cpc'

export type PromotionProfilePreview = {
  uid: number
  username?: string
  nickname?: string
  avatar?: string
}

export type PromotionSettlementSummary = {
  txId?: string
  orderId?: string
  status?: string
  grossCents: number
  platformFeeCents: number
  netCents: number
  currency?: string
  buyerBalanceAfter: number
  splitApplied: boolean
  idempotent: boolean
}

export type PromotionCampaign = {
  campaignId: string
  advertiserAccountId: string
  advertiserUid: number
  advertiserProfile?: PromotionProfilePreview
  title: string
  creativeId: string
  targetKind?: string
  targetId?: string
  creativeTitle: string
  creativeSummary?: string
  coverKey?: string
  landingUrl?: string
  billingModel: PromotionBillingModel
  bidCents: number
  budgetCents: number
  spentCents: number
  remainingBudgetCents: number
  currency: string
  escrowId?: string
  targetPartitions: string[]
  targetTags: string[]
  targetKinds: string[]
  dailyCapPerViewer: number
  status: PromotionCampaignStatus
  rejectionReason?: string
  startAt: number
  endAt?: number
  impressions: number
  clicks: number
  createdAt: number
  updatedAt: number
}

export type PromotionRejectCampaignRequest = {
  reason: string
}

export type PromotionCampaignRefundResult = {
  campaign: PromotionCampaign
  refundedCents: number
  settlement?: PromotionSettlementSummary
}

export type BrandDealStatus =
  | 'quoted'
  | 'contracted'
  | 'escrow_funded'
  | 'submitted'
  | 'accepted_settled'
  | 'disputed'
  | 'canceled'
  | 'refunded'

export type BrandDealResolveAction = 'release' | 'refund'

export type PromotionResolveDealRequest = {
  action: BrandDealResolveAction
  note?: string
}

export type PromotionBrandDeal = {
  dealId: string
  briefId: string
  brandAccountId: string
  brandName: string
  brandProfile?: PromotionProfilePreview
  creatorAccountId: string
  creatorUid: number
  creatorProfile?: PromotionProfilePreview
  quotedCents: number
  currency: string
  proposalNote?: string
  status: BrandDealStatus
  escrowId?: string
  deliverableWorkKind?: string
  deliverableWorkId?: string
  disclosureLabel: string
  disclosureLocked: boolean
  submittedAt?: number
  autoAcceptAt?: number
  settledAt?: number
  disputeReason?: string
  resolutionNote?: string
  createdAt: number
  updatedAt: number
}

export type PromotionDealSettlementResult = {
  deal: PromotionBrandDeal
  settlement?: PromotionSettlementSummary
  idempotent: boolean
}

// ============================================================================
// 3. Monetization — Refund Disputes, Wallet Credit & Creator Incentives
// ============================================================================

export type RefundDisputeOrder = {
  orderId: string
  txId?: string
  buyerAccountId: string
  recipientAccountId: string
  category: string
  workKind?: string
  workId?: string
  status: string
  grossCents: number
  platformFeeCents: number
  netCents: number
  currency: string
  splitApplied: boolean
  refundEventId?: string
  refundProvider?: string
  refundProviderTxId?: string
  disputeReason?: string
  settledAt?: number
  updatedAt: number
}

export type RefundDisputeResolveAction = 'complete_refund' | 'dismiss'

export type ResolveRefundDisputeRequest = {
  action: RefundDisputeResolveAction
  reason?: string
}

export type PaymentCallbackOutcome = {
  orderId: string
  txId?: string
  eventId: string
  status: string
  grossCents: number
  platformFeeCents: number
  netCents: number
  currency: string
  splitApplied: boolean
  idempotent: boolean
  settledAt?: number
}

export type AdminCreditWalletRequest = {
  amountCents: number
  currency?: string
  reason?: string
  idempotencyKey: string
}

export type AdminCreditWalletResult = {
  txId: string
  orderId: string
  accountId: string
  uid: number
  currency: string
  amountCents: number
  balanceAfter: number
  idempotent: boolean
  createdAt: number
}

export type TelemetryWorkKind =
  | 'video'
  | 'moment'
  | 'article'
  | 'visual_work'
  | 'audio'
  | 'course'

export const TELEMETRY_WORK_KINDS: readonly TelemetryWorkKind[] = [
  'video',
  'moment',
  'article',
  'visual_work',
  'audio',
  'course',
] as const

export type TelemetryIngestMode = 'replace' | 'increment'

export type TelemetryItemRequest = {
  workKind: string
  workId: string
  creatorUid?: number
  creatorAccountId?: string
  effectiveCompletionSeconds: number
  weightedInteractions: number
  windowStart?: number
  windowEnd?: number
}

export type IngestTelemetryRequest = {
  periodKey: string
  mode?: TelemetryIngestMode
  items: TelemetryItemRequest[]
}

export type IngestTelemetryResult = {
  periodKey: string
  upserted: number
}

export type TriggerIncentiveRunRequest = {
  periodKey?: string
}

export type IncentiveRun = {
  runId: string
  periodKey: string
  poolBudgetCents: number
  currency: string
  distributedCents: number
  totalQualityScore: number
  eligibleWorkCount: number
  excludedWorkCount: number
  settledCreatorCount: number
  status: string
  triggeredBy: string
  idempotent: boolean
  startedAt: number
  completedAt?: number
}

// ============================================================================
// Pure Formatting & Validation Helpers
// ============================================================================

export function formatMoneyCents(cents: number | null | undefined, currency = 'CNY'): string {
  if (cents === null || cents === undefined || !Number.isFinite(cents)) return '—'
  const code = (currency || 'CNY').trim().toUpperCase()
  const major = cents / 100
  const formatted = major.toLocaleString(undefined, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })
  return `${code} ${formatted}`
}

export function formatBpsPercent(bps: number | null | undefined): string {
  if (bps === null || bps === undefined || !Number.isFinite(bps)) return '0%'
  return `${(bps / 100).toFixed(2).replace(/\.00$/, '')}%`
}

export function isValidPeriodKey(value: string): boolean {
  if (!/^\d{4}-\d{2}$/.test(value)) return false
  const month = Number.parseInt(value.slice(5, 7), 10)
  return month >= 1 && month <= 12
}

export function getPreviousMonthPeriodKey(now: Date = new Date()): string {
  const year = now.getUTCFullYear()
  const monthIndex = now.getUTCMonth() // 0..11
  const prev = new Date(Date.UTC(year, monthIndex - 1, 1))
  const yyyy = String(prev.getUTCFullYear())
  const mm = String(prev.getUTCMonth() + 1).padStart(2, '0')
  return `${yyyy}-${mm}`
}

export function generateCreditIdempotencyKey(): string {
  const ts = Date.now().toString(36)
  const rand =
    typeof globalThis.crypto?.randomUUID === 'function'
      ? globalThis.crypto.randomUUID().slice(0, 8)
      : Math.random().toString(36).slice(2, 10)
  return `admin-credit-${ts}-${rand}`
}
