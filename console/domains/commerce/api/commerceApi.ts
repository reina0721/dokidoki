import type { DokiDokiClient } from '~/sdk'
import type { NormalizedPage } from '~/sdk'
import type {
  AdminCreditWalletRequest,
  AdminCreditWalletResult,
  BrandDealStatus,
  IncentiveRun,
  IngestTelemetryRequest,
  IngestTelemetryResult,
  MallBundleType,
  PaymentCallbackOutcome,
  PromotionBrandDeal,
  PromotionCampaign,
  PromotionCampaignRefundResult,
  PromotionCampaignStatus,
  PromotionDealSettlementResult,
  PromotionRejectCampaignRequest,
  PromotionResolveDealRequest,
  RefundDisputeOrder,
  ResolveRefundDisputeRequest,
  StorefrontCreateMallSKURequest,
  StorefrontCreateVIPPlanRequest,
  StorefrontDeleteOutcome,
  StorefrontMallSKU,
  StorefrontUpdateMallSKURequest,
  StorefrontUpdateVIPPlanRequest,
  StorefrontVIPPlan,
  TriggerIncentiveRunRequest,
} from '../types/commerce.ts'

export class HighSecCancelledError extends Error {
  constructor() {
    super('High-security elevation cancelled by operator')
    this.name = 'HighSecCancelledError'
  }
}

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
    // 4. Monetization Settlement, Refunds, Wallet & Creator Incentives
    //    (6 admin routes — ALL RequireBearerOnly High-Sec in backend)
    // =========================================================================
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
