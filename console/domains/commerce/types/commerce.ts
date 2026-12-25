import type { components } from '~/sdk'

type ApiSchemas = components['schemas']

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
  {
    id: 'storefront.vip.inspectUser',
    method: 'GET',
    path: '/api/v1/admin/vip/subscriptions/{uid}',
    permission: 'admin.commerce.vip.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.vip.grantUser',
    method: 'POST',
    path: '/api/v1/admin/vip/subscriptions/{uid}/grant',
    permission: 'admin.commerce.vip.write',
    highSec: true,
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
  {
    id: 'storefront.paidOfferings.list',
    method: 'GET',
    path: '/api/v1/admin/paid-offerings',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.paidOfferings.takedown',
    method: 'POST',
    path: '/api/v1/admin/paid-offerings/{offeringId}/takedown',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.showcase.list',
    method: 'GET',
    path: '/api/v1/admin/showcase/products',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },
  {
    id: 'storefront.showcase.takedown',
    method: 'POST',
    path: '/api/v1/admin/showcase/products/{productId}/takedown',
    permission: 'admin.commerce.mall.write',
    highSec: false,
    page: '/commerce/storefront',
  },

  // 3. Promotions & Brand Deals (6 — brand-deals resolve is RequireBearerOnly High-Sec)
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
    id: 'promotions.campaigns.pause',
    method: 'POST',
    path: '/api/v1/admin/promotions/campaigns/{campaignId}/pause',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.brandDeals.list',
    method: 'GET',
    path: '/api/v1/admin/brand-deals',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.briefs.list',
    method: 'GET',
    path: '/api/v1/admin/brand-deals/briefs',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.briefs.takedown',
    method: 'POST',
    path: '/api/v1/admin/brand-deals/briefs/{briefId}/takedown',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.brandDeals.get',
    method: 'GET',
    path: '/api/v1/admin/brand-deals/{dealId}',
    permission: 'admin.commerce.promotions.write',
    highSec: false,
    page: '/commerce/promotions',
  },
  {
    id: 'promotions.brandDeals.resolve',
    method: 'POST',
    path: '/api/v1/admin/brand-deals/{dealId}/resolve',
    permission: 'admin.commerce.promotions.write',
    highSec: true,
    page: '/commerce/promotions',
  },

  // 4. Settlement, Refunds, Wallet, Global Ledger/Orders & Creator Incentives (11)
  {
    id: 'monetization.wallet.get',
    method: 'GET',
    path: '/api/v1/admin/commerce/wallets/{uid}',
    permission: 'admin.commerce.wallet.write',
    highSec: false,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.ledger.list',
    method: 'GET',
    path: '/api/v1/admin/commerce/ledger',
    permission: 'admin.commerce.wallet.write',
    highSec: false,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.orders.list',
    method: 'GET',
    path: '/api/v1/admin/commerce/orders',
    permission: 'admin.commerce.wallet.write',
    highSec: false,
    page: '/commerce/settlement',
  },
  {
    id: 'monetization.incentives.statements.list',
    method: 'GET',
    path: '/api/v1/admin/monetization/incentives/runs/{runId}/statements',
    permission: 'admin.commerce.incentives.read',
    highSec: false,
    page: '/commerce/settlement',
  },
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
    id: 'monetization.wallet.debit',
    method: 'POST',
    path: '/api/v1/admin/commerce/wallets/{uid}/debit',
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

// 1. Storefront — OpenAPI schema derivations
export type StorefrontDeleteOutcome = ApiSchemas['StorefrontDeleteOutcomeData']
export type StorefrontVIPPlan = ApiSchemas['StorefrontVIPPlanData']
export type StorefrontCreateVIPPlanRequest = ApiSchemas['StorefrontCreateVIPPlanRequest']
export type StorefrontUpdateVIPPlanRequest = ApiSchemas['StorefrontUpdateVIPPlanRequest']

export type StorefrontMallSKU = ApiSchemas['StorefrontMallSKUData']
export type MallBundleType = StorefrontMallSKU['bundleType']

export const MALL_BUNDLE_TYPES: readonly MallBundleType[] = [
  'set',
  'avatar_frame',
  'sticker_pack',
  'single',
] as const

export type StorefrontCreateMallSKURequest = ApiSchemas['StorefrontCreateMallSKURequest']
export type StorefrontUpdateMallSKURequest = ApiSchemas['StorefrontUpdateMallSKURequest']
export type StorefrontAdminUserVIP = ApiSchemas['StorefrontAdminUserVIPData']
export type StorefrontAdminGrantVIPRequest = ApiSchemas['StorefrontAdminGrantVIPRequest']
export type StorefrontAdminTakedownRequest = ApiSchemas['StorefrontAdminTakedownRequest']
export type StorefrontPaidOffering = ApiSchemas['StorefrontPaidOfferingData']
export type StorefrontShowcaseProduct = ApiSchemas['StorefrontShowcaseProductData']

// 2. Promotions & Brand Deals — OpenAPI schema derivations
export type PromotionProfilePreview = ApiSchemas['PromotionsProfilePreviewData']
export type PromotionSettlementSummary = ApiSchemas['PromotionsSettlementSummaryData']
export type PromotionCampaign = ApiSchemas['PromotionsCampaignData']
export type PromotionCampaignStatus = PromotionCampaign['status']
export type PromotionBillingModel = PromotionCampaign['billingModel']
export type PromotionBrandBrief = ApiSchemas['PromotionsBrandBriefData']
export type BrandBriefStatus = PromotionBrandBrief['status']

export const PROMOTION_CAMPAIGN_STATUSES: readonly PromotionCampaignStatus[] = [
  'pending_review',
  'active',
  'paused',
  'exhausted',
  'rejected',
  'completed',
] as const

export type PromotionRejectCampaignRequest = ApiSchemas['PromotionsRejectCampaignRequest']
export type PromotionCampaignRefundResult = ApiSchemas['PromotionsCampaignRefundData']
export type PromotionBrandDeal = ApiSchemas['PromotionsBrandDealData']
export type BrandDealStatus = PromotionBrandDeal['status']
export type PromotionResolveDealRequest = ApiSchemas['PromotionsResolveDealRequest']
export type BrandDealResolveAction = PromotionResolveDealRequest['action']
export type PromotionDealSettlementResult = ApiSchemas['PromotionsDealSettlementData']

// 3. Monetization — OpenAPI schema derivations
export type RefundDisputeOrder = ApiSchemas['MonetizationRefundDisputeOrderData']
export type ResolveRefundDisputeRequest = ApiSchemas['MonetizationResolveRefundDisputeRequest']
export type RefundDisputeResolveAction = ResolveRefundDisputeRequest['action']
export type PaymentCallbackOutcome = ApiSchemas['MonetizationPaymentCallbackData']
export type AdminCreditWalletRequest = ApiSchemas['MonetizationAdminCreditWalletRequest']
export type AdminCreditWalletResult = ApiSchemas['MonetizationAdminCreditWalletData']
export type AdminDebitWalletRequest = ApiSchemas['MonetizationAdminDebitWalletRequest']
export type AdminDebitWalletResult = ApiSchemas['MonetizationAdminDebitWalletData']
export type AdminWalletPage = ApiSchemas['MonetizationAdminWalletPageData']
export type LedgerEntry = ApiSchemas['MonetizationLedgerEntryData']
export type AdminPaymentOrder = ApiSchemas['MonetizationAdminPaymentOrderData']
export type IncentiveStatement = ApiSchemas['MonetizationIncentiveStatementData']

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

export type TelemetryItemRequest = ApiSchemas['MonetizationTelemetryItemRequest']
export type IngestTelemetryRequest = ApiSchemas['MonetizationIngestTelemetryRequest']
export type TelemetryIngestMode = NonNullable<IngestTelemetryRequest['mode']>
export type IngestTelemetryResult = ApiSchemas['MonetizationIngestTelemetryData']
export type TriggerIncentiveRunRequest = ApiSchemas['MonetizationTriggerIncentiveRunRequest']
export type IncentiveRun = ApiSchemas['MonetizationIncentiveRunData']

// Pure Formatting & Validation Helpers
export function parseMajorAmountToCents(
  raw: string | number | null | undefined,
  options?: { allowZero?: boolean },
): number | null {
  if (raw === null || raw === undefined) return null
  const str = String(raw).trim().replace(/,/g, '')
  if (!str) return null
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(str)
  if (!match) return null
  const whole = Number.parseInt(match[1]!, 10)
  const fracStr = (match[2] ?? '').padEnd(2, '0')
  const frac = Number.parseInt(fracStr, 10)
  if (!Number.isSafeInteger(whole) || !Number.isSafeInteger(frac)) return null
  const cents = whole * 100 + frac
  if (!Number.isSafeInteger(cents)) return null
  if (options?.allowZero ? cents < 0 : cents <= 0) return null
  return cents
}

export function formatCentsToMajorInput(cents: number | null | undefined): string {
  if (cents === null || cents === undefined || !Number.isSafeInteger(cents) || cents < 0) {
    return ''
  }
  const whole = Math.floor(cents / 100)
  const frac = String(cents % 100).padStart(2, '0')
  return `${whole}.${frac}`
}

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
  const monthIndex = now.getUTCMonth()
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
