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
import { computed, reactive, ref } from 'vue'
import { HighSecCancelledError, useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  PROMOTION_CAMPAIGN_STATUSES,
  formatMoneyCents,
  type BrandDealResolveAction,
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

const campaigns = computed<readonly PromotionCampaign[]>(() => campaignsQ.data.value?.items ?? [])
const totalCampaigns = computed(() => campaignsQ.data.value?.total ?? campaigns.value.length)
const pendingReviewCount = computed(
  () => campaigns.value.filter(c => c.status === 'pending_review').length,
)
const activeDeliveryCount = computed(
  () => campaigns.value.filter(c => c.status === 'active').length,
)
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
    await campaignsQ.refetch()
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
    await campaignsQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.promotions.campaigns.rejectFailed'))
  } finally {
    rejecting.value = false
  }
}

// ============================================================================
// 2. Disputed Brand Deal Escrow Arbitration (1 Admin Endpoint)
// ============================================================================

const dealForm = reactive({
  dealId: '',
  action: 'release' as BrandDealResolveAction,
})
const dealResolveDialogOpen = ref(false)
const resolvingDeal = ref(false)
const lastDealResolution = ref<PromotionDealSettlementResult | null>(null)
const sessionResolvedDeals = ref<PromotionDealSettlementResult[]>([])

const dealActionOptions = computed<DkSelectOption[]>(() => [
  { value: 'release', label: t('commerce.promotions.brandDeals.actionRelease') },
  { value: 'refund', label: t('commerce.promotions.brandDeals.actionRefund') },
])

const dealConfirmKeyword = computed(() =>
  dealForm.action === 'release' ? 'RELEASE' : 'REFUND',
)

function promptResolveBrandDeal() {
  if (!dealForm.dealId.trim()) return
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
    badge: sessionResolvedDeals.value.length || undefined,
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
            :value="campaignsQ.isSuccess.value ? formatNumber(pendingReviewCount) : '—'"
            :hint="t('commerce.storefront.kpiPageScopeHint')"
            icon="clock"
            :tone="pendingReviewCount > 0 ? 'warning' : 'default'"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.isFetched.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && campaignsQ.isFetched.value"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiActive')"
            :value="campaignsQ.isSuccess.value ? formatNumber(activeDeliveryCount) : '—'"
            :hint="t('commerce.storefront.kpiPageScopeHint')"
            icon="check-circle"
            tone="success"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.isFetched.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && campaignsQ.isFetched.value"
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

            <DkField
              v-model="dealForm.dealId"
              :label="t('commerce.promotions.brandDeals.fieldDealId')"
              :placeholder="t('commerce.promotions.brandDeals.dealIdPlaceholder')"
              :required="true"
            />
            <DkSelect
              v-model="dealForm.action"
              :label="t('commerce.promotions.brandDeals.fieldAction')"
              :options="dealActionOptions"
            />

            <template v-if="canManagePromotions" #footer>
              <DkButton
                :variant="dealForm.action === 'refund' ? 'danger' : 'filled'"
                icon="scale"
                :disabled="!dealForm.dealId.trim()"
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
        t('commerce.promotions.brandDeals.confirmImpact', {
          dealId: dealForm.dealId.trim(),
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
</style>
