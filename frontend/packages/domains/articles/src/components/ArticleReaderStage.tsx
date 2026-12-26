import { useAppShell } from '@dokidoki/app-shell'
import {
  AnimatedStateIcon,
  AttachmentVaultCard,
  Avatar,
  Badge,
  BookOpen,
  Button,
  COVER_SCENE_ACCENT_HEX,
  CopyButton,
  CoverAtmosphereScope,
  Drawer,
  Edit3,
  EditorialCardSubAction,
  EmptyState,
  Field,
  History,
  MessageCircle,
  Paperclip,
  PaywallGateCard,
  ProgressBar,
  Quote,
  QuoteSharePosterModal,
  ReaderTypographyPopover,
  RichDocumentRenderer,
  RollingNumber,
  SectionHeader,
  Send,
  ShadingIcon,
  StatusStage,
  Switch,
  Tag,
  TextField,
  Textarea,
  Users,
  DEFAULT_READER_TYPOGRAPHY_PREFS,
  type ReaderTypographyPrefs,
  type RichDocumentAttachmentItem,
  type RichDocumentBlock,
  type RichSelectionActionPayload,
} from '@dokidoki/design-system'
import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  ARTICLE_UNLOCK_STORAGE_PREFIX,
  CREATED_ARTICLES_STORAGE_KEY,
  HIGHLIGHT_NOTES_STORAGE_KEY,
  READER_TYPOGRAPHY_STORAGE_KEY,
  SEED_ERRATA_LIST,
  SEED_HIGHLIGHT_NOTES,
  resolveSeedArticle,
  type SeedArticleBundle,
  type SeedErrataRecord,
  type SeedHighlightNote,
  type SeedMainComment,
  type SeedMarginAnnotation,
} from '../data/seed-articles.ts'
import { useArticlesI18n } from '../i18n.ts'

export interface ArticleReaderStageProps {
  readonly articleRef: string
  readonly onOpenCircle?: (slug: string) => void
  readonly onOpenArticle?: (articleRef: string) => void
  readonly onOpenAnthology?: (anthologyId: string) => void
  readonly onEditInWorkbench?: (publicCode: string) => void
  readonly testId?: string
}

/**
 * Luminous Acrylic Immersive Article & Circle Discussion Reader (`/articles/$articleRef`):
 * - Resolves `cv<articleNo>`, raw `<articleNo>`, 12-char `DA1...` Base58 shortcodes, or UUIDs.
 * - Supports persistent `ReaderTypographyPrefs` (`ports.storage`), sticky TOC, inline Password
 *   Trial-Preview Unlock (`PaywallGateCard`), Magic-Byte verified `AttachmentVaultCard`s,
 *   Block-Anchored Margin Annotations (`段评`, zero thread bump), Main Floor Replies with
 *   `只看楼主` & **`Sage 免顶帖`**, Structured Reader Errata, Revision Diff Drawer, and `QuoteSharePosterModal`.
 */
export function ArticleReaderStage({
  articleRef,
  onOpenCircle,
  onOpenArticle,
  onOpenAnthology,
  onEditInWorkbench,
  testId = 'article-reader-stage',
}: ArticleReaderStageProps) {
  const { ports, isDark, effectiveSeedHex, session, requireAuthThen, pushToast } = useAppShell()
  const { ta } = useArticlesI18n()

  const [storedArticles, setStoredArticles] = useState<readonly SeedArticleBundle[]>([])
  const [typography, setTypography] = useState<ReaderTypographyPrefs>(
    DEFAULT_READER_TYPOGRAPHY_PREFS,
  )
  const [scrollProgress, setScrollProgress] = useState(0)

  useEffect(() => {
    let cancelled = false
    void ports.storage.getJSON<readonly SeedArticleBundle[]>(CREATED_ARTICLES_STORAGE_KEY).then(saved => {
      if (!cancelled && Array.isArray(saved)) setStoredArticles(saved)
    })
    void ports.storage.getJSON<ReaderTypographyPrefs>(READER_TYPOGRAPHY_STORAGE_KEY).then(saved => {
      if (!cancelled && saved && saved.fontSize && saved.lineHeight && saved.measure) {
        setTypography(saved)
      }
    })
    return () => {
      cancelled = true
    }
  }, [ports.storage])

  const article = useMemo(
    () => resolveSeedArticle(articleRef, storedArticles),
    [articleRef, storedArticles],
  )

  const [unlocked, setUnlocked] = useState(false)
  const [liked, setLiked] = useState(false)
  const [likeCount, setLikeCount] = useState(() => article?.likeCount ?? 0)
  const [bookmarked, setBookmarked] = useState(false)
  const [lastRepliedAt, setLastRepliedAt] = useState(() => article?.lastRepliedAt ?? '')
  const [comments, setComments] = useState<readonly SeedMainComment[]>(() => article?.comments ?? [])
  const [annotations, setAnnotations] = useState<readonly SeedMarginAnnotation[]>(
    () => article?.annotations ?? [],
  )
  const [errataList, setErrataList] = useState<readonly SeedErrataRecord[]>(() =>
    SEED_ERRATA_LIST.filter(e => e.articleId === article?.articleId),
  )
  const [downloadsById, setDownloadsById] = useState<Readonly<Record<string, number>>>({})

  const [authorOnly, setAuthorOnly] = useState(false)
  const [sageReply, setSageReply] = useState(false)
  const [commentDraft, setCommentDraft] = useState('')

  const [activeAnnotBlockId, setActiveAnnotBlockId] = useState<string | null>(null)
  const [annotQuote, setAnnotQuote] = useState<string>('')
  const [annotDraft, setAnnotDraft] = useState<string>('')

  const [revisionsOpen, setRevisionsOpen] = useState(false)
  const [errataOpen, setErrataOpen] = useState(false)
  const [errataBlockId, setErrataBlockId] = useState('')
  const [errataOriginal, setErrataOriginal] = useState('')
  const [errataSuggested, setErrataSuggested] = useState('')
  const [errataReason, setErrataReason] = useState('')

  const [quotePosterOpen, setQuotePosterOpen] = useState(false)
  const [quotePosterText, setQuotePosterText] = useState('')

  // Re-sync local reader state when navigating between chapters or articles
  useEffect(() => {
    if (!article) return
    setLiked(false)
    setLikeCount(article.likeCount)
    setLastRepliedAt(article.lastRepliedAt)
    setComments(article.comments)
    setAnnotations(article.annotations)
    setErrataList(SEED_ERRATA_LIST.filter(e => e.articleId === article.articleId))
    setUnlocked(false)

    if (article.accessGate?.locked) {
      let cancelled = false
      void ports.storage
        .getJSON<{ readonly token: string }>(`${ARTICLE_UNLOCK_STORAGE_PREFIX}${article.articleId}`)
        .then(saved => {
          if (!cancelled && saved?.token) {
            setUnlocked(true)
          }
        })
      return () => {
        cancelled = true
      }
    }
    return undefined
  }, [article, ports.storage])

  useEffect(() => {
    if (typeof window === 'undefined') return
    const updateScroll = () => {
      const doc = document.documentElement
      const maxScroll = Math.max(1, doc.scrollHeight - window.innerHeight)
      const pct = Math.max(0, Math.min(100, Math.round((window.scrollY / maxScroll) * 100)))
      setScrollProgress(pct)
    }
    updateScroll()
    window.addEventListener('scroll', updateScroll, { passive: true })
    return () => window.removeEventListener('scroll', updateScroll)
  }, [])

  const handleTypographyChange = useCallback(
    (next: ReaderTypographyPrefs) => {
      setTypography(next)
      void ports.storage.setJSON(READER_TYPOGRAPHY_STORAGE_KEY, next)
    },
    [ports.storage],
  )

  const annotationCounts = useMemo(() => {
    const counts: Record<string, number> = {}
    for (const ann of annotations) {
      counts[ann.blockId] = (counts[ann.blockId] ?? 0) + 1
    }
    return counts
  }, [annotations])

  const hydratedAttachments = useMemo<readonly RichDocumentAttachmentItem[]>(
    () =>
      (article?.attachments ?? []).map(att => ({
        ...att,
        downloadCount: att.downloadCount + (downloadsById[att.attachmentId] ?? 0),
      })),
    [article?.attachments, downloadsById],
  )

  const displayedComments = useMemo(
    () =>
      authorOnly
        ? comments.filter(c => c.isAuthor || c.authorUid === article?.author.uid)
        : comments,
    [article?.author.uid, authorOnly, comments],
  )

  const blockAnnotations = useMemo(
    () => annotations.filter(a => a.blockId === activeAnnotBlockId),
    [activeAnnotBlockId, annotations],
  )

  if (!article) {
    return (
      <StatusStage
        code={404}
        testId="article-not-found-stage"
        title="未找到对应的专栏或圈内讨论帖"
        description={`公开编号或短码「${articleRef}」不存在或已设为私密归档。`}
        action={
          <Button variant="primary" shape="capsule" href="/?stage=community">
            返回社区专栏流
          </Button>
        }
      />
    )
  }

  const isLocked = Boolean(article.accessGate?.locked && !unlocked)
  const visibleBlocks: readonly RichDocumentBlock[] =
    isLocked && article.previewBlocks ? article.previewBlocks : article.blocks

  const handleUnlockPassword = async (password: string): Promise<boolean> => {
    const expected = article.unlockPassword || 'dokidoki'
    if (password.trim() !== expected) {
      return false
    }
    await ports.storage.setJSON(`${ARTICLE_UNLOCK_STORAGE_PREFIX}${article.articleId}`, {
      token: `hmac-unlock-${article.articleNo}-${Date.now()}`,
    })
    setUnlocked(true)
    pushToast(ta('articles.unlockedToast'), 'success')
    return true
  }

  const handleDownloadAttachment = async (att: RichDocumentAttachmentItem) => {
    setDownloadsById(prev => ({
      ...prev,
      [att.attachmentId]: (prev[att.attachmentId] ?? 0) + 1,
    }))
    pushToast(ta('articles.downloadStarted', { name: att.filename }), 'success')
  }

  const handleSaveHighlightNote = async (payload: RichSelectionActionPayload) => {
    const saved =
      (await ports.storage.getJSON<readonly SeedHighlightNote[]>(HIGHLIGHT_NOTES_STORAGE_KEY)) ??
      SEED_HIGHLIGHT_NOTES
    const created: SeedHighlightNote = {
      noteId: `hl-${Date.now()}`,
      articleRef: article.publicCode,
      publicCode: article.publicCode,
      articleTitle: article.title,
      blockId: payload.blockId,
      quoteText: payload.text,
      createdAt: new Date().toISOString().slice(0, 16).replace('T', ' '),
    }
    await ports.storage.setJSON(HIGHLIGHT_NOTES_STORAGE_KEY, [created, ...saved])
    pushToast(ta('articles.highlightSavedToast'), 'success')
  }

  const handlePostMainComment = () => {
    const text = commentDraft.trim()
    if (!text) return
    const submit = () => {
      const nowText = '2026-04-15 12:08'
      const nextComment: SeedMainComment = {
        commentId: `cmt-${Date.now()}`,
        articleId: article.articleId,
        floorNo: comments.length + 1,
        authorUid: 9001,
        authorName: session.displayName || 'KiraCreator',
        authorSeed: 'pink',
        isAuthor: (session.displayName || '') === article.author.nickname,
        sage: sageReply,
        body: text,
        likeCount: 1,
        createdAt: nowText,
      }
      setComments(prev => [...prev, nextComment])
      setCommentDraft('')
      if (!sageReply) {
        setLastRepliedAt(nowText)
        pushToast(ta('articles.commentPostedBump'), 'success')
      } else {
        pushToast(ta('articles.commentPostedSage'), 'info')
      }
    }
    if (!session.authenticated) {
      requireAuthThen(ta('articles.postCommentBtn'), submit)
      return
    }
    submit()
  }

  const handlePostAnnotation = () => {
    const text = annotDraft.trim()
    if (!text || !activeAnnotBlockId) return
    const submit = () => {
      const nextAnn: SeedMarginAnnotation = {
        annotationId: `ann-${Date.now()}`,
        articleId: article.articleId,
        blockId: activeAnnotBlockId,
        authorName: session.displayName || 'KiraCreator',
        authorSeed: 'green',
        quoteText: annotQuote || undefined,
        body: text,
        createdAt: '2026-04-15 12:10',
      }
      // Margin annotations strictly anchor to blockId and NEVER mutate lastRepliedAt!
      setAnnotations(prev => [...prev, nextAnn])
      setAnnotDraft('')
      setAnnotQuote('')
      pushToast(ta('articles.annotationPosted'), 'success')
    }
    if (!session.authenticated) {
      requireAuthThen(ta('articles.postAnnotationBtn'), submit)
      return
    }
    submit()
  }

  const handleSubmitErrata = () => {
    if (!errataOriginal.trim() || !errataSuggested.trim()) return
    const submit = () => {
      const created: SeedErrataRecord = {
        errataId: `err-${Date.now()}`,
        articleId: article.articleId,
        publicCode: article.publicCode,
        articleTitle: article.title,
        revisionNo: article.currentRevision,
        blockId: errataBlockId || (article.blocks[0]?.id ?? 'blk-root'),
        proposerName: session.displayName || 'KiraCreator',
        originalText: errataOriginal.trim(),
        suggestedText: errataSuggested.trim(),
        reason: errataReason.trim() || '文字与公式表述校准',
        status: 'pending',
        createdAt: '2026-04-15 12:12',
      }
      setErrataList(prev => [created, ...prev])
      setErrataOpen(false)
      setErrataOriginal('')
      setErrataSuggested('')
      setErrataReason('')
      pushToast(ta('articles.errataSubmittedToast'), 'success')
    }
    if (!session.authenticated) {
      requireAuthThen(ta('articles.errataSubmitBtn'), submit)
      return
    }
    submit()
  }

  const acceptedCoAuthors = article.collaborators.filter(c => c.status === 'accepted')
  const shareUrl = `https://dokidoki.moe/articles/${article.shortCode}`

  return (
    <div
      data-testid={testId}
      style={{ display: 'flex', flexDirection: 'column', gap: '22px', paddingBottom: '36px' }}
    >
      {/* Subtle Top Reading Progress Bar */}
      <ProgressBar
        value={scrollProgress}
        height={3}
        ariaLabel={article.title}
        testId="article-reading-progress"
      />

      {/* Editorial Header with Scoped Atmosphere */}
      <CoverAtmosphereScope
        coverHex={COVER_SCENE_ACCENT_HEX[article.scene]}
        dark={isDark}
        fallbackSeedHex={effectiveSeedHex}
        testId="article-reader-hero"
        style={{ padding: '24px 26px' }}
      >
        <ShadingIcon preset="sparkles" position="bottom-right" size={124} motion="elastic-steps" />
        <div
          style={{
            position: 'relative',
            zIndex: 1,
            display: 'flex',
            flexDirection: 'column',
            gap: '14px',
          }}
        >
          {/* Circle Venue & Addressing Row */}
          <div
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: '10px',
            }}
          >
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
              {article.circle ? (
                <EditorialCardSubAction
                  tone="accent"
                  testId="article-reader-circle-pill"
                  href={`/circles/${encodeURIComponent(article.circle.slug)}`}
                  onClick={
                    onOpenCircle
                      ? e => {
                          e.preventDefault()
                          onOpenCircle(article.circle!.slug)
                        }
                      : undefined
                  }
                >
                  <Users size={13} aria-hidden="true" />
                  <span>{article.circle.name}</span>
                </EditorialCardSubAction>
              ) : (
                <Badge tone="soft">{ta('articles.filterStandalone')}</Badge>
              )}

              {article.circle?.flairName ? (
                <Badge tone="neutral">{article.circle.flairName}</Badge>
              ) : null}

              {Object.entries(article.circle?.templateValues ?? {}).map(([k, v]) => (
                <Badge key={k} tone="neutral">
                  {k}: {v}
                </Badge>
              ))}
            </div>

            <div style={{ display: 'inline-flex', flexWrap: 'wrap', alignItems: 'center', gap: '6px' }}>
              <CopyButton
                size="sm"
                text={article.publicCode}
                label={article.publicCode}
                copiedLabel={article.publicCode}
                testId="article-copy-cv-code"
              />
              <CopyButton
                size="sm"
                text={article.shortCode}
                label={article.shortCode}
                copiedLabel={article.shortCode}
                testId="article-copy-shortcode"
              />
              <ReaderTypographyPopover
                value={typography}
                onChange={handleTypographyChange}
                testId="article-typography-popover"
              />
            </div>
          </div>

          {/* Title & Subtitle */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', maxWidth: '78ch' }}>
            <h1
              data-testid="article-reader-title"
              style={{
                margin: 0,
                fontSize: 'clamp(22px, 2.6vw, 30px)',
                fontWeight: 850,
                lineHeight: 1.32,
                color: 'var(--dkf-text-1)',
              }}
            >
              {article.title}
            </h1>
            {article.subtitle ? (
              <p style={{ margin: 0, fontSize: '15px', lineHeight: 1.6, color: 'var(--dkf-text-2)' }}>
                {article.subtitle}
              </p>
            ) : null}
          </div>

          {/* Author + Co-Author Attribution & Action Strip */}
          <div
            style={{
              display: 'flex',
              flexWrap: 'wrap',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: '12px',
            }}
          >
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '10px' }}>
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: '8px' }}>
                <Avatar
                  size="sm"
                  fallback={article.author.nickname.slice(0, 1)}
                  illustrationSeed={article.author.seed}
                  verified
                />
                <strong style={{ fontSize: '13.5px', color: 'var(--dkf-text-1)' }}>
                  {article.author.nickname}
                </strong>
              </div>

              {acceptedCoAuthors.map(co => (
                <span
                  key={co.uid}
                  style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '6px',
                    padding: '3px 10px',
                    borderRadius: 'var(--dkf-radius-pill)',
                    backgroundColor: 'var(--dkf-inset-bg)',
                    fontSize: '12px',
                    color: 'var(--dkf-text-2)',
                  }}
                >
                  <Avatar size="xs" fallback={co.nickname.slice(0, 1)} illustrationSeed={co.seed} />
                  <span>@{co.nickname}</span>
                  <span>· {co.roleLabel}</span>
                </span>
              ))}

              <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                {ta('articles.wordsReadTime', {
                  words: article.wordCount.toLocaleString('en-US'),
                  minutes: article.readingMinutes,
                })}
                {' · '}
                活跃 <span data-testid="article-last-replied-at">{lastRepliedAt}</span>
              </span>
            </div>

            <div style={{ display: 'inline-flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
              <Button
                size="sm"
                variant={liked ? 'primary' : 'secondary'}
                shape="capsule"
                leadingIcon={<AnimatedStateIcon kind="heart" active={liked} size={14} />}
                testId="article-like-btn"
                onClick={() => {
                  const next = !liked
                  setLiked(next)
                  setLikeCount(c => (next ? c + 1 : Math.max(0, c - 1)))
                }}
              >
                <RollingNumber value={likeCount} />
              </Button>

              <Button
                size="sm"
                variant={bookmarked ? 'primary' : 'secondary'}
                shape="capsule"
                leadingIcon={<AnimatedStateIcon kind="bookmark" active={bookmarked} size={14} />}
                testId="article-bookmark-btn"
                onClick={() => setBookmarked(v => !v)}
              >
                收藏
              </Button>

              <Button
                size="sm"
                variant="secondary"
                shape="capsule"
                leadingIcon={<History size={14} />}
                testId="article-revisions-btn"
                onClick={() => setRevisionsOpen(true)}
              >
                {ta('articles.revisionsBtn', { rev: article.currentRevision })}
              </Button>

              <Button
                size="sm"
                variant="secondary"
                shape="capsule"
                leadingIcon={<Edit3 size={14} />}
                testId="article-errata-btn"
                onClick={() => setErrataOpen(true)}
              >
                {ta('articles.errataBtn', { count: errataList.length })}
              </Button>

              <Button
                size="sm"
                variant="tertiary"
                shape="capsule"
                leadingIcon={<Quote size={14} />}
                testId="article-quote-poster-btn"
                onClick={() => {
                  setQuotePosterText(article.summary)
                  setQuotePosterOpen(true)
                }}
              >
                {ta('articles.shareQuoteBtn')}
              </Button>

              <Button
                size="sm"
                variant="tertiary"
                shape="capsule"
                href={`/studio/articles/${encodeURIComponent(article.publicCode)}`}
                onClick={
                  onEditInWorkbench
                    ? e => {
                        e.preventDefault()
                        onEditInWorkbench(article.publicCode)
                      }
                    : undefined
                }
                testId="article-open-studio-btn"
              >
                写作台打开
              </Button>
            </div>
          </div>
        </div>
      </CoverAtmosphereScope>

      {/* Main Content + Sticky TOC Layout */}
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'minmax(0, 1fr)',
          gap: '24px',
          alignItems: 'start',
        }}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}>
          {/* Compact Horizontal Chapter TOC Strip */}
          {article.toc.length > 0 ? (
            <nav
              aria-label={ta('articles.readerTocTitle')}
              data-testid="article-toc-bar"
              style={{
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                gap: '8px',
                padding: '12px 16px',
                borderRadius: 'var(--dkf-radius-card)',
                backgroundColor: 'var(--dkf-surface-subtle)',
              }}
            >
              <span style={{ fontSize: '12px', fontWeight: 760, color: 'var(--dkf-accent-text)' }}>
                {ta('articles.readerTocTitle')}
              </span>
              {article.toc.map(item => (
                <Button
                  key={item.id}
                  size="sm"
                  variant="tertiary"
                  shape="capsule"
                  onClick={() => {
                    if (typeof document !== 'undefined') {
                      document.getElementById(item.blockId || item.id)?.scrollIntoView({
                        behavior: 'smooth',
                        block: 'start',
                      })
                    }
                  }}
                >
                  {item.text}
                </Button>
              ))}
            </nav>
          ) : null}

          {/* Rich Document AST Body */}
          <RichDocumentRenderer
            blocks={visibleBlocks}
            typography={typography}
            attachments={isLocked ? [] : hydratedAttachments}
            embeddedCards={article.embeddedCards}
            annotationCounts={annotationCounts}
            activeAnnotationBlockId={activeAnnotBlockId}
            lockedAttachments={isLocked}
            onDownloadAttachment={handleDownloadAttachment}
            onOpenBlockAnnotations={blk => {
              if (blk.id) {
                setActiveAnnotBlockId(blk.id)
                setAnnotQuote('')
              }
            }}
            onSelectionAnnotate={payload => {
              setActiveAnnotBlockId(payload.blockId || article.blocks[0]?.id || 'blk-root')
              setAnnotQuote(payload.text)
            }}
            onSelectionHighlightNote={payload => {
              void handleSaveHighlightNote(payload)
            }}
            onSelectionProposeErrata={payload => {
              setErrataBlockId(payload.blockId || '')
              setErrataOriginal(payload.text)
              setErrataSuggested(payload.text)
              setErrataOpen(true)
            }}
            onSelectionShareQuote={payload => {
              setQuotePosterText(payload.text)
              setQuotePosterOpen(true)
            }}
            testId="article-rich-renderer"
          />

          {/* Server-Truncated Trial-Preview Gate Card */}
          {isLocked && article.accessGate ? (
            <PaywallGateCard
              gate={article.accessGate}
              onUnlockPassword={handleUnlockPassword}
              testId="article-paywall-gate"
            />
          ) : null}

          {/* Controlled Attachments Summary Vault */}
          {!isLocked && hydratedAttachments.length > 0 ? (
            <section
              style={{
                display: 'flex',
                flexDirection: 'column',
                gap: '10px',
                padding: '18px 20px',
                borderRadius: 'var(--dkf-radius-lg)',
                backgroundColor: 'var(--dkf-surface-subtle)',
              }}
              data-testid="article-attachments-vault"
            >
              <SectionHeader
                icon={<Paperclip size={16} />}
                title={ta('articles.attachmentsTitle')}
                badge={hydratedAttachments.length}
              />
              {hydratedAttachments.map(att => (
                <AttachmentVaultCard
                  key={att.attachmentId}
                  attachment={att}
                  onDownload={handleDownloadAttachment}
                  testId={`vault-attachment-${att.attachmentId}`}
                />
              ))}
            </section>
          ) : null}

          {/* Tags Strip */}
          {article.tags.length > 0 ? (
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '8px' }}>
              {article.tags.map(tag => (
                <Tag key={tag}>{tag}</Tag>
              ))}
            </div>
          ) : null}

          {/* Serialized Anthology Chapter Navigation */}
          {article.anthology ? (
            <div
              data-testid="article-anthology-nav"
              style={{
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: '12px',
                padding: '16px 20px',
                borderRadius: 'var(--dkf-radius-lg)',
                backgroundColor: 'var(--dkf-surface-subtle)',
              }}
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                <span style={{ fontSize: '12px', fontWeight: 720, color: 'var(--dkf-accent-text)' }}>
                  <BookOpen size={13} aria-hidden="true" /> {ta('articles.anthologyNavLabel')} · 第{' '}
                  {article.anthology.chapterOrder}/{article.anthology.totalChapters} 章
                </span>
                <Button
                  size="sm"
                  variant="tertiary"
                  shape="capsule"
                  href={`/anthologies/${encodeURIComponent(article.anthology.anthologyId)}`}
                  onClick={
                    onOpenAnthology
                      ? e => {
                          e.preventDefault()
                          onOpenAnthology(article.anthology!.anthologyId)
                        }
                      : undefined
                  }
                >
                  {article.anthology.title}
                </Button>
              </div>

              <div style={{ display: 'inline-flex', flexWrap: 'wrap', gap: '8px' }}>
                {article.anthology.prevRef ? (
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    href={`/articles/${encodeURIComponent(article.anthology.prevRef)}`}
                    onClick={
                      onOpenArticle
                        ? e => {
                            e.preventDefault()
                            onOpenArticle(article.anthology!.prevRef!)
                          }
                        : undefined
                    }
                    testId="article-prev-chapter-btn"
                  >
                    ← {ta('articles.prevChapter')}
                  </Button>
                ) : null}
                {article.anthology.nextRef ? (
                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    href={`/articles/${encodeURIComponent(article.anthology.nextRef)}`}
                    onClick={
                      onOpenArticle
                        ? e => {
                            e.preventDefault()
                            onOpenArticle(article.anthology!.nextRef!)
                          }
                        : undefined
                    }
                    testId="article-next-chapter-btn"
                  >
                    {ta('articles.nextChapter')} →
                  </Button>
                ) : null}
              </div>
            </div>
          ) : null}

          {/* Main Floor Discussion Thread (Bump vs Sage) */}
          <section
            data-testid="article-main-comments"
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: '16px',
              padding: '20px 22px',
              borderRadius: 'var(--dkf-radius-lg)',
              backgroundColor: 'var(--dkf-surface-subtle)',
            }}
          >
            <SectionHeader
              icon={<MessageCircle size={17} />}
              title={ta('articles.commentsTitle')}
              badge={displayedComments.length}
              actions={
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: '8px' }}>
                  <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
                    {ta('articles.authorOnlySwitch')}
                  </span>
                  <Switch
                    size="sm"
                    ariaLabel={ta('articles.authorOnlySwitch')}
                    checked={authorOnly}
                    onCheckedChange={setAuthorOnly}
                    testId="article-author-only-switch"
                  />
                </div>
              }
            />

            {/* Reply Composer with Sage Non-Bump Switch */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
              <Textarea
                value={commentDraft}
                onValueChange={setCommentDraft}
                placeholder={ta('articles.commentPlaceholder')}
                minRows={3}
                maxRows={8}
                testId="article-comment-input"
              />
              <div
                style={{
                  display: 'flex',
                  flexWrap: 'wrap',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: '10px',
                }}
              >
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: '8px' }}>
                  <Switch
                    size="sm"
                    ariaLabel={ta('articles.sageSwitch')}
                    checked={sageReply}
                    onCheckedChange={setSageReply}
                    testId="article-sage-switch"
                  />
                  <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>
                    {ta('articles.sageSwitch')}
                  </span>
                </div>

                <Button
                  size="sm"
                  variant="primary"
                  shape="capsule"
                  leadingIcon={<Send size={13} />}
                  disabled={!commentDraft.trim()}
                  testId="article-comment-submit-btn"
                  onClick={handlePostMainComment}
                >
                  {ta('articles.postCommentBtn')}
                </Button>
              </div>
            </div>

            {/* Floor List */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
              {displayedComments.length > 0 ? (
                displayedComments.map(cmt => (
                  <div
                    key={cmt.commentId}
                    data-testid={`article-comment-floor-${cmt.floorNo}`}
                    style={{
                      display: 'flex',
                      flexDirection: 'column',
                      gap: '8px',
                      padding: '14px 16px',
                      borderRadius: 'var(--dkf-radius-card)',
                      backgroundColor: 'var(--dkf-inset-bg)',
                    }}
                  >
                    <div
                      style={{
                        display: 'flex',
                        flexWrap: 'wrap',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: '8px',
                      }}
                    >
                      <div style={{ display: 'inline-flex', alignItems: 'center', gap: '8px' }}>
                        <Avatar
                          size="xs"
                          fallback={cmt.authorName.slice(0, 1)}
                          illustrationSeed={cmt.authorSeed}
                        />
                        <strong style={{ fontSize: '13px', color: 'var(--dkf-text-1)' }}>
                          {cmt.authorName}
                        </strong>
                        {cmt.isAuthor ? <Badge tone="soft">楼主</Badge> : null}
                        {cmt.sage ? <Badge tone="neutral">SAGE 免顶帖</Badge> : null}
                      </div>
                      <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                        {cmt.floorNo}F · {cmt.createdAt}
                      </span>
                    </div>
                    <p style={{ margin: 0, fontSize: '13.5px', lineHeight: 1.65, color: 'var(--dkf-text-1)' }}>
                      {cmt.body}
                    </p>
                  </div>
                ))
              ) : (
                <EmptyState title={ta('articles.commentsTitle')} />
              )}
            </div>
          </section>
        </div>
      </div>

      {/* Block-Anchored Margin Annotation Drawer ("段评 · 不顶主帖") */}
      <Drawer
        open={activeAnnotBlockId !== null}
        onOpenChange={open => {
          if (!open) setActiveAnnotBlockId(null)
        }}
        side="right"
        title={ta('articles.annotationsDrawerTitle')}
        testId="article-annotations-drawer"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          {activeAnnotBlockId ? (
            <Badge tone="soft">锚定段落块: {activeAnnotBlockId}</Badge>
          ) : null}

          {annotQuote ? (
            <blockquote
              style={{
                margin: 0,
                padding: '10px 12px',
                borderRadius: 'var(--dkf-radius-card)',
                backgroundColor: 'var(--dkf-inset-bg)',
                fontSize: '12.5px',
                color: 'var(--dkf-text-2)',
              }}
            >
              「{annotQuote}」
            </blockquote>
          ) : null}

          <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
            {blockAnnotations.length > 0 ? (
              blockAnnotations.map(ann => (
                <div
                  key={ann.annotationId}
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    gap: '6px',
                    padding: '12px 14px',
                    borderRadius: 'var(--dkf-radius-card)',
                    backgroundColor: 'var(--dkf-surface-subtle)',
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontSize: '12.5px', fontWeight: 720 }}>
                      <Avatar size="xs" fallback={ann.authorName.slice(0, 1)} illustrationSeed={ann.authorSeed} />
                      <span>{ann.authorName}</span>
                    </span>
                    <span style={{ fontSize: '11.5px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                      {ann.createdAt}
                    </span>
                  </div>
                  <p style={{ margin: 0, fontSize: '13px', lineHeight: 1.6, color: 'var(--dkf-text-1)' }}>
                    {ann.body}
                  </p>
                </div>
              ))
            ) : (
              <EmptyState title={ta('articles.annotationsDrawerTitle')} />
            )}
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', paddingTop: '6px' }}>
            <Textarea
              value={annotDraft}
              onValueChange={setAnnotDraft}
              placeholder={ta('articles.annotationInputPlaceholder')}
              minRows={3}
              testId="article-annotation-input"
            />
            <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
              <Button
                size="sm"
                variant="primary"
                shape="capsule"
                disabled={!annotDraft.trim()}
                testId="article-annotation-submit-btn"
                onClick={handlePostAnnotation}
              >
                {ta('articles.postAnnotationBtn')}
              </Button>
            </div>
          </div>
        </div>
      </Drawer>

      {/* Immutable Revision History & Semantic Block Diff Drawer */}
      <Drawer
        open={revisionsOpen}
        onOpenChange={setRevisionsOpen}
        side="right"
        title={ta('articles.revisionsDrawerTitle')}
        testId="article-revisions-drawer"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
          {article.revisions.length > 0 ? (
            article.revisions.map(rev => (
              <div
                key={rev.revisionNo}
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '8px',
                  padding: '14px',
                  borderRadius: 'var(--dkf-radius-card)',
                  backgroundColor: 'var(--dkf-surface-subtle)',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
                  <Badge tone="soft">v{rev.revisionNo}</Badge>
                  <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                    {rev.createdAt}
                  </span>
                </div>
                <strong style={{ fontSize: '13.5px', color: 'var(--dkf-text-1)' }}>
                  {rev.changeNote}
                </strong>
                <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                  +{rev.addedCount} 新增块 · ~{rev.modifiedCount} 修订块 · -{rev.removedCount} 移除块
                </div>
                {rev.diffItems.map((d, idx) => (
                  <div
                    key={`${d.blockId}-${idx}`}
                    style={{
                      display: 'flex',
                      flexDirection: 'column',
                      gap: '4px',
                      padding: '10px',
                      borderRadius: 'var(--dkf-radius-sm)',
                      backgroundColor: 'var(--dkf-inset-bg)',
                      fontSize: '12px',
                    }}
                  >
                    <span className="dkf-tabular" style={{ color: 'var(--dkf-accent-text)' }}>
                      [{d.kind}] {d.blockId}
                    </span>
                    {d.beforeText ? <del style={{ color: 'var(--dkf-text-3)' }}>{d.beforeText}</del> : null}
                    {d.afterText ? <span style={{ color: 'var(--dkf-text-1)' }}>{d.afterText}</span> : null}
                  </div>
                ))}
              </div>
            ))
          ) : (
            <EmptyState title={`v${article.currentRevision} 初版正式稿`} />
          )}
        </div>
      </Drawer>

      {/* Structured Reader Errata Drawer */}
      <Drawer
        open={errataOpen}
        onOpenChange={setErrataOpen}
        side="right"
        title={ta('articles.errataDrawerTitle')}
        testId="article-errata-drawer"
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '14px' }}>
          <Field label={ta('articles.errataOriginalLabel')} required>
            <TextField
              value={errataOriginal}
              onValueChange={setErrataOriginal}
              placeholder="粘贴需要勘误的原文或公式片段⋯⋯"
              testId="article-errata-original-input"
            />
          </Field>
          <Field label={ta('articles.errataSuggestedLabel')} required>
            <TextField
              value={errataSuggested}
              onValueChange={setErrataSuggested}
              placeholder="输入修订后的准确文字或公式⋯⋯"
              testId="article-errata-suggested-input"
            />
          </Field>
          <Field label={ta('articles.errataReasonLabel')}>
            <Textarea
              value={errataReason}
              onValueChange={setErrataReason}
              placeholder="简要说明勘误依据⋯⋯"
              minRows={2}
              testId="article-errata-reason-input"
            />
          </Field>
          <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
            <Button
              size="sm"
              variant="primary"
              shape="capsule"
              disabled={!errataOriginal.trim() || !errataSuggested.trim()}
              testId="article-errata-submit-btn"
              onClick={handleSubmitErrata}
            >
              {ta('articles.errataSubmitBtn')}
            </Button>
          </div>

          {errataList.length > 0 ? (
            <div style={{ display: 'flex', flexDirection: 'column', gap: '8px', paddingTop: '8px' }}>
              {errataList.map(err => (
                <div
                  key={err.errataId}
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    gap: '4px',
                    padding: '12px',
                    borderRadius: 'var(--dkf-radius-card)',
                    backgroundColor: 'var(--dkf-surface-subtle)',
                    fontSize: '12.5px',
                  }}
                >
                  <div style={{ display: 'flex', justifyContent: 'space-between', gap: '8px' }}>
                    <strong>@{err.proposerName}</strong>
                    <Badge tone={err.status === 'accepted' ? 'success' : 'soft'}>{err.status}</Badge>
                  </div>
                  <div>
                    <del>{err.originalText}</del> → <strong>{err.suggestedText}</strong>
                  </div>
                </div>
              ))}
            </div>
          ) : null}
        </div>
      </Drawer>

      {/* Luminous Golden-Quote Share Card Modal */}
      <QuoteSharePosterModal
        open={quotePosterOpen}
        onOpenChange={setQuotePosterOpen}
        quoteText={quotePosterText || article.summary}
        articleTitle={article.title}
        authorName={article.author.nickname}
        circleName={article.circle?.name}
        publicCode={`${article.publicCode} · ${article.shortCode}`}
        shareUrl={shareUrl}
      />
    </div>
  )
}
