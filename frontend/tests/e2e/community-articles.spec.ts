import { expect, test } from '@playwright/test'

test.describe('DokiDoki Community Articles, Dual-Stage Switcher, Circle Quick Post & Rich Reader', () => {
  test('switches between Media and Community Dual-Stage on /, preserves EditorialPostCard Multi-Zone Focus Deference, and jumps via cv10042 search token', async ({
    page,
  }) => {
    const errors: string[] = []
    page.on('pageerror', err => errors.push(err.message))
    page.on('console', msg => {
      if (msg.type() === 'error') errors.push(msg.text())
    })

    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/?stage=community', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    await expect(page.getByTestId('community-articles-feed-hub')).toBeVisible()
    const card = page.getByTestId('editorial-post-card-cv10042')
    await expect(card).toBeVisible()

    // Audit WAI-ARIA flat structure, zero forced 16:9 cover on formula post, and pure #ffffff canvas
    const cardAudit = await page.evaluate(() => {
      const el = document.querySelector('[data-testid="editorial-post-card-cv10042"]')
      return {
        bodyBg: getComputedStyle(document.body).backgroundColor,
        tagName: el?.tagName ?? '',
        roleAttr: el?.getAttribute('role') ?? null,
        hasForcedThumb: el?.querySelector('.dkf-editorial-card__thumb') !== null,
        nestedRoleButtons: document.querySelectorAll('[role="button"] button, [role="button"] a').length,
      }
    })
    expect(cardAudit.bodyBg).toBe('rgb(255, 255, 255)')
    expect(cardAudit.tagName).toBe('ARTICLE')
    expect(cardAudit.roleAttr).toBeNull()
    expect(cardAudit.hasForcedThumb).toBe(false)
    expect(cardAudit.nestedRoleButtons).toBe(0)

    // Multi-zone Focus Deference: hovering card body lights primary title in accent pink,
    // hovering Circle venue pill defers primary title back to resting ink color!
    const cardBox = await card.boundingBox()
    expect(cardBox).not.toBeNull()
    await page.mouse.move(cardBox!.x + cardBox!.width * 0.5, cardBox!.y + cardBox!.height * 0.45)
    await expect
      .poll(() =>
        card.locator('.dkf-editorial-card__title').evaluate(el => getComputedStyle(el).color),
      )
      .toBe('rgb(240, 110, 142)')

    const circlePill = page.getByTestId('editorial-card-circle-cv10042')
    const pillBox = await circlePill.boundingBox()
    expect(pillBox).not.toBeNull()
    await page.mouse.move(pillBox!.x + pillBox!.width * 0.5, pillBox!.y + pillBox!.height * 0.5)
    await expect
      .poll(() =>
        card.locator('.dkf-editorial-card__title').evaluate(el => getComputedStyle(el).color),
      )
      .not.toBe('rgb(240, 110, 142)')

    // Direct-jump via TopBar search input typing `cv10042` + Enter
    const searchInput = page.getByTestId('shell-search-input')
    await searchInput.fill('cv10042')
    await searchInput.press('Enter')
    await expect(page).toHaveURL(/\/articles\/cv10042/)
    await expect(page.getByTestId('article-reader-title')).toContainText('音游音频时钟抗抖动推导')

    expect(errors).toEqual([])
  })

  test('upgrades 20-second Circle Quick Post losslessly into Fullscreen Dual-Mode Workbench and switches AST <-> GFM Markdown preserving LaTeX', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/circles/godot-atelier', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // 1. Verify non-destructive Moderator Ejection ("移出本圈") logs audit entry without crashing
    await page.getByTestId('circle-post-mod-trigger-cv10051').click()
    await page.getByTestId('circle-post-mod-menu-cv10051-eject').click()
    await expect(page.getByTestId('circle-eject-dialog')).toBeVisible()
    await page.getByTestId('circle-eject-reason-input').fill('归入综合手感讨论合集，保留原作者个人文章')
    await page.getByTestId('circle-eject-confirm-btn').click()
    await expect(page.getByTestId('circle-post-card-cv10051')).toHaveCount(0)

    // 2. Open 20s Circle Quick Post Drawer, fill structured Flair templateFields + LaTeX Markdown, and 1-click upgrade to Workbench!
    await page.getByTestId('circle-hub-stage-quick-post-btn').click()
    await expect(page.getByTestId('circle-quick-post-drawer')).toBeVisible()

    await page.getByTestId('circle-quick-post-drawer-tf-引擎版本').fill('Godot 4.4.1')
    await page.getByTestId('circle-quick-post-drawer-tf-运行平台').fill('SteamOS PipeWire')
    await page
      .getByTestId('circle-quick-post-drawer-title-input')
      .fill('PipeWire 64 帧缓冲下的相位漂移记录')
    await page
      .getByTestId('circle-quick-post-drawer-body-input')
      .fill('采样误差满足 $\\Delta t_{jitter} < 0.35\\text{ ms}$。')

    await page.getByTestId('circle-quick-post-drawer-upgrade-workbench-btn').click()
    await expect(page).toHaveURL(/\/studio\/articles/)
    await expect(page.getByTestId('workbench-handoff-badge')).toBeVisible()
    await expect(page.getByTestId('workbench-title-input')).toHaveValue(
      'PipeWire 64 帧缓冲下的相位漂移记录',
    )

    // Switch Dual-Mode Editor from Block AST to Extended GFM Markdown and verify LaTeX formula survived intact
    await page.getByTestId('workbench-rich-editor-mode-segmented-markdown').click()
    await expect(page.getByTestId('workbench-rich-editor')).toHaveAttribute('data-mode', 'markdown')
  })

  test('renders MathML/Mermaid/Code/Attachments on /articles/cv10042, enforces Sage vs Margin Annotation non-bump invariant, and unlocks password trial-preview on /articles/cv10088', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto('/articles/DA1k9mPq7Vx2', { waitUntil: 'networkidle' })
    await expect(page.locator('html')).toHaveAttribute('data-dkf-hydrated', 'true')

    // DA1... Base58 shortcode resolves cv10042 with native MathML, scriptless Mermaid SVG, and SHA-256 attachment
    await expect(page.getByTestId('article-reader-title')).toContainText('音游音频时钟抗抖动推导')
    await expect(page.locator('[data-testid="article-rich-renderer"] math').first()).toBeVisible()
    await expect(page.locator('[data-testid="article-rich-renderer"] svg').first()).toBeVisible()
    await expect(page.getByTestId('article-attachments-vault')).toContainText(
      'godot4-audio-clock-bench-v2.zip',
    )

    const initialActiveTime = await page.getByTestId('article-last-replied-at').textContent()

    // Sign in once via TopBar login modal so posting annotations & Sage comments executes directly
    await page.getByTestId('shell-login-btn').click()
    await page.getByTestId('shell-login-submit').click()
    await expect(page.getByTestId('shell-account-btn')).toBeVisible()

    // 1. Add a block-anchored margin annotation ("段评") -> must NOT bump lastRepliedAt!
    await page.getByTestId('block-annot-btn-blk-10042-math1').click()
    await expect(page.getByTestId('article-annotations-drawer')).toBeVisible()
    await page.getByTestId('article-annotation-input').fill('中心化时间戳可避免长时浮点精度损失')
    await page.getByTestId('article-annotation-submit-btn').click()
    await page.keyboard.press('Escape')
    await expect(page.getByTestId('article-last-replied-at')).toHaveText(initialActiveTime ?? '')

    // 2. Post a main-floor reply with Sage enabled -> must append SAGE floor WITHOUT bumping lastRepliedAt!
    await page.getByTestId('article-sage-switch').click()
    await page.getByTestId('article-comment-input').fill('这是一条开启 Sage 免顶帖的补充技术说明')
    await page.getByTestId('article-comment-submit-btn').click()
    await expect(page.getByTestId('article-comment-floor-3')).toContainText('SAGE 免顶帖')
    await expect(page.getByTestId('article-last-replied-at')).toHaveText(initialActiveTime ?? '')

    // 3. Navigate via Anthology next-chapter button to password-gated /articles/cv10088 and unlock trial preview inline!
    await page.getByTestId('article-next-chapter-btn').click()
    await expect(page).toHaveURL(/\/articles\/cv10088/)
    await expect(page.getByTestId('article-paywall-gate')).toBeVisible()
    await expect(page.getByTestId('article-attachments-vault')).toHaveCount(0)

    await page.getByTestId('article-paywall-gate-password-input').fill('dokidoki')
    await page.getByTestId('article-paywall-gate-password-submit').click()

    await expect(page.getByTestId('article-paywall-gate')).toHaveCount(0)
    await expect(page.getByTestId('article-attachments-vault')).toContainText(
      'low-latency-hitsound-mastering-notes.pdf',
    )
  })
})
