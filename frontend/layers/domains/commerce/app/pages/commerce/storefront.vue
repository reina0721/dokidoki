<script setup lang="ts">
import { usePermission } from '@dokidoki/platform-auth'
import { reportApiErrorToast } from '@dokidoki/platform-data'
import { useConsoleI18n } from '@dokidoki/platform-i18n'
import {
  DkWorkPage,
  DkBadge,
  DkButton,
  DkIconButton,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkSelect,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '@dokidoki/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  MALL_BUNDLE_TYPES,
  formatBpsPercent,
  formatMoneyCents,
  type MallBundleType,
  type StorefrontMallSKU,
  type StorefrontVIPPlan,
} from '../../types/commerce.ts'

const { t, formatDateTime, formatNumber } = useConsoleI18n()
const { can } = usePermission()
const toast = useToast()
const api = useCommerceApi()

const canManageVip = computed(() => can({ allOf: ['admin.commerce.vip.write'] }))
const canManageMall = computed(() => can({ allOf: ['admin.commerce.mall.write'] }))

const activeTab = ref<'vip' | 'mall'>(canManageVip.value ? 'vip' : 'mall')

// ============================================================================
// VIP Plans (4 Admin Endpoints)
// ============================================================================

const vipSearch = ref('')
const vipStatusFilter = ref<'all' | 'active' | 'inactive'>('all')

const vipPlansQ = useQuery({
  queryKey: ['commerce', 'storefront', 'vip-plans'],
  enabled: () => canManageVip.value,
  queryFn: ({ signal }) => api.listAdminVIPPlans(signal),
})

const vipPlans = computed<StorefrontVIPPlan[]>(() => vipPlansQ.data.value ?? [])
const activeVipCount = computed(() => vipPlans.value.filter(p => p.active).length)

const filteredVipPlans = computed<StorefrontVIPPlan[]>(() => {
  const q = vipSearch.value.trim().toLowerCase()
  return vipPlans.value.filter((plan) => {
    if (vipStatusFilter.value === 'active' && !plan.active) return false
    if (vipStatusFilter.value === 'inactive' && plan.active) return false
    if (!q) return true
    return (
      plan.planId.toLowerCase().includes(q) ||
      plan.name.toLowerCase().includes(q) ||
      plan.currency.toLowerCase().includes(q)
    )
  })
})

const vipStatusOptions = computed<DkSelectOption[]>(() => [
  { value: 'all', label: t('commerce.common.allStatuses') },
  { value: 'active', label: t('commerce.common.active') },
  { value: 'inactive', label: t('commerce.common.inactive') },
])

const vipColumns = computed<DkTableColumn<StorefrontVIPPlan>[]>(() => [
  { key: 'planId', label: t('commerce.storefront.vip.colPlanId'), width: '165px' },
  { key: 'name', label: t('commerce.storefront.vip.colName'), minWidth: '170px' },
  { key: 'billingMonths', label: t('commerce.storefront.vip.colCycle'), width: '110px' },
  { key: 'priceCents', label: t('commerce.storefront.vip.colPrice'), width: '140px', align: 'right' },
  { key: 'perks', label: t('commerce.storefront.vip.colPerks'), minWidth: '185px' },
  { key: 'active', label: t('commerce.common.status'), width: '105px' },
  { key: 'updatedAt', label: t('commerce.common.updatedAt'), width: '160px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '175px', align: 'right' },
])

// VIP Create / Edit Dialog
const vipDialogOpen = ref(false)
const vipEditingId = ref<string | null>(null)
const vipSaving = ref(false)
const vipForm = reactive({
  planId: '',
  name: '',
  billingMonths: '1',
  priceCents: '1900',
  currency: 'CNY',
  monthlyCoins: '0',
  monthlyCouponCents: '0',
  active: true,
})

const vipPreviewPrice = computed(() => {
  const cents = Number.parseInt(vipForm.priceCents, 10)
  return Number.isFinite(cents) && cents > 0
    ? formatMoneyCents(cents, vipForm.currency || 'CNY')
    : '—'
})

function openCreateVipDialog() {
  vipEditingId.value = null
  vipForm.planId = ''
  vipForm.name = ''
  vipForm.billingMonths = '1'
  vipForm.priceCents = '1900'
  vipForm.currency = 'CNY'
  vipForm.monthlyCoins = '0'
  vipForm.monthlyCouponCents = '0'
  vipForm.active = true
  vipDialogOpen.value = true
}

function openEditVipDialog(plan: StorefrontVIPPlan) {
  vipEditingId.value = plan.planId
  vipForm.planId = plan.planId
  vipForm.name = plan.name
  vipForm.billingMonths = String(plan.billingMonths)
  vipForm.priceCents = String(plan.priceCents)
  vipForm.currency = plan.currency
  vipForm.monthlyCoins = String(plan.monthlyCoins)
  vipForm.monthlyCouponCents = String(plan.monthlyCouponCents)
  vipForm.active = plan.active
  vipDialogOpen.value = true
}

const vipFormValid = computed(() => {
  const name = vipForm.name.trim()
  const months = Number.parseInt(vipForm.billingMonths, 10)
  const price = Number.parseInt(vipForm.priceCents, 10)
  const coins = Number.parseInt(vipForm.monthlyCoins || '0', 10)
  const coupon = Number.parseInt(vipForm.monthlyCouponCents || '0', 10)
  const currency = vipForm.currency.trim()
  return (
    name.length > 0 &&
    Number.isInteger(months) &&
    months >= 1 &&
    months <= 60 &&
    Number.isInteger(price) &&
    price >= 1 &&
    currency.length === 3 &&
    Number.isInteger(coins) &&
    coins >= 0 &&
    Number.isInteger(coupon) &&
    coupon >= 0
  )
})

async function submitVipForm() {
  if (!vipFormValid.value) return
  vipSaving.value = true
  try {
    const billingMonths = Number.parseInt(vipForm.billingMonths, 10)
    const priceCents = Number.parseInt(vipForm.priceCents, 10)
    const currency = vipForm.currency.trim().toUpperCase()
    const monthlyCoins = Number.parseInt(vipForm.monthlyCoins || '0', 10)
    const monthlyCouponCents = Number.parseInt(vipForm.monthlyCouponCents || '0', 10)

    if (vipEditingId.value) {
      await api.updateAdminVIPPlan(vipEditingId.value, {
        name: vipForm.name.trim(),
        billingMonths,
        priceCents,
        currency,
        monthlyCoins,
        monthlyCouponCents,
        active: vipForm.active,
      })
      toast.success(t('commerce.storefront.vip.updatedToast', { planId: vipEditingId.value }))
    } else {
      const created = await api.createAdminVIPPlan({
        planId: vipForm.planId.trim() || undefined,
        name: vipForm.name.trim(),
        billingMonths,
        priceCents,
        currency,
        monthlyCoins,
        monthlyCouponCents,
        active: vipForm.active,
      })
      toast.success(t('commerce.storefront.vip.createdToast', { planId: created.planId }))
    }
    vipDialogOpen.value = false
    await vipPlansQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.storefront.vip.saveFailed'))
  } finally {
    vipSaving.value = false
  }
}

const togglingVipId = ref<string | null>(null)
async function toggleVipPlanActive(plan: StorefrontVIPPlan) {
  togglingVipId.value = plan.planId
  try {
    await api.updateAdminVIPPlan(plan.planId, { active: !plan.active })
    toast.success(t('commerce.storefront.vip.updatedToast', { planId: plan.planId }))
    await vipPlansQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.storefront.vip.saveFailed'))
  } finally {
    togglingVipId.value = null
  }
}

const deleteVipTarget = ref<StorefrontVIPPlan | null>(null)
const deleteVipOpen = ref(false)
const deletingVip = ref(false)

function promptDeleteVip(plan: StorefrontVIPPlan) {
  deleteVipTarget.value = plan
  deleteVipOpen.value = true
}

async function confirmDeleteVip() {
  const target = deleteVipTarget.value
  if (!target) return
  deletingVip.value = true
  try {
    await api.deleteAdminVIPPlan(target.planId)
    toast.success(t('commerce.storefront.vip.deletedToast', { planId: target.planId }))
    deleteVipOpen.value = false
    deleteVipTarget.value = null
    await vipPlansQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.storefront.vip.deleteFailed'))
  } finally {
    deletingVip.value = false
  }
}

// ============================================================================
// Mall Decorations SKUs (4 Admin Endpoints)
// ============================================================================

const mallPage = ref(1)
const mallPageSize = ref(20)
const mallBundleFilter = ref<MallBundleType | ''>('')
const mallSearch = ref('')

const mallSkusQ = useQuery({
  queryKey: ['commerce', 'storefront', 'mall-skus', mallBundleFilter, mallPage, mallPageSize],
  enabled: () => canManageMall.value,
  placeholderData: keepPreviousData,
  queryFn: ({ signal }) =>
    api.listAdminMallSKUs(
      {
        bundleType: mallBundleFilter.value,
        page: mallPage.value,
        pageSize: mallPageSize.value,
      },
      signal,
    ),
})

const mallItems = computed<StorefrontMallSKU[]>(() => [...(mallSkusQ.data.value?.items ?? [])])
const filteredMallItems = computed<StorefrontMallSKU[]>(() => {
  const q = mallSearch.value.trim().toLowerCase()
  if (!q) return mallItems.value
  return mallItems.value.filter(
    sku =>
      sku.skuId.toLowerCase().includes(q) ||
      sku.title.toLowerCase().includes(q) ||
      sku.description.toLowerCase().includes(q) ||
      sku.decorationItemIds.some(id => id.toLowerCase().includes(q)),
  )
})

const mallTotalCount = computed(() => mallSkusQ.data.value?.total ?? mallItems.value.length)
const coBrandedSkuCount = computed(
  () => mallItems.value.filter(s => s.coBrandSplitBps > 0 && Boolean(s.coBrandCreatorAccountId)).length,
)

const bundleTypeOptions = computed<DkSelectOption[]>(() =>
  MALL_BUNDLE_TYPES.map(bt => ({
    value: bt,
    label: t(`commerce.storefront.mall.bundle_${bt}`),
  })),
)

const bundleFilterOptions = computed<DkSelectOption[]>(() => [
  { value: '', label: t('commerce.storefront.mall.allBundleTypes') },
  ...bundleTypeOptions.value,
])

const mallColumns = computed<DkTableColumn<StorefrontMallSKU>[]>(() => [
  { key: 'skuId', label: t('commerce.storefront.mall.colSkuId'), width: '155px' },
  { key: 'title', label: t('commerce.storefront.mall.colTitle'), minWidth: '185px' },
  { key: 'bundleType', label: t('commerce.storefront.mall.colBundleType'), width: '125px' },
  { key: 'items', label: t('commerce.storefront.mall.colItems'), width: '140px' },
  { key: 'pricing', label: t('commerce.storefront.mall.colPricing'), width: '165px', align: 'right' },
  { key: 'stock', label: t('commerce.storefront.mall.colStock'), width: '135px' },
  { key: 'coBrand', label: t('commerce.storefront.mall.colCoBrand'), width: '130px' },
  { key: 'active', label: t('commerce.common.status'), width: '100px' },
  { key: 'actions', label: t('commerce.common.actions'), width: '175px', align: 'right' },
])

// Mall Create / Edit Dialog
const mallDialogOpen = ref(false)
const mallEditingId = ref<string | null>(null)
const mallSaving = ref(false)
const mallForm = reactive({
  skuId: '',
  title: '',
  description: '',
  coverKey: '',
  bundleType: 'single' as MallBundleType,
  decorationItemIdsText: '',
  grantDurationDays: '0',
  priceCents: '600',
  vipPriceCents: '0',
  currency: 'CNY',
  stockLimit: '0',
  coBrandCreatorAccountId: '',
  coBrandSplitBps: '0',
  active: true,
})

const parsedDecorationIds = computed<string[]>(() =>
  mallForm.decorationItemIdsText
    .split(/[\n,]+/)
    .map(s => s.trim())
    .filter(Boolean),
)

const mallPricePreview = computed(() => {
  const cents = Number.parseInt(mallForm.priceCents, 10)
  return Number.isFinite(cents) && cents > 0
    ? formatMoneyCents(cents, mallForm.currency || 'CNY')
    : '—'
})

const mallVipPricePreview = computed(() => {
  const cents = Number.parseInt(mallForm.vipPriceCents || '0', 10)
  if (!Number.isFinite(cents) || cents <= 0) return t('commerce.storefront.mall.noVipOverride')
  return formatMoneyCents(cents, mallForm.currency || 'CNY')
})

const mallSplitPreview = computed(() => {
  const bps = Number.parseInt(mallForm.coBrandSplitBps || '0', 10)
  return Number.isFinite(bps) && bps >= 0 ? formatBpsPercent(bps) : '0%'
})

function openCreateMallDialog() {
  mallEditingId.value = null
  mallForm.skuId = ''
  mallForm.title = ''
  mallForm.description = ''
  mallForm.coverKey = ''
  mallForm.bundleType = 'single'
  mallForm.decorationItemIdsText = ''
  mallForm.grantDurationDays = '0'
  mallForm.priceCents = '600'
  mallForm.vipPriceCents = '0'
  mallForm.currency = 'CNY'
  mallForm.stockLimit = '0'
  mallForm.coBrandCreatorAccountId = ''
  mallForm.coBrandSplitBps = '0'
  mallForm.active = true
  mallDialogOpen.value = true
}

function openEditMallDialog(sku: StorefrontMallSKU) {
  mallEditingId.value = sku.skuId
  mallForm.skuId = sku.skuId
  mallForm.title = sku.title
  mallForm.description = sku.description ?? ''
  mallForm.coverKey = sku.coverKey ?? ''
  mallForm.bundleType = sku.bundleType
  mallForm.decorationItemIdsText = sku.decorationItemIds.join(', ')
  mallForm.grantDurationDays = String(sku.grantDurationDays)
  mallForm.priceCents = String(sku.priceCents)
  mallForm.vipPriceCents = String(sku.vipPriceCents)
  mallForm.currency = sku.currency
  mallForm.stockLimit = String(sku.stockLimit)
  mallForm.coBrandCreatorAccountId = sku.coBrandCreatorAccountId ?? ''
  mallForm.coBrandSplitBps = String(sku.coBrandSplitBps)
  mallForm.active = sku.active
  mallDialogOpen.value = true
}

const mallFormValid = computed(() => {
  const title = mallForm.title.trim()
  const price = Number.parseInt(mallForm.priceCents, 10)
  const vipPrice = Number.parseInt(mallForm.vipPriceCents || '0', 10)
  const days = Number.parseInt(mallForm.grantDurationDays || '0', 10)
  const stock = Number.parseInt(mallForm.stockLimit || '0', 10)
  const bps = Number.parseInt(mallForm.coBrandSplitBps || '0', 10)
  const currency = mallForm.currency.trim()
  return (
    title.length > 0 &&
    parsedDecorationIds.value.length > 0 &&
    Number.isInteger(price) &&
    price >= 1 &&
    Number.isInteger(vipPrice) &&
    vipPrice >= 0 &&
    Number.isInteger(days) &&
    days >= 0 &&
    Number.isInteger(stock) &&
    stock >= 0 &&
    Number.isInteger(bps) &&
    bps >= 0 &&
    bps <= 10000 &&
    currency.length === 3
  )
})

async function submitMallForm() {
  if (!mallFormValid.value) return
  mallSaving.value = true
  try {
    const common = {
      title: mallForm.title.trim(),
      description: mallForm.description.trim(),
      coverKey: mallForm.coverKey.trim(),
      bundleType: mallForm.bundleType,
      decorationItemIds: parsedDecorationIds.value,
      grantDurationDays: Number.parseInt(mallForm.grantDurationDays || '0', 10),
      priceCents: Number.parseInt(mallForm.priceCents, 10),
      vipPriceCents: Number.parseInt(mallForm.vipPriceCents || '0', 10),
      currency: mallForm.currency.trim().toUpperCase(),
      stockLimit: Number.parseInt(mallForm.stockLimit || '0', 10),
      coBrandCreatorAccountId: mallForm.coBrandCreatorAccountId.trim(),
      coBrandSplitBps: Number.parseInt(mallForm.coBrandSplitBps || '0', 10),
      active: mallForm.active,
    }
    if (mallEditingId.value) {
      await api.updateAdminMallSKU(mallEditingId.value, common)
      toast.success(t('commerce.storefront.mall.updatedToast', { skuId: mallEditingId.value }))
    } else {
      const created = await api.createAdminMallSKU({
        skuId: mallForm.skuId.trim() || undefined,
        ...common,
      })
      toast.success(t('commerce.storefront.mall.createdToast', { skuId: created.skuId }))
    }
    mallDialogOpen.value = false
    await mallSkusQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.storefront.mall.saveFailed'))
  } finally {
    mallSaving.value = false
  }
}

const togglingMallId = ref<string | null>(null)
async function toggleMallSkuActive(sku: StorefrontMallSKU) {
  togglingMallId.value = sku.skuId
  try {
    await api.updateAdminMallSKU(sku.skuId, { active: !sku.active })
    toast.success(t('commerce.storefront.mall.updatedToast', { skuId: sku.skuId }))
    await mallSkusQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.storefront.mall.saveFailed'))
  } finally {
    togglingMallId.value = null
  }
}

const deleteMallTarget = ref<StorefrontMallSKU | null>(null)
const deleteMallOpen = ref(false)
const deletingMall = ref(false)

function promptDeleteMall(sku: StorefrontMallSKU) {
  deleteMallTarget.value = sku
  deleteMallOpen.value = true
}

async function confirmDeleteMall() {
  const target = deleteMallTarget.value
  if (!target) return
  deletingMall.value = true
  try {
    await api.deleteAdminMallSKU(target.skuId)
    toast.success(t('commerce.storefront.mall.deletedToast', { skuId: target.skuId }))
    deleteMallOpen.value = false
    deleteMallTarget.value = null
    await mallSkusQ.refetch()
  } catch (err) {
    reportApiErrorToast(err, t('commerce.storefront.mall.deleteFailed'))
  } finally {
    deletingMall.value = false
  }
}

const tabs = computed<DkTabItem[]>(() => [
  {
    id: 'vip',
    label: t('commerce.storefront.tabVip'),
    icon: 'award',
    badge: vipPlansQ.isSuccess.value ? vipPlans.value.length : undefined,
  },
  {
    id: 'mall',
    label: t('commerce.storefront.tabMall'),
    icon: 'sparkles',
    badge: mallSkusQ.isSuccess.value ? mallTotalCount.value : undefined,
  },
].filter(tab => tab.id === 'vip' ? canManageVip.value : canManageMall.value))
watch(tabs, list => {
  if (list.length && !list.some(tab => tab.id === activeTab.value)) activeTab.value = list[0]!.id as 'vip' | 'mall'
}, { immediate: true })
</script>

<template>
  <DkWorkPage class="dk-commerce-page" :title="t('commerce.storefront.title')" :description="t('commerce.storefront.subtitle')">
    <template #actions>
      <DkButton
        v-if="activeTab === 'vip' && canManageVip"
        variant="filled"
        size="sm"
        icon="plus"
        @click="openCreateVipDialog"
      >
        {{ t('commerce.storefront.vip.createAction') }}
      </DkButton>
      <DkButton
        v-if="activeTab === 'mall' && canManageMall"
        variant="filled"
        size="sm"
        icon="plus"
        @click="openCreateMallDialog"
      >
        {{ t('commerce.storefront.mall.createAction') }}
      </DkButton>
    </template>

    <div class="dk-kpi-grid">
      <DkStatCard
        :label="t('commerce.storefront.kpiActiveVip')"
        v-if="canManageVip"
        :value="vipPlansQ.isSuccess.value ? formatNumber(activeVipCount) : '—'"
        :hint="t('commerce.storefront.kpiTotalHint', { count: vipPlans.length })"
        icon="award"
        tone="primary"
        :loading="vipPlansQ.isPending.value && !vipPlansQ.data.value"
        :refreshing="vipPlansQ.isFetching.value && Boolean(vipPlansQ.data.value)"
      />
      <DkStatCard
        :label="t('commerce.storefront.kpiTotalVip')"
        v-if="canManageVip"
        :value="vipPlansQ.isSuccess.value ? formatNumber(vipPlans.length) : '—'"
        icon="layers"
        :loading="vipPlansQ.isPending.value && !vipPlansQ.data.value"
        :refreshing="vipPlansQ.isFetching.value && Boolean(vipPlansQ.data.value)"
      />
      <DkStatCard
        :label="t('commerce.storefront.kpiMallSkus')"
        v-if="canManageMall"
        :value="mallSkusQ.isSuccess.value ? formatNumber(mallTotalCount) : '—'"
        icon="shopping-bag"
        tone="success"
        :loading="mallSkusQ.isPending.value && !mallSkusQ.data.value"
        :refreshing="mallSkusQ.isFetching.value && Boolean(mallSkusQ.data.value)"
      />
      <DkStatCard
        :label="t('commerce.storefront.kpiCoBrandSkus')"
        v-if="canManageMall"
        :value="mallSkusQ.isSuccess.value ? formatNumber(coBrandedSkuCount) : '—'"
        :hint="t('commerce.storefront.kpiPageScopeHint')"
        icon="sparkles"
        :loading="mallSkusQ.isPending.value && !mallSkusQ.data.value"
        :refreshing="mallSkusQ.isFetching.value && Boolean(mallSkusQ.data.value)"
      />
    </div>

    <DkTabs
      :model-value="activeTab"
      :items="tabs"
      @update:model-value="v => { activeTab = v as 'vip' | 'mall' }"
    />

    <DkStageTransition :stage-key="activeTab" :order="tabs.map(t => t.id)">
      <!-- TAB 1: VIP Subscription Plans -->
      <template v-if="canManageVip && activeTab === 'vip'">
        <DkDataTable
          :rows="filteredVipPlans"
          :columns="vipColumns"
          row-key="planId"
          :loading="vipPlansQ.isFetching.value"
          :stale="vipPlansQ.isPlaceholderData.value"
          :failed="vipPlansQ.isError.value"
          @retry="vipPlansQ.refetch()"
          :empty-title="t('commerce.storefront.vip.emptyTitle')"
          :empty-description="t('commerce.storefront.vip.emptyDesc')"
          :row-action-label="canManageVip ? t('commerce.common.edit') : undefined"
          @row-click="row => { if (canManageVip) openEditVipDialog(row) }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="vipSearch"
              :search-placeholder="t('commerce.storefront.vip.searchPlaceholder')"
              :show-reset="Boolean(vipSearch || vipStatusFilter !== 'all')"
              :loading="vipPlansQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { vipSearch = ''; vipStatusFilter = 'all' }"
              @refresh="vipPlansQ.refetch()"
            >
              <DkSelect
                :model-value="vipStatusFilter"
                :options="vipStatusOptions"
                @update:model-value="v => { vipStatusFilter = v as 'all' | 'active' | 'inactive' }"
              />
            </DkFilterBar>
          </template>
          <template #cell-planId="{ row }">
            <code class="dk-code-pill">{{ row.planId }}</code>
          </template>

          <template #cell-name="{ row }">
            <strong class="dk-cell-strong">{{ row.name }}</strong>
          </template>

          <template #cell-billingMonths="{ row }">
            <span class="dk-tabular">
              {{ t('commerce.storefront.vip.monthsValue', { months: row.billingMonths }) }}
            </span>
          </template>

          <template #cell-priceCents="{ row }">
            <div class="dk-cell-right">
              <strong class="dk-tabular">{{ formatMoneyCents(row.priceCents, row.currency) }}</strong>
              <span class="dk-muted-xs dk-tabular">{{ row.priceCents }}¢</span>
            </div>
          </template>

          <template #cell-perks="{ row }">
            <div class="dk-chip-group">
              <DkBadge tone="info" size="sm" icon="coins">
                {{ t('commerce.storefront.vip.coinsPerk', { coins: formatNumber(row.monthlyCoins) }) }}
              </DkBadge>
              <DkBadge v-if="row.monthlyCouponCents > 0" tone="primary" size="sm">
                {{ formatMoneyCents(row.monthlyCouponCents, row.currency) }}
              </DkBadge>
            </div>
          </template>

          <template #cell-active="{ row }">
            <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
              {{ row.active ? t('commerce.common.active') : t('commerce.common.inactive') }}
            </DkBadge>
          </template>

          <template #cell-updatedAt="{ row }">
            <span class="dk-muted-copy dk-tabular">{{ formatDateTime(row.updatedAt) }}</span>
          </template>

          <template #cell-actions="{ row }">
            <div v-if="canManageVip" class="dk-row-actions">
              <DkButton
                variant="text"
                size="sm"
                :loading="togglingVipId === row.planId"
                @click.stop="toggleVipPlanActive(row)"
              >
                {{ row.active ? t('commerce.common.deactivate') : t('commerce.common.activate') }}
              </DkButton>
              <DkButton variant="text" size="sm" @click.stop="openEditVipDialog(row)">
                {{ t('commerce.common.edit') }}
              </DkButton>
              <DkIconButton icon="trash" :label="t('commerce.common.delete')" @click.stop="promptDeleteVip(row)" />
            </div>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Mall Decorations SKUs -->
      <template v-else-if="canManageMall">
        <DkDataTable
          :rows="filteredMallItems"
          :columns="mallColumns"
          row-key="skuId"
          :loading="mallSkusQ.isFetching.value"
          :stale="mallSkusQ.isPlaceholderData.value"
          :failed="mallSkusQ.isError.value"
          @retry="mallSkusQ.refetch()"
          :page="mallPage"
          :page-size="mallPageSize"
          :page-meta="
            mallSkusQ.data.value
              ? {
                page: mallSkusQ.data.value.page,
                pageSize: mallSkusQ.data.value.pageSize,
                total: mallSkusQ.data.value.total,
                hasMore: mallSkusQ.data.value.hasMore,
              }
              : null
          "
          :empty-title="t('commerce.storefront.mall.emptyTitle')"
          :empty-description="t('commerce.storefront.mall.emptyDesc')"
          @update:page="p => { mallPage = p }"
          @update:page-size="s => { mallPageSize = s; mallPage = 1 }"
          :row-action-label="canManageMall ? t('commerce.common.edit') : undefined"
          @row-click="row => { if (canManageMall) openEditMallDialog(row) }"
        >
          <template #toolbar>
            <DkFilterBar
              v-model:search="mallSearch"
              :search-placeholder="t('commerce.storefront.mall.searchPlaceholder')"
              :show-reset="Boolean(mallSearch || mallBundleFilter)"
              :loading="mallSkusQ.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { mallSearch = ''; mallBundleFilter = ''; mallPage = 1 }"
              @refresh="mallSkusQ.refetch()"
            >
              <DkSelect
                :model-value="mallBundleFilter"
                :options="bundleFilterOptions"
                @update:model-value="v => { mallBundleFilter = v as MallBundleType | ''; mallPage = 1 }"
              />
            </DkFilterBar>
          </template>
          <template #cell-skuId="{ row }">
            <code class="dk-code-pill">{{ row.skuId }}</code>
          </template>

          <template #cell-title="{ row }">
            <div class="dk-cell-col">
              <strong class="dk-cell-strong">{{ row.title }}</strong>
              <span v-if="row.description" class="dk-muted-copy">{{ row.description }}</span>
            </div>
          </template>

          <template #cell-bundleType="{ row }">
            <DkBadge tone="primary" size="sm">
              {{ t(`commerce.storefront.mall.bundle_${row.bundleType}`) }}
            </DkBadge>
          </template>

          <template #cell-items="{ row }">
            <div class="dk-cell-col">
              <span class="dk-tabular">
                {{ t('commerce.storefront.mall.itemsCount', { count: row.decorationItemIds.length }) }}
              </span>
              <span class="dk-muted-xs">
                {{
                  row.grantDurationDays > 0
                    ? t('commerce.storefront.mall.durationDays', { days: row.grantDurationDays })
                    : t('commerce.storefront.mall.permanent')
                }}
              </span>
            </div>
          </template>

          <template #cell-pricing="{ row }">
            <div class="dk-cell-right">
              <strong class="dk-tabular">{{ formatMoneyCents(row.priceCents, row.currency) }}</strong>
              <span v-if="row.vipPriceCents > 0" class="dk-muted-xs dk-tabular">
                VIP {{ formatMoneyCents(row.vipPriceCents, row.currency) }}
              </span>
            </div>
          </template>

          <template #cell-stock="{ row }">
            <div class="dk-chip-group">
              <span v-if="row.stockLimit === 0" class="dk-muted-copy">
                {{ t('commerce.storefront.mall.unlimitedStock', { sold: formatNumber(row.stockSold) }) }}
              </span>
              <span v-else class="dk-tabular">
                {{ formatNumber(row.stockSold) }} / {{ formatNumber(row.stockLimit) }}
              </span>
              <DkBadge v-if="row.soldOut" tone="danger" size="sm">
                {{ t('commerce.storefront.mall.soldOut') }}
              </DkBadge>
            </div>
          </template>

          <template #cell-coBrand="{ row }">
            <DkBadge v-if="row.coBrandSplitBps > 0" tone="info" size="sm">
              {{ formatBpsPercent(row.coBrandSplitBps) }}
            </DkBadge>
            <span v-else class="dk-muted-copy">—</span>
          </template>

          <template #cell-active="{ row }">
            <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
              {{ row.active ? t('commerce.common.active') : t('commerce.common.inactive') }}
            </DkBadge>
          </template>

          <template #cell-actions="{ row }">
            <div v-if="canManageMall" class="dk-row-actions">
              <DkButton
                variant="text"
                size="sm"
                :loading="togglingMallId === row.skuId"
                @click.stop="toggleMallSkuActive(row)"
              >
                {{ row.active ? t('commerce.common.deactivate') : t('commerce.common.activate') }}
              </DkButton>
              <DkButton variant="text" size="sm" @click.stop="openEditMallDialog(row)">
                {{ t('commerce.common.edit') }}
              </DkButton>
              <DkIconButton icon="trash" :label="t('commerce.common.delete')" @click.stop="promptDeleteMall(row)" />
            </div>
          </template>
        </DkDataTable>
      </template>
    </DkStageTransition>

    <!-- VIP Create / Edit Dialog -->
    <DkDialog
      v-model:open="vipDialogOpen"
      :title="
        vipEditingId
          ? t('commerce.storefront.vip.editDialogTitle')
          : t('commerce.storefront.vip.createDialogTitle')
      "
      size="md"
    >
      <div class="dk-form-stack">
        <DkField
          v-model="vipForm.planId"
          :label="t('commerce.storefront.vip.colPlanId')"
          :placeholder="t('commerce.storefront.vip.planIdPlaceholder')"
          :disabled="Boolean(vipEditingId)"
        />
        <DkField
          v-model="vipForm.name"
          :label="t('commerce.storefront.vip.colName')"
          :required="true"
        />
        <div class="dk-form-grid">
          <DkField
            v-model="vipForm.billingMonths"
            type="number"
            :label="t('commerce.storefront.vip.fieldBillingMonths')"
            :supporting-text="t('commerce.storefront.vip.billingMonthsHint')"
            :required="true"
          />
          <DkField
            v-model="vipForm.currency"
            :label="t('commerce.common.currency')"
            placeholder="CNY"
            :maxlength="3"
            :required="true"
          />
        </div>
        <DkField
          v-model="vipForm.priceCents"
          type="number"
          :label="t('commerce.storefront.vip.fieldPriceCents')"
          :supporting-text="t('commerce.common.formattedPreview', { value: vipPreviewPrice })"
          :required="true"
        />
        <div class="dk-form-grid">
          <DkField
            v-model="vipForm.monthlyCoins"
            type="number"
            :label="t('commerce.storefront.vip.fieldMonthlyCoins')"
          />
          <DkField
            v-model="vipForm.monthlyCouponCents"
            type="number"
            :label="t('commerce.storefront.vip.fieldMonthlyCouponCents')"
          />
        </div>
        <DkSwitch v-model="vipForm.active" :label="t('commerce.common.active')" />
      </div>

      <template #footer>
        <DkButton variant="text" @click="vipDialogOpen = false">
          {{ t('commerce.common.cancel') }}
        </DkButton>
        <DkButton
          variant="filled"
          :disabled="!vipFormValid"
          :loading="vipSaving"
          @click="submitVipForm"
        >
          {{ t('commerce.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Delete VIP Plan Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteVipOpen"
      :title="t('commerce.storefront.vip.deleteTitle')"
      :impact-summary="
        t('commerce.storefront.vip.deleteImpact', {
          planId: deleteVipTarget?.planId ?? '',
          name: deleteVipTarget?.name ?? '',
        })
      "
      :require-reason="false"
      :confirm-label="t('commerce.common.delete')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="deletingVip"
      @confirm="confirmDeleteVip"
    />

    <!-- Mall SKU Create / Edit Dialog -->
    <DkDialog
      v-model:open="mallDialogOpen"
      :title="
        mallEditingId
          ? t('commerce.storefront.mall.editDialogTitle')
          : t('commerce.storefront.mall.createDialogTitle')
      "
      size="lg"
    >
      <div class="dk-form-stack">
        <div class="dk-form-grid">
          <DkField
            v-model="mallForm.skuId"
            :label="t('commerce.storefront.mall.colSkuId')"
            :placeholder="t('commerce.storefront.mall.skuIdPlaceholder')"
            :disabled="Boolean(mallEditingId)"
          />
          <DkSelect
            v-model="mallForm.bundleType"
            :label="t('commerce.storefront.mall.colBundleType')"
            :options="bundleTypeOptions"
          />
        </div>
        <DkField
          v-model="mallForm.title"
          :label="t('commerce.storefront.mall.colTitle')"
          :required="true"
        />
        <DkField
          v-model="mallForm.description"
          type="textarea"
          :rows="2"
          :label="t('commerce.common.description')"
        />
        <DkField
          v-model="mallForm.coverKey"
          :label="t('commerce.storefront.mall.fieldCoverKey')"
          placeholder="commerce/mall/sakura-set.webp"
        />
        <DkField
          v-model="mallForm.decorationItemIdsText"
          type="textarea"
          :rows="2"
          :label="t('commerce.storefront.mall.fieldDecorationIds')"
          :placeholder="t('commerce.storefront.mall.decorationIdsPlaceholder')"
          :supporting-text="
            t('commerce.storefront.mall.parsedIdsHint', { count: parsedDecorationIds.length })
          "
          :required="true"
        />
        <div v-if="parsedDecorationIds.length > 0" class="dk-chip-group dk-chip-wrap">
          <DkBadge v-for="itemId in parsedDecorationIds" :key="itemId" tone="neutral" size="sm">
            {{ itemId }}
          </DkBadge>
        </div>

        <div class="dk-form-grid dk-form-grid--3">
          <DkField
            v-model="mallForm.priceCents"
            type="number"
            :label="t('commerce.storefront.mall.fieldPriceCents')"
            :supporting-text="mallPricePreview"
            :required="true"
          />
          <DkField
            v-model="mallForm.vipPriceCents"
            type="number"
            :label="t('commerce.storefront.mall.fieldVipPriceCents')"
            :supporting-text="mallVipPricePreview"
          />
          <DkField
            v-model="mallForm.currency"
            :label="t('commerce.common.currency')"
            placeholder="CNY"
            :maxlength="3"
            :required="true"
          />
        </div>

        <div class="dk-form-grid">
          <DkField
            v-model="mallForm.grantDurationDays"
            type="number"
            :label="t('commerce.storefront.mall.fieldDurationDays')"
            :supporting-text="t('commerce.storefront.mall.durationHint')"
          />
          <DkField
            v-model="mallForm.stockLimit"
            type="number"
            :label="t('commerce.storefront.mall.fieldStockLimit')"
            :supporting-text="t('commerce.storefront.mall.stockHint')"
          />
        </div>

        <div class="dk-form-grid">
          <DkField
            v-model="mallForm.coBrandCreatorAccountId"
            :label="t('commerce.storefront.mall.fieldCoBrandCreator')"
            :placeholder="t('commerce.storefront.mall.coBrandCreatorPlaceholder')"
          />
          <DkField
            v-model="mallForm.coBrandSplitBps"
            type="number"
            :label="t('commerce.storefront.mall.fieldCoBrandSplitBps')"
            :supporting-text="t('commerce.storefront.mall.splitBpsHint', { percent: mallSplitPreview })"
          />
        </div>

        <DkSwitch v-model="mallForm.active" :label="t('commerce.common.active')" />
      </div>

      <template #footer>
        <DkButton variant="text" @click="mallDialogOpen = false">
          {{ t('commerce.common.cancel') }}
        </DkButton>
        <DkButton
          variant="filled"
          :disabled="!mallFormValid"
          :loading="mallSaving"
          @click="submitMallForm"
        >
          {{ t('commerce.common.save') }}
        </DkButton>
      </template>
    </DkDialog>

    <!-- Delete Mall SKU Danger Dialog -->
    <DkConfirmDangerDialog
      v-model:open="deleteMallOpen"
      :title="t('commerce.storefront.mall.deleteTitle')"
      :impact-summary="
        t('commerce.storefront.mall.deleteImpact', {
          skuId: deleteMallTarget?.skuId ?? '',
          title: deleteMallTarget?.title ?? '',
        })
      "
      :require-reason="false"
      :confirm-label="t('commerce.common.delete')"
      :cancel-label="t('commerce.common.cancel')"
      :loading="deletingMall"
      @confirm="confirmDeleteMall"
    />
  </DkWorkPage>
</template>

<style scoped>

.dk-kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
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

.dk-chip-group,
.dk-row-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.dk-chip-wrap {
  flex-wrap: wrap;
}

.dk-form-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dk-form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.dk-form-grid--3 {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

@media (max-width: 1100px) {
  .dk-kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 680px) {
  .dk-kpi-grid,
  .dk-form-grid,
  .dk-form-grid--3 {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
