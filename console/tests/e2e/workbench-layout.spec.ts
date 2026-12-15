import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('patrol panels share a baseline and keep tools within their card', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/video/patrol')
  const panels = page.locator('.dk-patrol-grid > section')
  await expect(panels).toHaveCount(2)
  const bounds = await panels.evaluateAll(nodes => nodes.map(node => {
    const rect = node.getBoundingClientRect()
    return { bottom: rect.bottom, top: rect.top }
  }))
  expect(Math.abs(bounds[0]!.top - bounds[1]!.top)).toBeLessThanOrEqual(1)
  expect(Math.abs(bounds[0]!.bottom - bounds[1]!.bottom)).toBeLessThanOrEqual(1)
  for (const width of [1100, 768, 390]) {
    await page.setViewportSize({ width, height: 800 })
    const overflow = await panels.evaluateAll(nodes => nodes.map(node => node.scrollWidth - node.clientWidth))
    expect(Math.max(...overflow)).toBeLessThanOrEqual(1)
  }
})

test('probe statuses keep their service names and endpoints', async ({ page }) => {
  await mockConsole(page, 'authenticated')
  await page.goto('/')
  const probes = page.locator('.dk-probe-rows')
  for (const label of ['Liveness Probe (/healthz)', 'Readiness Probe (/readyz)', 'Console BFF Proxy']) {
    await expect(probes.getByText(label, { exact: true })).toBeVisible()
  }
})
