import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import type { DokiDokiClient, RequestOptions } from '~/sdk'
import { SUPPORTED_LOCALES } from '~/sdk'
import { describe, expect, it } from 'vitest'
import { createCommerceApi, HighSecCancelledError } from '../api/commerceApi.ts'
import {
  COMMERCE_ADMIN_ROUTES,
  formatBpsPercent,
  formatCentsToMajorInput,
  formatMoneyCents,
  generateCreditIdempotencyKey,
  getPreviousMonthPeriodKey,
  isValidPeriodKey,
  parseMajorAmountToCents,
} from '../types/commerce.ts'
import manifest from '../extension.manifest.ts'

const testDir = path.dirname(fileURLToPath(import.meta.url))
const domainRoot = path.resolve(testDir, '..')

interface RecordedCall {
  kind: 'request' | 'requestData' | 'requestList'
  method: string
  path: string
  query?: Record<string, unknown>
  body?: unknown
  highSec: boolean
}

function createMockClient() {
  const calls: RecordedCall[] = []

  const client: DokiDokiClient = {
    async request<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'request',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
        highSec: Boolean(options.highSec),
      })
      return { data: undefined as T }
    },
    async requestData<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'requestData',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
        highSec: Boolean(options.highSec),
      })
      return {} as T
    },
    async requestList<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'requestList',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
        highSec: Boolean(options.highSec),
      })
      return {
        items: [] as T[],
        page: 1,
        pageSize: 20,
        total: 0,
        hasMore: false,
      }
    },
    async requestRaw<T>() {
      return {} as T
    },
    async downloadVerifiedStream() {
      throw new Error('not used')
    },
  }

  return { client, calls }
}

function normalizeRoute(call: RecordedCall): string {
  return `${call.method} ${call.path}`
    .replace('/vip/plans/vip-annual', '/vip/plans/{planId}')
    .replace(/\/vip\/subscriptions\/1001(?=\/|$)/, '/vip/subscriptions/{uid}')
    .replace('/mall/decorations/sku-sakura', '/mall/decorations/{skuId}')
    .replace('/paid-offerings/off-1/', '/paid-offerings/{offeringId}/')
    .replace('/showcase/products/prod-1/', '/showcase/products/{productId}/')
    .replace('/promotions/campaigns/camp-1/', '/promotions/campaigns/{campaignId}/')
    .replace('/brand-deals/briefs/brief-1/', '/brand-deals/briefs/{briefId}/')
    .replace(/\/brand-deals\/deal-1(?=\/|$)/, '/brand-deals/{dealId}')
    .replace('/commerce/orders/ord-1/', '/commerce/orders/{orderId}/')
    .replace(/\/commerce\/wallets\/1001(?=\/|$)/, '/commerce/wallets/{uid}')
    .replace('/incentives/runs/run-1/', '/incentives/runs/{runId}/')
}

function flattenKeys(
  obj: Record<string, unknown>,
  prefix = '',
  out: Record<string, string> = {},
): Record<string, string> {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') {
      out[key] = v
    } else if (v && typeof v === 'object' && !Array.isArray(v)) {
      flattenKeys(v as Record<string, unknown>, key, out)
    }
  }
  return out
}

function extractPlaceholders(str: string): string[] {
  const found = new Set<string>()
  for (const m of str.matchAll(/\{([a-zA-Z0-9_]+)\}/g)) {
    if (m[1]) found.add(m[1])
  }
  return [...found].toSorted()
}

describe('@dokidoki/domain-commerce manifest, nav & commands', () => {
  it('declares console host, id, and storefront/settlement capabilities', () => {
    expect(manifest.id).toBe('domain.commerce')
    expect(manifest.hosts).toEqual(['console'])
    expect(manifest.providesCapabilities).toEqual([
      'commerce.storefront@1',
      'commerce.settlement@1',
    ])
  })

  it('registers all 3 commerce nav items and commands with High-Sec flags on /commerce/settlement', async () => {
    const navs = (await manifest.contributions?.nav?.()) ?? []
    const cmds = (await manifest.contributions?.commands?.()) ?? []

    expect(navs.map(n => n.to)).toEqual([
      '/commerce/storefront',
      '/commerce/promotions',
      '/commerce/settlement',
    ])
    expect(navs.every(n => n.group === 'operations')).toBe(true)

    const highSecNavs = navs.filter(n => n.permissions?.requiresHighSec).map(n => n.to)
    expect(highSecNavs).toEqual(['/commerce/settlement'])

    expect(cmds).toHaveLength(3)
    expect(cmds.map(c => c.to)).toEqual(navs.map(n => n.to))
    const highSecCmds = cmds.filter(c => c.permissions?.requiresHighSec).map(c => c.to)
    expect(highSecCmds).toEqual(['/commerce/settlement'])
  })
})

describe('@dokidoki/domain-commerce 34-route admin API & High-Sec coverage', () => {
  it('wires all 34 backend admin endpoints with exact HTTP methods, paths, and High-Sec enforcement', async () => {
    expect(COMMERCE_ADMIN_ROUTES).toHaveLength(34)

    const uniqueSignatures = new Set(COMMERCE_ADMIN_ROUTES.map(r => `${r.method} ${r.path}`))
    expect(uniqueSignatures.size).toBe(34)

    let highSecPrompts = 0
    const { client, calls } = createMockClient()
    const api = createCommerceApi(client, async () => {
      highSecPrompts += 1
      return true
    })

    // 1. Storefront VIP Plans & CS (5 standard + 1 High-Sec grant)
    await api.listAdminVIPPlans()
    await api.createAdminVIPPlan({
      planId: 'vip-annual',
      name: 'Annual VIP',
      billingMonths: 12,
      priceCents: 16800,
      currency: 'CNY',
      monthlyCoins: 50,
      monthlyCouponCents: 500,
      active: true,
    })
    await api.updateAdminVIPPlan('vip-annual', { priceCents: 15800, active: true })
    await api.deleteAdminVIPPlan('vip-annual')
    await api.getAdminUserVIP(1001)

    // 2. Storefront Mall SKUs, Paid Offerings & Creator Showcase (8 standard)
    await api.listAdminMallSKUs({ bundleType: 'set', page: 1, pageSize: 20 })
    await api.createAdminMallSKU({
      skuId: 'sku-sakura',
      title: 'Sakura Bundle',
      bundleType: 'set',
      decorationItemIds: ['sakura_frame', 'sakura_bg'],
      priceCents: 2900,
      vipPriceCents: 2300,
      currency: 'CNY',
      stockLimit: 500,
      coBrandCreatorAccountId: 'acct-creator-1',
      coBrandSplitBps: 2000,
      active: true,
    })
    await api.updateAdminMallSKU('sku-sakura', { stockLimit: 1000, active: true })
    await api.deleteAdminMallSKU('sku-sakura')
    await api.listAdminPaidOfferings({ page: 1, pageSize: 20 })
    await api.takedownAdminPaidOffering('off-1', { reason: 'Policy violation' })
    await api.listAdminShowcaseProducts({ page: 1, pageSize: 20 })
    await api.takedownAdminShowcaseProduct('prod-1', { reason: 'Policy violation' })

    // 3. Promotions Campaigns, Brand Briefs & Brand Deals Inspection (8 standard)
    await api.listAdminCampaigns({ status: 'pending_review', advertiserUid: 1001, page: 1, pageSize: 20 })
    await api.approveAdminCampaign('camp-1')
    await api.rejectAdminCampaign('camp-1', { reason: 'Creative policy mismatch' })
    await api.pauseAdminCampaign('camp-1', { reason: 'Emergency compliance pause' })
    await api.listAdminBrandDeals({ status: 'disputed', page: 1, pageSize: 20 })
    await api.listAdminBrandBriefs({ status: 'open', page: 1, pageSize: 20 })
    await api.takedownAdminBrandBrief('brief-1', { reason: 'Violates brief rules' })
    await api.inspectBrandDeal('deal-1')

    // 4a. Monetization read-only inspection routes (4 standard)
    await api.getAdminUserWallet(1001)
    await api.listAdminLedger({ uid: 1001, page: 1, pageSize: 20 })
    await api.listAdminOrders({ status: 'settled', page: 1, pageSize: 20 })
    await api.listIncentiveRunStatements('run-1', { page: 1, pageSize: 20 })

    // Standard routes must NOT trigger High-Sec elevation
    expect(highSecPrompts).toBe(0)
    expect(calls.every(c => !c.highSec)).toBe(true)

    // High-Sec routes (9 total)
    await api.grantAdminUserVIP(1001, { action: 'grant', days: 30, reason: 'CS comp' })
    await api.resolveAdminBrandDeal('deal-1', { action: 'release', note: 'Deliverable verified' })
    await api.listRefundDisputes({ page: 1, pageSize: 20 })
    await api.resolveRefundDispute('ord-1', { action: 'complete_refund', reason: 'Verified chargeback' })
    await api.creditUserWallet(1001, {
      amountCents: 5000,
      currency: 'CNY',
      reason: 'Support ticket #4201 compensation',
      idempotencyKey: 'admin-credit-test-1',
    })
    await api.debitUserWallet(1001, {
      amountCents: 1000,
      currency: 'CNY',
      referenceOrderId: 'ord-1',
      reason: 'Duplicate credit reversal',
      idempotencyKey: 'admin-debit-test-1',
    })
    await api.ingestIncentiveTelemetry({
      periodKey: '2026-11',
      mode: 'replace',
      items: [
        {
          workKind: 'video',
          workId: 'vid-1',
          creatorUid: 1001,
          effectiveCompletionSeconds: 3600,
          weightedInteractions: 140,
        },
      ],
    })
    await api.listIncentiveRuns({ page: 1, pageSize: 20 })
    await api.triggerIncentiveRun({ periodKey: '2026-11' })

    expect(calls).toHaveLength(34)
    expect(calls.map(normalizeRoute).toSorted()).toEqual(
      COMMERCE_ADMIN_ROUTES.map(r => `${r.method} ${r.path}`).toSorted(),
    )

    // Verify all 9 RequireBearerOnly routes triggered ensureHighSec() and sent { highSec: true }
    expect(highSecPrompts).toBe(9)
    const highSecCalls = calls.filter(c => c.highSec).map(normalizeRoute).toSorted()
    expect(highSecCalls).toEqual([
      'GET /api/v1/admin/commerce/refund-disputes',
      'GET /api/v1/admin/monetization/incentives/runs',
      'POST /api/v1/admin/brand-deals/{dealId}/resolve',
      'POST /api/v1/admin/commerce/orders/{orderId}/resolve-refund-dispute',
      'POST /api/v1/admin/commerce/wallets/{uid}/credit',
      'POST /api/v1/admin/commerce/wallets/{uid}/debit',
      'POST /api/v1/admin/monetization/incentives/runs',
      'POST /api/v1/admin/monetization/incentives/telemetry',
      'POST /api/v1/admin/vip/subscriptions/{uid}/grant',
    ])

    // Explicitly assert all 4 primary financial High-Sec routes are covered
    for (const requiredFinancialRoute of [
      'POST /api/v1/admin/commerce/wallets/{uid}/credit',
      'POST /api/v1/admin/monetization/incentives/telemetry',
      'GET /api/v1/admin/monetization/incentives/runs',
      'POST /api/v1/admin/monetization/incentives/runs',
    ]) {
      expect(highSecCalls).toContain(requiredFinancialRoute)
    }

    // Verify all 3 page files exist on disk
    const pages = new Set(COMMERCE_ADMIN_ROUTES.map(r => r.page))
    for (const pagePath of pages) {
      const filePath = path.join(domainRoot, 'pages', `${pagePath.slice(1)}.vue`)
      expect(fs.existsSync(filePath), `Missing page file for ${pagePath}`).toBe(true)
    }
  })

  it('aborts High-Sec requests with HighSecCancelledError when operator cancels elevation', async () => {
    const { client, calls } = createMockClient()
    const api = createCommerceApi(client, async () => false)

    await expect(
      api.creditUserWallet(1001, {
        amountCents: 100,
        currency: 'CNY',
        reason: 'test',
        idempotencyKey: 'key-1',
      }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)

    await expect(
      api.ingestIncentiveTelemetry({
        periodKey: '2026-11',
        items: [],
      }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)

    await expect(api.listIncentiveRuns()).rejects.toBeInstanceOf(HighSecCancelledError)
    await expect(api.triggerIncentiveRun({ periodKey: '2026-11' })).rejects.toBeInstanceOf(
      HighSecCancelledError,
    )
    await expect(api.listRefundDisputes()).rejects.toBeInstanceOf(HighSecCancelledError)
    await expect(
      api.resolveRefundDispute('ord-1', { action: 'dismiss' }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)
    await expect(
      api.resolveAdminBrandDeal('deal-1', { action: 'release' }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)
    await expect(
      api.debitUserWallet(1001, {
        amountCents: 100,
        currency: 'CNY',
        referenceOrderId: 'ord-1',
        reason: 'reversal',
        idempotencyKey: 'debit-1',
      }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)
    await expect(
      api.grantAdminUserVIP(1001, { action: 'grant', days: 30 }),
    ).rejects.toBeInstanceOf(HighSecCancelledError)

    expect(calls).toHaveLength(0)
  })
})

describe('@dokidoki/domain-commerce UI hygiene, helpers & 5-locale i18n parity', () => {
  it('formats currency minor units, basis points, period keys, and idempotency keys accurately', () => {
    expect(formatMoneyCents(1990, 'cny')).toContain('CNY')
    expect(formatMoneyCents(1990, 'cny')).toContain('19.90')
    expect(formatMoneyCents(null)).toBe('—')
    expect(formatBpsPercent(2000)).toBe('20%')
    expect(formatBpsPercent(1250)).toBe('12.50%')
    expect(isValidPeriodKey('2026-11')).toBe(true)
    expect(isValidPeriodKey('2026-13')).toBe(false)
    expect(isValidPeriodKey('2026-00')).toBe(false)
    expect(getPreviousMonthPeriodKey(new Date('2026-01-15T00:00:00Z'))).toBe('2025-12')
    expect(generateCreditIdempotencyKey().startsWith('admin-credit-')).toBe(true)

    expect(parseMajorAmountToCents('19.90')).toBe(1990)
    expect(parseMajorAmountToCents('19.9')).toBe(1990)
    expect(parseMajorAmountToCents('19')).toBe(1900)
    expect(parseMajorAmountToCents('1,234.56')).toBe(123456)
    expect(parseMajorAmountToCents('0')).toBeNull()
    expect(parseMajorAmountToCents('0', { allowZero: true })).toBe(0)
    expect(parseMajorAmountToCents('19.999')).toBeNull()
    expect(parseMajorAmountToCents('-5.00')).toBeNull()
    expect(formatCentsToMajorInput(1990)).toBe('19.90')
    expect(formatCentsToMajorInput(0)).toBe('0.00')
  })

  it('supports brand-deal lookup preview without triggering premature High-Sec elevation', async () => {
    let highSecPrompts = 0
    const { client, calls } = createMockClient()
    const api = createCommerceApi(client, async () => {
      highSecPrompts += 1
      return true
    })

    await api.inspectBrandDeal('deal_019abc')
    expect(highSecPrompts).toBe(0)
    expect(calls).toHaveLength(1)
    expect(calls[0]?.method).toBe('GET')
    expect(calls[0]?.path).toBe('/api/v1/admin/brand-deals/deal_019abc')
    expect(calls[0]?.highSec).toBe(false)
  })

  it('enforces danger-dialog keyword CREDIT and borderless aesthetic across pages', () => {
    const settlementSrc = fs.readFileSync(
      path.join(domainRoot, 'pages', 'commerce', 'settlement.vue'),
      'utf8',
    )
    expect(settlementSrc).toContain('confirm-keyword="CREDIT"')
    expect(settlementSrc).toContain('DkConfirmDangerDialog')

    for (const rel of ['storefront.vue', 'promotions.vue', 'settlement.vue']) {
      const src = fs.readFileSync(path.join(domainRoot, 'pages', 'commerce', rel), 'utf8')
      expect(src).not.toMatch(/<hr[\s/>]/i)
      expect(src).not.toMatch(/1px\s+solid/i)
    }
  })

  it('maintains 100% key and placeholder parity across all 5 locales and covers all referenced keys', () => {
    const enMap = flattenKeys(
      JSON.parse(fs.readFileSync(path.join(domainRoot, 'locales', 'en.json'), 'utf8')) as Record<
        string,
        unknown
      >,
    )
    const enKeys = Object.keys(enMap).toSorted()
    expect(enKeys.length).toBeGreaterThan(200)
    expect(enKeys.every(k => k.startsWith('commerce.'))).toBe(true)

    for (const locale of SUPPORTED_LOCALES) {
      const locMap = flattenKeys(
        JSON.parse(
          fs.readFileSync(path.join(domainRoot, 'locales', `${locale}.json`), 'utf8'),
        ) as Record<string, unknown>,
      )
      expect(Object.keys(locMap).toSorted()).toEqual(enKeys)
      for (const key of enKeys) {
        expect(extractPlaceholders(locMap[key]!), `${locale}:${key}`).toEqual(
          extractPlaceholders(enMap[key]!),
        )
      }
    }

    const missingKeys: string[] = []
    const scanDirs = ['pages', 'components', 'composables', 'api', 'types', 'utils', 'contributions'].map(d => path.join(domainRoot, d)).filter(d => fs.existsSync(d))
    const walk = (dir: string): string[] => {
      const out: string[] = []
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) out.push(...walk(full))
        else if (entry.name.endsWith('.vue') || entry.name.endsWith('.ts')) out.push(full)
      }
      return out
    }

    for (const dir of scanDirs) {
      for (const file of walk(dir)) {
        const src = fs.readFileSync(file, 'utf8')
        for (const match of src.matchAll(
          /(?:t\(\s*|labelKey:\s*|titleKey:\s*|subtitleKey:\s*)'(commerce\.[a-zA-Z0-9._-]+)'/g,
        )) {
          const key = match[1]
          if (key && !(key in enMap)) {
            missingKeys.push(`${path.relative(domainRoot, file)}: ${key}`)
          }
        }
      }
    }
    expect(missingKeys).toEqual([])
  })
})
