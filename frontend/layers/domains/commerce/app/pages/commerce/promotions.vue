<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast, useUrlTableState } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import { useEntityNavigator } from '@dokidoki/platform-shell'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkDrawer,
  DkElevatedCard,
  DkField,
  DkFilterBar,
  DkIcon,
  DkSelect,
  DkStageTransition,
  DkStatCard,
  DkTabs,
  DkTonalRow,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref } from 'vue'
import { useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  PROMOTION_CAMPAIGN_STATUSES,
  formatMoneyCents,
  type BrandDealResolveAction,
  type PromotionCampaign,
  type PromotionCampaignRefundResult,
  type PromotionCampaignStatus,
  type PromotionDealSettlementResult,
} from '../../types/commerce.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const { navigateToEntity: navigateEntity } = useEntityNavigator()
const toast = useToast()
const api = useCommerceApi()

const canManagePromotions = computed(() =>
  can({ allOf: ['admin.commerce.promotions.write'] }),
)

const activeTab = ref<'campaigns' | 'brand-deals'>('campaigns')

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

const campaigns = computed<PromotionCampaign[]>(() => [...(campaignsQ.data.value?.items ?? [])])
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
      @update:model-value="v => { activeTab = v as 'campaigns' | 'brand-deals' }"
    />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- TAB 1: Native Ad Campaigns -->
      <template v-if="activeTab === 'campaigns'">
        <div class="dk-kpi-grid">
          <DkStatCard
            :label="t('commerce.promotions.kpiTotal')"
            :value="campaignsQ.isSuccess.value ? formatNumber(totalCampaigns) : '—'"
            icon="zap"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.data.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && Boolean(campaignsQ.data.value)"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiPending')"
            :value="campaignsQ.isSuccess.value ? formatNumber(pendingReviewCount) : '—'"
            :hint="t('commerce.storefront.kpiPageScopeHint')"
            icon="clock"
            :tone="pendingReviewCount > 0 ? 'warning' : 'default'"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.data.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && Boolean(campaignsQ.data.value)"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiActive')"
            :value="campaignsQ.isSuccess.value ? formatNumber(activeDeliveryCount) : '—'"
            :hint="t('commerce.storefront.kpiPageScopeHint')"
            icon="check-circle"
            tone="success"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.data.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && Boolean(campaignsQ.data.value)"
          />
          <DkStatCard
            :label="t('commerce.promotions.kpiRemainingBudget')"
            :value="remainingBudgets.join(' · ') || '—'"
            :hint="t('commerce.storefront.kpiPageScopeHint')"
            icon="coins"
            tone="primary"
            :loading="canManagePromotions && campaignsQ.isPending.value && !campaignsQ.data.value"
            :refreshing="canManagePromotions && campaignsQ.isFetching.value && Boolean(campaignsQ.data.value)"
          />
        </div>

        <DkElevatedCard v-if="lastRejectReceipt" padding="md">
          <div class="dk-receipt-stack">
            <div class="dk-receipt-head">
              <div class="dk-inline">
                <DkIcon name="check-circle" :size="17" />
                <strong>{{ t('commerce.promotions.campaigns.refundReceiptTitle') }}</strong>
                <DkBadge tone="danger" size="sm">{{ lastRejectReceipt.campaign.status }}</DkBadge>
              </div>
              <DkButton variant="text" size="sm" icon="x" @click="lastRejectReceipt = null">
                {{ t('commerce.common.dismiss') }}
              </DkButton>
            </div>
            <DkTonalRow>
              <span class="dk-muted-copy">
                {{ lastRejectReceipt.campaign.campaignId }} · {{ lastRejectReceipt.campaign.title }}
              </span>
              <strong class="dk-tabular">
                {{
                  t('commerce.promotions.campaigns.refundedAmount', {
                    amount: formatMoneyCents(
                      lastRejectReceipt.refundedCents,
                      lastRejectReceipt.campaign.currency,
                    ),
                  })
                }}
              </strong>
            </DkTonalRow>
          </div>
        </DkElevatedCard>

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
              <div class="dk-filter-inline">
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
              </div>
            </DkFilterBar>
          </template>
          <template #cell-title="{ row }">
            <div class="dk-cell-col">
              <strong class="dk-cell-strong">{{ row.title }}</strong>
              <span class="dk-muted-copy">{{ row.creativeTitle }} · {{ row.campaignId }}</span>
            </div>
          </template>

          <template #cell-advertiser="{ row }">
            <DkButton
              variant="text" size="sm" class="dk-tabular"
              @click.stop="jumpToUser(row.advertiserUid)"
            >
              <DkIcon name="user" :size="13" />
              <span>
                {{ row.advertiserProfile?.nickname || row.advertiserProfile?.username || `uid:${row.advertiserUid}` }}
              </span>
            </DkButton>
          </template>

          <template #cell-billing="{ row }">
            <div class="dk-chip-group">
              <DkBadge tone="primary" size="sm">{{ row.billingModel.toUpperCase() }}</DkBadge>
              <span class="dk-tabular">{{ formatMoneyCents(row.bidCents, row.currency) }}</span>
            </div>
          </template>

          <template #cell-budget="{ row }">
            <div class="dk-cell-right">
              <strong class="dk-tabular">{{ formatMoneyCents(row.budgetCents, row.currency) }}</strong>
              <span class="dk-muted-xs dk-tabular">
                {{
                  t('commerce.promotions.campaigns.spentRemaining', {
                    spent: formatMoneyCents(row.spentCents, row.currency),
                    remaining: formatMoneyCents(row.remainingBudgetCents, row.currency),
                  })
                }}
              </span>
            </div>
          </template>

          <template #cell-delivery="{ row }">
            <div class="dk-cell-right dk-tabular">
              <span>{{ formatNumber(row.impressions) }} / {{ formatNumber(row.clicks) }}</span>
              <span class="dk-muted-xs">CTR {{ formatCtr(row.impressions, row.clicks) }}</span>
            </div>
          </template>

          <template #cell-status="{ row }">
            <DkBadge :tone="campaignStatusTone(row.status)" size="sm">
              {{ t(`commerce.promotions.status_${row.status}`) }}
            </DkBadge>
          </template>

          <template #cell-actions="{ row }">
            <div class="dk-row-actions">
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
            </div>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Disputed Brand Deal Escrow Arbitration -->
      <template v-else>
        <DkTonalRow>
          <div class="dk-inline">
            <DkIcon name="info" :size="16" />
            <span>{{ t('commerce.promotions.brandDeals.scopeNotice') }}</span>
          </div>
        </DkTonalRow>

        <div class="dk-two-col">
          <DkElevatedCard padding="lg">
            <div class="dk-card-head">
              <DkIcon name="scale" :size="18" />
              <div>
                <h2>{{ t('commerce.promotions.brandDeals.workbenchTitle') }}</h2>
                <p class="dk-card-sub">{{ t('commerce.promotions.brandDeals.workbenchDesc') }}</p>
              </div>
            </div>

            <div class="dk-form-stack">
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
            </div>

            <div class="dk-card-footer">
              <DkButton
                v-if="canManagePromotions"
                :variant="dealForm.action === 'refund' ? 'danger' : 'filled'"
                icon="scale"
                :disabled="!dealForm.dealId.trim()"
                @click="promptResolveBrandDeal"
              >
                {{ t('commerce.promotions.brandDeals.resolveAction') }}
              </DkButton>
            </div>
          </DkElevatedCard>

          <DkElevatedCard padding="lg">
            <div class="dk-card-head">
              <DkIcon name="shield-check" :size="18" />
              <div>
                <h2>{{ t('commerce.promotions.brandDeals.receiptTitle') }}</h2>
                <p class="dk-card-sub">{{ t('commerce.promotions.brandDeals.receiptSubtitle') }}</p>
              </div>
            </div>

            <div v-if="lastDealResolution" class="dk-stack-sm">
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.promotions.brandDeals.fieldDealId') }}</span>
                <code class="dk-code-pill">{{ lastDealResolution.deal.dealId }}</code>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.common.status') }}</span>
                <div class="dk-chip-group">
                  <DkBadge tone="success" size="sm">{{ lastDealResolution.deal.status }}</DkBadge>
                  <DkBadge v-if="lastDealResolution.idempotent" tone="info" size="sm">
                    {{ t('commerce.common.idempotentReplay') }}
                  </DkBadge>
                </div>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.promotions.brandDeals.brandAndCreator') }}</span>
                <div class="dk-chip-group">
                  <span>{{ lastDealResolution.deal.brandName }}</span>
                  <DkButton
                    variant="text" size="sm" class="dk-tabular"
                    @click="jumpToUser(lastDealResolution.deal.creatorUid)"
                  >
                    uid:{{ lastDealResolution.deal.creatorUid }}
                  </DkButton>
                </div>
              </DkTonalRow>
              <DkTonalRow>
                <span class="dk-muted-copy">{{ t('commerce.promotions.brandDeals.quotedAmount') }}</span>
                <strong class="dk-tabular">
                  {{ formatMoneyCents(lastDealResolution.deal.quotedCents, lastDealResolution.deal.currency) }}
                </strong>
              </DkTonalRow>
              <DkTonalRow v-if="lastDealResolution.settlement">
                <span class="dk-muted-copy">{{ t('commerce.promotions.brandDeals.settlementBreakdown') }}</span>
                <span class="dk-tabular">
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
                </span>
              </DkTonalRow>
              <DkTonalRow v-if="lastDealResolution.settlement?.txId">
                <span class="dk-muted-copy">{{ t('commerce.common.txId') }}</span>
                <code class="dk-code-pill">{{ lastDealResolution.settlement.txId }}</code>
              </DkTonalRow>
              <DkTonalRow v-if="lastDealResolution.deal.resolutionNote">
                <span class="dk-muted-copy">{{ t('commerce.promotions.brandDeals.resolutionNote') }}</span>
                <span>{{ lastDealResolution.deal.resolutionNote }}</span>
              </DkTonalRow>
            </div>

            <p v-else class="dk-muted-block">
              {{ t('commerce.promotions.brandDeals.noReceiptYet') }}
            </p>
          </DkElevatedCard>
        </div>

        <DkElevatedCard v-if="sessionResolvedDeals.length > 0" padding="md">
          <div class="dk-stack-sm">
            <strong class="dk-section-heading">
              {{ t('commerce.promotions.brandDeals.sessionLogTitle') }}
            </strong>
            <DkTonalRow v-for="entry in sessionResolvedDeals" :key="entry.deal.dealId + String(entry.deal.updatedAt)">
              <div class="dk-chip-group">
                <code class="dk-code-pill">{{ entry.deal.dealId }}</code>
                <span>{{ entry.deal.brandName }}</span>
                <DkBadge tone="info" size="sm">{{ entry.deal.status }}</DkBadge>
              </div>
              <span class="dk-tabular">
                {{ formatMoneyCents(entry.deal.quotedCents, entry.deal.currency) }}
              </span>
            </DkTonalRow>
          </div>
        </DkElevatedCard>
      </template>
    </DkStageTransition>

    <!-- Campaign Detail Inspection Drawer -->
    <DkDrawer
      v-model:open="drawerOpen"
      :title="selectedCampaign?.title || t('commerce.promotions.campaigns.drawerTitle')"
      :subtitle="selectedCampaign?.campaignId"
      width="lg"
    >
      <div v-if="selectedCampaign" class="dk-stack-sm">
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.common.status') }}</span>
          <DkBadge :tone="campaignStatusTone(selectedCampaign.status)" size="sm">
            {{ t(`commerce.promotions.status_${selectedCampaign.status}`) }}
          </DkBadge>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.colAdvertiser') }}</span>
          <DkButton
            variant="text" size="sm" class="dk-tabular"
            @click="jumpToUser(selectedCampaign.advertiserUid)"
          >
            uid:{{ selectedCampaign.advertiserUid }}
            <span v-if="selectedCampaign.advertiserProfile?.nickname">
              ({{ selectedCampaign.advertiserProfile.nickname }})
            </span>
          </DkButton>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.creativeTitle') }}</span>
          <strong>{{ selectedCampaign.creativeTitle }}</strong>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.creativeSummary">
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.creativeSummary') }}</span>
          <span class="dk-break">{{ selectedCampaign.creativeSummary }}</span>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.landingUrl">
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.landingUrl') }}</span>
          <code class="dk-code-pill dk-break">{{ selectedCampaign.landingUrl }}</code>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.coverKey">
          <span class="dk-muted-copy">{{ t('commerce.storefront.mall.fieldCoverKey') }}</span>
          <code class="dk-code-pill dk-break">{{ selectedCampaign.coverKey }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.colBilling') }}</span>
          <span class="dk-tabular">
            {{ selectedCampaign.billingModel.toUpperCase() }} ·
            {{ formatMoneyCents(selectedCampaign.bidCents, selectedCampaign.currency) }}
          </span>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.colBudget') }}</span>
          <span class="dk-tabular">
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
          </span>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.escrowId">
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.escrowId') }}</span>
          <code class="dk-code-pill">{{ selectedCampaign.escrowId }}</code>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.targeting') }}</span>
          <div class="dk-chip-group dk-chip-wrap">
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
            <span
              v-if="selectedCampaign.targetPartitions.length === 0 && selectedCampaign.targetTags.length === 0"
              class="dk-muted-copy"
            >
              {{ t('commerce.promotions.campaigns.broadTargeting') }}
            </span>
          </div>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.scheduleWindow') }}</span>
          <span class="dk-tabular">
            {{ formatDateTime(selectedCampaign.startAt) }} →
            {{ selectedCampaign.endAt ? formatDateTime(selectedCampaign.endAt) : '∞' }}
          </span>
        </DkTonalRow>
        <DkTonalRow v-if="selectedCampaign.rejectionReason">
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.rejectionReason') }}</span>
          <span class="dk-break">{{ selectedCampaign.rejectionReason }}</span>
        </DkTonalRow>
      </div>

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
      <div v-if="approveTarget" class="dk-stack-sm">
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.colCampaign') }}</span>
          <strong>{{ approveTarget.title }}</strong>
        </DkTonalRow>
        <DkTonalRow>
          <span class="dk-muted-copy">{{ t('commerce.promotions.campaigns.colBudget') }}</span>
          <strong class="dk-tabular">
            {{ formatMoneyCents(approveTarget.budgetCents, approveTarget.currency) }}
          </strong>
        </DkTonalRow>
      </div>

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

.dk-kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
}

.dk-filter-inline {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 10px;
}

.dk-two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.dk-card-head {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-bottom: 14px;
}

.dk-card-head h2 {
  margin: 0;
  font-size: 15.5px;
  font-weight: 600;
}

.dk-card-sub {
  margin: 3px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-card-footer {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}

.dk-receipt-stack,
.dk-stack-sm {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.dk-receipt-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-inline {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.dk-code-pill {
  padding: 2px 7px;
  border-radius: var(--dk-radius-sm);
  background: var(--md-sys-color-surface-container-low);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}

.dk-cell-col {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.dk-cell-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  min-width: 0;
}

.dk-cell-strong {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-muted-copy {
  font-size: 12px;
  color: var(--md-sys-color-on-surface-variant);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dk-muted-xs {
  font-size: 11px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-muted-block {
  margin: 8px 0 0;
  font-size: 12.5px;
  color: var(--md-sys-color-on-surface-variant);
}

.dk-section-heading {
  font-size: 13.5px;
  font-weight: 600;
}

.dk-chip-group,
.dk-row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dk-chip-wrap {
  flex-wrap: wrap;
}

.dk-break {
  word-break: break-all;
}

@media (max-width: 1100px) {
  .dk-kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 860px) {
  .dk-two-col {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 640px) {
  .dk-kpi-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
