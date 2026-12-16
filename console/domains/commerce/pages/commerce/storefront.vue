<script setup lang="ts">
import { usePermission } from '~/platform/auth'
import { reportApiErrorToast, useRouteQueryState, useUrlTableState } from '~/platform/data'
import { useConsoleI18n } from '~/platform/i18n'
import {
  DkBadge,
  DkButton,
  DkCellMeta,
  DkConfirmDangerDialog,
  DkDataTable,
  DkDialog,
  DkField,
  DkFilterBar,
  DkGrid,
  DkIconButton,
  DkSelect,
  DkStack,
  DkStageTransition,
  DkStatCard,
  DkSwitch,
  DkTabs,
  DkText,
  DkWorkPage,
  useToast,
  type DkSelectOption,
  type DkTabItem,
  type DkTableColumn,
} from '~/ui'
import { keepPreviousData, useQuery } from '@tanstack/vue-query'
import { computed, reactive, ref, watch } from 'vue'
import { useCommerceApi } from '../../composables/useCommerceApi.ts'
import {
  MALL_BUNDLE_TYPES,
  formatBpsPercent,
  formatCentsToMajorInput,
  formatMoneyCents,
  parseMajorAmountToCents,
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

const activeTab = useRouteQueryState('tab', 'vip', {
  allowed: ['vip', 'mall'] as const,
})

const { state: tableState } = useUrlTableState({
  pageSize: 20,
  filters: {
    vipQ: '',
    vipStatus: 'all',
    bundleType: '',
  },
})

// ============================================================================
// VIP Plans (4 Admin Endpoints)
// ============================================================================

const vipSearch = computed({
  get: () => tableState.filters.vipQ,
  set: (v: string) => {
    tableState.filters.vipQ = v
  },
})
const vipStatusFilter = computed({
  get: () => (tableState.filters.vipStatus || 'all') as 'all' | 'active' | 'inactive',
  set: (v: 'all' | 'active' | 'inactive') => {
    tableState.filters.vipStatus = v
  },
})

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
  priceMajor: '19.00',
  currency: 'CNY',
  monthlyCoins: '0',
  monthlyCouponMajor: '0.00',
  active: true,
})

const parsedVipPriceCents = computed(() => parseMajorAmountToCents(vipForm.priceMajor))
const parsedVipCouponCents = computed(() =>
  vipForm.monthlyCouponMajor.trim() === ''
    ? 0
    : parseMajorAmountToCents(vipForm.monthlyCouponMajor, { allowZero: true }),
)

const vipPriceError = computed(() => {
  if (!vipForm.priceMajor.trim()) return undefined
  return parsedVipPriceCents.value === null ? t('commerce.common.invalidMajorAmount') : undefined
})

const vipCouponError = computed(() => {
  if (!vipForm.monthlyCouponMajor.trim()) return undefined
  return parsedVipCouponCents.value === null ? t('commerce.common.invalidMajorAmount') : undefined
})

const vipPreviewPrice = computed(() => {
  const cents = parsedVipPriceCents.value
  return cents !== null && cents > 0
    ? formatMoneyCents(cents, vipForm.currency || 'CNY')
    : '—'
})

function openCreateVipDialog() {
  vipEditingId.value = null
  vipForm.planId = ''
  vipForm.name = ''
  vipForm.billingMonths = '1'
  vipForm.priceMajor = '19.00'
  vipForm.currency = 'CNY'
  vipForm.monthlyCoins = '0'
  vipForm.monthlyCouponMajor = '0.00'
  vipForm.active = true
  vipDialogOpen.value = true
}

function openEditVipDialog(plan: StorefrontVIPPlan) {
  vipEditingId.value = plan.planId
  vipForm.planId = plan.planId
  vipForm.name = plan.name
  vipForm.billingMonths = String(plan.billingMonths)
  vipForm.priceMajor = formatCentsToMajorInput(plan.priceCents)
  vipForm.currency = plan.currency
  vipForm.monthlyCoins = String(plan.monthlyCoins)
  vipForm.monthlyCouponMajor = formatCentsToMajorInput(plan.monthlyCouponCents)
  vipForm.active = plan.active
  vipDialogOpen.value = true
}

const vipFormValid = computed(() => {
  const name = vipForm.name.trim()
  const months = Number.parseInt(vipForm.billingMonths, 10)
  const price = parsedVipPriceCents.value
  const coins = Number.parseInt(vipForm.monthlyCoins || '0', 10)
  const coupon = parsedVipCouponCents.value
  const currency = vipForm.currency.trim()
  return (
    name.length > 0 &&
    Number.isInteger(months) &&
    months >= 1 &&
    months <= 60 &&
    price !== null &&
    price >= 1 &&
    currency.length === 3 &&
    Number.isInteger(coins) &&
    coins >= 0 &&
    coupon !== null &&
    coupon >= 0
  )
})

async function submitVipForm() {
  if (!vipFormValid.value) return
  const priceCents = parsedVipPriceCents.value
  const monthlyCouponCents = parsedVipCouponCents.value
  if (priceCents === null || monthlyCouponCents === null) return
  vipSaving.value = true
  try {
    const billingMonths = Number.parseInt(vipForm.billingMonths, 10)
    const currency = vipForm.currency.trim().toUpperCase()
    const monthlyCoins = Number.parseInt(vipForm.monthlyCoins || '0', 10)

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

const MALL_SEARCH_SCAN_PAGE_SIZE = 100
const MALL_SEARCH_MAX_SCAN_PAGES = 5

const mallPage = computed({
  get: () => tableState.page,
  set: (p: number) => {
    tableState.page = p
  },
})
const mallPageSize = computed({
  get: () => tableState.pageSize,
  set: (s: number) => {
    tableState.pageSize = s
  },
})
const mallBundleFilter = computed({
  get: () => (tableState.filters.bundleType || '') as MallBundleType | '',
  set: (v: MallBundleType | '') => {
    tableState.filters.bundleType = v
  },
})
const mallSearch = computed({
  get: () => tableState.q,
  set: (v: string) => {
    tableState.q = v
  },
})
const isMallSearchActive = computed(() => mallSearch.value.trim().length > 0)

watch(
  () => tableState.filters.bundleType,
  () => {
    tableState.page = 1
  },
)

const mallSkusQ = useQuery({
  queryKey: ['commerce', 'storefront', 'mall-skus', mallBundleFilter, mallPage, mallPageSize],
  enabled: () => canManageMall.value && !isMallSearchActive.value,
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

const mallSearchScanQ = useQuery({
  queryKey: ['commerce', 'storefront', 'mall-skus-scan', mallBundleFilter],
  enabled: () => canManageMall.value && isMallSearchActive.value,
  placeholderData: keepPreviousData,
  queryFn: async ({ signal }) => {
    const items: StorefrontMallSKU[] = []
    let serverTotal = 0
    for (let page = 1; page <= MALL_SEARCH_MAX_SCAN_PAGES; page += 1) {
      const res = await api.listAdminMallSKUs(
        {
          bundleType: mallBundleFilter.value,
          page,
          pageSize: MALL_SEARCH_SCAN_PAGE_SIZE,
        },
        signal,
      )
      items.push(...res.items)
      serverTotal = res.total
      if (!res.hasMore || items.length >= res.total) break
    }
    return { items, serverTotal }
  },
})

const activeMallQuery = computed(() => (isMallSearchActive.value ? mallSearchScanQ : mallSkusQ))

const mallItems = computed<readonly StorefrontMallSKU[]>(() => mallSkusQ.data.value?.items ?? [])
const allMatchedMallItems = computed<readonly StorefrontMallSKU[]>(() => {
  const q = mallSearch.value.trim().toLowerCase()
  const pool = isMallSearchActive.value ? (mallSearchScanQ.data.value?.items ?? []) : mallItems.value
  if (!q) return pool
  return pool.filter(
    sku =>
      sku.skuId.toLowerCase().includes(q) ||
      sku.title.toLowerCase().includes(q) ||
      sku.description.toLowerCase().includes(q) ||
      sku.decorationItemIds.some(id => id.toLowerCase().includes(q)),
  )
})

const filteredMallItems = computed<readonly StorefrontMallSKU[]>(() => {
  if (!isMallSearchActive.value) return mallItems.value
  const start = (mallPage.value - 1) * mallPageSize.value
  return allMatchedMallItems.value.slice(start, start + mallPageSize.value)
})

const mallTablePageMeta = computed(() => {
  if (isMallSearchActive.value) {
    if (!mallSearchScanQ.data.value) return null
    const total = allMatchedMallItems.value.length
    return {
      page: mallPage.value,
      pageSize: mallPageSize.value,
      total,
      hasMore: mallPage.value * mallPageSize.value < total,
    }
  }
  return mallSkusQ.data.value
    ? {
      page: mallSkusQ.data.value.page,
      pageSize: mallSkusQ.data.value.pageSize,
      total: mallSkusQ.data.value.total,
      hasMore: mallSkusQ.data.value.hasMore,
    }
    : null
})

const mallTotalCount = computed(() =>
  isMallSearchActive.value
    ? (mallSearchScanQ.data.value?.serverTotal ?? mallSkusQ.data.value?.total ?? 0)
    : (mallSkusQ.data.value?.total ?? mallItems.value.length),
)
const coBrandedSkuCount = computed(
  () => filteredMallItems.value.filter(s => s.coBrandSplitBps > 0 && Boolean(s.coBrandCreatorAccountId)).length,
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
  priceMajor: '6.00',
  vipPriceMajor: '0.00',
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

const parsedMallPriceCents = computed(() => parseMajorAmountToCents(mallForm.priceMajor))
const parsedMallVipPriceCents = computed(() =>
  mallForm.vipPriceMajor.trim() === ''
    ? 0
    : parseMajorAmountToCents(mallForm.vipPriceMajor, { allowZero: true }),
)

const mallPriceError = computed(() => {
  if (!mallForm.priceMajor.trim()) return undefined
  return parsedMallPriceCents.value === null ? t('commerce.common.invalidMajorAmount') : undefined
})

const mallVipPriceError = computed(() => {
  if (!mallForm.vipPriceMajor.trim()) return undefined
  return parsedMallVipPriceCents.value === null ? t('commerce.common.invalidMajorAmount') : undefined
})

const mallPricePreview = computed(() => {
  const cents = parsedMallPriceCents.value
  return cents !== null && cents > 0
    ? formatMoneyCents(cents, mallForm.currency || 'CNY')
    : '—'
})

const mallVipPricePreview = computed(() => {
  const cents = parsedMallVipPriceCents.value
  if (cents === null || cents <= 0) return t('commerce.storefront.mall.noVipOverride')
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
  mallForm.priceMajor = '6.00'
  mallForm.vipPriceMajor = '0.00'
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
  mallForm.priceMajor = formatCentsToMajorInput(sku.priceCents)
  mallForm.vipPriceMajor = formatCentsToMajorInput(sku.vipPriceCents)
  mallForm.currency = sku.currency
  mallForm.stockLimit = String(sku.stockLimit)
  mallForm.coBrandCreatorAccountId = sku.coBrandCreatorAccountId ?? ''
  mallForm.coBrandSplitBps = String(sku.coBrandSplitBps)
  mallForm.active = sku.active
  mallDialogOpen.value = true
}

const mallFormValid = computed(() => {
  const title = mallForm.title.trim()
  const price = parsedMallPriceCents.value
  const vipPrice = parsedMallVipPriceCents.value
  const days = Number.parseInt(mallForm.grantDurationDays || '0', 10)
  const stock = Number.parseInt(mallForm.stockLimit || '0', 10)
  const bps = Number.parseInt(mallForm.coBrandSplitBps || '0', 10)
  const currency = mallForm.currency.trim()
  return (
    title.length > 0 &&
    parsedDecorationIds.value.length > 0 &&
    price !== null &&
    price >= 1 &&
    vipPrice !== null &&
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
  const priceCents = parsedMallPriceCents.value
  const vipPriceCents = parsedMallVipPriceCents.value
  if (priceCents === null || vipPriceCents === null) return
  mallSaving.value = true
  try {
    const common = {
      title: mallForm.title.trim(),
      description: mallForm.description.trim(),
      coverKey: mallForm.coverKey.trim(),
      bundleType: mallForm.bundleType,
      decorationItemIds: parsedDecorationIds.value,
      grantDurationDays: Number.parseInt(mallForm.grantDurationDays || '0', 10),
      priceCents,
      vipPriceCents,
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
    await Promise.all([mallSkusQ.refetch(), mallSearchScanQ.refetch()])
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
    await Promise.all([mallSkusQ.refetch(), mallSearchScanQ.refetch()])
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
    await Promise.all([mallSkusQ.refetch(), mallSearchScanQ.refetch()])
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
].filter(tab => (tab.id === 'vip' ? canManageVip.value : canManageMall.value)))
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

    <DkGrid cols="auto" min-item-width="210px" gap="md">
      <DkStatCard
        :label="t('commerce.storefront.kpiActiveVip')"
        v-if="canManageVip"
        :value="vipPlansQ.isSuccess.value ? formatNumber(activeVipCount) : '—'"
        :hint="t('commerce.storefront.kpiTotalHint', { count: vipPlans.length })"
        icon="award"
        tone="primary"
        :loading="vipPlansQ.isPending.value && !vipPlansQ.isFetched.value"
        :refreshing="vipPlansQ.isFetching.value && vipPlansQ.isFetched.value"
      />
      <DkStatCard
        :label="t('commerce.storefront.kpiTotalVip')"
        v-if="canManageVip"
        :value="vipPlansQ.isSuccess.value ? formatNumber(vipPlans.length) : '—'"
        icon="layers"
        :loading="vipPlansQ.isPending.value && !vipPlansQ.isFetched.value"
        :refreshing="vipPlansQ.isFetching.value && vipPlansQ.isFetched.value"
      />
      <DkStatCard
        :label="t('commerce.storefront.kpiMallSkus')"
        v-if="canManageMall"
        :value="activeMallQuery.isSuccess.value ? formatNumber(mallTotalCount) : '—'"
        icon="shopping-bag"
        tone="success"
        :loading="activeMallQuery.isPending.value && !activeMallQuery.isFetched.value"
        :refreshing="activeMallQuery.isFetching.value && activeMallQuery.isFetched.value"
      />
      <DkStatCard
        :label="t('commerce.storefront.kpiCoBrandSkus')"
        v-if="canManageMall"
        :value="activeMallQuery.isSuccess.value ? formatNumber(coBrandedSkuCount) : '—'"
        :hint="t('commerce.storefront.kpiPageScopeHint')"
        icon="sparkles"
        :loading="activeMallQuery.isPending.value && !activeMallQuery.isFetched.value"
        :refreshing="activeMallQuery.isFetching.value && activeMallQuery.isFetched.value"
      />
    </DkGrid>

    <DkTabs
      :model-value="activeTab"
      :items="tabs"
      :label="t('commerce.storefront.title')"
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
            <DkText as="code" variant="mono">{{ row.planId }}</DkText>
          </template>

          <template #cell-name="{ row }">
            <DkText as="strong" variant="body-strong" truncate>{{ row.name }}</DkText>
          </template>

          <template #cell-billingMonths="{ row }">
            <DkText tabular>
              {{ t('commerce.storefront.vip.monthsValue', { months: row.billingMonths }) }}
            </DkText>
          </template>

          <template #cell-priceCents="{ row }">
            <DkText as="strong" variant="body-strong" tabular>
              {{ formatMoneyCents(row.priceCents, row.currency) }}
            </DkText>
          </template>

          <template #cell-perks="{ row }">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkBadge tone="info" size="sm" icon="coins">
                {{ t('commerce.storefront.vip.coinsPerk', { coins: formatNumber(row.monthlyCoins) }) }}
              </DkBadge>
              <DkBadge v-if="row.monthlyCouponCents > 0" tone="primary" size="sm">
                {{ formatMoneyCents(row.monthlyCouponCents, row.currency) }}
              </DkBadge>
            </DkStack>
          </template>

          <template #cell-active="{ row }">
            <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
              {{ row.active ? t('commerce.common.active') : t('commerce.common.inactive') }}
            </DkBadge>
          </template>

          <template #cell-updatedAt="{ row }">
            <DkText variant="caption" tone="muted" tabular>{{ formatDateTime(row.updatedAt) }}</DkText>
          </template>

          <template #cell-actions="{ row }">
            <DkStack v-if="canManageVip" direction="row" align="center" justify="end" gap="xs">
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
            </DkStack>
          </template>
        </DkDataTable>
      </template>

      <!-- TAB 2: Mall Decorations SKUs -->
      <template v-else-if="canManageMall">
        <DkDataTable
          :rows="filteredMallItems"
          :columns="mallColumns"
          row-key="skuId"
          :loading="activeMallQuery.isFetching.value"
          :stale="activeMallQuery.isPlaceholderData.value"
          :failed="activeMallQuery.isError.value"
          @retry="activeMallQuery.refetch()"
          :page="mallPage"
          :page-size="mallPageSize"
          :page-meta="mallTablePageMeta"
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
              :loading="activeMallQuery.isFetching.value"
              :reset-label="t('commerce.common.reset')"
              :refresh-label="t('commerce.common.refresh')"
              @reset="() => { mallSearch = ''; mallBundleFilter = ''; mallPage = 1 }"
              @refresh="activeMallQuery.refetch()"
            >
              <DkSelect
                :model-value="mallBundleFilter"
                :options="bundleFilterOptions"
                @update:model-value="v => { mallBundleFilter = v as MallBundleType | ''; mallPage = 1 }"
              />
            </DkFilterBar>
          </template>
          <template #cell-skuId="{ row }">
            <DkText as="code" variant="mono">{{ row.skuId }}</DkText>
          </template>

          <template #cell-title="{ row }">
            <DkCellMeta :primary="row.title" :secondary="row.description" />
          </template>

          <template #cell-bundleType="{ row }">
            <DkBadge tone="primary" size="sm">
              {{ t(`commerce.storefront.mall.bundle_${row.bundleType}`) }}
            </DkBadge>
          </template>

          <template #cell-items="{ row }">
            <DkStack gap="xs">
              <DkText tabular>
                {{ t('commerce.storefront.mall.itemsCount', { count: row.decorationItemIds.length }) }}
              </DkText>
              <DkText variant="caption" tone="muted">
                {{
                  row.grantDurationDays > 0
                    ? t('commerce.storefront.mall.durationDays', { days: row.grantDurationDays })
                    : t('commerce.storefront.mall.permanent')
                }}
              </DkText>
            </DkStack>
          </template>

          <template #cell-pricing="{ row }">
            <DkStack align="end" gap="xs">
              <DkText as="strong" variant="body-strong" tabular>
                {{ formatMoneyCents(row.priceCents, row.currency) }}
              </DkText>
              <DkText v-if="row.vipPriceCents > 0" variant="caption" tone="muted" tabular>
                VIP {{ formatMoneyCents(row.vipPriceCents, row.currency) }}
              </DkText>
            </DkStack>
          </template>

          <template #cell-stock="{ row }">
            <DkStack direction="row" align="center" gap="xs" wrap>
              <DkText v-if="row.stockLimit === 0" variant="caption" tone="muted">
                {{ t('commerce.storefront.mall.unlimitedStock', { sold: formatNumber(row.stockSold) }) }}
              </DkText>
              <DkText v-else tabular>
                {{ formatNumber(row.stockSold) }} / {{ formatNumber(row.stockLimit) }}
              </DkText>
              <DkBadge v-if="row.soldOut" tone="danger" size="sm">
                {{ t('commerce.storefront.mall.soldOut') }}
              </DkBadge>
            </DkStack>
          </template>

          <template #cell-coBrand="{ row }">
            <DkBadge v-if="row.coBrandSplitBps > 0" tone="info" size="sm">
              {{ formatBpsPercent(row.coBrandSplitBps) }}
            </DkBadge>
            <DkText v-else variant="caption" tone="muted">—</DkText>
          </template>

          <template #cell-active="{ row }">
            <DkBadge :tone="row.active ? 'success' : 'neutral'" size="sm">
              {{ row.active ? t('commerce.common.active') : t('commerce.common.inactive') }}
            </DkBadge>
          </template>

          <template #cell-actions="{ row }">
            <DkStack v-if="canManageMall" direction="row" align="center" justify="end" gap="xs">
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
            </DkStack>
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
      <DkStack gap="md">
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
        <DkGrid :cols="2" gap="md">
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
        </DkGrid>
        <DkField
          v-model="vipForm.priceMajor"
          :label="t('commerce.storefront.vip.fieldPriceCents')"
          placeholder="19.00"
          :error="vipPriceError"
          :supporting-text="t('commerce.common.formattedPreview', { value: vipPreviewPrice })"
          :required="true"
        />
        <DkGrid :cols="2" gap="md">
          <DkField
            v-model="vipForm.monthlyCoins"
            type="number"
            :label="t('commerce.storefront.vip.fieldMonthlyCoins')"
          />
          <DkField
            v-model="vipForm.monthlyCouponMajor"
            :label="t('commerce.storefront.vip.fieldMonthlyCouponCents')"
            placeholder="0.00"
            :error="vipCouponError"
          />
        </DkGrid>
        <DkSwitch v-model="vipForm.active" :label="t('commerce.common.active')" />
      </DkStack>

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
      <DkStack gap="md">
        <DkGrid :cols="2" gap="md">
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
        </DkGrid>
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
        <DkStack v-if="parsedDecorationIds.length > 0" direction="row" align="center" gap="xs" wrap>
          <DkBadge v-for="itemId in parsedDecorationIds" :key="itemId" tone="neutral" size="sm">
            {{ itemId }}
          </DkBadge>
        </DkStack>

        <DkGrid :cols="3" gap="md">
          <DkField
            v-model="mallForm.priceMajor"
            :label="t('commerce.storefront.mall.fieldPriceCents')"
            placeholder="6.00"
            :error="mallPriceError"
            :supporting-text="mallPricePreview"
            :required="true"
          />
          <DkField
            v-model="mallForm.vipPriceMajor"
            :label="t('commerce.storefront.mall.fieldVipPriceCents')"
            placeholder="0.00"
            :error="mallVipPriceError"
            :supporting-text="mallVipPricePreview"
          />
          <DkField
            v-model="mallForm.currency"
            :label="t('commerce.common.currency')"
            placeholder="CNY"
            :maxlength="3"
            :required="true"
          />
        </DkGrid>

        <DkGrid :cols="2" gap="md">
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
        </DkGrid>

        <DkGrid :cols="2" gap="md">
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
        </DkGrid>

        <DkSwitch v-model="mallForm.active" :label="t('commerce.common.active')" />
      </DkStack>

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
