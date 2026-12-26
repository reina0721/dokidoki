import { expect, test } from '@playwright/test'
import { mockConsole } from './mock-console.ts'

test('inspects unified circle-mounted articles with co-authors, SHA-256 attachments, structured AST blocks, and revision diffs', async ({ page }) => {
  const articleSummary = {
    articleId: 'art-unified-42',
    articleNo: 10042,
    shortCode: 'DA1x9k2p7m3q',
    title: 'OKLab Optical Acrylic Material Study',
    summary: 'Unified rich document mounted on shader-craft circle',
    authorUid: 42,
    collaboratorUids: [108],
    circleId: 'circle-shader',
    circle: {
      circleId: 'circle-shader',
      slug: 'shader-craft',
      name: 'Shader Craft Lab',
      flairId: 'flair-paper',
      flairName: 'Technical Paper',
    },
    circleOnly: false,
    flagged: true,
    hasMath: true,
    hasCode: true,
    attachmentCount: 1,
    tags: ['oklab', 'shaders'],
    tagIds: [],
    status: 'published',
    visibility: 'password',
    ageRating: 'all',
    currentRevision: 2,
    wordCount: 1850,
    youthPoolApproved: true,
    createdAt: '2026-03-01T10:00:00Z',
  }

  const articleDetail = {
    ...articleSummary,
    publishReviewMode: 'risk_tiered',
    templateValues: {
      renderer: 'WebGPU WGSL',
    },
    collaborators: [
      {
        uid: 108,
        roleLabel: 'Shader Verification Co-Author',
        status: 'accepted',
        user: { uid: 108, nickname: 'KiraLab' },
      },
    ],
    attachments: [
      {
        attachmentId: 'att-wgsl-01',
        filename: 'oklab-lut-samples.zip',
        mimeType: 'application/zip',
        sizeBytes: 32768,
        sha256: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855',
        downloadCount: 19,
      },
    ],
    format: 'ast',
    markdown: '',
    sanitizedHtml: '<p>Rendered OKLab optical preview body</p>',
    astBlocks: [
      {
        id: 'blk-math-01',
        type: 'math_block',
        text: 'L_{ok} = \\sqrt[3]{0.8189 R + 0.3618 G - 0.1288 B}',
      },
      {
        id: 'blk-paywall-01',
        type: 'paywall_divider',
      },
      {
        id: 'blk-code-01',
        type: 'code',
        language: 'wgsl',
        filename: 'acrylic.wgsl',
        highlightLines: '2-4',
        text: '@fragment fn main() -> @location(0) vec4<f32> { return vec4<f32>(1.0); }',
      },
    ],
  }

  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/articles': [articleSummary],
    '/api/v1/admin/articles/art-unified-42': articleDetail,
    '/api/v1/articles/art-unified-42/revisions/1/diff/2': {
      articleId: 'art-unified-42',
      fromRevision: 1,
      toRevision: 2,
      summary: { addedChars: 140, removedChars: 18, changeCount: 3 },
      segments: [
        { op: 'equal', text: 'OKLab base ' },
        { op: 'insert', text: '+ physical paywall truncation' },
      ],
    },
  })

  await page.goto('/community/content?tab=articles&status=published&venue=circle')

  const row = page.getByRole('row').filter({ hasText: 'OKLab Optical Acrylic Material Study' })
  await expect(row).toBeVisible()
  await expect(row).toContainText('cv10042 · DA1x9k2p7m3q')
  await expect(row).toContainText('Shader Craft Lab')
  await expect(row).toContainText('+1 co-authors')

  await row.getByRole('button', { name: 'Review', exact: true }).click()
  const drawer = page.getByRole('dialog')
  await expect(drawer).toBeVisible()
  await expect(drawer.getByText('KiraLab (#108)')).toBeVisible()
  await expect(drawer.getByText('oklab-lut-samples.zip')).toBeVisible()
  await expect(drawer.getByText('WebGPU WGSL')).toBeVisible()
  await expect(drawer.getByText('Rendered OKLab optical preview body')).toBeVisible()

  await drawer.getByRole('radio', { name: 'Structured AST Blocks' }).click()
  await expect(drawer.getByText('Paywall Trial-Preview Divider')).toBeVisible()
  await expect(drawer.getByText('acrylic.wgsl')).toBeVisible()

  await drawer.getByRole('radio', { name: 'Revision Diff' }).click()
  await expect(drawer.getByText('+140 / -18 chars (3 changes) from v1 to v2')).toBeVisible()
})

test('audits circle autonomous moderation logs and cross-links to circle-mounted articles', async ({ page }) => {
  const circle = {
    circleId: 'circle-shader',
    slug: 'shader-craft',
    name: 'Shader Craft Lab',
    description: 'Dedicated circle for real-time rendering and anime NPR shaders.',
    rules: '1. Cite primary papers.\n2. Attach reproducible shaders.',
    category: 'tech',
    joinMode: 'open',
    status: 'active',
    ownerUid: 42,
    memberCount: 320,
    postCount: 48,
    createdAt: '2026-02-10T08:00:00Z',
  }

  await mockConsole(page, 'authenticated', {
    '/api/v1/admin/circles': [circle],
    '/api/v1/circles/circle-shader': circle,
    '/api/v1/circles/circle-shader/mod-logs': [
      {
        logId: 'modlog-01',
        circleId: 'circle-shader',
        actorUid: 42,
        actor: { uid: 42, nickname: 'LeadMod' },
        action: 'eject_post',
        targetType: 'article',
        targetId: 'cv10051',
        reason: 'Off-topic general chat detached non-destructively to personal space',
        createdAt: '2026-03-02T12:00:00Z',
      },
    ],
    '/api/v1/admin/articles': [],
  })

  await page.goto('/community/structure?tab=circles')
  const row = page.getByRole('row').filter({ hasText: 'Shader Craft Lab' })
  await expect(row).toBeVisible()
  await row.getByRole('button', { name: 'Review', exact: true }).click()

  const drawer = page.getByRole('dialog')
  await expect(drawer).toBeVisible()
  await expect(drawer.getByText('eject_post · article:cv10051')).toBeVisible()
  await expect(drawer.getByText(/Off-topic general chat detached non-destructively/)).toBeVisible()

  await drawer.getByRole('button', { name: 'View Mounted Posts', exact: true }).click()
  await expect(page).toHaveURL(/\/community\/content\?.*tab=articles.*venue=circle.*circleId=circle-shader/)
})
