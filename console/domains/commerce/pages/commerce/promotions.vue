<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import {
  AdminAssetPreview,
  AdminUserPicker,
  reportApiErrorToast,
  useRouteQueryState,
  useUrlTableState,
} from '~/platform/data'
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
  DkMediaThumb,
  DkSection,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkStatCard,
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
import { computed, ref, watch } from 'vue'
import { HighSecCancelledError, useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  PROMOTION_CAMPAIGN_STATUSES,
  formatMoneyCents,
  type BrandBriefStatus,
  type BrandDealResolveAction,
  type BrandDealStatus,
  type PromotionBrandBrief,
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

type PromotionsTabId = 'campaigns' | 'brand-deals' | 'brand-briefs'
const activeTab = useRouteQueryState<PromotionsTabId>('tab', 'campaigns', {
  allowed: ['campaigns', 'brand-deals', 'brand-briefs'] as const,
})

function jumpToUser(uid?: number | null) {
  if (uid && uid > 0) {
    void navigateEntity({ kind: 'account', uid })
  }
}

// ============================================================================
// 1. Native Ad Campaigns Review (Approve / Reject / Emergency Pause + Media)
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

const advertiserUidPicker = computed<number | null>({
  get: () => {
    const num = Number.parseInt(tableState.filters.advertiserUid.trim(), 10)
    return Number.isSafeInteger(num) && num > 0 ? num : null
  },
  set: (v: number | null) => {
    tableState.filters.advertiserUid = v ? String(v) : ''
  },
})

const parsedAdvertiserUid = computed<number | undefined>(() => advertiserUidPicker.value ?? undefined)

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
  { key: 'title', label: t('commerce.promotions.campaigns.colCampaign'), minWidth: '230px' },
  { key: 'advertiser', label: t('commerce.promotions.campaigns.colAdvertiser'), width: '150px' },
  { key: 'billing', label: t('commerce.promotions.campaigns.colBilling'), width: '140px' },
  { key: 'budget', label: t('commerce.promotions.campaigns.colBudget'), width: '175px', align: 'right' },
  { key: 'delivery', label: t('commerce.promotions.campaigns.colDelivery'), width: '145px', align: 'right' },
  { key: 'status', label: t('commerce.common.status'), width: '125px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '185px', align: 'right' },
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

const selectedCampaign = ref<PromotionCampaign | null>(null)
const drawerOpen = ref(false)

function openCampaignDrawer(row: PromotionCampaign) {
  selectedCampaign.value = row
  drawerOpen.value = true
}

// Approve dialog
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
    toast.success(t('commerce.promotions.campaigns.approvedToast', { campaignId: updated.campaignId }))
    approveDialogOpen.value = false
    approveTarget.value = null
    if (selectedCampaign.value?.campaignId === updated.campaignId) {
      selectedCampaign.value = updated
    }
    await Promise.all([campaignsQ.refetch(), pendingCampaignsTotalQ.refetch(), activeCampaignsTotalQ.refetch()])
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
    const res = await api.rejectAdminCampaign(target.campaignId, { reason: payload.reason })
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
    await Promise.all([campaignsQ.refetch(), pendingCampaignsTotalQ.refetch(), activeCampaignsTotalQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.campaigns.rejectFailed'))
  } finally {
    rejecting.value = false
  }
}

// Emergency Pause Danger Dialog
const pauseTarget = ref<PromotionCampaign | null>(null)
const pauseDialogOpen = ref(false)
const pausing = ref(false)

function promptPauseCampaign(campaign: PromotionCampaign) {
  pauseTarget.value = campaign
  pauseDialogOpen.value = true
}

async function confirmPauseCampaign(payload: { reason: string }) {
  const target = pauseTarget.value
  if (!target) return
  pausing.value = true
  try {
    const updated = await api.pauseAdminCampaign(target.campaignId, { reason: payload.reason })
    toast.success(t('commerce.promotions.campaigns.pausedToast', { campaignId: updated.campaignId }))
    pauseDialogOpen.value = false
    pauseTarget.value = null
    if (selectedCampaign.value?.campaignId === updated.campaignId) {
      selectedCampaign.value = updated
    }
    await Promise.all([campaignsQ.refetch(), activeCampaignsTotalQ.refetch()])
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.campaigns.pauseFailed'))
  } finally {
    pausing.value = false
  }
}

// ============================================================================
// 2. Brand Deals Queue + Drawer Arbitration
// ============================================================================

const brandDealsPage = ref(1)
const brandDealsPageSize = ref(20)
const brandDealsStatusFilter = ref<BrandDealStatus | ''>('disputed')
const quickDealIdInput = ref('')
const quickFindingDeal = ref(false)

const brandDealStatusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('commerce.common.allStatuses') },
  { value: 'disputed', label: te(null, 'disputed') },
  { value: 'quoted', label: te(null, 'quoted') },
  { value: 'escrow_funded', label: te(null, 'escrow_funded') },
  { value: 'submitted', label: te(null, 'submitted') },
  { value: 'accepted_settled', label: te(null, 'accepted_settled') },
  { value: 'refunded', label: te(null, 'refunded') },
  { value: 'canceled', label: te(null, 'canceled') },
])

const dealsQ = useQuery({
  queryKey: [
    'commerce',
    'promotions',
    'brand-deals',
    brandDealsStatusFilter,
    brandDealsPage,
    brandDealsPageSize,
  ],
  enabled: () => canManagePromotions.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminBrandDeals(
      {
        status: brandDealsStatusFilter.value || undefined,
        page: brandDealsPage.value,
        pageSize: brandDealsPageSize.value,
      },
      signal,
    ),
})

const brandDeals = computed<readonly PromotionBrandDeal[]>(() => dealsQ.data.value?.items ?? [])
const brandDealsTotal = computed(() => dealsQ.data.value?.total ?? brandDeals.value.length)
const brandDealsPageMeta = computed(() => {
  const data = dealsQ.data.value
  if (!data) return null
  return {
    page: data.page,
    pageSize: data.pageSize,
    total: data.total,
    hasMore: data.hasMore,
    nextCursor: data.nextCursor,
  }
})

const brandDealColumns = computed<DkTableColumn<PromotionBrandDeal>[]>(() => [
  { key: 'dealId', label: t('commerce.promotions.brandDeals.fieldDealId'), minWidth: '190px' },
  { key: 'parties', label: t('commerce.promotions.brandDeals.brandAndCreator'), minWidth: '200px' },
  { key: 'quoted', label: t('commerce.promotions.brandDeals.quotedAmount'), width: '145px', align: 'right' },
  { key: 'status', label: t('commerce.common.status'), width: '130px' },
  { key: 'updatedAt', label: t('commerce.common.updatedAt'), width: '155px' },
])

const selectedDeal = ref<PromotionBrandDeal | null>(null)
const dealDrawerOpen = ref(false)
const dealResolveAction = ref<BrandDealResolveAction>('release')
const dealResolveDialogOpen = ref(false)
const resolvingDeal = ref(false)
const lastDealResolution = ref<PromotionDealSettlementResult | null>(null)

function openDealDrawer(deal: PromotionBrandDeal) {
  selectedDeal.value = deal
  dealDrawerOpen.value = true
}

async function quickInspectDealById() {
  const id = quickDealIdInput.value.trim()
  if (!id) return
  quickFindingDeal.value = true
  try {
    const deal = await api.inspectBrandDeal(id)
    selectedDeal.value = deal
    dealDrawerOpen.value = true
    quickDealIdInput.value = ''
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.brandDeals.lookupFailed'))
  } finally {
    quickFindingDeal.value = false
  }
}

function promptResolveSelectedDeal(action: BrandDealResolveAction) {
  if (!selectedDeal.value || selectedDeal.value.status !== 'disputed') return
  dealResolveAction.value = action
  dealResolveDialogOpen.value = true
}

async function confirmResolveBrandDeal(payload: { reason: string }) {
  const target = selectedDeal.value
  if (!target) return
  resolvingDeal.value = true
  try {
    const res = await api.resolveAdminBrandDeal(target.dealId, {
      action: dealResolveAction.value,
      note: payload.reason || undefined,
    })
    lastDealResolution.value = res
    selectedDeal.value = res.deal
    toast.success(
      t('commerce.promotions.brandDeals.resolvedToast', {
        dealId: res.deal.dealId,
        status: res.deal.status,
      }),
    )
    dealResolveDialogOpen.value = false
    await dealsQ.refetch()
  } catch (err) {
    if (err instanceof HighSecCancelledError) return
    reportApiErrorToast(err, t('commerce.promotions.brandDeals.resolveFailed'))
  } finally {
    resolvingDeal.value = false
  }
}

// ============================================================================
// 3. Brand Sponsorship Briefs Governance
// ============================================================================

const briefsPage = ref(1)
const briefsPageSize = ref(20)
const briefsStatusFilter = ref<BrandBriefStatus | ''>('')

const briefStatusOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('commerce.common.allStatuses') },
  { value: 'open', label: t('commerce.promotions.brandBriefs.status_open') },
  { value: 'closed', label: t('commerce.promotions.brandBriefs.status_closed') },
  { value: 'archived', label: t('commerce.promotions.brandBriefs.status_archived') },
])

const briefsQ = useQuery({
  queryKey: ['commerce', 'promotions', 'brand-briefs', briefsStatusFilter, briefsPage, briefsPageSize],
  enabled: () => canManagePromotions.value && activeTab.value === 'brand-briefs',
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminBrandBriefs(
      {
        status: briefsStatusFilter.value || undefined,
        page: briefsPage.value,
        pageSize: briefsPageSize.value,
      },
      signal,
    ),
})

const briefColumns = computed<DkTableColumn<PromotionBrandBrief>[]>(() => [
  { key: 'title', label: t('commerce.promotions.brandBriefs.colBrief'), minWidth: '220px' },
  { key: 'brand', label: t('commerce.promotions.brandBriefs.colBrand'), width: '165px' },
  { key: 'budget', label: t('commerce.promotions.brandBriefs.colBudget'), width: '175px', align: 'right' },
  { key: 'targets', label: t('commerce.promotions.brandBriefs.colTargets'), width: '160px' },
  { key: 'status', label: t('commerce.common.status'), width: '105px' },
  { key: 'deadlineAt', label: t('commerce.promotions.brandBriefs.colDeadline'), width: '150px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '130px', align: 'right' },
])

const takedownBriefTarget = ref<PromotionBrandBrief | null>(null)
const takedownBriefOpen = ref(false)
const takingDownBrief = ref(false)

async function confirmTakedownBrief(payload: { reason: string }) {
  const target = takedownBriefTarget.value
  if (!target) return
  takingDownBrief.value = true
  try {
    await api.takedownAdminBrandBrief(target.briefId, { reason: payload.reason })
    toast.success(t('commerce.promotions.brandBriefs.takedownSuccess', { title: target.title }))
    takedownBriefOpen.value = false
    takedownBriefTarget.value = null
    await briefsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.brandBriefs.takedownFailed'))
  } finally {
    takingDownBrief.value = false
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
    badge: brandDealsTotal.value || undefined,
  },
  {
    id: 'brand-briefs',
    label: t('commerce.promotions.tabBrandBriefs'),
    icon: 'file-text',
  },
])
</script>

<template>
  <DkWorkPage class="dk-commerce-page" :title="t('commerce.promotions.title')" :description="t('commerce.promotions.subtitle')">
    <DkTabs
      :model-value="activeTab"
      :items="tabs"
      :label="t('commerce.promotions.title')"
      @update:model-value="v => { activeTab = v as PromotionsTabId }"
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
                <AdminUserPicker
                  v-model="advertiserUidPicker"
                  :label="t('commerce.promotions.campaigns.filterAdvertiserUid')"
                  placeholder="1001"
                />
              </DkStack>
            </DkFilterBar>
          </template>
          <template #cell-title="{ row }">
            <DkStack direction="row" align="center" gap="sm">
              <DkMediaThumb v-if="row.coverKey" :src="row.coverKey" :alt="row.creativeTitle" :width="48" :height="32" />
              <DkCellMeta :primary="row.title" :secondary="`${row.creativeTitle} · ${row.campaignId}`" />
            </DkStack>
          </template>
          <template #cell-advertiser="{ row }">
            <DkButton variant="text" size="sm" class="dk-tabular" @click.stop="jumpToUser(row.advertiserUid)">
              <DkIcon name="user" :size="13" />
              <span>{{ row.advertiserProfile?.nickname || row.advertiserProfile?.username || `uid:${row.advertiserUid}` }}</span>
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
              <DkText as="strong" variant="body-strong" tabular>{{ formatMoneyCents(row.budgetCents, row.currency) }}</DkText>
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
                <DkButton variant="tonal" size="sm" icon="check" @click.stop="promptApproveCampaign(row)">
                  {{ t('commerce.common.approve') }}
                </DkButton>
                <DkButton variant="text" size="sm" icon="x" @click.stop="promptRejectCampaign(row)">
                  {{ t('commerce.common.reject') }}
                </DkButton>
              </template>
              <DkButton
                v-else-if="canManagePromotions && row.status === 'active'"
                variant="danger"
                size="sm"
                icon="pause"
                @click.stop="promptPauseCampaign(row)"
              >
                {{ t('commerce.promotions.campaigns.pauseAction') }}
              </DkButton>
              <DkButton v-else variant="text" size="sm" @click.stop="openCampaignDrawer(row)">
                {{ t('commerce.common.inspect') }}
              </DkButton>
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Brand Deals Queue & Drawer Arbitration -->
      <template v-else-if="activeTab === 'brand-deals'">
        <DkBanner tone="info">
          {{ t('commerce.promotions.brandDeals.scopeNotice') }}
        </DkBanner>

        <DkBanner
          v-if="lastDealResolution"
          tone="success"
          :title="t('commerce.promotions.brandDeals.receiptTitle')"
        >
          <DkStack direction="row" align="center" gap="sm" wrap>
            <DkBadge tone="success" size="sm">{{ te(null, lastDealResolution.deal.status) }}</DkBadge>
            <DkText as="code" variant="mono">{{ lastDealResolution.deal.dealId }}</DkText>
            <DkText as="strong" variant="body-strong" tabular>
              {{ formatMoneyCents(lastDealResolution.deal.quotedCents, lastDealResolution.deal.currency) }}
            </DkText>
          </DkStack>
          <template #actions>
            <DkButton variant="text" size="sm" icon="x" @click="lastDealResolution = null">
              {{ t('commerce.common.dismiss') }}
            </DkButton>
          </template>
        </DkBanner>

        <DkDataTable
          :rows="brandDeals"
          :columns="brandDealColumns"
          row-key="dealId"
          :loading="dealsQ.isFetching.value"
          :stale="dealsQ.isPlaceholderData.value"
          :failed="dealsQ.isError.value"
          :active-key="selectedDeal?.dealId ?? null"
          :page-meta="brandDealsPageMeta"
          :page="brandDealsPage"
          :page-size="brandDealsPageSize"
          :empty-title="t('commerce.promotions.brandDeals.queueEmptyTitle')"
          :empty-description="t('commerce.promotions.brandDeals.emptyQueueDesc')"
          :row-action-label="t('commerce.common.inspect')"
          @retry="dealsQ.refetch()"
          @row-click="openDealDrawer"
          @update:page="p => { brandDealsPage = p }"
          @update:page-size="ps => { brandDealsPageSize = ps; brandDealsPage = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="brandDealsStatusFilter !== 'disputed'"
              :loading="dealsQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { brandDealsStatusFilter = 'disputed'; brandDealsPage = 1 }"
              @refresh="dealsQ.refetch()"
            >
              <DkSelect
                :model-value="brandDealsStatusFilter"
                :label="t('commerce.promotions.brandDeals.filterStatus')"
                :options="brandDealStatusOptions"
                @update:model-value="v => { brandDealsStatusFilter = v as BrandDealStatus | ''; brandDealsPage = 1 }"
              />
              <div class="dk-deal-lookup-row">
                <DkField
                  v-model="quickDealIdInput"
                  :label="t('commerce.promotions.brandDeals.fieldDealId')"
                  :placeholder="t('commerce.promotions.brandDeals.quickLookupPlaceholder')"
                  @enter="quickInspectDealById"
                />
                <DkButton
                  variant="tonal"
                  size="sm"
                  icon="search"
                  :disabled="!quickDealIdInput.trim()"
                  :loading="quickFindingDeal"
                  @click="quickInspectDealById"
                >
                  {{ t('commerce.promotions.brandDeals.lookupAction') }}
                </DkButton>
              </div>
            </DkFilterBar>
          </template>

          <template #cell-dealId="{ row }">
            <DkCellMeta :primary="row.disputeReason || row.proposalNote || row.dealId" :secondary="row.dealId" />
          </template>
          <template #cell-parties="{ row }">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText>
                {{ row.brandProfile?.uid ? `${row.brandName} (uid:${row.brandProfile.uid})` : row.brandName }}
              </DkText>
              <DkButton variant="text" size="sm" class="dk-tabular" @click.stop="jumpToUser(row.creatorUid)">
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
            <DkBadge :tone="row.status === 'disputed' ? 'danger' : row.status === 'accepted_settled' ? 'success' : 'info'" size="sm">
              {{ te(null, row.status) }}
            </DkBadge>
          </template>
          <template #cell-updatedAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 3: Brand Sponsorship Briefs Governance -->
      <template v-else>
        <DkDataTable
          :rows="briefsQ.data.value?.items ?? []"
          :columns="briefColumns"
          row-key="briefId"
          :loading="briefsQ.isFetching.value"
          :stale="briefsQ.isPlaceholderData.value"
          :failed="briefsQ.isError.value"
          @retry="briefsQ.refetch()"
          :page="briefsPage"
          :page-size="briefsPageSize"
          :page-meta="
            briefsQ.data.value
              ? {
                page: briefsQ.data.value.page,
                pageSize: briefsQ.data.value.pageSize,
                total: briefsQ.data.value.total,
                hasMore: briefsQ.data.value.hasMore,
              }
              : null
          "
          :empty-title="t('commerce.promotions.brandBriefs.emptyTitle')"
          :empty-description="t('commerce.promotions.brandBriefs.emptyDesc')"
          @update:page="p => { briefsPage = p }"
          @update:page-size="s => { briefsPageSize = s; briefsPage = 1 }"
        >
          <template #toolbar>
            <DkFilterBar
              :show-search="false"
              :show-reset="Boolean(briefsStatusFilter)"
              :loading="briefsQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { briefsStatusFilter = ''; briefsPage = 1 }"
              @refresh="briefsQ.refetch()"
            >
              <DkSelect
                :model-value="briefsStatusFilter"
                :label="t('commerce.promotions.brandBriefs.filterStatus')"
                :options="briefStatusOptions"
                @update:model-value="v => { briefsStatusFilter = v as BrandBriefStatus | ''; briefsPage = 1 }"
              />
            </DkFilterBar>
          </template>

          <template #cell-title="{ row }">
            <DkCellMeta :primary="row.title" :secondary="row.briefId" />
          </template>
          <template #cell-brand="{ row }">
            <DkStack gap="xs">
              <DkText as="strong" variant="body-strong">{{ row.brandName }}</DkText>
              <DkButton variant="text" size="sm" class="dk-tabular" @click.stop="jumpToUser(row.brandUid)">
                uid:{{ row.brandUid }}
              </DkButton>
            </DkStack>
          </template>
          <template #cell-budget="{ row }">
            <DkText tabular>
              {{ formatMoneyCents(row.budgetMinCents, row.currency) }} –
              {{ formatMoneyCents(row.budgetMaxCents, row.currency) }}
            </DkText>
          </template>
          <template #cell-targets="{ row }">
            <DkStack direction="row" gap="xs" wrap>
              <DkBadge v-for="k in row.targetKinds" :key="k" tone="neutral" size="sm">{{ te(null, k) }}</DkBadge>
            </DkStack>
          </template>
          <template #cell-status="{ row }">
            <DkBadge :tone="row.status === 'open' ? 'success' : 'neutral'" size="sm">
              {{ t(`commerce.promotions.brandBriefs.status_${row.status}`) }}
            </DkBadge>
          </template>
          <template #cell-deadlineAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>
              {{ row.deadlineAt ? formatDateTime(row.deadlineAt) : '—' }}
            </DkText>
          </template>
          <template #cell-actions="{ row }">
            <DkButton
              v-if="row.status === 'open'"
              variant="danger"
              size="sm"
              @click.stop="() => { takedownBriefTarget = row; takedownBriefOpen = true }"
            >
              {{ t('commerce.promotions.brandBriefs.takedownAction') }}
            </DkButton>
          </template>
        </DkDataTable>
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
        <DkSection v-if="selectedCampaign.coverKey" surface="low" padding="md" :title="t('commerce.promotions.campaigns.creativePreview')">
          <AdminAssetPreview :assets="[selectedCampaign.coverKey]" :thumb-width="180" :thumb-height="112" />
        </DkSection>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.common.status') }}</DkText>
          <DkBadge :tone="campaignStatusTone(selectedCampaign.status)" size="sm">
            {{ t(`commerce.promotions.status_${selectedCampaign.status}`) }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.campaigns.colAdvertiser') }}</DkText>
          <DkButton variant="text" size="sm" class="dk-tabular" @click="jumpToUser(selectedCampaign.advertiserUid)">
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
                remaining: formatMoneyCents(selectedCampaign.remainingBudgetCents, selectedCampaign.currency),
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
            <DkBadge v-for="p in selectedCampaign.targetPartitions" :key="`p-${p}`" tone="neutral" size="sm">{{ p }}</DkBadge>
            <DkBadge v-for="tag in selectedCampaign.targetTags" :key="`t-${tag}`" tone="info" size="sm">#{{ tag }}</DkBadge>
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
        v-if="selectedCampaign && canManagePromotions && (selectedCampaign.status === 'pending_review' || selectedCampaign.status === 'active')"
        #footer
      >
        <template v-if="selectedCampaign.status === 'pending_review'">
          <DkButton variant="danger" icon="x" @click="promptRejectCampaign(selectedCampaign)">
            {{ t('commerce.common.reject') }}
          </DkButton>
          <DkButton variant="filled" icon="check" @click="promptApproveCampaign(selectedCampaign)">
            {{ t('commerce.common.approve') }}
          </DkButton>
        </template>
        <DkButton
          v-else-if="selectedCampaign.status === 'active'"
          variant="danger"
          icon="pause"
          @click="promptPauseCampaign(selectedCampaign)"
        >
          {{ t('commerce.promotions.campaigns.pauseAction') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Brand Deal Arbitration Drawer -->
    <DkDrawer
      v-model:open="dealDrawerOpen"
      :title="t('commerce.promotions.brandDeals.drawerTitle')"
      :subtitle="selectedDeal?.dealId"
      width="md"
    >
      <DkStack v-if="selectedDeal" gap="sm">
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.common.status') }}</DkText>
          <DkBadge :tone="selectedDeal.status === 'disputed' ? 'danger' : 'info'" size="sm">
            {{ te(null, selectedDeal.status) }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.brandAndCreator') }}</DkText>
          <DkStack direction="row" align="center" gap="xs" wrap>
            <DkText>{{ selectedDeal.brandName }}</DkText>
            <DkButton variant="text" size="sm" class="dk-tabular" @click="jumpToUser(selectedDeal.creatorUid)">
              uid:{{ selectedDeal.creatorUid }}
            </DkButton>
          </DkStack>
        </DkTonalRow>
        <DkTonalRow>
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.quotedAmount') }}</DkText>
          <DkText as="strong" variant="body-strong" tabular>
            {{ formatMoneyCents(selectedDeal.quotedCents, selectedDeal.currency) }}
          </DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedDeal.escrowId">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.escrowId') }}</DkText>
          <DkText as="code" variant="mono">{{ selectedDeal.escrowId }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedDeal.deliverableWorkId">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.deliverableWork') }}</DkText>
          <DkText as="code" variant="mono">{{ selectedDeal.deliverableWorkKind }}:{{ selectedDeal.deliverableWorkId }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedDeal.disclosureLabel">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.disclosureLocked') }}</DkText>
          <DkBadge :tone="selectedDeal.disclosureLocked ? 'warning' : 'neutral'" size="sm">
            {{ selectedDeal.disclosureLabel }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow v-if="selectedDeal.disputeReason">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.disputeReason') }}</DkText>
          <DkText class="dk-break">{{ selectedDeal.disputeReason }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedDeal.proposalNote">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.proposalNote') }}</DkText>
          <DkText class="dk-break">{{ selectedDeal.proposalNote }}</DkText>
        </DkTonalRow>
        <DkTonalRow v-if="selectedDeal.resolutionNote">
          <DkText variant="caption" tone="muted">{{ t('commerce.promotions.brandDeals.resolutionNote') }}</DkText>
          <DkText class="dk-break">{{ selectedDeal.resolutionNote }}</DkText>
        </DkTonalRow>
      </DkStack>

      <template v-if="selectedDeal && canManagePromotions && selectedDeal.status === 'disputed'" #footer>
        <DkButton variant="danger" icon="scale" @click="promptResolveSelectedDeal('refund')">
          {{ t('commerce.promotions.brandDeals.actionRefund') }}
        </DkButton>
        <DkButton variant="filled" icon="check" @click="promptResolveSelectedDeal('release')">
          {{ t('commerce.promotions.brandDeals.actionRelease') }}
        </DkButton>
      </template>
    </DkDrawer>

    <!-- Approve Campaign Dialog -->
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
        <DkButton variant="text" :disabled="approving" @click="approveDialogOpen = false">{{ t('commerce.common.cancel') }}</DkButton>
        <DkButton variant="filled" icon="check" :loading="approving" @click="confirmApproveCampaign">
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

    <!-- Emergency Pause Campaign Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="pauseDialogOpen"
      :title="t('commerce.promotions.campaigns.pauseDialogTitle')"
      :impact-summary="
        t('commerce.promotions.campaigns.pauseImpact', {
          campaignId: pauseTarget?.campaignId ?? '',
          title: pauseTarget?.title ?? '',
        })
      "
      :require-reason="true"
      :reason-label="t('commerce.common.auditReason')"
      :reason-placeholder="t('commerce.promotions.campaigns.pauseReasonPlaceholder')"
      :confirm-label="t('commerce.promotions.campaigns.pauseAction')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="pausing"
      @confirm="confirmPauseCampaign"
    />

    <!-- Brand Deal Resolution Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="dealResolveDialogOpen"
      :title="t('commerce.promotions.brandDeals.confirmTitle')"
      :impact-summary="
        t('commerce.promotions.brandDeals.confirmImpactWithAmount', {
          dealId: selectedDeal?.dealId ?? '',
          amount: selectedDeal ? formatMoneyCents(selectedDeal.quotedCents, selectedDeal.currency) : '—',
          action:
            dealResolveAction === 'release'
              ? t('commerce.promotions.brandDeals.actionRelease')
              : t('commerce.promotions.brandDeals.actionRefund'),
        })
      "
      :confirm-keyword="dealResolveAction === 'release' ? 'RELEASE' : 'REFUND'"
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

    <!-- Force-Close Brand Brief Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="takedownBriefOpen"
      :title="t('commerce.promotions.brandBriefs.takedownTitle')"
      :impact-summary="
        t('commerce.promotions.brandBriefs.takedownImpact', {
          title: takedownBriefTarget?.title ?? '',
        })
      "
      :require-reason="true"
      :reason-label="t('commerce.common.auditReason')"
      :reason-placeholder="t('commerce.promotions.brandBriefs.takedownReasonPlaceholder')"
      :confirm-label="t('commerce.promotions.brandBriefs.takedownAction')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="takingDownBrief"
      @confirm="confirmTakedownBrief"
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
