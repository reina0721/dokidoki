import { expect, test } from '@playwright/test'

test.describe('DokiDoki Community Stage, Optical Purity & Tactile Physics', () => {
  test('serves independent /_web/healthz probe with 200 OK', async ({ request }) => {
    const res = await request.get('/_web/healthz')
    expect(res.status()).toBe(200)
    const body = await res.json()
    expect(body).toMatchObject({ status: 'ok', service: 'frontend-web' })
  })

  test('renders pure #ffffff light canvas, vivid untouched #f06e8e Sakura Pink, and zero outer block borders', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/')

    const opticalAudit = await page.evaluate(() => {
      const root = document.documentElement
      const rootStyle = getComputedStyle(root)
      const bodyStyle = getComputedStyle(document.body)

      const checkBorderZero = (el: Element | null) => {
        if (!el) return 'missing'
        return getComputedStyle(el).borderTopWidth
      }

      const dock = document.querySelector('[data-testid="shell-desktop-dock"]')
      const topbar = document.querySelector('[data-testid="shell-topbar"]')
      const field = document.querySelector('.dkf-field')
      const tabItem = document.querySelector('.dkf-tab-item')
      const card = document.querySelector('.dkf-thumb-card')
      const loginBtn = document.querySelector('[data-testid="shell-login-btn"]')
      const dockStyle = dock ? getComputedStyle(dock) : null

      return {
        theme: root.dataset.theme,
        seed: root.dataset.seed,
        accentToken: rootStyle.getPropertyValue('--dkf-accent').trim().toLowerCase(),
        bodyBg: bodyStyle.backgroundColor,
        borders: {
          dock: checkBorderZero(dock),
          topbar: checkBorderZero(topbar),
          field: checkBorderZero(field),
          tabItem: checkBorderZero(tabItem),
          card: checkBorderZero(card),
          loginBtn: checkBorderZero(loginBtn),
        },
        dockBackdrop:
          dockStyle?.backdropFilter ||
          (dockStyle as (CSSStyleDeclaration & { webkitBackdropFilter?: string }) | null)?.webkitBackdropFilter ||
          '',
        dockTransition: dockStyle?.transitionProperty ?? '',
      }
    })

    expect(opticalAudit.theme).toBe('light')
    expect(opticalAudit.seed).toBe('#f06e8e')
    expect(opticalAudit.accentToken).toBe('#f06e8e')
    expect(opticalAudit.bodyBg).toBe('rgb(255, 255, 255)')
    expect(opticalAudit.borders).toEqual({
      dock: '0px',
      topbar: '0px',
      field: '0px',
      tabItem: '0px',
      card: '0px',
      loginBtn: '0px',
    })
    expect(opticalAudit.dockBackdrop).toContain('blur(')
    expect(opticalAudit.dockTransition).not.toContain('border-radius')
  })

  test('switches palettes and custom 2D ColorPicker without tinting the pure white light canvas or using native color inputs', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/')

    await page.getByTestId('open-appearance-btn').click()
    await expect(page.getByTestId('appearance-modal-body')).toBeVisible()

    // Switch to Chino Blue and verify canvas remains 100% pure white (zero blue soup)
    await page.getByTestId('palette-card-blue').click()
    const blueAudit = await page.evaluate(() => ({
      seed: document.documentElement.dataset.seed,
      bodyBg: getComputedStyle(document.body).backgroundColor,
    }))
    expect(blueAudit.seed).toBe('#4581e1')
    expect(blueAudit.bodyBg).toBe('rgb(255, 255, 255)')

    // Open custom 2D ColorPicker popover and verify zero native <input type="color">
    await page.getByTestId('palette-card-custom').click()
    await expect(page.getByTestId('dkf-color-picker')).toBeVisible()
    await expect(page.locator('input[type="color"]')).toHaveCount(0)

    const plane = page.getByTestId('color-picker-plane')
    const box = await plane.boundingBox()
    expect(box).not.toBeNull()
    if (box) {
      await page.mouse.click(box.x + box.width * 0.78, box.y + box.height * 0.24)
    }

    const afterCustomPick = await page.evaluate(() => ({
      bodyBg: getComputedStyle(document.body).backgroundColor,
    }))
    expect(afterCustomPick.bodyBg).toBe('rgb(255, 255, 255)')
  })

  test('preserves stable button corner radius during press, isolates nested card action, and locks async button width', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/')

    const loginBtn = page.getByTestId('shell-login-btn')
    const btnBox = await loginBtn.boundingBox()
    expect(btnBox).not.toBeNull()
    if (btnBox) {
      await page.mouse.move(btnBox.x + btnBox.width / 2, btnBox.y + btnBox.height / 2)
      await page.mouse.down()
      await page.waitForTimeout(55)

      const midPress = await loginBtn.evaluate(el => ({
        pressed: el.getAttribute('data-dkf-pressed'),
        radius: Number.parseFloat(getComputedStyle(el).borderTopLeftRadius),
        ripples: el.querySelectorAll('.dkf-ripple-wave').length,
      }))
      expect(midPress.pressed).toBe('true')
      expect(midPress.radius).toBeGreaterThanOrEqual(14)
      expect(midPress.ripples).toBeGreaterThanOrEqual(1)
      await page.mouse.up()
    }
    // Dismiss login modal opened by mouse click
    await page.keyboard.press('Escape')

    // Nested bookmark button inside ThumbCard must NOT mark parent card as pressed
    const bookmarkBtn = page.getByTestId('bookmark-btn-starlight-vocal')
    const bBox = await bookmarkBtn.boundingBox()
    expect(bBox).not.toBeNull()
    if (bBox) {
      await page.mouse.move(bBox.x + bBox.width / 2, bBox.y + bBox.height / 2)
      await page.mouse.down()
      await page.waitForTimeout(45)
      const parentCardPressed = await page
        .getByTestId('work-card-starlight-vocal')
        .evaluate(el => el.getAttribute('data-dkf-pressed'))
      expect(parentCardPressed).toBeNull()
      await page.mouse.up()
    }

    // Complete in-place login continuation triggered by guest bookmark click
    await expect(page.getByTestId('shell-login-form')).toBeVisible()
    await page.getByTestId('shell-login-submit').click()
    await expect(page.getByTestId('shell-account-btn')).toBeVisible()

    // Async refresh button must lock width (0px jump) while aria-busy="true"
    const refreshBtn = page.getByTestId('refresh-feed-btn')
    const widthBefore = await refreshBtn.evaluate(el => Math.round(el.getBoundingClientRect().width))
    await refreshBtn.click()
    const busyAudit = await refreshBtn.evaluate(el => ({
      ariaBusy: el.getAttribute('aria-busy'),
      widthDuring: Math.round(el.getBoundingClientRect().width),
    }))
    expect(busyAudit.ariaBusy).toBe('true')
    expect(busyAudit.widthDuring).toBe(widthBefore)

    // Rapid bookmarks produce 3-layer micro-scale stacked ToastStack cards (gracefully evicting older overflow)
    await page.getByTestId('bookmark-btn-sky-atelier').click()
    await page.getByTestId('bookmark-btn-neon-otomad').click()
    await page.getByTestId('bookmark-btn-lighthouse-diary').click()

    const activeStackCount = await page
      .locator('[data-testid="toast-stack-region"] .dkf-toast-card:not([data-phase="exiting"])')
      .count()
    expect(activeStackCount).toBe(3)
    await expect
      .poll(() => page.locator('[data-testid="toast-stack-region"] .dkf-toast-card').count())
      .toBe(3)

    // Toggle dark mode cleanly
    await page.getByTestId('theme-toggle-btn').click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark')
  })

  test('keeps 390x844 mobile viewport overflow-free with centered floating safe-area bottom Dock', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/')

    await expect(page.getByTestId('shell-mobile-dock')).toBeVisible()
    await expect(page.getByTestId('shell-login-btn')).toBeVisible()

    const mobileGeometry = await page.evaluate(() => {
      const dock = document.querySelector('[data-testid="shell-mobile-dock"]')
      const rect = dock?.getBoundingClientRect()
      const canvasW = document.body.clientWidth
      return {
        canvasW,
        scrollWidth: document.body.scrollWidth,
        dockBottom: rect ? Math.round(rect.bottom) : 0,
        dockCenterOffsetPx: rect ? Math.round(Math.abs(rect.left + rect.width / 2 - canvasW / 2)) : 999,
      }
    })

    expect(mobileGeometry.scrollWidth).toBeLessThanOrEqual(mobileGeometry.canvasW)
    expect(mobileGeometry.dockBottom).toBeLessThanOrEqual(844)
    expect(mobileGeometry.dockBottom).toBeGreaterThanOrEqual(780)
    expect(mobileGeometry.dockCenterOffsetPx).toBeLessThanOrEqual(2)
  })
})
