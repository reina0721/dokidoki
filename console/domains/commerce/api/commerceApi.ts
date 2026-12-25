import { HighSecCancelledError, type DokiDokiClient, type NormalizedPage } from '~/sdk'
import type {
  AdminCreditWalletRequest,
  AdminCreditWalletResult,
  AdminDebitWalletRequest,
  AdminDebitWalletResult,
  AdminPaymentOrder,
  AdminWalletPage,
  BrandBriefStatus,
  BrandDealStatus,
  IncentiveRun,
  IncentiveStatement,
  IngestTelemetryRequest,
  IngestTelemetryResult,
  LedgerEntry,
  MallBundleType,
  PaymentCallbackOutcome,
  PromotionBrandBrief,
  PromotionBrandDeal,
  PromotionCampaign,
  PromotionCampaignRefundResult,
  PromotionCampaignStatus,
  PromotionDealSettlementResult,
  PromotionRejectCampaignRequest,
  PromotionResolveDealRequest,
  RefundDisputeOrder,
  ResolveRefundDisputeRequest,
  StorefrontAdminGrantVIPRequest,
  StorefrontAdminTakedownRequest,
  StorefrontAdminUserVIP,
  StorefrontCreateMallSKURequest,
  StorefrontCreateVIPPlanRequest,
  StorefrontDeleteOutcome,
  StorefrontMallSKU,
  StorefrontPaidOffering,
  StorefrontShowcaseProduct,
  StorefrontUpdateMallSKURequest,
  StorefrontUpdateVIPPlanRequest,
  StorefrontVIPPlan,
  TriggerIncentiveRunRequest,
} from '../types/commerce.ts'

export { HighSecCancelledError }

function enc(segment: string): string {
  return encodeURIComponent(segment)
}

/**
 * Strongly typed API facade wiring all 18 backend admin endpoints for domain.commerce:
 * - Storefront VIP Plans (4) & Mall Decorations SKUs (4)
 * - Promotions Campaigns (3) & Brand Deal Arbitration (1)
 * - Monetization Refund Disputes (2), Manual Wallet Credit (1) & Creator Incentives (3)
 *
 * Every RequireBearerOnly monetization route enforces `await ensureHighSec()` and passes
 * `{ highSec: true }` so requests travel exclusively over the Nitro BFF Bearer proxy.
 */
export function createCommerceApi(
  client: DokiDokiClient,
  ensureHighSec: () => Promise<boolean>,
) {
  async function requireHighSec(): Promise<void> {
    const ok = await ensureHighSec()
    if (!ok) {
      throw new HighSecCancelledError()
    }
  }

  return {
    // =========================================================================
    // 1. Storefront Catalog — VIP Plans (4 admin routes)
    // =========================================================================
    listAdminVIPPlans(signal?: AbortSignal): Promise<StorefrontVIPPlan[]> {
      return client.requestData<StorefrontVIPPlan[]>('/api/v1/admin/vip/plans', {
        signal,
      })
    },

    createAdminVIPPlan(body: StorefrontCreateVIPPlanRequest): Promise<StorefrontVIPPlan> {
      return client.requestData<StorefrontVIPPlan>('/api/v1/admin/vip/plans', {
        method: 'POST',
        body,
      })
    },

    updateAdminVIPPlan(
      planId: string,
      body: StorefrontUpdateVIPPlanRequest,
    ): Promise<StorefrontVIPPlan> {
      return client.requestData<StorefrontVIPPlan>(`/api/v1/admin/vip/plans/${enc(planId)}`, {
        method: 'PATCH',
        body,
      })
    },

    deleteAdminVIPPlan(planId: string): Promise<StorefrontDeleteOutcome> {
      return client.requestData<StorefrontDeleteOutcome>(`/api/v1/admin/vip/plans/${enc(planId)}`, {
        method: 'DELETE',
      })
    },

    getAdminUserVIP(uid: number, signal?: AbortSignal): Promise<StorefrontAdminUserVIP> {
      return client.requestData<StorefrontAdminUserVIP>(
        `/api/v1/admin/vip/subscriptions/${enc(String(uid))}`,
        { signal },
      )
    },

    async grantAdminUserVIP(
      uid: number,
      body: StorefrontAdminGrantVIPRequest,
    ): Promise<StorefrontAdminUserVIP> {
      await requireHighSec()
      return client.requestData<StorefrontAdminUserVIP>(
        `/api/v1/admin/vip/subscriptions/${enc(String(uid))}/grant`,
        {
          method: 'POST',
          body,
          highSec: true,
        },
      )
    },

    // =========================================================================
    // 2. Storefront Catalog — Mall Decorations SKUs (4 admin routes)
    // =========================================================================
    listAdminMallSKUs(
      query?: {
        bundleType?: MallBundleType | ''
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<StorefrontMallSKU>> {
      return client.requestList<StorefrontMallSKU>('/api/v1/admin/mall/decorations', {
        query: {
          bundleType: query?.bundleType || undefined,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    createAdminMallSKU(body: StorefrontCreateMallSKURequest): Promise<StorefrontMallSKU> {
      return client.requestData<StorefrontMallSKU>('/api/v1/admin/mall/decorations', {
        method: 'POST',
        body,
      })
    },

    updateAdminMallSKU(
      skuId: string,
      body: StorefrontUpdateMallSKURequest,
    ): Promise<StorefrontMallSKU> {
      return client.requestData<StorefrontMallSKU>(`/api/v1/admin/mall/decorations/${enc(skuId)}`, {
        method: 'PATCH',
        body,
      })
    },

    deleteAdminMallSKU(skuId: string): Promise<StorefrontDeleteOutcome> {
      return client.requestData<StorefrontDeleteOutcome>(
        `/api/v1/admin/mall/decorations/${enc(skuId)}`,
        {
          method: 'DELETE',
        },
      )
    },

    listAdminPaidOfferings(
      query?: {
        kind?: string
        status?: string
        creatorUid?: number
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<StorefrontPaidOffering>> {
      return client.requestList<StorefrontPaidOffering>('/api/v1/admin/paid-offerings', {
        query: {
          kind: query?.kind || undefined,
          status: query?.status || undefined,
          creatorUid: query?.creatorUid,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    takedownAdminPaidOffering(
      offeringId: string,
      body: StorefrontAdminTakedownRequest = {},
    ): Promise<StorefrontPaidOffering> {
      return client.requestData<StorefrontPaidOffering>(
        `/api/v1/admin/paid-offerings/${enc(offeringId)}/takedown`,
        {
          method: 'POST',
          body,
        },
      )
    },

    listAdminShowcaseProducts(
      query?: {
        kind?: string
        creatorUid?: number
        includeInactive?: boolean
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<StorefrontShowcaseProduct>> {
      return client.requestList<StorefrontShowcaseProduct>('/api/v1/admin/showcase/products', {
        query: {
          kind: query?.kind || undefined,
          creatorUid: query?.creatorUid,
          includeInactive: query?.includeInactive ?? true,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    takedownAdminShowcaseProduct(
      productId: string,
      body: StorefrontAdminTakedownRequest = {},
    ): Promise<StorefrontShowcaseProduct> {
      return client.requestData<StorefrontShowcaseProduct>(
        `/api/v1/admin/showcase/products/${enc(productId)}/takedown`,
        {
          method: 'POST',
          body,
        },
      )
    },

    // =========================================================================
    // 3. Promotions & Brand Deals (4 admin routes)
    // =========================================================================
    listAdminCampaigns(
      query?: {
        status?: PromotionCampaignStatus | ''
        advertiserUid?: number
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<PromotionCampaign>> {
      return client.requestList<PromotionCampaign>('/api/v1/admin/promotions/campaigns', {
        query: {
          status: query?.status || undefined,
          advertiserUid: query?.advertiserUid,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    approveAdminCampaign(campaignId: string): Promise<PromotionCampaign> {
      return client.requestData<PromotionCampaign>(
        `/api/v1/admin/promotions/campaigns/${enc(campaignId)}/approve`,
        {
          method: 'POST',
        },
      )
    },

    rejectAdminCampaign(
      campaignId: string,
      body: PromotionRejectCampaignRequest,
    ): Promise<PromotionCampaignRefundResult> {
      return client.requestData<PromotionCampaignRefundResult>(
        `/api/v1/admin/promotions/campaigns/${enc(campaignId)}/reject`,
        {
          method: 'POST',
          body,
        },
      )
    },

    pauseAdminCampaign(
      campaignId: string,
      body: Partial<PromotionRejectCampaignRequest> = {},
    ): Promise<PromotionCampaign> {
      return client.requestData<PromotionCampaign>(
        `/api/v1/admin/promotions/campaigns/${enc(campaignId)}/pause`,
        {
          method: 'POST',
          body,
        },
      )
    },

    listAdminBrandBriefs(
      query?: {
        status?: BrandBriefStatus | ''
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<PromotionBrandBrief>> {
      return client.requestList<PromotionBrandBrief>('/api/v1/admin/brand-deals/briefs', {
        query: {
          status: query?.status || undefined,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    takedownAdminBrandBrief(
      briefId: string,
      body: Partial<PromotionRejectCampaignRequest> = {},
    ): Promise<PromotionBrandBrief> {
      return client.requestData<PromotionBrandBrief>(
        `/api/v1/admin/brand-deals/briefs/${enc(briefId)}/takedown`,
        {
          method: 'POST',
          body,
        },
      )
    },

    listAdminBrandDeals(
      query?: {
        status?: BrandDealStatus | ''
        briefId?: string
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<PromotionBrandDeal>> {
      return client.requestList<PromotionBrandDeal>('/api/v1/admin/brand-deals', {
        query: {
          status: query?.status || undefined,
          briefId: query?.briefId?.trim() || undefined,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    inspectBrandDeal(dealId: string, signal?: AbortSignal): Promise<PromotionBrandDeal> {
      return client.requestData<PromotionBrandDeal>(`/api/v1/admin/brand-deals/${enc(dealId)}`, {
        signal,
      })
    },

    async resolveAdminBrandDeal(
      dealId: string,
      body: PromotionResolveDealRequest,
    ): Promise<PromotionDealSettlementResult> {
      await requireHighSec()
      return client.requestData<PromotionDealSettlementResult>(
        `/api/v1/admin/brand-deals/${enc(dealId)}/resolve`,
        {
          method: 'POST',
          body,
          highSec: true,
        },
      )
    },

    // =========================================================================
    // 4. Monetization Settlement, Refunds, Wallet, Global Ledger/Orders & Incentives
    // =========================================================================
    getAdminUserWallet(
      uid: number,
      query?: { currency?: string; page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<AdminWalletPage> {
      return client.requestData<AdminWalletPage>(
        `/api/v1/admin/commerce/wallets/${enc(String(uid))}`,
        {
          query: {
            currency: query?.currency || undefined,
            page: query?.page,
            pageSize: query?.pageSize,
          },
          signal,
        },
      )
    },

    listAdminLedger(
      query?: { uid?: number; category?: string; page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<LedgerEntry>> {
      return client.requestList<LedgerEntry>('/api/v1/admin/commerce/ledger', {
        query: {
          uid: query?.uid,
          category: query?.category || undefined,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    listAdminOrders(
      query?: {
        status?: string
        category?: string
        buyerUid?: number
        recipientUid?: number
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<AdminPaymentOrder>> {
      return client.requestList<AdminPaymentOrder>('/api/v1/admin/commerce/orders', {
        query: {
          status: query?.status || undefined,
          category: query?.category || undefined,
          buyerUid: query?.buyerUid,
          recipientUid: query?.recipientUid,
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
      })
    },

    listIncentiveRunStatements(
      runId: string,
      query?: { page?: number; pageSize?: number },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<IncentiveStatement>> {
      return client.requestList<IncentiveStatement>(
        `/api/v1/admin/monetization/incentives/runs/${enc(runId)}/statements`,
        {
          query: {
            page: query?.page,
            pageSize: query?.pageSize,
          },
          signal,
        },
      )
    },

    async listRefundDisputes(
      query?: {
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<RefundDisputeOrder>> {
      await requireHighSec()
      return client.requestList<RefundDisputeOrder>('/api/v1/admin/commerce/refund-disputes', {
        query: {
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
        highSec: true,
      })
    },

    async resolveRefundDispute(
      orderId: string,
      body: ResolveRefundDisputeRequest,
    ): Promise<PaymentCallbackOutcome> {
      await requireHighSec()
      return client.requestData<PaymentCallbackOutcome>(
        `/api/v1/admin/commerce/orders/${enc(orderId)}/resolve-refund-dispute`,
        {
          method: 'POST',
          body,
          highSec: true,
        },
      )
    },

    async creditUserWallet(
      uid: number,
      body: AdminCreditWalletRequest,
    ): Promise<AdminCreditWalletResult> {
      await requireHighSec()
      return client.requestData<AdminCreditWalletResult>(
        `/api/v1/admin/commerce/wallets/${enc(String(uid))}/credit`,
        {
          method: 'POST',
          body,
          highSec: true,
        },
      )
    },

    async debitUserWallet(
      uid: number,
      body: AdminDebitWalletRequest,
    ): Promise<AdminDebitWalletResult> {
      await requireHighSec()
      return client.requestData<AdminDebitWalletResult>(
        `/api/v1/admin/commerce/wallets/${enc(String(uid))}/debit`,
        {
          method: 'POST',
          body,
          highSec: true,
        },
      )
    },

    async ingestIncentiveTelemetry(
      body: IngestTelemetryRequest,
    ): Promise<IngestTelemetryResult> {
      await requireHighSec()
      return client.requestData<IngestTelemetryResult>(
        '/api/v1/admin/monetization/incentives/telemetry',
        {
          method: 'POST',
          body,
          highSec: true,
        },
      )
    },

    async listIncentiveRuns(
      query?: {
        page?: number
        pageSize?: number
      },
      signal?: AbortSignal,
    ): Promise<NormalizedPage<IncentiveRun>> {
      await requireHighSec()
      return client.requestList<IncentiveRun>('/api/v1/admin/monetization/incentives/runs', {
        query: {
          page: query?.page,
          pageSize: query?.pageSize,
        },
        signal,
        highSec: true,
      })
    },

    async triggerIncentiveRun(body: TriggerIncentiveRunRequest = {}): Promise<IncentiveRun> {
      await requireHighSec()
      return client.requestData<IncentiveRun>('/api/v1/admin/monetization/incentives/runs', {
        method: 'POST',
        body,
        highSec: true,
      })
    },
  }
}

export type CommerceApi = ReturnType<typeof createCommerceApi>
