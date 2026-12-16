<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import { useEntityNavigator } from '~/platform/shell'
import {
  DkBadge,
  DkBanner,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIcon,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkText,
  DkTonalRow,
  DkWorkPage,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { HighSecCancelledError, useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  PROMOTION_CAMPAIGN_STATUSES,
  formatMoneyCents,
  parseMajorAmountToCents,
  type BrandDealResolveAction,
  type PromotionBrandDeal,
  type PromotionCampaign,
  type PromotionCampaignRefundResult,
  type PromotionCampaignStatus,
  type PromotionDealSettlementResult,
} from '../../types/commerce.ts'

const { t, te, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity: navigateEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommerceApi()

const canManagePromotions = computed(() =>
  can({ allOf: ['admin.commerce.promotions.write'] }),
)

const activeTab = useRouteQueryState('tab', 'campaigns', {
  allowed: ['campaigns', 'brand-deals'] as const,
})

// ============================================================================
// 1. Native Ad Campaigns Review (3 Admin Endpoints)
// ============================================================================

const {
  state: tableState,
  hasActiveFilters,
  reset: resetFilters,
} = useUrlTableState({
  pageSize: 20,
  filters: {
    status: '',
    advertiserUid: '',
  },
})

const parsedAdvertiserUid = computed<number | undefined>(() => {
  const raw = tableState.filters.advertiserUid.trim()
  if (!raw) return undefined
  const num = Number.parseInt(raw, 10)
  return Number.isSafeInteger(num) && num > 0 ? num : undefined
})

watch(
  () => [tableState.filters.status, tableState.filters.advertiserUid],
  () => {
    tableState.page = 1
  },
)

const campaignsQ = useQuery({
  queryKey: [
    'commerce',
    'promotions',
    'campaigns',
    () => tableState.page,
    () => tableState.pageSize,
    () => tableState.filters.status,
    () => parsedAdvertiserUid.value ?? '',
  ],
  enabled: () => canManagePromotions.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminCampaigns(
      {
        status: (tableState.filters.status as PromotionCampaignStatus | '') || undefined,
        advertiserUid: parsedAdvertiserUid.value,
        page: tableState.page,
        pageSize: tableState.pageSize,
      },
      signal,
    ),
})

const pendingCampaignsTotalQ = useQuery({
  queryKey: ['commerce', 'promotions', 'campaigns-kpi', 'pending_review', () => parsedAdvertiserUid.value ?? ''],
  enabled: () => canManagePromotions.value,
  queryFn: ({ signal }) =>
    api.listAdminCampaigns(
      {
        status: 'pending_review',
        advertiserUid: parsedAdvertiserUid.value,
        page: 1,
        pageSize: 1,
      },
      signal,
    ),
})

const activeCampaignsTotalQ = useQuery({
  queryKey: ['commerce', 'promotions', 'campaigns-kpi', 'active', () => parsedAdvertiserUid.value ?? ''],
  enabled: () => canManagePromotions.value,
  queryFn: ({ signal }) =>
    api.listAdminCampaigns(
      {
        status: 'active',
        advertiserUid: parsedAdvertiserUid.value,
        page: 1,
        pageSize: 1,
      },
      signal,
    ),
})

const campaigns = computed<readonly PromotionCampaign[]>(() => campaignsQ.data.value?.items ?? [])
const totalCampaigns = computed(() => campaignsQ.data.value?.total ?? campaigns.value.length)
const pendingReviewCount = computed(() => pendingCampaignsTotalQ.data.value?.total ?? 0)
const activeDeliveryCount = computed(() => activeCampaignsTotalQ.data.value?.total ?? 0)
const remainingBudgets = computed(() => {
  const totals = new Map<string, number>()
  for (const campaign of campaigns.value) {
    totals.set(campaign.currency, (totals.get(campaign.currency) ?? 0) + campaign.remainingBudgetCents)
  }
  return [...totals].toSorted(([a], [b]) => a.localeCompare(b)).map(([currency, cents]) => formatMoneyCents(cents, currency))
})

const statusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('commerce.common.allStatuses') },
  ...PROMOTION_CAMPAIGN_STATUSES.map(st => ({
    value: st,
    label: t(`commerce.promotions.status_${st}`),
  })),
])

const campaignColumns = computed<DkTableColumn<PromotionCampaign>[]>(() => [
  { key: 'title', label: t('commerce.promotions.campaigns.colCampaign'), minWidth: '210px' },
  { key: 'advertiser', label: t('commerce.promotions.campaigns.colAdvertiser'), width: '150px' },
  { key: 'billing', label: t('commerce.promotions.campaigns.colBilling'), width: '140px' },
  { key: 'budget', label: t('commerce.promotions.campaigns.colBudget'), width: '175px', align: 'right' },
  { key: 'delivery', label: t('commerce.promotions.campaigns.colDelivery'), width: '145px', align: 'right' },
  { key: 'status', label: t('commerce.common.status'), width: '130px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '175px', align: 'right' },
])

function campaignStatusTone(
  status: PromotionCampaignStatus,
): 'success' | 'warning' | 'danger' | 'info' | 'neutral' {
  switch (status) {
    case 'active':
      return 'success'
    case 'pending_review':
      return 'warning'
    case 'rejected':
      return 'danger'
    case 'completed':
      return 'info'
    default:
      return 'neutral'
  }
}

function formatCtr(impressions: number, clicks: number): string {
  if (!impressions || impressions <= 0) return '0.00%'
  return `${((clicks / impressions) * 100).toFixed(2)}%`
}

// Inspection drawer
const selectedCampaign = ref<PromotionCampaign | null>(null)
const drawerOpen = ref(false)

function openCampaignDrawer(row: PromotionCampaign) {
  selectedCampaign.value = row
  drawerOpen.value = true
}

// Approve confirmation dialog
const approveTarget = ref<PromotionCampaign | null>(null)
const approveDialogOpen = ref(false)
const approving = ref(false)

function promptApproveCampaign(campaign: PromotionCampaign) {
  approveTarget.value = campaign
  approveDialogOpen.value = true
}

async function confirmApproveCampaign() {
  const target = approveTarget.value
  if (!target) return
  approving.value = true
  try {
    const updated = await api.approveAdminCampaign(target.campaignId)
    toast.success(
      t('commerce.promotions.campaigns.approvedToast', {
        campaignId: updated.campaignId,
      }),
    )
    approveDialogOpen.value = false
    approveTarget.value = null
    if (selectedCampaign.value?.campaignId === updated.campaignId) {
      selectedCampaign.value = updated
    }
    await Promise.all([
      campaignsQ.refetch(),
      pendingCampaignsTotalQ.refetch(),
      activeCampaignsTotalQ.refetch(),
    ])
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.campaigns.approveFailed'))
  } finally {
    approving.value = false
  }
}

// Reject Danger Dialog
const rejectTarget = ref<PromotionCampaign | null>(null)
const rejectDialogOpen = ref(false)
const rejecting = ref(false)
const lastRejectReceipt = ref<PromotionCampaignRefundResult | null>(null)

function promptRejectCampaign(campaign: PromotionCampaign) {
  rejectTarget.value = campaign
  rejectDialogOpen.value = true
}

async function confirmRejectCampaign(payload: { reason: string }) {
  const target = rejectTarget.value
  if (!target) return
  rejecting.value = true
  try {
    const res = await api.rejectAdminCampaign(target.campaignId, {
      reason: payload.reason,
    })
    lastRejectReceipt.value = res
    toast.success(
      t('commerce.promotions.campaigns.rejectedToast', {
        campaignId: res.campaign.campaignId,
        refunded: formatMoneyCents(res.refundedCents, res.campaign.currency),
      }),
    )
    rejectDialogOpen.value = false
    rejectTarget.value = null
    if (selectedCampaign.value?.campaignId === res.campaign.campaignId) {
      selectedCampaign.value = res.campaign
    }
    await Promise.all([
      campaignsQ.refetch(),
      pendingCampaignsTotalQ.refetch(),
      activeCampaignsTotalQ.refetch(),
    ])
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.campaigns.rejectFailed'))
  } finally {
    rejecting.value = false
  }
}

// ============================================================================
// 2. Disputed Brand Deal Escrow Arbitration (3 Admin Endpoints)
// ============================================================================

const brandDealsPage = ref(1)
const brandDealsPageSize = ref(10)

const disputedDealsQ = useQuery({
  queryKey: [
    'commerce',
    'promotions',
    'brand-deals',
    'disputed',
    () => brandDealsPage.value,
    () => brandDealsPageSize.value,
  ],
  enabled: () => canManagePromotions.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminBrandDeals(
      {
        status: 'disputed',
        page: brandDealsPage.value,
        pageSize: brandDealsPageSize.value,
      },
      signal,
    ),
})

const disputedDeals = computed<readonly PromotionBrandDeal[]>(
  () => disputedDealsQ.data.value?.items ?? [],
)
const disputedDealsTotal = computed(
  () => disputedDealsQ.data.value?.total ?? disputedDeals.value.length,
)
const disputedDealsPageMeta = computed(() => {
  const data = disputedDealsQ.data.value
  if (!data) return null
  return {
    page: data.page,
    pageSize: data.pageSize,
    total: data.total,
    hasMore: data.hasMore,
    nextCursor: data.nextCursor,
  }
})

const disputedDealColumns = computed<DkTableColumn<PromotionBrandDeal>[]>(() => [
  { key: 'dealId', label: t('commerce.promotions.brandDeals.fieldDealId'), minWidth: '180px' },
  { key: 'parties', label: t('commerce.promotions.brandDeals.brandAndCreator'), minWidth: '200px' },
  { key: 'quoted', label: t('commerce.promotions.brandDeals.quotedAmount'), width: '150px', align: 'right' },
  { key: 'status', label: t('commerce.common.status'), width: '120px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '140px', align: 'right' },
])

const dealForm = reactive({
  dealId: '',
  action: 'release' as BrandDealResolveAction,
  expectedAmountMajor: '',
  currency: 'CNY',
  contextVerified: false,
})
const inspectedDeal = ref<PromotionBrandDeal | null>(null)
const inspectingDeal = ref(false)
const dealLookupAttempted = ref(false)
const dealLookupFallbackRequired = ref(false)
const dealResolveDialogOpen = ref(false)
const resolvingDeal = ref(false)
const lastDealResolution = ref<PromotionDealSettlementResult | null>(null)
const sessionResolvedDeals = ref<PromotionDealSettlementResult[]>([])

function selectDisputedDeal(row: PromotionBrandDeal) {
  dealForm.dealId = row.dealId
  inspectedDeal.value = row
  dealLookupAttempted.value = true
  dealLookupFallbackRequired.value = false
}

watch(
  () => dealForm.dealId,
  (next) => {
    const trimmed = next.trim()
    if (inspectedDeal.value && inspectedDeal.value.dealId !== trimmed) {
      inspectedDeal.value = null
    }
    dealLookupAttempted.value = false
    dealLookupFallbackRequired.value = false
    dealForm.contextVerified = false
  },
)

const expectedDealCents = computed(() => parseMajorAmountToCents(dealForm.expectedAmountMajor))
const expectedDealAmountError = computed(() => {
  if (!dealForm.expectedAmountMajor.trim()) return undefined
  return expectedDealCents.value === null
    ? t('commerce.common.invalidMajorAmount')
    : undefined
})

const hasActiveInspectedDeal = computed(
  () =>
    Boolean(inspectedDeal.value) &&
    inspectedDeal.value?.dealId === dealForm.dealId.trim(),
)

const canPromptDealResolution = computed(() => {
  if (!dealForm.dealId.trim()) return false
  if (hasActiveInspectedDeal.value) {
    return inspectedDeal.value?.status === 'disputed'
  }
  return (
    dealLookupAttempted.value &&
    dealForm.contextVerified &&
    expectedDealCents.value !== null &&
    dealForm.currency.trim().length === 3
  )
})

const dealPreviewFormattedAmount = computed(() => {
  if (hasActiveInspectedDeal.value && inspectedDeal.value) {
    return formatMoneyCents(inspectedDeal.value.quotedCents, inspectedDeal.value.currency)
  }
  if (expectedDealCents.value !== null) {
    return formatMoneyCents(expectedDealCents.value, dealForm.currency || 'CNY')
  }
  return '—'
})

async function lookupBrandDeal() {
  const dealId = dealForm.dealId.trim()
  if (!dealId) return
  inspectingDeal.value = true
  dealLookupAttempted.value = true
  try {
    const found = await api.inspectBrandDeal(dealId)
    inspectedDeal.value = found
    dealLookupFallbackRequired.value = false
  } catch {
    inspectedDeal.value = null
    dealLookupFallbackRequired.value = true
  } finally {
    inspectingDeal.value = false
  }
}

const dealActionOptions = computed<DkSelectOption[]>(() => [
  { value: 'release', label: t('commerce.promotions.brandDeals.actionRelease') },
  { value: 'refund', label: t('commerce.promotions.brandDeals.actionRefund') },
])

const dealConfirmKeyword = computed(() =>
  dealForm.action === 'release' ? 'RELEASE' : 'REFUND',
)

function promptResolveBrandDeal() {
  if (!canPromptDealResolution.value) return
  dealResolveDialogOpen.value = true
}

async function confirmResolveBrandDeal(payload: { reason: string }) {
  const dealId = dealForm.dealId.trim()
  if (!dealId) return
  resolvingDeal.value = true
  try {
    const res = await api.resolveAdminBrandDeal(dealId, {
      action: dealForm.action,
      note: payload.reason || undefined,
    })
    lastDealResolution.value = res
    sessionResolvedDeals.value = [res, ...sessionResolvedDeals.value.slice(0, 19)]
    toast.success(
      t('commerce.promotions.brandDeals.resolvedToast', {
        dealId: res.deal.dealId,
        status: res.deal.status,
      }),
    )
    dealResolveDialogOpen.value = false
    dealForm.dealId = ''
    dealForm.expectedAmountMajor = ''
    dealForm.contextVerified = false
    inspectedDeal.value = null
    dealLookupAttempted.value = false
    dealLookupFallbackRequired.value = false
    await disputedDealsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.promotions.brandDeals.resolveFailed'))
  } finally {
    resolvingDeal.value = false
  }
}

const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'campaigns',
    label: t('commerce.promotions.tabCampaigns'),
    icon: 'zap',
    badge: totalCampaigns.value,
  },
  {
    id: 'brand-deals',
    label: t('commerce.promotions.tabBrandDeals'),
    icon: 'scale',
    badge: disputedDealsTotal.value || sessionResolvedDeals.value.length || undefined,
  },
])

function jumpToUser(uid: number) {
  if (uid > 0) {
    void navigateEntity({ kind: 'account', uid })
  }
}
</script>

<template>
  <DkWorkPage class="dk-commerce-page" :title="t('commerce.promotions.title')" :description="t('commerce.promotions.subtitle')">
    <DkTabs
      :model-value="activeTab"
      :items="tabs"
      :label="t('commerce.promotions.title')"
      @update:model-value="v => { activeTab = v as 'campaigns' | 'brand-deals' }"
    />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- TAB 1: Native Ad Campaigns -->
      <template v-if="activeTab === 'campaigns'">
        <DkGrid cols="auto" min-item-width="210px" gap="md">
          <DkStatCard
            :label="t('commerce.promotions.kpiTotal')"
            :value="campaignsQ.isSuccess.value ? formatNumber(totalCampaigns) : '—'"
            icon="zap"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.isFetched.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && campaignsQ.isFetched.value"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiPending')"
            :value="pendingCampaignsTotalQ.isSuccess.value ? formatNumber(pendingReviewCount) : '—'"
            icon="clock"
            :tone="pendingReviewCount > 0 ? 'warning' : 'default'"
            :loading="canManagePromotions && pendingCampaignsTotalQ.isPending.value && !pendingCampaignsTotalQ.isFetched.value"
            :refreshing="canManagePromotions && pendingCampaignsTotalQ.isFetching.value && pendingCampaignsTotalQ.isFetched.value"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiActive')"
            :value="activeCampaignsTotalQ.isSuccess.value ? formatNumber(activeDeliveryCount) : '—'"
            icon="check-circle"
            tone="success"
            :loading="canManagePromotions && activeCampaignsTotalQ.isPending.value && !activeCampaignsTotalQ.isFetched.value"
            :refreshing="canManagePromotions && activeCampaignsTotalQ.isFetching.value && activeCampaignsTotalQ.isFetched.value"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiRemainingBudget')"
            :value="remainingBudgets.join(' · ') || '—'"
            :hint="t('commerce.storefront.kpiPageScopeHint')"
            icon="coins"
            tone="primary"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.isFetched.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && campaignsQ.isFetched.value"
          />
        </DkGrid>

        <DkBanner
          v-if="lastRejectReceipt"
          tone="info"
          icon="check-circle"
          :title="t('commerce.promotions.campaigns.refundReceiptTitle')"
        >
          <DkStack direction="row" align="center" gap="sm" wrap>
            <DkBadge tone="danger" size="sm">{{ te(null, lastRejectReceipt.campaign.status) }}</DkBadge>
            <DkText variant="caption" tone="muted">
              {{ lastRejectReceipt.campaign.campaignId }} · {{ lastRejectReceipt.campaign.title }}
            </DkText>
            <DkText as="strong" variant="body-strong" tabular>
              {{
                t('commerce.promotions.campaigns.refundedAmount', {
                  amount: formatMoneyCents(
                    lastRejectReceipt.refundedCents,
                    lastRejectReceipt.campaign.currency,
                  ),
                })
              }}
            </DkText>
          </DkStack>
          <template #actions>
            <DkButton variant="text" size="sm" icon="x" @click="lastRejectReceipt = null">
              {{ t('commerce.common.dismiss') }}
            </DkButton>
          </template>
        </DkBanner>

        <DkDataTable
          :rows="campaigns"
          :columns="campaignColumns"
          row-key="campaignId"
          :active-key="selectedCampaign?.campaignId ?? null"
          :loading="campaignsQ.isFetching.value"
          :stale="campaignsQ.isPlaceholderData.value"
          :failed="campaignsQ.isError.value"
          @retry="campaignsQ.refetch()"
          :page="tableState.page"
          :page-size="tableState.pageSize"
          :page-meta="
            campaignsQ.data.value
              ? {
                page: campaignsQ.data.value.page,
                pageSize: campaignsQ.data.value.pageSize,
                total: campaignsQ.data.value.total,
                hasMore: campaignsQ.data.value.hasMore,
              }
              : null
          "
          :empty-title="t('commerce.promotions.campaigns.emptyTitle')"
          :empty-description="t('commerce.promotions.campaigns.emptyDesc')"
          @update:page="p => { tableState.page = p }"
          @update:page-size="s => { tableState.pageSize = s; tableState.page = 1 }"
          :row-action-label="t('commerce.common.inspect')"
          @row-click="openCampaignDrawer"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="hasActiveFilters"
              :loading="campaignsQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="resetFilters"
              @refresh="campaignsQ.refetch()"
            >
              <DkStack direction="row" align="end" gap="sm" wrap>
                <DkSelect
                  v-model="tableState.filters.status"
                  :label="t('commerce.common.status')"
                  :options="statusOptions"
                />
                <DkField
                  v-model="tableState.filters.advertiserUid"
                  type="number"
                  :label="t('commerce.promotions.campaigns.filterAdvertiserUid')"
                  placeholder="1001"
                />
              </DkStack>
            </DkFilterBar>
          </template>
          <template #cell-title="{ row }">
            <DkCellMeta :primary="row.title" :secondary="`${row.creativeTitle} · ${row.campaignId}`" />
          </template>

          <template #cell-advertiser="{ row }">
            <DkButton
              variant="text"
              size="sm"
              class="dk-tabular"
              @click.stop="jumpToUser(row.advertiserUid)"
            >
              <DkIcon name="user" :size="13" />
              <span>
                {{ row.advertiserProfile?.nickname || row.advertiserProfile?.username || `uid:${row.advertiserUid}` }}
              </span>
            </DkButton>
          </template>

          <template #cell-billing="{ row }">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkBadge tone="primary" size="sm">{{ row.billingModel.toUpperCase() }}</DkBadge>
              <DkText tabular>{{ formatMoneyCents(row.bidCents, row.currency) }}</DkText>
            </DkStack>
          </template>

          <template #cell-budget="{ row }">
            <DkStack align="end" gap="xs">
              <DkText as="strong" variant="body-strong" tabular>
                {{ formatMoneyCents(row.budgetCents, row.currency) }}
              </DkText>
              <DkText variant="caption" tone="muted" tabular>
                {{
                  t('commerce.promotions.campaigns.spentRemaining', {
                    spent: formatMoneyCents(row.spentCents, row.currency),
                    remaining: formatMoneyCents(row.remainingBudgetCents, row.currency),
                  })
                }}
              </DkText>
            </DkStack>
          </template>

          <template #cell-delivery="{ row }">
            <DkStack align="end" gap="xs">
              <DkText tabular>{{ formatNumber(row.impressions) }} / {{ formatNumber(row.clicks) }}</DkText>
              <DkText variant="caption" tone="muted" tabular>CTR {{ formatCtr(row.impressions, row.clicks) }}</DkText>
            </DkStack>
          </template>

          <template #cell-status="{ row }">
            <DkBadge :tone="campaignStatusTone(row.status)" size="sm">
              {{ t(`commerce.promotions.status_${row.status}`) }}
            </DkBadge>
          </template>

          <template #cell-actions="{ row }">
            <DkStack direction="row" align="center" justify="end" gap="xs">
              <template v-if="canManagePromotions && row.status === 'pending_review'">
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="check"
                  @click.stop="promptApproveCampaign(row)"
                >
                  {{ t('commerce.common.approve') }}
                </DkButton>
                <DkButton
                  variant="text"
                  size="sm"
                  icon="x"
                  @click.stop="promptRejectCampaign(row)"
                >
                  {{ t('commerce.common.reject') }}
                </DkButton>
              </template>
              <DkButton
                v-else
                variant="text"
                size="sm"
                @click.stop="openCampaignDrawer(row)"
              >
                {{ t('commerce.common.inspect') }}
              </DkButton>
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Disputed Brand Deal Escrow Arbitration -->
      <template v-else>
        <DkBanner tone="info">
          {{ t('commerce.promotions.brandDeals.scopeNotice') }}
        </DkBanner>

        <DkDataTable
          :rows="disputedDeals"
          :columns="disputedDealColumns"
          row-key="dealId"
          :loading="disputedDealsQ.isPending.value && !disputedDealsQ.isFetched.value"
          :stale="disputedDealsQ.isPlaceholderData.value"
          :failed="disputedDealsQ.isError.value"
          :active-key="dealForm.dealId.trim() || null"
          :page-meta="disputedDealsPageMeta"
          :page="brandDealsPage"
          :page-size="brandDealsPageSize"
          :empty-title="t('commerce.promotions.brandDeals.queueEmptyTitle')"
          :empty-description="t('commerce.promotions.brandDeals.queueEmptyDesc')"
          :row-action-label="t('commerce.promotions.brandDeals.lookupAction')"
          @retry="disputedDealsQ.refetch()"
          @row-click="selectDisputedDeal"
          @update:page="p => { brandDealsPage = p }"
          @update:page-size="ps => { brandDealsPageSize = ps; brandDealsPage = 1 }"
        >
          <template #toolbar>
            <DkStack direction="row" justify="between" align="center" gap="sm" wrap>
              <DkText as="h2" variant="section-title">
                {{ t('commerce.promotions.brandDeals.queueTitle') }}
              </DkText>
              <DkButton
                variant="tonal"
                size="sm"
                icon="refresh-cw"
                :loading="disputedDealsQ.isFetching.value"
                @click="disputedDealsQ.refetch()"
              >
                {{ t('commerce.common.refresh') }}
              </DkButton>
            </DkStack>
          </template>

          <template #cell-dealId="{ row }">
            <DkCellMeta :primary="row.disputeReason || row.proposalNote || row.dealId" :secondary="row.dealId" />
          </template>

          <template #cell-parties="{ row }">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText>
                {{ row.brandProfile?.uid ? `${row.brandName} (uid:${row.brandProfile.uid})` : row.brandName }}
              </DkText>
              <DkButton
                variant="text"
                size="sm"
                class="dk-tabular"
                @click.stop="jumpToUser(row.creatorUid)"
              >
                uid:{{ row.creatorUid }}
              </DkButton>
            </DkStack>
          </template>

          <template #cell-quoted="{ row }">
            <DkText as="strong" variant="body-strong" tabular>
              {{ formatMoneyCents(row.quotedCents, row.currency) }}
            </DkText>
          </template>

          <template #cell-status="{ row }">
            <DkBadge tone="warning" size="sm">{{ te(null, row.status) }}</DkBadge>
          </template>

          <template #cell-actions="{ row }">
            <DkButton
              variant="tonal"
              size="sm"
              icon="search"
              @click.stop="selectDisputedDeal(row)"
            >
              {{ t('commerce.promotions.brandDeals.lookupAction') }}
            </DkButton>
          </template>
        </DkDataTable>

        <DkGrid :cols="2" gap="lg">
          <DkSection padding="lg" :busy="resolvingDeal">
            <template #header>
              <DkStack direction="row" align="start" gap="sm">
                <DkIcon name="scale" :size="18" />
                <DkStack gap="xs">
                  <DkText as="h2" variant="section-title">{{ t('commerce.promotions.brandDeals.workbenchTitle') }}</DkText>
                  <DkText as="p" variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.workbenchDesc') }}</DkText>
                </DkStack>
              </DkStack>
            </template>

            <DkStack gap="md">
              <div class="dk-deal-lookup-row">
                <DkField
                  v-model="dealForm.dealId"
                  :label="t('commerce.promotions.brandDeals.fieldDealId')"
                  :placeholder="t('commerce.promotions.brandDeals.dealIdPlaceholder')"
                  :required="true"
                  @enter="lookupBrandDeal"
                />
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="search"
                  :disabled="!dealForm.dealId.trim()"
                  :loading="inspectingDeal"
                  @click="lookupBrandDeal"
                >
                  {{ t('commerce.promotions.brandDeals.lookupAction') }}
                </DkButton>
              </div>

              <!-- Live Deal Summary Card (when participant read succeeds) -->
              <DkSection
                v-if="hasActiveInspectedDeal && inspectedDeal"
                surface="low"
                padding="md"
                :title="t('commerce.promotions.brandDeals.previewTitle')"
              >
                <DkStack gap="xs">
                  <DkTonalRow>
                    <DkText variant="caption" tone="muted">{{ t('commerce.common.status') }}</DkText>
                    <DkBadge :tone="inspectedDeal.status === 'disputed' ? 'warning' : 'neutral'" size="sm">
                      {{ te(null, inspectedDeal.status) }}
                    </DkBadge>
                  </DkTonalRow>
                  <DkTonalRow>
                    <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.brandAndCreator') }}</DkText>
                    <DkStack direction="row" align="center" gap="xs" wrap>
                      <DkText>
                        {{
                          inspectedDeal.brandProfile?.uid
                            ? `${inspectedDeal.brandName} (uid:${inspectedDeal.brandProfile.uid})`
                            : inspectedDeal.brandName
                        }}
                      </DkText>
                      <DkButton
                        variant="text"
                        size="sm"
                        class="dk-tabular"
                        @click="jumpToUser(inspectedDeal.creatorUid)"
                      >
                        uid:{{ inspectedDeal.creatorUid }}
                      </DkButton>
                    </DkStack>
                  </DkTonalRow>
                  <DkTonalRow>
                    <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.quotedAmount') }}</DkText>
                    <DkText as="strong" variant="body-strong" tabular>
                      {{ formatMoneyCents(inspectedDeal.quotedCents, inspectedDeal.currency) }}
                    </DkText>
                  </DkTonalRow>
                  <DkTonalRow v-if="inspectedDeal.disputeReason || inspectedDeal.proposalNote">
                    <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.dealTitle') }}</DkText>
                    <DkText class="dk-break">{{ inspectedDeal.disputeReason || inspectedDeal.proposalNote }}</DkText>
                  </DkTonalRow>
                  <DkBanner v-if="inspectedDeal.status !== 'disputed'" tone="warning">
                    {{ t('commerce.promotions.brandDeals.notDisputedHint', { status: inspectedDeal.status }) }}
                  </DkBanner>
                </DkStack>
              </DkSection>

              <!-- Ticket Verification Context (when admin session is non-participant on deal GET) -->
              <DkSection
                v-else-if="dealLookupFallbackRequired"
                surface="low"
                padding="md"
                :title="t('commerce.promotions.brandDeals.verifyContextTitle')"
                :description="t('commerce.promotions.brandDeals.verifyContextDesc')"
              >
                <DkStack gap="sm">
                  <DkGrid :cols="2" gap="sm">
                    <DkField
                      v-model="dealForm.expectedAmountMajor"
                      :label="t('commerce.promotions.brandDeals.expectedAmountLabel')"
                      placeholder="199.00"
                      :error="expectedDealAmountError"
                      :supporting-text="
                        expectedDealCents !== null
                          ? t('commerce.common.formattedPreview', { value: dealPreviewFormattedAmount })
                          : undefined
                      "
                      :required="true"
                    />
                    <DkField
                      v-model="dealForm.currency"
                      :label="t('commerce.common.currency')"
                      placeholder="CNY"
                      :maxlength="3"
                      :required="true"
                    />
                  </DkGrid>
                  <DkSwitch
                    v-model="dealForm.contextVerified"
                    :label="t('commerce.promotions.brandDeals.verifyContextAck')"
                  />
                </DkStack>
              </DkSection>

              <DkText v-else variant="caption" tone="muted">
                {{ t('commerce.promotions.brandDeals.lookupBeforeResolveHint') }}
              </DkText>

              <DkSelect
                v-model="dealForm.action"
                :label="t('commerce.promotions.brandDeals.fieldAction')"
                :options="dealActionOptions"
              />
            </DkStack>

            <template v-if="canManagePromotions" #footer>
              <DkButton
                :variant="dealForm.action === 'refund' ? 'danger' : 'filled'"
                icon="scale"
                :disabled="!canPromptDealResolution"
                @click="promptResolveBrandDeal"
              >
                {{ t('commerce.promotions.brandDeals.resolveAction') }}
              </DkButton>
            </template>
          </DkSection>

          <DkSection padding="lg">
            <template #header>
              <DkStack direction="row" align="start" gap="sm">
                <DkIcon name="shield-check" :size="18" />
                <DkStack gap="xs">
                  <DkText as="h2" variant="section-title">{{ t('commerce.promotions.brandDeals.receiptTitle') }}</DkText>
                  <DkText as="p" variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.receiptSubtitle') }}</DkText>
                </DkStack>
              </DkStack>
            </template>

            <DkStack v-if="lastDealResolution" gap="sm">
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.fieldDealId') }}</DkText>
                <DkText as="code" variant="mono">{{ lastDealResolution.deal.dealId }}</DkText>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.common.status') }}</DkText>
                <DkStack direction="row" align="center" gap="xs" wrap>
                  <DkBadge tone="success" size="sm">{{ te(null, lastDealResolution.deal.status) }}</DkBadge>
                  <DkBadge v-if="lastDealResolution.idempotent" tone="info" size="sm">
                    {{ t('commerce.common.idempotentReplay') }}
                  </DkBadge>
                </DkStack>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.brandAndCreator') }}</DkText>
                <DkStack direction="row" align="center" gap="xs" wrap>
                  <DkText>{{ lastDealResolution.deal.brandName }}</DkText>
                  <DkButton
                    variant="text"
                    size="sm"
                    class="dk-tabular"
                    @click="jumpToUser(lastDealResolution.deal.creatorUid)"
                  >
                    uid:{{ lastDealResolution.deal.creatorUid }}
                  </DkButton>
                </DkStack>
              </DkTonalRow>
              <DkTonalRow>
                <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.quotedAmount') }}</DkText>
                <DkText as="strong" variant="body-strong" tabular>
                  {{ formatMoneyCents(lastDealResolution.deal.quotedCents, lastDealResolution.deal.currency) }}
                </DkText>
              </DkTonalRow>
              <DkTonalRow v-if="lastDealResolution.settlement">
                <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.settlementBreakdown') }}</DkText>
                <DkText tabular>
                  {{
                    t('commerce.promotions.brandDeals.netAndFee', {
                      net: formatMoneyCents(
                        lastDealResolution.settlement.netCents,
                        lastDealResolution.settlement.currency || lastDealResolution.deal.currency,
                      ),
                      fee: formatMoneyCents(
                        lastDealResolution.settlement.platformFeeCents,
                        lastDealResolution.settlement.currency || lastDealResolution.deal.currency,
                      ),
                    })
                  }}
                </DkText>
              </DkTonalRow>
              <DkTonalRow v-if="lastDealResolution.settlement?.txId">
                <DkText variant="caption" tone="muted">{{ t('commerce.common.txId') }}</DkText>
                <DkText as="code" variant="mono">{{ lastDealResolution.settlement.txId }}</DkText>
              </DkTonalRow>
              <DkTonalRow v-if="lastDealResolution.deal.resolutionNote">
                <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.resolutionNote') }}</DkText>
                <DkText>{{ lastDealResolution.deal.resolutionNote }}</DkText>
              </DkTonalRow>
            </DkStack>

            <DkText v-else as="p" variant="caption" tone="muted">
              {{ t('commerce.promotions.brandDeals.noReceiptYet') }}
            </DkText>
          </DkSection>
        </DkGrid>

        <DkSection
          v-if="sessionResolvedDeals.length > 0"
          padding="md"
          :title="t('commerce.promotions.brandDeals.sessionLogTitle')"
        >
          <DkStack gap="sm">
            <DkTonalRow v-for="entry in sessionResolvedDeals" :key="entry.deal.dealId + String(entry.deal.updatedAt)">
              <DkStack direction="row" align="center" gap="xs" wrap>
                <DkText as="code" variant="mono">{{ entry.deal.dealId }}</DkText>
                <DkText>{{ entry.deal.brandName }}</DkText>
                <DkBadge tone="info" size="sm">{{ te(null, entry.deal.status) }}</DkBadge>
              </DkStack>
              <DkText tabular>
                {{ formatMoneyCents(entry.deal.quotedCents, entry.deal.currency) }}
              </DkText>
            </DkTonalRow>
          </DkStack>
        </DkSection>
      </template>
    </DkStageTransition>

    <!-- Campaign Detail Inspection Drawer -->
    <DkDrawer
      v-model:open="drawerOpen"
      :title="selectedCampaign?.title || t('commerce.promotions.campaigns.drawerTitle')"
      :subtitle="selectedCampaign?.campaignId"
      width="lg"
    >
      <DkStack v-if="selectedCampaign" gap="sm">
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.common.status') }}</DkText>
          <DkBadge :tone="campaignStatusTone(selectedCampaign.status)" size="sm">
            {{ t(`commerce.promotions.status_${selectedCampaign.status}`) }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.colAdvertiser') }}</DkText>
          <DkButton
            variant="text"
            size="sm"
            class="dk-tabular"
            @click="jumpToUser(selectedCampaign.advertiserUid)"
          >
            uid:{{ selectedCampaign.advertiserUid }}
            <span v-if="selectedCampaign.advertiserProfile?.nickname">
              ({{ selectedCampaign.advertiserProfile.nickname }})
            </span>
          </DkButton>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.creativeTitle') }}</DkText>
          <DkText as="strong" variant="body-strong">{{ selectedCampaign.creativeTitle }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.creativeSummary">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.creativeSummary') }}</DkText>
          <DkText class="dk-break">{{ selectedCampaign.creativeSummary }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.landingUrl">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.landingUrl') }}</DkText>
          <DkText as="code" variant="mono" class="dk-break">{{ selectedCampaign.landingUrl }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.coverKey">
          <DkText variant="caption" tone="muted">{{ t('commerce.storefront.mall.fieldCoverKey') }}</DkText>
          <DkText as="code" variant="mono" class="dk-break">{{ selectedCampaign.coverKey }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.colBilling') }}</DkText>
          <DkText tabular>
            {{ selectedCampaign.billingModel.toUpperCase() }} ·
            {{ formatMoneyCents(selectedCampaign.bidCents, selectedCampaign.currency) }}
          </DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.colBudget') }}</DkText>
          <DkText tabular>
            {{ formatMoneyCents(selectedCampaign.budgetCents, selectedCampaign.currency) }}
            ({{
              t('commerce.promotions.campaigns.spentRemaining', {
                spent: formatMoneyCents(selectedCampaign.spentCents, selectedCampaign.currency),
                remaining: formatMoneyCents(
                  selectedCampaign.remainingBudgetCents,
                  selectedCampaign.currency,
                ),
              })
            }})
          </DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.escrowId">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.escrowId') }}</DkText>
          <DkText as="code" variant="mono">{{ selectedCampaign.escrowId }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.targeting') }}</DkText>
          <DkStack direction="row" align="center" gap="xs" wrap>
            <DkBadge
              v-for="p in selectedCampaign.targetPartitions"
              :key="`p-${p}`"
              tone="neutral"
              size="sm"
            >
              {{ p }}
            </DkBadge>
            <DkBadge
              v-for="tag in selectedCampaign.targetTags"
              :key="`t-${tag}`"
              tone="info"
              size="sm"
            >
              #{{ tag }}
            </DkBadge>
            <DkText
              v-if="selectedCampaign.targetPartitions.length === 0 && selectedCampaign.targetTags.length === 0"
              variant="caption"
              tone="muted"
            >
              {{ t('commerce.promotions.campaigns.broadTargeting') }}
            </DkText>
          </DkStack>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.scheduleWindow') }}</DkText>
          <DkText tabular>
            {{ formatDateTime(selectedCampaign.startAt) }} →
            {{ selectedCampaign.endAt ? formatDateTime(selectedCampaign.endAt) : '∞' }}
          </DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.rejectionReason">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.rejectionReason') }}</DkText>
          <DkText class="dk-break">{{ selectedCampaign.rejectionReason }}</DkText>
        </DkTonalRow>
      </DkStack>

      <template
        v-if="selectedCampaign && canManagePromotions && selectedCampaign.status === 'pending_review'"
        #footer
      >
        <DkButton
          variant="danger"
          icon="x"
          @click="promptRejectCampaign(selectedCampaign)"
        >
          {{ t('commerce.common.reject') }}
        </DkButton>
        <DkButton
          variant="filled"
          icon="check"
          @click="promptApproveCampaign(selectedCampaign)"
        >
          {{ t('commerce.common.approve') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Approve Campaign Confirmation Dialog -->
    <DkDialog
      v-model:open="approveDialogOpen"
      :title="t('commerce.promotions.campaigns.approveDialogTitle')"
      :description="t('commerce.promotions.campaigns.approveDialogDesc')"
      size="sm"
    >
      <DkStack v-if="approveTarget" gap="sm">
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.colCampaign') }}</DkText>
          <DkText as="strong" variant="body-strong">{{ approveTarget.title }}</DkText>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.colBudget') }}</DkText>
          <DkText as="strong" variant="body-strong" tabular>
            {{ formatMoneyCents(approveTarget.budgetCents, approveTarget.currency) }}
          </DkText>
        </DkTonalRow>
      </DkStack>

      <template #footer>
        <DkButton variant="text" :disabled="approving" @click="approveDialogOpen = false">
          {{ t('commerce.common.cancel') }}
        </DkButton>
        <DkButton
          variant="filled"
          icon="check"
          :loading="approving"
          @click="confirmApproveCampaign"
        >
          {{ t('commerce.common.approve') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Reject Campaign Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="rejectDialogOpen"
      :title="t('commerce.promotions.campaigns.rejectDialogTitle')"
      :impact-summary="
        t('commerce.promotions.campaigns.rejectImpact', {
          campaignId: rejectTarget?.campaignId ?? '',
          budget: rejectTarget
            ? formatMoneyCents(rejectTarget.remainingBudgetCents, rejectTarget.currency)
            : '—',
        })
      "
      :require-reason="true"
      :max-reason-runes="1000"
      :reason-label="t('commerce.promotions.campaigns.rejectReasonLabel')"
      :reason-placeholder="t('commerce.promotions.campaigns.rejectReasonPlaceholder')"
      :confirm-label="t('commerce.promotions.campaigns.confirmReject')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="rejecting"
      @confirm="confirmRejectCampaign"
    />

    <!-- Brand Deal Resolution Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="dealResolveDialogOpen"
      :title="t('commerce.promotions.brandDeals.confirmTitle')"
      :impact-summary="
        t('commerce.promotions.brandDeals.confirmImpactWithAmount', {
          dealId: dealForm.dealId.trim(),
          amount: dealPreviewFormattedAmount,
          action:
            dealForm.action === 'release'
              ? t('commerce.promotions.brandDeals.actionRelease')
              : t('commerce.promotions.brandDeals.actionRefund'),
        })
      "
      :confirm-keyword="dealConfirmKeyword"
      :keyword-label="t('commerce.common.confirmKeywordLabel')"
      :require-reason="true"
      :max-reason-runes="1000"
      :reason-label="t('commerce.promotions.brandDeals.resolutionNote')"
      :reason-placeholder="t('commerce.promotions.brandDeals.resolutionNotePlaceholder')"
      :confirm-label="t('commerce.promotions.brandDeals.resolveAction')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="resolvingDeal"
      @confirm="confirmResolveBrandDeal"
    />
  </DkWorkPage>
</template>

<style scoped>
.dk-break {
  overflow-wrap: anywhere;
}

.dk-deal-lookup-row {
  display: flex;
  align-items: flex-end;
  gap: var(--dk-space-2);
}

.dk-deal-lookup-row > :first-child {
  flex: 1 1 auto;
  min-inline-size: 0;
}
</style>
