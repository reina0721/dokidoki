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
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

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
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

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
    await page.goto('/', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    const loginBtn = page.getByTestId('shell-login-btn')
    await loginBtn.hover()
    await page.mouse.down()
    await expect.poll(() => loginBtn.getAttribute('data-dkf-pressed')).toBe('true')

    const midPress = await loginBtn.evaluate(el => ({
      pressed: el.getAttribute('data-dkf-pressed'),
      radius: Number.parseFloat(getComputedStyle(el).borderTopLeftRadius),
      ripples: el.querySelectorAll('.dkf-ripple-wave').length,
    }))
    expect(midPress.pressed).toBe('true')
    expect(midPress.radius).toBeGreaterThanOrEqual(14)
    expect(midPress.ripples).toBeGreaterThanOrEqual(1)
    await page.mouse.up()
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

  test('executes 4 consecutive Light <-> Dark circular ViewTransitions without zombie 0px clip-path, dead-zone stall, or lost modal origin', async ({
    page,
    browserName,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    const toggleBtn = page.getByTestId('theme-toggle-btn')
    const btnBox = await toggleBtn.boundingBox()
    expect(btnBox).not.toBeNull()

    const inspectDarkToLightMidFlight = async () => {
      await page.evaluate(() => {
        const samples: Array<{
          readonly oldClip: string
          readonly newClip: string
          readonly radiusPx: number | null
          readonly originX: number | null
          readonly originY: number | null
          readonly inlineStyleCount: number
        }> = []
        ;(window as unknown as { __dkfVtSamples?: typeof samples; __dkfVtStop?: boolean }).__dkfVtSamples = samples
        ;(window as unknown as { __dkfVtStop?: boolean }).__dkfVtStop = false
        const sample = () => {
          const root = document.documentElement
          if (root.dataset.vtRunning === 'true') {
            const oldClip = getComputedStyle(root, '::view-transition-old(root)').clipPath
            const newClip = getComputedStyle(root, '::view-transition-new(root)').clipPath
            const match = /circle\(([\d.]+)px at ([\d.]+)px ([\d.]+)px\)/.exec(newClip)
            if (match) {
              samples.push({
                oldClip,
                newClip,
                radiusPx: Number(match[1]),
                originX: Number(match[2]),
                originY: Number(match[3]),
                inlineStyleCount: root.style.length,
              })
            }
          }
          if (!(window as unknown as { __dkfVtStop?: boolean }).__dkfVtStop) {
            requestAnimationFrame(sample)
          }
        }
        requestAnimationFrame(sample)
      })

      await toggleBtn.click()
      await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('light')
      await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()

      const { samples, settled } = await page.evaluate(() => {
        ;(window as unknown as { __dkfVtStop?: boolean }).__dkfVtStop = true
        return {
          samples:
            (
              window as unknown as {
                __dkfVtSamples?: Array<{
                  readonly oldClip: string
                  readonly newClip: string
                  readonly radiusPx: number | null
                  readonly originX: number | null
                  readonly originY: number | null
                  readonly inlineStyleCount: number
                }>
              }
            ).__dkfVtSamples ?? [],
          settled: {
            bodyBg: getComputedStyle(document.body).backgroundColor,
            inlineStyleCount: document.documentElement.style.length,
            liveRootAnimations: document.documentElement.getAnimations().length,
          },
        }
      })

      expect(settled.inlineStyleCount).toBe(0)
      expect(settled.bodyBg).toBe('rgb(255, 255, 255)')
      expect(settled.liveRootAnimations).toBe(0)

      if (browserName === 'chromium') {
        expect(samples.length).toBeGreaterThan(0)
        // Must NEVER regress to zombie circle(0px) on ::view-transition-old(root) on ANY frame
        for (const s of samples) {
          expect(s.oldClip).toBe('none')
          expect(s.inlineStyleCount).toBe(0)
        }
        // Immediate-launch curve must expand well past the old 50px dead-zone mid-flight
        const maxRadius = Math.max(...samples.map(s => s.radiusPx ?? 0))
        expect(maxRadius).toBeGreaterThanOrEqual(220)
        const activeSample = samples.find(s => (s.radiusPx ?? 0) >= 220) ?? samples[0]!
        if (btnBox) {
          expect(Math.abs((activeSample.originX ?? 0) - (btnBox.x + btnBox.width / 2))).toBeLessThanOrEqual(30)
          expect(Math.abs((activeSample.originY ?? 0) - (btnBox.y + btnBox.height / 2))).toBeLessThanOrEqual(30)
        }
      }
    }

    // Toggle #1: Light -> Dark
    await toggleBtn.click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark')
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()
    expect(await page.evaluate(() => document.documentElement.style.length)).toBe(0)

    // Toggle #2: Dark -> Light (exact scenario previously broken by zombie fill:'forwards')
    await inspectDarkToLightMidFlight()

    // Toggle #3: Light -> Dark
    await toggleBtn.click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark')
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()

    // Toggle #4: Dark -> Light (confirms unlimited round-trip stability)
    await inspectDarkToLightMidFlight()

    // Appearance modal ThemeSchemeCard click must originate from the clicked card, not viewport center
    await page.getByTestId('open-appearance-btn').click()
    await expect(page.getByTestId('appearance-modal-body')).toBeVisible()

    const darkCard = page.getByTestId('scheme-card-dark')
    const darkCardBox = await darkCard.boundingBox()
    expect(darkCardBox).not.toBeNull()
    await darkCard.click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark')
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()

    const lightCard = page.getByTestId('scheme-card-light')
    const lightCardBox = await lightCard.boundingBox()
    expect(lightCardBox).not.toBeNull()
    await page.evaluate(() => {
      const samples: Array<{ readonly oldClip: string; readonly newClip: string }> = []
      ;(window as unknown as { __dkfModalVtSamples?: typeof samples; __dkfModalVtStop?: boolean }).__dkfModalVtSamples =
        samples
      ;(window as unknown as { __dkfModalVtStop?: boolean }).__dkfModalVtStop = false
      const sample = () => {
        const root = document.documentElement
        if (root.dataset.vtRunning === 'true') {
          const oldClip = getComputedStyle(root, '::view-transition-old(root)').clipPath
          const newClip = getComputedStyle(root, '::view-transition-new(root)').clipPath
          if (/circle\([\d.]+px at [\d.]+px [\d.]+px\)/.test(newClip)) {
            samples.push({ oldClip, newClip })
          }
        }
        if (!(window as unknown as { __dkfModalVtStop?: boolean }).__dkfModalVtStop) {
          requestAnimationFrame(sample)
        }
      }
      requestAnimationFrame(sample)
    })
    await lightCard.click()
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('light')
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.vtRunning ?? null)).toBeNull()
    const modalSamples = await page.evaluate(() => {
      ;(window as unknown as { __dkfModalVtStop?: boolean }).__dkfModalVtStop = true
      return (
        (
          window as unknown as {
            __dkfModalVtSamples?: Array<{ readonly oldClip: string; readonly newClip: string }>
          }
        ).__dkfModalVtSamples ?? []
      )
    })
    if (browserName === 'chromium' && lightCardBox) {
      expect(modalSamples.length).toBeGreaterThan(0)
      const lastSample = modalSamples[modalSamples.length - 1]!
      expect(lastSample.oldClip).toBe('none')
      const m = /circle\(([\d.]+)px at ([\d.]+)px ([\d.]+)px\)/.exec(lastSample.newClip)
      expect(m).not.toBeNull()
      const cx = lightCardBox.x + lightCardBox.width / 2
      const cy = lightCardBox.y + lightCardBox.height / 2
      expect(Math.abs(Number(m?.[2] ?? 0) - cx)).toBeLessThanOrEqual(45)
      expect(Math.abs(Number(m?.[3] ?? 0) - cy)).toBeLessThanOrEqual(45)
    }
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

  test('synchronizes 3-mode view, channel, and search query with URL across reload, plus searchable Settings Workbench and shortcuts', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // Switch card layout to List and category to Music
    await page.getByTestId('stage-view-segmented-list').click()
    await page.getByTestId('home-category-tabs-music').click()

    // Press `/` global shortcut to focus TopBar Autocomplete search and submit query
    await page.keyboard.press('/')
    const searchInput = page.getByTestId('shell-search-input')
    await expect(searchInput).toBeFocused()
    await searchInput.fill('AoiSynth')
    await searchInput.press('Enter')

    await expect(page).toHaveURL(/cat=music/)
    await expect(page).toHaveURL(/view=list/)
    await expect(page).toHaveURL(/q=AoiSynth/)
    await expect(page.getByTestId('discover-video-grid')).toHaveAttribute('data-view', 'list')

    // Reload page and confirm URL remains the single source of truth
    await page.reload()
    await expect(page.getByTestId('discover-video-grid')).toHaveAttribute('data-view', 'list')
    await expect(page.getByTestId('active-search-banner')).toContainText('AoiSynth')

    // Open searchable Settings Workbench, verify Live Mini-Stage Preview & live search filter
    await page.getByTestId('open-appearance-btn').click()
    await expect(page.getByTestId('settings-mini-stage-preview')).toBeVisible()
    const settingsSearch = page.getByTestId('settings-search-input')
    await settingsSearch.fill('省流')
    await expect(page.getByTestId('settings-quality-segmented')).toBeVisible()
    // Closing from searched state must preserve single-column search results during [data-ending-style] (never snap back to split-pane tabs mid-fade)
    await page.evaluate(() => {
      const dlg = document.querySelector('[data-testid="settings-center-dialog"]') as HTMLElement | null
      const samples: Array<{ hasResults: boolean; hasTabBar: boolean }> = []
      ;(window as unknown as { __dkfSettingsExitLog?: typeof samples }).__dkfSettingsExitLog = samples
      if (!dlg) return
      const record = () => {
        if (!dlg.isConnected) return
        if (dlg.hasAttribute('data-ending-style')) {
          samples.push({
            hasResults: dlg.querySelector('[data-testid="settings-search-results"]') !== null,
            hasTabBar: dlg.querySelector('[data-testid="settings-tabbar"]') !== null,
          })
        }
      }
      const mo = new MutationObserver(record)
      mo.observe(dlg, { attributes: true, subtree: true, childList: true })
      const tick = () => {
        record()
        if (dlg.isConnected) requestAnimationFrame(tick)
        else mo.disconnect()
      }
      requestAnimationFrame(tick)
    })
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('settings-center-dialog')).toBeHidden()
    const settingsExitSamples = await page.evaluate(
      () => (window as unknown as { __dkfSettingsExitLog?: Array<{ hasResults: boolean; hasTabBar: boolean }> }).__dkfSettingsExitLog ?? [],
    )
    expect(settingsExitSamples.length).toBeGreaterThan(0)
    for (const s of settingsExitSamples) {
      expect(s.hasResults).toBe(true)
      expect(s.hasTabBar).toBe(false)
    }

    // Press `?` shortcut to jump directly to Keyboard Shortcut Guide (search query cleared cleanly after previous exit completed)
    await page.keyboard.press('?')
    await expect(page.getByTestId('settings-shortcuts-panel')).toBeVisible()
    await expect(page.getByTestId('settings-search-input')).toHaveValue('')
  })

  test('renders AnimatedStateIcon silently on initial mount and soft-dismisses info work preview AlertModal on outside blank click without grayscale veil', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/')
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // Initial mount must NOT play bounce keyframes on AnimatedStateIcon instances
    const mountIconStates = await page.evaluate(() =>
      [...document.querySelectorAll('.dkf-anim-icon')].map(el => el.getAttribute('data-transition')),
    )
    expect(mountIconStates.length).toBeGreaterThan(0)
    expect(mountIconStates.every(state => state === 'idle')).toBe(true)

    await page.getByTestId('work-card-starlight-vocal').click()
    const modal = page.getByTestId('shell-alert-modal')
    await expect(modal).toBeVisible()
    await expect(modal).toHaveAttribute('data-dismissible', 'true')
    await expect(modal).toContainText(/DokiDoki (?:提示您|Notice)/)

    // L1 info notice keeps the background vibrant (no grayscale backdrop filter)
    const backdropFilter = await page
      .getByTestId('shell-alert-modal-backdrop')
      .evaluate(el => getComputedStyle(el).backdropFilter)
    expect(backdropFilter).not.toContain('grayscale')

    // Clicking outside on blank space smoothly dismisses L1 info notice without pendulum swing
    await page.mouse.click(40, 40)
    await expect(modal).toBeHidden()
  })

  test('pins Search + TabBar and smoothly scrolls SettingsCenterModal content to bottom on short desktop (1280x620) and landscape mobile (844x390)', async ({
    page,
  }) => {
    for (const vp of [
      { width: 1280, height: 620, label: 'short-desktop' },
      { width: 844, height: 390, label: 'landscape-mobile' },
    ]) {
      await page.setViewportSize({ width: vp.width, height: vp.height })
      await page.goto('/', { waitUntil: 'networkidle' })

      await page.getByTestId('open-appearance-btn').click()
      const contentViewport = page.getByTestId('settings-content-scroll-viewport')
      await expect(contentViewport).toBeVisible()

      // Optical bleed clearance audit: first-column cards, trailing cards, and top block must never sit flush against clip edge
      const splitClearance = await page.evaluate(() => {
        const vpRect = document.querySelector('[data-testid="settings-content-scroll-viewport"]')?.getBoundingClientRect()
        const mini = document.querySelector('[data-testid="settings-mini-stage-preview"]')?.getBoundingClientRect()
        const lightCard = document.querySelector('[data-testid="scheme-card-light"]')?.getBoundingClientRect()
        const sysCard = document.querySelector('[data-testid="scheme-card-system"]')?.getBoundingClientRect()
        const pinkCard = document.querySelector('[data-testid="palette-card-pink"]')?.getBoundingClientRect()
        const lightStage = document.querySelector('[data-testid="scheme-card-light"] .dkf-scheme-card__stage')
        const afterShadow = lightStage ? getComputedStyle(lightStage, '::after').boxShadow : ''
        return {
          topGap: vpRect && mini ? Math.round(mini.top - vpRect.top) : -1,
          lightLeftGap: vpRect && lightCard ? Math.round(lightCard.left - vpRect.left) : -1,
          sysRightGap: vpRect && sysCard ? Math.round(vpRect.right - sysCard.right) : -1,
          pinkLeftGap: vpRect && pinkCard ? Math.round(pinkCard.left - vpRect.left) : -1,
          hasInsetSelectedRing: afterShadow.includes('inset'),
        }
      })
      expect(splitClearance.topGap, `${vp.label}: top bleed clearance`).toBeGreaterThanOrEqual(4)
      expect(splitClearance.lightLeftGap, `${vp.label}: scheme-card-light left bleed`).toBeGreaterThanOrEqual(8)
      expect(splitClearance.sysRightGap, `${vp.label}: scheme-card-system right scrollbar bleed`).toBeGreaterThanOrEqual(12)
      expect(splitClearance.pinkLeftGap, `${vp.label}: palette-card-pink left bleed`).toBeGreaterThanOrEqual(8)
      expect(splitClearance.hasInsetSelectedRing, `${vp.label}: scheme-card-light inset ring`).toBe(true)

      if (vp.label === 'short-desktop') {
        // Composite card ripple surface & grid row parity audit (no ghost tail below PaletteCard, no blue box on ThemeSchemeCard caption, equal row heights)
        const paletteRowAudit = await page.evaluate(() => {
          const cards = [...document.querySelectorAll<HTMLElement>('[data-testid^="palette-card-"]')]
          const customCard = document.querySelector<HTMLElement>('[data-testid="palette-card-custom"]')
          if (!customCard) return null
          const customTop = Math.round(customCard.getBoundingClientRect().top)
          const sameRow = cards.filter(c => Math.abs(Math.round(c.getBoundingClientRect().top) - customTop) <= 4)
          const heights = sameRow.map(c => Math.round(c.getBoundingClientRect().height))
          const stageDeltas = sameRow.map(c => {
            const st = c.querySelector('.dkf-palette-card__stage')
            return st ? Math.abs(c.getBoundingClientRect().height - st.getBoundingClientRect().height) : 999
          })
          return {
            rowCount: sameRow.length,
            heightSpan: Math.max(...heights) - Math.min(...heights),
            maxButtonStageDelta: Math.max(...stageDeltas),
          }
        })
        expect(paletteRowAudit).not.toBeNull()
        expect(paletteRowAudit!.rowCount).toBeGreaterThanOrEqual(2)
        expect(paletteRowAudit!.heightSpan).toBeLessThanOrEqual(1)
        expect(paletteRowAudit!.maxButtonStageDelta).toBeLessThanOrEqual(1)

        // Press a row-2 palette card beside Custom and assert ripple stays strictly inside __stage
        const row2Card = page.locator('[data-testid^="palette-card-"]').nth(6)
        await row2Card.scrollIntoViewIfNeeded()
        const pBox = await row2Card.boundingBox()
        expect(pBox).not.toBeNull()
        await page.mouse.move(pBox!.x + pBox!.width / 2, pBox!.y + pBox!.height / 2)
        await page.mouse.down()
        await page.waitForTimeout(45)
        const paletteRippleCheck = await row2Card.evaluate(el => ({
          directLayer: el.querySelector(':scope > .dkf-ripple-layer') !== null,
          stageLayer: el.querySelector('.dkf-palette-card__stage > .dkf-ripple-layer') !== null,
        }))
        await page.mouse.up()
        expect(paletteRippleCheck.directLayer).toBe(false)
        expect(paletteRippleCheck.stageLayer).toBe(true)

        // Press ThemeSchemeCard directly on its caption label ("深色") and verify overlay ripple stays strictly inside __stage above caption
        const darkScheme = page.getByTestId('scheme-card-dark')
        await darkScheme.scrollIntoViewIfNeeded()
        const captionBox = await darkScheme.locator('.dkf-card-caption').boundingBox()
        expect(captionBox).not.toBeNull()
        await page.mouse.move(captionBox!.x + captionBox!.width / 2, captionBox!.y + captionBox!.height / 2)
        await page.mouse.down()
        await page.waitForTimeout(45)
        const schemeRippleCheck = await darkScheme.evaluate(el => {
          const directLayer = el.querySelector(':scope > .dkf-ripple-layer') !== null
          const layer = el.querySelector<HTMLElement>('.dkf-scheme-card__stage > .dkf-ripple-layer--overlay')
          const caption = el.querySelector<HTMLElement>('.dkf-card-caption')
          const layerRect = layer?.getBoundingClientRect()
          const captionRect = caption?.getBoundingClientRect()
          return {
            directLayer,
            hasOverlayLayer: layer !== null,
            layerZ: layer ? Number.parseInt(getComputedStyle(layer).zIndex || '0', 10) : 0,
            leaksIntoCaption: Boolean(layerRect && captionRect && layerRect.bottom > captionRect.top + 0.5),
          }
        })
        await page.mouse.up()
        expect(schemeRippleCheck.directLayer).toBe(false)
        expect(schemeRippleCheck.hasOverlayLayer).toBe(true)
        expect(schemeRippleCheck.layerZ).toBeGreaterThanOrEqual(3)
        expect(schemeRippleCheck.leaksIntoCaption).toBe(false)
        // Restore light theme after testing dark scheme card click
        await page.getByTestId('scheme-card-light').click()
        await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('light')

        // Wallpaper RadioGroup cards in the same row must share uniform height (<= 1px delta)
        const wallpaperGroup = page.getByTestId('settings-wallpaper-group')
        await wallpaperGroup.scrollIntoViewIfNeeded()
        const wallpaperParity = await wallpaperGroup.evaluate(el => {
          const cards = [...el.querySelectorAll<HTMLElement>('.dkf-radio-card')]
          if (cards.length < 2) return null
          const firstTop = Math.round(cards[0]!.getBoundingClientRect().top)
          const row1 = cards.filter(c => Math.abs(Math.round(c.getBoundingClientRect().top) - firstTop) <= 4)
          const heights = row1.map(c => Math.round(c.getBoundingClientRect().height))
          return {
            row1Count: row1.length,
            heightSpan: Math.max(...heights) - Math.min(...heights),
          }
        })
        expect(wallpaperParity).not.toBeNull()
        expect(wallpaperParity!.row1Count).toBeGreaterThanOrEqual(2)
        expect(wallpaperParity!.heightSpan).toBeLessThanOrEqual(1)

        // Reset scroll to top before search clearance audit
        await contentViewport.evaluate(el => {
          el.scrollTop = 0
        })

        // Search results scroll viewport must maintain the exact same optical bleed clearances
        const searchBox = page.getByTestId('settings-search-input')
        await searchBox.fill('主题')
        await expect(page.getByTestId('settings-search-scroll-viewport')).toBeVisible()
        const searchClearance = await page.evaluate(() => {
          const vpRect = document.querySelector('[data-testid="settings-search-scroll-viewport"]')?.getBoundingClientRect()
          const lightCard = document.querySelector('[data-testid="scheme-card-light"]')?.getBoundingClientRect()
          const sysCard = document.querySelector('[data-testid="scheme-card-system"]')?.getBoundingClientRect()
          return {
            lightLeftGap: vpRect && lightCard ? Math.round(lightCard.left - vpRect.left) : -1,
            sysRightGap: vpRect && sysCard ? Math.round(vpRect.right - sysCard.right) : -1,
          }
        })
        expect(searchClearance.lightLeftGap).toBeGreaterThanOrEqual(8)
        expect(searchClearance.sysRightGap).toBeGreaterThanOrEqual(12)
        await searchBox.fill('')
        await expect(contentViewport).toBeVisible()
      }

      const searchTopBefore = await page
        .getByTestId('settings-search-input')
        .evaluate(el => Math.round(el.getBoundingClientRect().top))
      const tabTopBefore = await page
        .getByTestId('settings-tabbar')
        .evaluate(el => Math.round(el.getBoundingClientRect().top))

      const scrollMetrics = await contentViewport.evaluate(el => {
        const before = el.scrollTop
        const maxScroll = el.scrollHeight - el.clientHeight
        el.scrollTop = maxScroll
        return {
          scrollHeight: el.scrollHeight,
          clientHeight: el.clientHeight,
          before,
          after: el.scrollTop,
        }
      })

      expect(scrollMetrics.scrollHeight, `${vp.label}: Settings pane must overflow vertically`).toBeGreaterThan(
        scrollMetrics.clientHeight + 40,
      )
      expect(scrollMetrics.after, `${vp.label}: Settings pane must actually scroll`).toBeGreaterThan(40)

      // Search bar & TabBar remain pinned while right content pane scrolls
      const searchTopAfter = await page
        .getByTestId('settings-search-input')
        .evaluate(el => Math.round(el.getBoundingClientRect().top))
      const tabTopAfter = await page
        .getByTestId('settings-tabbar')
        .evaluate(el => Math.round(el.getBoundingClientRect().top))
      expect(Math.abs(searchTopAfter - searchTopBefore)).toBeLessThanOrEqual(2)
      expect(Math.abs(tabTopAfter - tabTopBefore)).toBeLessThanOrEqual(2)

      // Bottom-most switch in Appearance panel is reachable and clickable inside the viewport
      const reducedMotionSwitch = page.getByTestId('toggle-reduced-motion-switch')
      await expect(reducedMotionSwitch).toBeVisible()
      const switchBox = await reducedMotionSwitch.boundingBox()
      expect(switchBox).not.toBeNull()
      expect((switchBox?.y ?? 0) + (switchBox?.height ?? 0)).toBeLessThanOrEqual(vp.height)
      await reducedMotionSwitch.click()
      await expect
        .poll(() => page.evaluate(() => document.documentElement.dataset.reducedMotion))
        .toBe('true')

      // Reset reduced motion and close cleanly
      await reducedMotionSwitch.click()
      await page.keyboard.press('Escape')
      await expect(contentViewport).toBeHidden()
    }
  })

  test('runs / with zero console errors across category switches, zero nested role=button controls, scoped spotlight atmosphere, live theme-color sync, and 375x812 mobile topbar fit', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // 1. Featured Spotlight uses CoverAtmosphereScope without tinting the pure #ffffff light canvas
    await expect(page.getByTestId('home-featured-spotlight')).toBeVisible()
    const homeAudit = await page.evaluate(() => ({
      bodyBg: getComputedStyle(document.body).backgroundColor,
      themeColorMeta: document.head.querySelector('meta[name="theme-color"]')?.getAttribute('content') ?? '',
      nestedRoleButtons: document.querySelectorAll('[role="button"] button, [role="button"] a').length,
    }))
    expect(homeAudit.bodyBg).toBe('rgb(255, 255, 255)')
    expect(homeAudit.themeColorMeta).toBe('#ffffff')
    expect(homeAudit.nestedRoleButtons).toBe(0)

    // 2. Category switch to otomad and back triggers zero React render-phase or duplicate-key console errors
    await page.getByTestId('home-category-tabs-otomad').click()
    await expect(page).toHaveURL(/cat=otomad/)
    await page.getByTestId('home-category-tabs-recommended').click()
    await expect(page.getByTestId('home-featured-spotlight')).toBeVisible()

    // 3. Dark mode toggles <meta name="theme-color"> from #ffffff to #141416 and back cleanly
    await page.getByTestId('theme-toggle-btn').click()
    await expect
      .poll(() =>
        page.evaluate(() => document.head.querySelector('meta[name="theme-color"]')?.getAttribute('content') ?? ''),
      )
      .toBe('#141416')
    await page.getByTestId('theme-toggle-btn').click()
    await expect
      .poll(() =>
        page.evaluate(() => document.head.querySelector('meta[name="theme-color"]')?.getAttribute('content') ?? ''),
      )
      .toBe('#ffffff')

    // 4. 375x812 narrow mobile viewport keeps topbar login button inside viewport and search usable
    await page.setViewportSize({ width: 375, height: 812 })
    const mobile375 = await page.evaluate(() => {
      const loginRect = document.querySelector('[data-testid="shell-login-btn"]')?.getBoundingClientRect()
      const searchRect = document.querySelector('[data-testid="shell-search-wrap"]')?.getBoundingClientRect()
      return {
        overflow: document.documentElement.scrollWidth > window.innerWidth,
        loginRight: loginRect ? Math.round(loginRect.right) : 9999,
        searchWidth: searchRect ? Math.round(searchRect.width) : 0,
      }
    })
    expect(mobile375.overflow).toBe(false)
    expect(mobile375.loginRight).toBeLessThanOrEqual(375)
    expect(mobile375.searchWidth).toBeGreaterThanOrEqual(100)

    expect(errors).toEqual([])
  })

  test('verifies ThumbCard creator focus deference, SectionHeader restrained watermark & accent typography, home RollingNumber cheer & Pagination, settings gear activation spin, and CJK centered ellipsis', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // 1. Locale ellipsis calibration: English uses Latin `…`, switching to zh-Hans uses CJK vertically centered `⋯⋯`
    await page.getByTestId('locale-popover-trigger').click()
    await page.getByTestId('locale-menu-zh-Hans').click()
    await expect(page.getByTestId('shell-search-input')).toHaveAttribute('placeholder', /⋯⋯/)

    // 2. Primary stage SectionHeader displays accent-bold title + hollow-stroke DISCOVER watermark;
    //    secondary nav sections stay clean without repetitive watermarks
    const primaryHeader = await page.evaluate(() => {
      const title = document.querySelector('.dkf-section-header__title') as HTMLElement | null
      const watermark = document.querySelector('.dkf-section-header__watermark') as HTMLElement | null
      const accentText = getComputedStyle(document.documentElement).getPropertyValue('--dkf-accent-text').trim()
      return {
        titleColor: title ? getComputedStyle(title).color : '',
        watermarkText: watermark?.textContent?.trim() ?? '',
        watermarkCount: document.querySelectorAll('.dkf-section-header__watermark').length,
        accentText,
      }
    })
    expect(primaryHeader.watermarkText).toBe('DISCOVER')
    expect(primaryHeader.watermarkCount).toBe(1)

    // 3. ThumbCard composite focus deference: hovering card body lights title with accent,
    //    moving pointer onto creator sub-hotzone defers title back to normal ink (--dkf-text-1)
    const card = page.getByTestId('work-card-sakura-express')
    await card.scrollIntoViewIfNeeded()
    const coverBox = await card.locator('.dkf-thumb-card__cover').boundingBox()
    expect(coverBox).not.toBeNull()
    await page.mouse.move(coverBox!.x + coverBox!.width * 0.4, coverBox!.y + coverBox!.height * 0.5)
    await expect
      .poll(() =>
        card.locator('.dkf-thumb-card__title').evaluate(el => getComputedStyle(el).color),
      )
      .toBe('rgb(240, 110, 142)')

    const creatorHotzone = page.getByTestId('work-creator-sakura-express')
    const creatorBox = await creatorHotzone.boundingBox()
    expect(creatorBox).not.toBeNull()
    await page.mouse.move(creatorBox!.x + creatorBox!.width * 0.5, creatorBox!.y + creatorBox!.height * 0.5)
    await expect
      .poll(() =>
        card.locator('.dkf-thumb-card__title').evaluate(el => getComputedStyle(el).color),
      )
      .toBe('rgb(31, 35, 40)')

    // 3b. Pressing creator sub-hotzone ripples strictly inside creator pill without pressing/rippling parent ThumbCard
    await page.mouse.down()
    await page.waitForTimeout(40)
    const creatorPressAudit = await card.evaluate(el => {
      const creatorBtn = el.querySelector<HTMLElement>('.dkf-thumb-card__creator-btn')
      return {
        cardPressed: el.dataset.dkfPressed === 'true',
        cardDirectRipple: el.querySelector(':scope > .dkf-ripple-layer .dkf-ripple-wave') !== null,
        creatorHasRipple: creatorBtn?.querySelector(':scope > .dkf-ripple-layer .dkf-ripple-wave') !== null,
      }
    })
    // Move outside creator button before releasing so home search filter stays clean for subsequent assertions
    await page.mouse.move(4, 4)
    await page.mouse.up()
    await page.keyboard.press('Escape')
    expect(creatorPressAudit.cardPressed).toBe(false)
    expect(creatorPressAudit.cardDirectRipple).toBe(false)
    expect(creatorPressAudit.creatorHasRipple).toBe(true)

    // 3c. Pressing ThumbCard's lower white body mounts a full-card overlay ripple across cover + body
    //     with un-clamped click origin, crisp z-index: 4 title above z-index: 3 wave, and intact surface tray
    const titleBox = await card.locator('.dkf-thumb-card__title').boundingBox()
    expect(titleBox).not.toBeNull()
    const clickBodyX = titleBox!.x + titleBox!.width * 0.55
    const clickBodyY = titleBox!.y + titleBox!.height * 0.5
    await page.mouse.move(clickBodyX, clickBodyY)
    await expect
      .poll(() => card.evaluate(el => getComputedStyle(el).backgroundColor))
      .toBe('rgb(255, 255, 255)')
    await page.mouse.down()
    await page.waitForTimeout(45)
    const fullCardRippleAudit = await card.evaluate(el => {
      const cardRect = el.getBoundingClientRect()
      const cover = el.querySelector<HTMLElement>('.dkf-thumb-card__cover')!
      const coverRect = cover.getBoundingClientRect()
      const layer = el.querySelector<HTMLElement>(':scope > .dkf-ripple-layer.dkf-ripple-layer--overlay')
      const layerRect = layer?.getBoundingClientRect()
      const wave = layer?.querySelector<HTMLElement>('.dkf-ripple-wave')
      const titleClamp = el.querySelector<HTMLElement>('.dkf-thumb-card__title-clamp')!
      const waveCenterViewportY =
        layerRect && wave
          ? layerRect.top + Number.parseFloat(wave.style.top) + Number.parseFloat(wave.style.height) / 2
          : -1
      return {
        coverHasTrappedLayer: cover.querySelector(':scope > .dkf-ripple-layer') !== null,
        hasFullCardOverlay: layer !== null,
        coversFullHeight: Boolean(layerRect && Math.abs(layerRect.height - cardRect.height) <= 1.5),
        extendsBelowCover: Boolean(layerRect && layerRect.bottom > coverRect.bottom + 36),
        waveAnchoredInBody: waveCenterViewportY > coverRect.bottom + 4,
        layerZ: layer ? Number.parseInt(getComputedStyle(layer).zIndex || '0', 10) : 0,
        titleClampZ: Number.parseInt(getComputedStyle(titleClamp).zIndex || '0', 10),
        elevatedBg: getComputedStyle(el).backgroundColor,
      }
    })
    await page.mouse.move(4, 4)
    await page.mouse.up()
    expect(fullCardRippleAudit.coverHasTrappedLayer).toBe(false)
    expect(fullCardRippleAudit.hasFullCardOverlay).toBe(true)
    expect(fullCardRippleAudit.coversFullHeight).toBe(true)
    expect(fullCardRippleAudit.extendsBelowCover).toBe(true)
    expect(fullCardRippleAudit.waveAnchoredInBody).toBe(true)
    expect(fullCardRippleAudit.layerZ).toBe(3)
    expect(fullCardRippleAudit.titleClampZ).toBeGreaterThanOrEqual(4)
    expect(fullCardRippleAudit.elevatedBg).toBe('rgb(255, 255, 255)')

    // 3d. Pressing active Segmented (recessed) cell renders un-buried on-accent ripple above thumb & below white overlay text
    const activeViewSeg = page.getByTestId('stage-view-segmented-grid')
    const segBox = await activeViewSeg.boundingBox()
    expect(segBox).not.toBeNull()
    await page.mouse.move(segBox!.x + segBox!.width / 2, segBox!.y + segBox!.height / 2)
    await page.mouse.down()
    await page.waitForTimeout(40)
    const recessedSegRipple = await page.getByTestId('stage-view-segmented').evaluate(rail => {
      const thumb = rail.querySelector<HTMLElement>('.dkf-segmented__thumb')!
      const overlay = rail.querySelector<HTMLElement>('.dkf-segmented__overlay')!
      const activeBtn = rail.querySelector<HTMLElement>('.dkf-segmented__item[aria-checked="true"]')!
      const layer = activeBtn.querySelector<HTMLElement>(':scope > .dkf-ripple-layer[data-dkf-ripple-tone="on-accent"]')
      return {
        btnIsolation: getComputedStyle(activeBtn).isolation,
        thumbZ: Number.parseInt(getComputedStyle(thumb).zIndex || '0', 10),
        layerZ: layer ? Number.parseInt(getComputedStyle(layer).zIndex || '0', 10) : -1,
        overlayZ: Number.parseInt(getComputedStyle(overlay).zIndex || '0', 10),
      }
    })
    await page.mouse.up()
    expect(recessedSegRipple.btnIsolation).toBe('auto')
    expect(recessedSegRipple.layerZ).toBeGreaterThanOrEqual(recessedSegRipple.thumbZ)
    expect(recessedSegRipple.overlayZ).toBeGreaterThan(recessedSegRipple.layerZ)

    // 4. Home spotlight RollingNumber cheer button flips up & down cleanly
    const cheerBtn = page.getByTestId('home-spotlight-cheer-btn')
    const cheerCount = page.getByTestId('home-spotlight-cheer-count')
    await cheerBtn.scrollIntoViewIfNeeded()
    await expect(cheerCount).toHaveText('1,284')
    await cheerBtn.click()
    await expect(cheerCount).toHaveText('1,285')
    await expect(cheerCount).toHaveAttribute('data-roll-direction', 'up')
    await cheerBtn.click()
    await expect(cheerCount).toHaveText('1,284')
    await expect(cheerCount).toHaveAttribute('data-roll-direction', 'down')

    // 5. Home stage Pagination rolls active page digits cleanly
    const pagination = page.getByTestId('home-discover-pagination')
    await pagination.scrollIntoViewIfNeeded()
    const rollingPage = page.getByTestId('home-discover-pagination-rolling-page')
    await expect(rollingPage).toHaveText('1')
    await page.getByTestId('home-discover-pagination-page-3').click()
    await expect(rollingPage).toHaveText('3')
    await expect(rollingPage).toHaveAttribute('data-roll-direction', 'up')
    await page.getByTestId('home-discover-pagination-page-2').click()
    await expect(rollingPage).toHaveText('2')
    await expect(rollingPage).toHaveAttribute('data-roll-direction', 'down')

    // 6. Settings gear trigger activates rotation when Settings Center opens
    const gearBtn = page.getByTestId('open-appearance-btn')
    await gearBtn.click()
    await expect(gearBtn).toHaveAttribute('data-active', 'true')
    await expect(page.getByTestId('appearance-modal-body')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('appearance-modal-body')).toBeHidden()
    await expect(gearBtn).not.toHaveAttribute('data-active', 'true')

    // 7. Secondary navigation section (`following`) renders crisp SectionHeader with zero watermark
    await page.getByTestId('dock-item-following').click()
    await expect(page.getByTestId('following-video-grid')).toBeVisible()
    expect(await page.locator('.dkf-section-header__watermark').count()).toBe(0)
  })

  test('locks first-frame zero-FOUC light/dark canvas, OKLab derived palette stylesheet, and bounded bare <svg> even before external CSS loads', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 800 })

    // 1. Light + Chino Blue preset with all external stylesheets blocked
    await page.addInitScript(() => {
      localStorage.setItem(
        'dokidoki:web:prefs:visual:v2',
        JSON.stringify({
          themeType: 'light',
          paletteId: 'blue',
          customSeedHex: '#4581e1',
          acrylicEnabled: true,
          coloredDock: false,
          reducedMotion: false,
          wallpaperId: 'none',
        }),
      )
    })
    await page.route('**/*.css', route => route.abort())
    await page.goto('/', { waitUntil: 'domcontentloaded' })

    const lightBootAudit = await page.evaluate(() => {
      const headChildren = [...document.head.children]
      const criticalIdx = headChildren.findIndex(
        el =>
          el.getAttribute('data-precedence') === 'dkf-critical' ||
          el.getAttribute('data-dkf-critical') === 'true',
      )
      const stylesheetIdx = headChildren.findIndex(
        el => el.tagName === 'LINK' && el.getAttribute('rel') === 'stylesheet',
      )
      const paletteSheet = document.head.querySelector('style[data-dkf-palette="true"]')
      const bareSvg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
      bareSvg.setAttribute('viewBox', '0 0 24 24')
      document.body.appendChild(bareSvg)
      const svgRect = bareSvg.getBoundingClientRect()
      bareSvg.remove()

      const rootStyle = getComputedStyle(document.documentElement)
      return {
        criticalIdx,
        stylesheetIdx,
        hasPaletteSheet: paletteSheet !== null,
        paletteSeed: paletteSheet?.getAttribute('data-dkf-palette-seed') ?? '',
        theme: document.documentElement.dataset.theme,
        bodyBg: getComputedStyle(document.body).backgroundColor,
        accent: rootStyle.getPropertyValue('--dkf-accent').trim().toLowerCase(),
        inlineRootStyles: document.documentElement.style.length,
        bareSvgMaxDim: Math.max(svgRect.width, svgRect.height),
      }
    })

    expect(lightBootAudit.criticalIdx).toBeGreaterThanOrEqual(0)
    expect(lightBootAudit.stylesheetIdx).toBeGreaterThan(lightBootAudit.criticalIdx)
    expect(lightBootAudit.hasPaletteSheet).toBe(true)
    expect(lightBootAudit.paletteSeed).toBe('#4581e1')
    expect(lightBootAudit.theme).toBe('light')
    expect(lightBootAudit.bodyBg).toBe('rgb(255, 255, 255)')
    expect(lightBootAudit.accent).toBe('#4581e1')
    expect(lightBootAudit.inlineRootStyles).toBe(0)
    expect(lightBootAudit.bareSvgMaxDim).toBeLessThanOrEqual(40)

    // 2. Dark + Custom Bright Yellow (#ffff00) with external CSS still blocked -> dark obsidian canvas + dark ink on-accent
    await page.addInitScript(() => {
      localStorage.setItem(
        'dokidoki:web:prefs:visual:v2',
        JSON.stringify({
          themeType: 'dark',
          paletteId: 'custom',
          customSeedHex: '#ffff00',
          acrylicEnabled: true,
          coloredDock: false,
          reducedMotion: false,
          wallpaperId: 'none',
        }),
      )
    })
    await page.goto('/', { waitUntil: 'domcontentloaded' })

    const darkBootAudit = await page.evaluate(() => {
      const rootStyle = getComputedStyle(document.documentElement)
      return {
        theme: document.documentElement.dataset.theme,
        bodyBg: getComputedStyle(document.body).backgroundColor,
        onAccent: rootStyle.getPropertyValue('--dkf-on-accent').trim().toLowerCase(),
        inlineRootStyles: document.documentElement.style.length,
      }
    })
    expect(darkBootAudit.theme).toBe('dark')
    expect(darkBootAudit.bodyBg).toBe('rgb(20, 20, 22)')
    expect(darkBootAudit.onAccent).toBe('#18181b')
    expect(darkBootAudit.inlineRootStyles).toBe(0)

    // 3. Unblock CSS, clear theme override, and verify persistent TopRouteProgressBar across routes
    await page.unroute('**/*.css')
    await page.addInitScript(() => {
      localStorage.removeItem('dokidoki:web:prefs:visual:v2')
    })
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })
    await page.goto('/', { waitUntil: 'networkidle' })
    await expect(page.locator('[data-testid="shell-route-progress"]')).toBeAttached()
    await page.goto('/dev', { waitUntil: 'networkidle' })
    await expect(page.getByTestId('dev-hub-stage')).toBeVisible()
    await expect(page.locator('[data-testid="shell-route-progress"]')).toBeAttached()
    expect(errors).toEqual([])
  })

  test('renders full-bleed CoverSceneArt SVGs (no 24px boot clamp), zero-jitter integer-centered gear/close rotation, and KIRAKIRA multi-part sidebar icons', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // 1. 【图1】Spotlight & ThumbCard CoverSceneArt SVGs fill >= 98% of their containers (never 24px postage stamp)
    const spotlightSvg = page.getByTestId('home-featured-spotlight').locator('svg.dkf-cover-scene-art').first()
    await expect(spotlightSvg).toBeVisible()
    const spotlightMetrics = await spotlightSvg.evaluate(svg => {
      const s = svg.getBoundingClientRect()
      const p = svg.parentElement!.getBoundingClientRect()
      return { sw: s.width, sh: s.height, pw: p.width, ph: p.height }
    })
    expect(spotlightMetrics.sw).toBeGreaterThan(240)
    expect(spotlightMetrics.sh).toBeGreaterThan(135)
    expect(spotlightMetrics.sw / spotlightMetrics.pw).toBeGreaterThanOrEqual(0.98)
    expect(spotlightMetrics.sh / spotlightMetrics.ph).toBeGreaterThanOrEqual(0.98)

    // 2. 【图5】TopBar settings gear & Settings modal close button keep exact integer center (0 jitter) during hover rotation
    const gearBtn = page.getByTestId('open-appearance-btn')
    const gearGlyph = gearBtn.locator('.dkf-soft-icon-btn__glyph')
    const gearRest = await gearGlyph.evaluate(el => {
      const r = el.getBoundingClientRect()
      return { cx: r.left + r.width / 2, cy: r.top + r.height / 2, w: r.width, h: r.height }
    })
    expect(Math.round(gearRest.w)).toBe(20)
    expect(Math.round(gearRest.h)).toBe(20)
    await gearBtn.hover()
    await page.waitForTimeout(220)
    const gearHovered = await gearGlyph.evaluate(el => {
      const r = el.getBoundingClientRect()
      return { cx: r.left + r.width / 2, cy: r.top + r.height / 2 }
    })
    expect(Math.abs(gearHovered.cx - gearRest.cx)).toBeLessThan(0.5)
    expect(Math.abs(gearHovered.cy - gearRest.cy)).toBeLessThan(0.5)

    await gearBtn.click()
    const closeBtn = page.getByTestId('settings-center-dialog-close')
    await expect(closeBtn).toBeVisible()
    await page.waitForTimeout(260)
    const closeGlyph = closeBtn.locator('.dkf-soft-icon-btn__glyph')
    const closeRest = await closeGlyph.evaluate(el => {
      const r = el.getBoundingClientRect()
      return { cx: r.left + r.width / 2, cy: r.top + r.height / 2, w: r.width, h: r.height }
    })
    expect(Math.round(closeRest.w)).toBe(18)
    expect(Math.round(closeRest.h)).toBe(18)
    await closeBtn.hover()
    await page.waitForTimeout(200)
    const closeHovered = await closeGlyph.evaluate(el => {
      const r = el.getBoundingClientRect()
      return { cx: r.left + r.width / 2, cy: r.top + r.height / 2 }
    })
    expect(Math.abs(closeHovered.cx - closeRest.cx)).toBeLessThan(0.5)
    expect(Math.abs(closeHovered.cy - closeRest.cy)).toBeLessThan(0.5)
    await page.keyboard.press('Escape')

    // 3. 【图6】Desktop sidebar Dock uses multi-part intrinsic AnimatedIcon glyphs
    const dockCompass = page.getByTestId('dock-item-discover').locator('.dkf-ico[data-icon-name="compass"] [data-part="needle"]')
    await expect(dockCompass).toBeAttached()
  })
})
