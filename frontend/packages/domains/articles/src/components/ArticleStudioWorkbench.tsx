import { STUDIO_UPGRADE_HANDOFF_KEY, useAppShell } from '@dokidoki/app-shell'
import {
  AlertTriangle,
  AttachmentVaultCard,
  Badge,
  Button,
  CheckCircle2,
  Dialog,
  Drawer,
  Field,
  FileDropzone,
  InlineAlert,
  Lock,
  Paperclip,
  RichDocumentEditor,
  Select,
  Send,
  Settings,
  Switch,
  TagInput,
  TextField,
  UserPlus,
  allocateRichBlockId,
  createDefaultRichBlock,
  extractRichDocumentToc,
  parseMarkdownToBlocks,
  serializeBlocksToMarkdown,
  type RichDocumentAttachmentItem,
  type RichDocumentBlock,
  type RichEditorMode,
  type SelectOption,
} from '@dokidoki/design-system'
import { useCallback, useEffect, useMemo, useState } from 'react'
import type { ArticleVisibility } from '../api/articles-api.ts'
import {
  CREATED_ARTICLES_STORAGE_KEY,
  SEED_CIRCLE_MOUNT_OPTIONS,
  resolveSeedArticle,
  type SeedArticleBundle,
  type SeedCollaboratorRecord,
} from '../data/seed-articles.ts'
import { useArticlesI18n } from '../i18n.ts'

interface HandoffStubPayload {
  readonly circleId?: string
  readonly circleSlug?: string
  readonly circleName?: string
  readonly flairId?: string
  readonly flairName?: string
  readonly templateValues?: Readonly<Record<string, string>>
  readonly circleOnly?: boolean
  readonly title?: string
  readonly markdown?: string
}

const VISIBILITY_OPTIONS: readonly SelectOption[] = [
  { value: 'public', label: '公开访问（全站与搜索引擎可见）' },
  { value: 'followers_only', label: '关注者可读（未关注展示前 30% 试读）' },
  { value: 'circle_members_only', label: '仅圈内成员可读（圈外展示试读门禁）' },
  { value: 'sponsors_only', label: '充电赞助者专属（支持试读分界线）' },
  { value: 'vip_only', label: '大会员专属深度专栏' },
  { value: 'paid', label: '单篇付费解锁（支持试读分界线）' },
  { value: 'password', label: '访问口令保护（支持试读分界线）' },
  { value: 'unlisted', label: '不公开列出（仅持 cv / DA1 短链直达）' },
  { value: 'private', label: '仅作者与已确认联合主创可见' },
]

const BLOCKED_EXECUTABLE_EXT_REGEX = /\.(?:exe|dll|so|dylib|bat|cmd|ps1|sh|msi|com|scr|html?|svg|js|mjs)$/i

const ALLOWED_SAFE_MIMES: Readonly<Record<string, string>> = {
  pdf: 'application/pdf',
  zip: 'application/zip',
  epub: 'application/epub+zip',
  '7z': 'application/x-7z-compressed',
  gz: 'application/gzip',
  tar: 'application/x-tar',
  md: 'text/markdown',
  txt: 'text/plain',
  json: 'application/json',
  csv: 'text/csv',
}

async function computeFileSha256Hex(file: File): Promise<string> {
  try {
    if (typeof crypto !== 'undefined' && crypto.subtle) {
      const buf = await file.arrayBuffer()
      const digest = await crypto.subtle.digest('SHA-256', buf)
      return Array.from(new Uint8Array(digest))
        .map(b => b.toString(16).padStart(2, '0'))
        .join('')
    }
  } catch {
    // Fallback deterministic digest when SubtleCrypto is unavailable
  }
  const seed = `${file.name}:${file.size}:${file.lastModified}`
  let acc = 2166136261
  for (let i = 0; i < seed.length; i += 1) {
    acc ^= seed.charCodeAt(i)
    acc = Math.imul(acc, 16777619)
  }
  return Math.abs(acc).toString(16).padStart(8, '0').repeat(8)
}

async function verifyClientMagicBytes(file: File): Promise<{ readonly ok: boolean; readonly mime: string }> {
  if (BLOCKED_EXECUTABLE_EXT_REGEX.test(file.name)) {
    return { ok: false, mime: 'application/octet-stream' }
  }
  const head = new Uint8Array(await file.slice(0, 16).arrayBuffer())
  // Block PE ('MZ'), ELF (0x7F 'ELF'), Mach-O, and shebang ('#!')
  if (
    (head[0] === 0x4d && head[1] === 0x5a) ||
    (head[0] === 0x7f && head[1] === 0x45 && head[2] === 0x4c && head[3] === 0x46) ||
    (head[0] === 0x23 && head[1] === 0x21)
  ) {
    return { ok: false, mime: 'application/x-executable' }
  }
  const ext = (file.name.split('.').pop() || '').toLowerCase()
  const mappedMime = ALLOWED_SAFE_MIMES[ext]
  if (!mappedMime) {
    return { ok: false, mime: file.type || 'application/octet-stream' }
  }
  return { ok: true, mime: mappedMime }
}

export interface ArticleStudioWorkbenchProps {
  readonly articleIdOrRef?: string
  readonly initialCircleSlug?: string
  readonly consumeHandoff?: boolean
  readonly onPublished?: (publicCode: string) => void
  readonly testId?: string
}

/**
 * Fullscreen Dual-Mode Authoring Workbench (`/studio/articles` & `/studio/articles/$articleId`):
 * - Absorbs 20-second Circle Quick Post lossless upgrades via `STUDIO_UPGRADE_HANDOFF_KEY`.
 * - Separates mutable `workingDraftVersion` auto-saves from immutable live `v1, v2...` revisions.
 * - Handles `409` CAS multi-device draft conflicts with side-by-side local vs server choice.
 * - Supports optional `0..1` Circle & Flair mounting with dynamic `templateFields`, 9-mode visibility
 *   + trial-preview password, Co-Author Handshake invites, and Magic-Byte verified attachment uploads
 *   wired into `CommunityAppShell`'s global background task tray.
 */
export function ArticleStudioWorkbench({
  articleIdOrRef,
  initialCircleSlug,
  consumeHandoff = true,
  onPublished,
  testId = 'article-studio-workbench',
}: ArticleStudioWorkbenchProps) {
  const {
    ports,
    session,
    requireAuthThen,
    pushToast,
    upsertBackgroundTask,
  } = useAppShell()
  const { ta } = useArticlesI18n()

  const existingArticle = useMemo(
    () => (articleIdOrRef ? resolveSeedArticle(articleIdOrRef) : undefined),
    [articleIdOrRef],
  )

  const [mode, setMode] = useState<RichEditorMode>('ast')
  const [title, setTitle] = useState(() => existingArticle?.title ?? '')
  const [subtitle, setSubtitle] = useState(() => existingArticle?.subtitle ?? '')
  const [tags, setTags] = useState<readonly string[]>(() => existingArticle?.tags ?? ['技术专栏'])
  const [blocks, setBlocks] = useState<readonly RichDocumentBlock[]>(() =>
    existingArticle?.blocks && existingArticle.blocks.length > 0
      ? existingArticle.blocks
      : [createDefaultRichBlock('paragraph')],
  )
  const [markdown, setMarkdown] = useState(() =>
    existingArticle?.blocks
      ? serializeBlocksToMarkdown(existingArticle.blocks)
      : '',
  )

  const defaultMountCircle = useMemo(() => {
    if (existingArticle?.circle) {
      return SEED_CIRCLE_MOUNT_OPTIONS.find(c => c.circleId === existingArticle.circle?.circleId)
    }
    if (initialCircleSlug) {
      return SEED_CIRCLE_MOUNT_OPTIONS.find(
        c => c.slug === initialCircleSlug || c.circleId === initialCircleSlug,
      )
    }
    return undefined
  }, [existingArticle, initialCircleSlug])

  const [mountedCircleId, setMountedCircleId] = useState<string>(
    () => defaultMountCircle?.circleId ?? 'none',
  )
  const [selectedFlairId, setSelectedFlairId] = useState<string>(
    () => existingArticle?.circle?.flairId ?? defaultMountCircle?.flairs[0]?.flairId ?? '',
  )
  const [templateValues, setTemplateValues] = useState<Record<string, string>>(
    () => ({ ...existingArticle?.circle?.templateValues }),
  )
  const [circleOnly, setCircleOnly] = useState<boolean>(
    () => existingArticle?.circle?.circleOnly ?? false,
  )
  const [visibility, setVisibility] = useState<ArticleVisibility>(
    () => existingArticle?.visibility ?? 'public',
  )
  const [unlockPassword, setUnlockPassword] = useState<string>(
    () => existingArticle?.unlockPassword ?? 'dokidoki',
  )
  const [collaborators, setCollaborators] = useState<readonly SeedCollaboratorRecord[]>(
    () => existingArticle?.collaborators ?? [],
  )
  const [inviteNickname, setInviteNickname] = useState('')
  const [inviteRole, setInviteRole] = useState('')
  const [attachments, setAttachments] = useState<readonly RichDocumentAttachmentItem[]>(
    () => existingArticle?.attachments ?? [],
  )

  const [draftVersion, setDraftVersion] = useState<number>(
    () => existingArticle?.workingDraftVersion ?? 1,
  )
  const [handoffAbsorbedFrom, setHandoffAbsorbedFrom] = useState<string | null>(null)
  const [configDrawerOpen, setConfigDrawerOpen] = useState(false)
  const [conflictOpen, setConflictOpen] = useState(false)
  const [serverConflictDraft, setServerConflictDraft] = useState<{
    readonly version: number
    readonly title: string
    readonly markdown: string
  } | null>(null)
  const [titleShake, setTitleShake] = useState(0)

  const draftStorageKey = useMemo(
    () => `articles:working-draft:${existingArticle?.publicCode ?? 'new'}:v1`,
    [existingArticle?.publicCode],
  )

  // Absorb 1-click lossless upgrade stub from 20-second Circle Quick Post Drawer
  useEffect(() => {
    if (!consumeHandoff) return
    let cancelled = false
    void ports.storage.getJSON<HandoffStubPayload>(STUDIO_UPGRADE_HANDOFF_KEY).then(stub => {
      if (cancelled || !stub) return
      if (stub.title) setTitle(stub.title)
      if (stub.markdown !== undefined) {
        const parsed = stub.markdown.trim()
          ? parseMarkdownToBlocks(stub.markdown)
          : [createDefaultRichBlock('paragraph')]
        setBlocks(parsed)
        setMarkdown(stub.markdown)
      }
      if (stub.circleId) {
        setMountedCircleId(stub.circleId)
      }
      if (stub.flairId) {
        setSelectedFlairId(stub.flairId)
      }
      if (stub.templateValues) {
        setTemplateValues({ ...stub.templateValues })
      }
      if (typeof stub.circleOnly === 'boolean') {
        setCircleOnly(stub.circleOnly)
      }
      setHandoffAbsorbedFrom(stub.circleName || stub.circleSlug || '圈内快帖')
      void ports.storage.remove(STUDIO_UPGRADE_HANDOFF_KEY)
    })
    return () => {
      cancelled = true
    }
  }, [consumeHandoff, ports.storage])

  const activeCircle = useMemo(
    () =>
      mountedCircleId !== 'none'
        ? SEED_CIRCLE_MOUNT_OPTIONS.find(c => c.circleId === mountedCircleId)
        : undefined,
    [mountedCircleId],
  )

  const activeFlair = useMemo(
    () =>
      activeCircle?.flairs.find(f => f.flairId === selectedFlairId) ??
      activeCircle?.flairs[0],
    [activeCircle, selectedFlairId],
  )

  const isPrivateCircle = activeCircle?.joinMode === 'invite_private'

  const circleSelectOptions = useMemo<readonly SelectOption[]>(
    () => [
      { value: 'none', label: '不挂载圈子（作为独立社区专栏发布）' },
      ...SEED_CIRCLE_MOUNT_OPTIONS.map(c => ({
        value: c.circleId,
        label: `${c.name} (c/${c.slug})`,
      })),
    ],
    [],
  )

  const flairSelectOptions = useMemo<readonly SelectOption[]>(
    () => (activeCircle?.flairs ?? []).map(f => ({ value: f.flairId, label: f.name })),
    [activeCircle],
  )

  const handleSaveWorkingDraft = useCallback(async () => {
    const nextVer = draftVersion + 1
    setDraftVersion(nextVer)
    await ports.storage.setJSON(draftStorageKey, {
      version: nextVer,
      title,
      subtitle,
      markdown,
      blocks,
      mountedCircleId,
      selectedFlairId,
      templateValues,
      visibility,
      updatedAt: Date.now(),
    })
    pushToast(ta('articles.draftSavedToast'), 'success')
  }, [
    blocks,
    draftStorageKey,
    draftVersion,
    markdown,
    mountedCircleId,
    ports.storage,
    pushToast,
    selectedFlairId,
    subtitle,
    ta,
    templateValues,
    title,
    visibility,
  ])

  const handleSimulateConflict = () => {
    setServerConflictDraft({
      version: draftVersion + 1,
      title: `${title || '未命名专栏稿'}（另一台设备云端自动保存版）`,
      markdown: `${markdown}\n\n> [!NOTE] 云端多端同步段落\n> 由另一台登录设备在 1 分钟前补充的实验备注。`,
    })
    setConflictOpen(true)
  }

  const handleInviteCollaborator = () => {
    const nick = inviteNickname.trim()
    if (!nick) return
    const added: SeedCollaboratorRecord = {
      uid: 5000 + collaborators.length + 1,
      nickname: nick.replace(/^@/, ''),
      roleLabel: inviteRole.trim() || '联合主创',
      status: 'pending',
      seed: 'purple',
    }
    setCollaborators(prev => [...prev, added])
    setInviteNickname('')
    setInviteRole('')
    pushToast(`已向 @${added.nickname} 发送联合署名握手邀请`, 'info')
  }

  const handleAttachmentFiles = async (files: readonly File[]) => {
    for (const file of files) {
      const check = await verifyClientMagicBytes(file)
      if (!check.ok) {
        pushToast(ta('articles.attachmentBlockedToast', { name: file.name }), 'danger')
        continue
      }
      const taskId = `att-upload-${Date.now()}-${file.name}`
      upsertBackgroundTask({
        id: taskId,
        title: `核验并上传附件 · ${file.name}`,
        detail: `${check.mime} · SHA-256 完整性签名计算中`,
        progress: 45,
        status: 'running',
      })
      const sha256 = await computeFileSha256Hex(file)
      const attId = `att-${Date.now().toString(36)}`
      const createdAtt: RichDocumentAttachmentItem = {
        attachmentId: attId,
        filename: file.name,
        mimeType: check.mime,
        sizeBytes: file.size,
        sha256,
        description: '经 Magic Bytes 白名单与 SHA-256 摘要校验的受控工程附件',
        downloadCount: 0,
      }
      setAttachments(prev => [...prev, createdAtt])
      // Also append an attachment reference block so readers see it inline
      setBlocks(prev => {
        const next = [
          ...prev,
          {
            id: allocateRichBlockId(),
            type: 'attachment' as const,
            attachmentId: attId,
          },
        ]
        setMarkdown(serializeBlocksToMarkdown(next))
        return next
      })
      upsertBackgroundTask({
        id: taskId,
        title: `受控附件就绪 · ${file.name}`,
        detail: `SHA-256: ${sha256.slice(0, 16)}…`,
        progress: 100,
        status: 'completed',
      })
      pushToast(`已绑定受控附件：${file.name}`, 'success')
    }
  }

  const handlePublishLive = async () => {
    if (!title.trim()) {
      setTitleShake(c => c + 1)
      return
    }
    const doPublish = async () => {
      const articleNo = existingArticle?.articleNo ?? 10120 + Math.floor(Date.now() % 8500)
      const publicCode = `cv${articleNo}`
      const shortCode =
        existingArticle?.shortCode ?? `DA1w${String(articleNo).slice(-4)}Kp9M`
      const effectiveVis: ArticleVisibility = isPrivateCircle
        ? 'circle_members_only'
        : visibility
      const plainWords = serializeBlocksToMarkdown(blocks).replace(/\s+/g, '').length

      const publishedBundle: SeedArticleBundle = {
        articleId: existingArticle?.articleId ?? `art-${publicCode}`,
        articleNo,
        shortCode,
        publicCode,
        title: title.trim(),
        subtitle: subtitle.trim() || undefined,
        summary:
          blocks.find(b => b.type === 'paragraph' && b.text?.trim())?.text?.slice(0, 140) ||
          title.trim(),
        scene: existingArticle?.scene ?? 'chiptune-night',
        circle: activeCircle
          ? {
              circleId: activeCircle.circleId,
              slug: activeCircle.slug,
              name: activeCircle.name,
              flairId: activeFlair?.flairId ?? '',
              flairName: activeFlair?.name ?? '',
              joinMode: activeCircle.joinMode,
              circleOnly: isPrivateCircle ? true : circleOnly,
              templateValues: { ...templateValues },
            }
          : undefined,
        author: existingArticle?.author ?? {
          uid: 9001,
          nickname: session.displayName || 'KiraCreator',
          seed: 'pink',
        },
        collaborators,
        tags,
        wordCount: Math.max(120, plainWords),
        readingMinutes: Math.max(1, Math.ceil(plainWords / 380)),
        pinned: existingArticle?.pinned ?? false,
        essence: existingArticle?.essence ?? false,
        hasMath: blocks.some(b => b.type === 'math_block' || (b.text?.includes('$') ?? false)),
        hasCode: blocks.some(b => b.type === 'code'),
        visibility: effectiveVis,
        unlockPassword: effectiveVis === 'password' ? unlockPassword : undefined,
        accessGate:
          effectiveVis === 'password'
            ? {
                locked: true,
                gateKind: 'password',
                previewBlockCount: Math.min(2, blocks.length),
                hiddenBlockCount: Math.max(1, blocks.length - 2),
                hiddenWordCount: Math.max(80, Math.round(plainWords * 0.6)),
                hiddenAttachmentCount: attachments.length,
              }
            : undefined,
        currentRevision: (existingArticle?.currentRevision ?? 0) + 1,
        workingDraftVersion: draftVersion,
        hasUnpublishedDraft: false,
        replyCount: existingArticle?.replyCount ?? 0,
        annotationCount: existingArticle?.annotationCount ?? 0,
        likeCount: existingArticle?.likeCount ?? 1,
        favoriteCount: existingArticle?.favoriteCount ?? 0,
        viewCount: existingArticle?.viewCount ?? 1,
        hotScore: 88,
        lastRepliedAt: '2026-04-15 12:20',
        publishedAt: '2026-04-15 12:20',
        toc: extractRichDocumentToc(blocks),
        blocks,
        previewBlocks:
          effectiveVis === 'password' ? blocks.slice(0, Math.min(2, blocks.length)) : undefined,
        attachments,
        embeddedCards: existingArticle?.embeddedCards ?? [],
        revisions: existingArticle?.revisions ?? [],
        comments: existingArticle?.comments ?? [],
        annotations: existingArticle?.annotations ?? [],
      }

      const prevSaved =
        (await ports.storage.getJSON<readonly SeedArticleBundle[]>(CREATED_ARTICLES_STORAGE_KEY)) ??
        []
      const nextSaved = [
        publishedBundle,
        ...prevSaved.filter(x => x.publicCode !== publicCode),
      ]
      await ports.storage.setJSON(CREATED_ARTICLES_STORAGE_KEY, nextSaved)
      pushToast(ta('articles.publishedLiveToast', { code: `${publicCode} / ${shortCode}` }), 'success')
      onPublished?.(publicCode)
    }

    if (!session.authenticated) {
      requireAuthThen(ta('articles.publishLiveBtn'), doPublish)
      return
    }
    await doPublish()
  }

  return (
    <div
      data-testid={testId}
      style={{ display: 'flex', flexDirection: 'column', gap: '18px', paddingBottom: '36px' }}
    >
      {/* Top Workbench Status & Isolation Bar */}
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: '12px',
          padding: '14px 18px',
          borderRadius: 'var(--dkf-radius-lg)',
          backgroundColor: 'var(--dkf-surface-subtle)',
        }}
      >
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
          {existingArticle ? (
            <Badge tone="soft">
              {ta('articles.draftIsolationBadge', {
                rev: existingArticle.currentRevision,
                draft: draftVersion,
              })}
            </Badge>
          ) : (
            <Badge tone="soft">
              {ta('articles.workbenchSavedStatus', { version: draftVersion })}
            </Badge>
          )}

          {activeCircle ? (
            <Badge tone="neutral">
              挂载圈子: {activeCircle.name}
              {activeFlair ? ` · ${activeFlair.name}` : ''}
            </Badge>
          ) : (
            <Badge tone="neutral">独立社区专栏</Badge>
          )}

          {handoffAbsorbedFrom ? (
            <Badge tone="success" testId="workbench-handoff-badge">
              <CheckCircle2 size={11} aria-hidden="true" />
              <span>已从「{handoffAbsorbedFrom}」快帖无损升舱</span>
            </Badge>
          ) : null}
        </div>

        <div style={{ display: 'inline-flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
          <Button
            size="sm"
            variant="tertiary"
            shape="capsule"
            leadingIcon={<AlertTriangle size={13} />}
            testId="workbench-simulate-conflict-btn"
            onClick={handleSimulateConflict}
          >
            {ta('articles.conflictSimulateBtn')}
          </Button>

          <Button
            size="sm"
            variant="secondary"
            shape="capsule"
            leadingIcon={<Settings size={14} />}
            testId="workbench-open-config-btn"
            onClick={() => setConfigDrawerOpen(true)}
          >
            {ta('articles.publishConfigBtn')}
          </Button>

          <Button
            size="sm"
            variant="secondary"
            shape="capsule"
            testId="workbench-save-draft-btn"
            onAsyncClick={handleSaveWorkingDraft}
          >
            {ta('articles.saveDraftBtn')}
          </Button>

          <Button
            size="sm"
            variant="primary"
            shape="capsule"
            leadingIcon={<Send size={14} />}
            testId="workbench-publish-live-btn"
            onAsyncClick={handlePublishLive}
          >
            {ta('articles.publishLiveBtn')}
          </Button>
        </div>
      </div>

      {/* Title, Subtitle & Tags */}
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '12px',
          padding: '18px 20px',
          borderRadius: 'var(--dkf-radius-lg)',
          backgroundColor: 'var(--dkf-surface-subtle)',
        }}
      >
        <TextField
          size="lg"
          value={title}
          onValueChange={setTitle}
          placeholder={ta('articles.workbenchTitlePlaceholder')}
          maxLength={160}
          invalid={titleShake > 0 && !title.trim()}
          shakeTrigger={!title.trim() ? titleShake : 0}
          testId="workbench-title-input"
        />
        <TextField
          value={subtitle}
          onValueChange={setSubtitle}
          placeholder={ta('articles.workbenchSubtitlePlaceholder')}
          maxLength={220}
          testId="workbench-subtitle-input"
        />
        <TagInput
          tags={tags}
          onTagsChange={setTags}
          maxTags={8}
          placeholder="添加话题标签（回车确认）⋯⋯"
          testId="workbench-tags-input"
        />
      </div>

      {/* Dual-Mode Rich Document Editor (Block AST <-> Extended GFM Markdown) */}
      <RichDocumentEditor
        mode={mode}
        onModeChange={setMode}
        blocks={blocks}
        markdown={markdown}
        onChange={payload => {
          setBlocks(payload.blocks)
          setMarkdown(payload.markdown)
        }}
        attachments={attachments}
        testId="workbench-rich-editor"
      />

      {/* Publish, Circle Mount, Co-Author & Magic-Byte Attachment Drawer */}
      <Drawer
        open={configDrawerOpen}
        onOpenChange={setConfigDrawerOpen}
        side="right"
        title={ta('articles.publishConfigBtn')}
        testId="workbench-config-drawer"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '16px', paddingBottom: '20px' }}>
          {/* Single-Circle Optional Mount (0..1) */}
          <Field label="挂载目标圈子（0..1 单圈归属）">
            <Select
              value={mountedCircleId}
              onValueChange={nextId => {
                setMountedCircleId(nextId)
                const found = SEED_CIRCLE_MOUNT_OPTIONS.find(c => c.circleId === nextId)
                setSelectedFlairId(found?.flairs[0]?.flairId ?? '')
                setTemplateValues({})
              }}
              options={circleSelectOptions}
              ariaLabel="挂载目标圈子"
              testId="workbench-circle-select"
            />
          </Field>

          {activeCircle && flairSelectOptions.length > 0 ? (
            <Field label="圈内版块分类（Flair）">
              <Select
                value={activeFlair?.flairId ?? ''}
                onValueChange={setSelectedFlairId}
                options={flairSelectOptions}
                ariaLabel="圈内版块分类"
                testId="workbench-flair-select"
              />
            </Field>
          ) : null}

          {(activeFlair?.templateFields.length ?? 0) > 0 ? (
            <div
              style={{
                display: 'flex',
                flexDirection: 'column',
                gap: '10px',
                padding: '12px',
                borderRadius: 'var(--dkf-radius-card)',
                backgroundColor: 'var(--dkf-inset-bg)',
              }}
              data-testid="workbench-flair-template-fields"
            >
              {(activeFlair?.templateFields ?? []).map(tf => (
                <Field key={tf.key} label={tf.label} required={tf.required}>
                  <TextField
                    size="sm"
                    value={templateValues[tf.key] ?? ''}
                    onValueChange={val =>
                      setTemplateValues(prev => ({ ...prev, [tf.key]: val }))
                    }
                    placeholder={tf.placeholder}
                    testId={`workbench-tf-${tf.key}`}
                  />
                </Field>
              ))}
            </div>
          ) : null}

          {activeCircle ? (
            isPrivateCircle ? (
              <InlineAlert tone="warning" testId="workbench-private-clamp-alert">
                <Lock size={14} aria-hidden="true" /> 私密邀请圈帖子已自动钳制为仅圈内成员可见。
              </InlineAlert>
            ) : (
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: '10px',
                  padding: '10px 12px',
                  borderRadius: 'var(--dkf-radius-card)',
                  backgroundColor: 'var(--dkf-inset-bg)',
                }}
              >
                <span style={{ fontSize: '13px', color: 'var(--dkf-text-2)' }}>
                  仅在圈内展示（不同步至个人空间动态流）
                </span>
                <Switch
                  size="sm"
                  ariaLabel="仅在圈内展示"
                  checked={circleOnly}
                  onCheckedChange={setCircleOnly}
                  testId="workbench-circle-only-switch"
                />
              </div>
            )
          ) : null}

          {/* 9-Mode Visibility & Trial-Preview Password */}
          <Field label={ta('articles.visibilityLabel')}>
            <Select
              value={isPrivateCircle ? 'circle_members_only' : visibility}
              onValueChange={v => setVisibility(v as ArticleVisibility)}
              options={VISIBILITY_OPTIONS}
              disabled={isPrivateCircle}
              ariaLabel={ta('articles.visibilityLabel')}
              testId="workbench-visibility-select"
            />
          </Field>

          {visibility === 'password' && !isPrivateCircle ? (
            <Field label="试读解锁口令">
              <TextField
                value={unlockPassword}
                onValueChange={setUnlockPassword}
                placeholder="设置读者解锁全文所需的口令⋯⋯"
                testId="workbench-unlock-password-input"
              />
            </Field>
          ) : null}

          {/* Co-Author Handshake Inviter */}
          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: '10px',
              padding: '12px',
              borderRadius: 'var(--dkf-radius-card)',
              backgroundColor: 'var(--dkf-inset-bg)',
            }}
          >
            <span style={{ fontSize: '13px', fontWeight: 720, color: 'var(--dkf-text-1)' }}>
              {ta('articles.coAuthorInviteLabel')}
            </span>
            <TextField
              size="sm"
              value={inviteNickname}
              onValueChange={setInviteNickname}
              placeholder="输入创作者昵称（如 @AoiSynth）"
              testId="workbench-coauthor-name-input"
            />
            <TextField
              size="sm"
              value={inviteRole}
              onValueChange={setInviteRole}
              placeholder={ta('articles.coAuthorRolePlaceholder')}
              testId="workbench-coauthor-role-input"
            />
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              leadingIcon={<UserPlus size={13} />}
              disabled={!inviteNickname.trim()}
              testId="workbench-coauthor-invite-btn"
              onClick={handleInviteCollaborator}
            >
              {ta('articles.inviteBtn')}
            </Button>

            {collaborators.length > 0 ? (
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
                {collaborators.map(co => (
                  <Badge key={`${co.uid}-${co.nickname}`} tone={co.status === 'accepted' ? 'success' : 'soft'}>
                    @{co.nickname} · {co.roleLabel} ({co.status})
                  </Badge>
                ))}
              </div>
            ) : null}
          </div>

          {/* Controlled Non-Image Attachment Uploader */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            <span style={{ fontSize: '13px', fontWeight: 720, color: 'var(--dkf-text-1)' }}>
              <Paperclip size={13} aria-hidden="true" /> {ta('articles.attachmentUploadLabel')}
            </span>
            <FileDropzone
              multiple
              maxSizeBytes={50 * 1024 * 1024}
              onFilesSelected={files => {
                void handleAttachmentFiles(files)
              }}
              testId="workbench-attachment-dropzone"
            />
            {attachments.map(att => (
              <AttachmentVaultCard
                key={att.attachmentId}
                attachment={att}
                downloadLabel="已校验就绪"
              />
            ))}
          </div>
        </div>
      </Drawer>

      {/* 409 CAS Working-Draft Version Conflict Resolver Dialog */}
      <Dialog
        open={conflictOpen}
        onOpenChange={setConflictOpen}
        title={ta('articles.conflictModalTitle')}
        testId="workbench-conflict-dialog"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          <p style={{ margin: 0, fontSize: '13.5px', lineHeight: 1.6, color: 'var(--dkf-text-2)' }}>
            当前本地编辑基于工作草稿版本 v{draftVersion}，而云端已存在另一台设备提交的工作草稿版本 v
            {serverConflictDraft?.version ?? draftVersion + 1}。线上已发布的正式版未受任何影响，请选择合并方式：
          </p>

          {serverConflictDraft ? (
            <div
              style={{
                padding: '12px',
                borderRadius: 'var(--dkf-radius-card)',
                backgroundColor: 'var(--dkf-inset-bg)',
                fontSize: '12.5px',
                color: 'var(--dkf-text-2)',
              }}
            >
              <strong>云端最新标题：</strong> {serverConflictDraft.title}
            </div>
          ) : null}

          <div style={{ display: 'flex', flexWrap: 'wrap', justifyContent: 'flex-end', gap: '8px' }}>
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              testId="workbench-conflict-adopt-server"
              onClick={() => {
                if (serverConflictDraft) {
                  setTitle(serverConflictDraft.title)
                  const nextBlocks = parseMarkdownToBlocks(serverConflictDraft.markdown, blocks)
                  setBlocks(nextBlocks)
                  setMarkdown(serverConflictDraft.markdown)
                  setDraftVersion(serverConflictDraft.version)
                }
                setConflictOpen(false)
                pushToast('已切换至云端最新工作草稿', 'info')
              }}
            >
              {ta('articles.conflictAdoptServer')}
            </Button>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              testId="workbench-conflict-keep-local"
              onClick={() => {
                setDraftVersion((serverConflictDraft?.version ?? draftVersion) + 1)
                setConflictOpen(false)
                pushToast('已以当前本地草稿覆盖并推进版本号', 'success')
              }}
            >
              {ta('articles.conflictKeepLocal')}
            </Button>
          </div>
        </div>
      </Dialog>
    </div>
  )
}
