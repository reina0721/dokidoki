import { useAppShell, type ShellNavDestinationId } from '@dokidoki/app-shell'
import {
  AnimatedStateIcon,
  Avatar,
  Badge,
  BookOpen,
  Bookmark,
  Button,
  CheckCircle2,
  CoverSceneArt,
  Download,
  Edit3,
  EditorialCardSubAction,
  EditorialPostCard,
  EmptyState,
  ExternalLink,
  FluidCollection,
  FluidItem,
  Inbox,
  MessageSquarePlus,
  PenTool,
  PillSwitcher,
  RollingNumber,
  SectionHeader,
  Segmented,
  ShadingIcon,
  SoftIconButton,
  Sparkles,
  TabBar,
  Users,
  runFluidTransition,
  type TabBarItem,
} from '@dokidoki/design-system'
import { useEffect, useMemo, useState } from 'react'
import {
  CREATED_ARTICLES_STORAGE_KEY,
  HIGHLIGHT_NOTES_STORAGE_KEY,
  SEED_ANTHOLOGIES,
  SEED_ARTICLES,
  SEED_COLLAB_INVITES,
  SEED_ERRATA_LIST,
  SEED_HIGHLIGHT_NOTES,
  type SeedArticleBundle,
  type SeedCollaborationInvite,
  type SeedErrataRecord,
  type SeedHighlightNote,
} from '../data/seed-articles.ts'
import { useArticlesI18n } from '../i18n.ts'

export type CommunityArticleFilterId =
  | 'all'
  | 'circle'
  | 'standalone'
  | 'math'
  | 'code'
  | 'attachments'

export type CommunityArticleSortId = 'last_replied' | 'hot' | 'newest'
type LibrarySubTabId = 'history' | 'anthologies' | 'highlights'

export interface CommunityFeedHubProps {
  readonly activeNav: Extract<ShellNavDestinationId, 'discover' | 'following' | 'library' | 'studio'>
  readonly searchQuery?: string
  readonly extraArticles?: readonly SeedArticleBundle[]
  readonly onOpenArticle?: (articleRef: string) => void
  readonly onOpenCircle?: (circleSlug: string) => void
  readonly onOpenAnthology?: (anthologyId: string) => void
  readonly onOpenQuickPost?: () => void
  readonly onOpenWorkbench?: (articleRef?: string) => void
  readonly testId?: string
}

/**
 * Community Editorial & Circle Discussions Stage Hub (`?stage=community`):
 * - Re-orients `discover`, `following`, `library`, and `studio` around borderless `EditorialPostCard`s
 *   (no forced `16:9` cover ratio), serialized Anthologies, Personal Highlight Markdown export,
 *   Working-Draft vs Live-Revision isolation status, Co-Author Handshake Inbox, and Reader Errata Inbox.
 */
export function CommunityFeedHub({
  activeNav,
  searchQuery = '',
  extraArticles = [],
  onOpenArticle,
  onOpenCircle,
  onOpenAnthology,
  onOpenQuickPost,
  onOpenWorkbench,
  testId = 'community-articles-feed-hub',
}: CommunityFeedHubProps) {
  const { ports, session, requireAuthThen, pushToast } = useAppShell()
  const { ta } = useArticlesI18n()

  const [facet, setFacet] = useState<CommunityArticleFilterId>('all')
  const [sortBy, setSortBy] = useState<CommunityArticleSortId>('last_replied')
  const [libraryTab, setLibraryTab] = useState<LibrarySubTabId>('history')
  const [savedRefs, setSavedRefs] = useState<readonly string[]>(['cv10042', 'cv10088'])
  const [storedArticles, setStoredArticles] = useState<readonly SeedArticleBundle[]>([])
  const [highlights, setHighlights] = useState<readonly SeedHighlightNote[]>(SEED_HIGHLIGHT_NOTES)
  const [collabInvites, setCollabInvites] =
    useState<readonly SeedCollaborationInvite[]>(SEED_COLLAB_INVITES)
  const [errataInbox, setErrataInbox] = useState<readonly SeedErrataRecord[]>(SEED_ERRATA_LIST)
  const [mintedRevisions, setMintedRevisions] = useState<Readonly<Record<string, number>>>({})

  useEffect(() => {
    let cancelled = false
    void ports.storage.getJSON<readonly SeedArticleBundle[]>(CREATED_ARTICLES_STORAGE_KEY).then(saved => {
      if (!cancelled && Array.isArray(saved)) {
        setStoredArticles(saved)
      }
    })
    void ports.storage.getJSON<readonly SeedHighlightNote[]>(HIGHLIGHT_NOTES_STORAGE_KEY).then(saved => {
      if (!cancelled && Array.isArray(saved) && saved.length > 0) {
        const seen = new Set(saved.map(n => n.noteId))
        setHighlights([...saved, ...SEED_HIGHLIGHT_NOTES.filter(s => !seen.has(s.noteId))])
      }
    })
    return () => {
      cancelled = true
    }
  }, [ports.storage])

  const allArticles = useMemo(() => {
    const merged: SeedArticleBundle[] = []
    const seen = new Set<string>()
    for (const item of [...extraArticles, ...storedArticles, ...SEED_ARTICLES]) {
      if (seen.has(item.articleId)) continue
      seen.add(item.articleId)
      const revOverride = mintedRevisions[item.articleId]
      merged.push(revOverride ? { ...item, currentRevision: revOverride } : item)
    }
    return merged
  }, [extraArticles, mintedRevisions, storedArticles])

  const filteredDiscover = useMemo(() => {
    const needle = searchQuery.trim().toLowerCase()
    const base = allArticles.filter(art => {
      if (facet === 'circle' && !art.circle) return false
      if (facet === 'standalone' && art.circle) return false
      if (facet === 'math' && !art.hasMath) return false
      if (facet === 'code' && !art.hasCode) return false
      if (facet === 'attachments' && art.attachments.length === 0) return false
      if (!needle) return true
      return (
        art.title.toLowerCase().includes(needle) ||
        art.publicCode.toLowerCase().includes(needle) ||
        art.shortCode.toLowerCase().includes(needle) ||
        art.author.nickname.toLowerCase().includes(needle) ||
        (art.circle?.name.toLowerCase().includes(needle) ?? false) ||
        art.tags.some(tag => tag.toLowerCase().includes(needle))
      )
    })
    return [...base].sort((a, b) => {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1
      if (sortBy === 'hot') return b.hotScore - a.hotScore
      if (sortBy === 'newest') return b.articleNo - a.articleNo
      return b.lastRepliedAt.localeCompare(a.lastRepliedAt)
    })
  }, [allArticles, facet, searchQuery, sortBy])

  const followingArticles = useMemo(
    () => allArticles.filter(a => a.followingFeed || collabInvites.some(i => i.articleId === a.articleId && i.status === 'accepted')),
    [allArticles, collabInvites],
  )

  const bookmarkedArticles = useMemo(
    () => allArticles.filter(a => savedRefs.includes(a.publicCode)),
    [allArticles, savedRefs],
  )

  const toggleSaveArticle = (publicCode: string) => {
    const doToggle = () => {
      runFluidTransition(() => {
        setSavedRefs(prev =>
          prev.includes(publicCode) ? prev.filter(x => x !== publicCode) : [publicCode, ...prev],
        )
      }, 'dkf-fluid-mutate')
    }
    if (!session.authenticated) {
      requireAuthThen(ta('articles.tabHistory'), doToggle)
      return
    }
    doToggle()
  }

  const handleExportHighlightsMarkdown = async () => {
    const lines = [
      '# DokiDoki 社区专栏划线摘录笔记',
      '',
      ...highlights.map(
        item =>
          `> 「${item.quoteText}」\n> ——《${item.articleTitle}》（${item.publicCode} · /articles/${item.articleRef}）\n`,
      ),
    ]
    const markdownDoc = lines.join('\n')
    try {
      await navigator.clipboard?.writeText?.(markdownDoc)
    } catch {
      // Clipboard fallback remains non-blocking in headless environments
    }
    pushToast(ta('articles.exportedToast', { count: highlights.length }), 'success')
  }

  const handleRespondCollab = (invite: SeedCollaborationInvite, nextStatus: 'accepted' | 'declined') => {
    setCollabInvites(prev =>
      prev.map(item => (item.inviteId === invite.inviteId ? { ...item, status: nextStatus } : item)),
    )
    if (nextStatus === 'accepted') {
      pushToast(ta('articles.collabAcceptedToast'), 'success')
    }
  }

  const handleAcceptErrata = (errata: SeedErrataRecord) => {
    const current =
      mintedRevisions[errata.articleId] ??
      allArticles.find(a => a.articleId === errata.articleId)?.currentRevision ??
      errata.revisionNo
    const nextRev = current + 1
    setMintedRevisions(prev => ({ ...prev, [errata.articleId]: nextRev }))
    setErrataInbox(prev =>
      prev.map(item => (item.errataId === errata.errataId ? { ...item, status: 'accepted' } : item)),
    )
    pushToast(ta('articles.errataAcceptedToast', { rev: nextRev }), 'success')
  }

  const renderEditorialCard = (art: SeedArticleBundle, idx: number) => {
    const saved = savedRefs.includes(art.publicCode)
    const templateFields = Object.entries(art.circle?.templateValues ?? {}).map(([label, value]) => ({
      label,
      value,
    }))
    const acceptedCoAuthors = art.collaborators.filter(c => c.status === 'accepted')

    return (
      <FluidItem key={art.articleId} itemKey={art.articleId} index={idx}>
        <EditorialPostCard
          testId={`editorial-post-card-${art.publicCode}`}
          title={art.title}
          subtitle={art.subtitle}
          excerpt={art.summary}
          publicCode={art.publicCode}
          wordCountText={`${art.wordCount.toLocaleString('en-US')} 字`}
          readTimeText={`约 ${art.readingMinutes} 分钟`}
          pinned={art.pinned}
          essence={art.essence}
          flairLabel={art.circle?.flairName}
          hasMath={art.hasMath}
          hasCode={art.hasCode}
          attachmentCount={art.attachments.length}
          templateFields={templateFields}
          tags={art.tags}
          href={`/articles/${encodeURIComponent(art.publicCode)}`}
          onClick={
            onOpenArticle
              ? e => {
                  e.preventDefault()
                  onOpenArticle(art.publicCode)
                }
              : undefined
          }
          cover={art.showFeedCover ? <CoverSceneArt scene={art.scene} /> : undefined}
          circleNode={
            art.circle ? (
              <EditorialCardSubAction
                tone="accent"
                testId={`editorial-card-circle-${art.publicCode}`}
                href={`/circles/${encodeURIComponent(art.circle.slug)}`}
                onClick={
                  onOpenCircle
                    ? e => {
                        e.preventDefault()
                        onOpenCircle(art.circle!.slug)
                      }
                    : undefined
                }
              >
                <Users size={12} aria-hidden="true" />
                <span>{art.circle.name}</span>
              </EditorialCardSubAction>
            ) : undefined
          }
          authorNode={
            <EditorialCardSubAction
              testId={`editorial-card-author-${art.publicCode}`}
              href={`/?stage=community&q=${encodeURIComponent(art.author.nickname)}`}
            >
              <Avatar
                size="xs"
                fallback={art.author.nickname.slice(0, 1)}
                illustrationSeed={art.author.seed}
              />
              <span>{art.author.nickname}</span>
            </EditorialCardSubAction>
          }
          coAuthorCount={acceptedCoAuthors.length}
          coAuthorLabel={
            acceptedCoAuthors.length > 0
              ? ta('articles.coAuthorsBadge', { count: acceptedCoAuthors.length })
              : undefined
          }
          timeText={art.lastRepliedAt}
          replyCount={art.replyCount}
          likeCount={art.likeCount}
          viewCount={art.viewCount}
          topRightAction={
            <SoftIconButton
              size="xs"
              active={saved}
              label={ta('articles.tabHistory')}
              data-testid={`editorial-bookmark-${art.publicCode}`}
              onClick={() => toggleSaveArticle(art.publicCode)}
            >
              <AnimatedStateIcon kind="bookmark" active={saved} size={14} />
            </SoftIconButton>
          }
        />
      </FluidItem>
    )
  }

  const libraryTabItems = useMemo<readonly TabBarItem<LibrarySubTabId>[]>(
    () => [
      { id: 'history', label: ta('articles.tabHistory') },
      { id: 'anthologies', label: ta('articles.tabAnthologies') },
      { id: 'highlights', label: ta('articles.tabHighlights') },
    ],
    [ta],
  )

  if (activeNav === 'following') {
    return (
      <section
        data-testid={`${testId}-following`}
        style={{ display: 'flex', flexDirection: 'column', gap: '18px' }}
      >
        <SectionHeader
          size="lg"
          icon={<Sparkles size={18} />}
          title={ta('articles.followingTitle')}
          badge={followingArticles.length}
          actions={
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              href="/anthologies/anth-indie-audio-craft"
              onClick={
                onOpenAnthology
                  ? e => {
                      e.preventDefault()
                      onOpenAnthology('anth-indie-audio-craft')
                    }
                  : undefined
              }
              trailingIcon={<ExternalLink size={13} />}
            >
              {ta('articles.tabAnthologies')}
            </Button>
          }
        />
        <FluidCollection scopeId="community-following-articles">
          <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
            {followingArticles.map((art, idx) => renderEditorialCard(art, idx))}
          </div>
        </FluidCollection>
      </section>
    )
  }

  if (activeNav === 'library') {
    return (
      <section
        data-testid={`${testId}-library`}
        style={{ display: 'flex', flexDirection: 'column', gap: '18px' }}
      >
        <SectionHeader
          size="lg"
          icon={<Bookmark size={18} />}
          title={ta('articles.libraryTitle')}
          badge={highlights.length}
          actions={
            libraryTab === 'highlights' && highlights.length > 0 ? (
              <Button
                size="sm"
                variant="primary"
                shape="capsule"
                leadingIcon={<Download size={14} />}
                testId="export-highlights-markdown-btn"
                onAsyncClick={handleExportHighlightsMarkdown}
              >
                {ta('articles.exportMarkdownBtn')}
              </Button>
            ) : undefined
          }
        />

        <TabBar
          items={libraryTabItems}
          value={libraryTab}
          onValueChange={setLibraryTab}
          ariaLabel={ta('articles.libraryTitle')}
          testId="community-library-tabs"
        />

        {libraryTab === 'history' ? (
          bookmarkedArticles.length > 0 ? (
            <FluidCollection scopeId="community-library-bookmarks">
              <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                {bookmarkedArticles.map((art, idx) => renderEditorialCard(art, idx))}
              </div>
            </FluidCollection>
          ) : (
            <EmptyState title={ta('articles.tabHistory')} description={ta('articles.emptyHighlights')} />
          )
        ) : null}

        {libraryTab === 'anthologies' ? (
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(auto-fill, minmax(300px, 1fr))',
              gap: '16px',
            }}
            data-testid="community-library-anthologies"
          >
            {SEED_ANTHOLOGIES.map(anth => (
              <div
                key={anth.anthologyId}
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  justifyContent: 'space-between',
                  gap: '14px',
                  padding: '18px 20px',
                  borderRadius: 'var(--dkf-radius-lg)',
                  backgroundColor: 'var(--dkf-surface-subtle)',
                }}
              >
                <div style={{ display: 'flex', flexDirection: 'column', gap: '8px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <BookOpen size={16} style={{ color: 'var(--dkf-accent-text)' }} />
                    <strong style={{ fontSize: '15.5px', color: 'var(--dkf-text-1)' }}>
                      {anth.title}
                    </strong>
                  </div>
                  <p style={{ margin: 0, fontSize: '13px', lineHeight: 1.6, color: 'var(--dkf-text-2)' }}>
                    {anth.description}
                  </p>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '10px' }}>
                  <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                    @{anth.authorName} · <RollingNumber value={anth.subscriberCount} /> 订阅
                  </span>
                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    href={`/anthologies/${encodeURIComponent(anth.anthologyId)}`}
                    onClick={
                      onOpenAnthology
                        ? e => {
                            e.preventDefault()
                            onOpenAnthology(anth.anthologyId)
                          }
                        : undefined
                    }
                    testId={`open-anthology-${anth.anthologyId}`}
                  >
                    阅读连载
                  </Button>
                </div>
              </div>
            ))}
          </div>
        ) : null}

        {libraryTab === 'highlights' ? (
          highlights.length > 0 ? (
            <div
              style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}
              data-testid="community-library-highlights-list"
            >
              {highlights.map(note => (
                <div
                  key={note.noteId}
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    gap: '8px',
                    padding: '16px 18px',
                    borderRadius: 'var(--dkf-radius-lg)',
                    backgroundColor: 'var(--dkf-surface-subtle)',
                  }}
                >
                  <blockquote
                    style={{
                      margin: 0,
                      fontSize: '14.5px',
                      lineHeight: 1.7,
                      fontWeight: 620,
                      color: 'var(--dkf-text-1)',
                    }}
                  >
                    「{note.quoteText}」
                  </blockquote>
                  <div
                    style={{
                      display: 'flex',
                      flexWrap: 'wrap',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      gap: '8px',
                      fontSize: '12.5px',
                      color: 'var(--dkf-text-3)',
                    }}
                  >
                    <span>
                      《{note.articleTitle}》 · <span className="dkf-tabular">{note.publicCode}</span>
                    </span>
                    <Button
                      size="sm"
                      variant="tertiary"
                      shape="capsule"
                      href={`/articles/${encodeURIComponent(note.articleRef)}`}
                      onClick={
                        onOpenArticle
                          ? e => {
                              e.preventDefault()
                              onOpenArticle(note.articleRef)
                            }
                          : undefined
                      }
                    >
                      回到原文段落
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <EmptyState title={ta('articles.tabHighlights')} description={ta('articles.emptyHighlights')} />
          )
        ) : null}
      </section>
    )
  }

  if (activeNav === 'studio') {
    const pendingCollabs = collabInvites.filter(i => i.status === 'pending')
    const pendingErrata = errataInbox.filter(e => e.status === 'pending')

    return (
      <section
        data-testid={`${testId}-studio`}
        style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}
      >
        <div
          className="dkf-surface-banner"
          data-testid="community-studio-launch-banner"
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '16px',
          }}
        >
          <ShadingIcon preset="sparkles" position="bottom-right" size={112} motion="elastic-steps" />
          <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', maxWidth: '64ch' }}>
            <h2 className="dkf-surface-banner__title">{ta('articles.studioTitle')}</h2>
            <p className="dkf-surface-banner__desc">{ta('articles.feedSubtitle')}</p>
          </div>
          <div style={{ display: 'inline-flex', flexWrap: 'wrap', gap: '8px' }}>
            <Button
              size="sm"
              variant="secondary"
              shape="capsule"
              leadingIcon={<MessageSquarePlus size={14} />}
              testId="studio-open-quick-post-btn"
              onClick={() => onOpenQuickPost?.()}
            >
              圈内 20 秒快帖
            </Button>
            <Button
              variant="primary"
              shape="capsule"
              leadingIcon={<PenTool size={14} />}
              href="/studio/articles"
              onClick={
                onOpenWorkbench
                  ? e => {
                      e.preventDefault()
                      onOpenWorkbench()
                    }
                  : undefined
              }
              testId="studio-new-article-workbench-btn"
            >
              {ta('articles.newArticleBtn')}
            </Button>
          </div>
        </div>

        {/* Working Draft vs Live Revision Isolation List */}
        <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
          {allArticles.slice(0, 3).map(art => (
            <div
              key={art.articleId}
              data-testid={`studio-article-row-${art.publicCode}`}
              style={{
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: '12px',
                padding: '16px 18px',
                borderRadius: 'var(--dkf-radius-lg)',
                backgroundColor: 'var(--dkf-surface-subtle)',
              }}
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 0 }}>
                <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
                  <Badge tone="neutral">{art.publicCode}</Badge>
                  {art.hasUnpublishedDraft ? (
                    <Badge tone="soft">
                      {ta('articles.draftIsolationBadge', {
                        rev: art.currentRevision,
                        draft: art.workingDraftVersion,
                      })}
                    </Badge>
                  ) : (
                    <Badge tone="success">v{art.currentRevision}</Badge>
                  )}
                </div>
                <strong style={{ fontSize: '15px', color: 'var(--dkf-text-1)' }}>{art.title}</strong>
              </div>

              <div style={{ display: 'inline-flex', gap: '8px' }}>
                <Button
                  size="sm"
                  variant="secondary"
                  shape="capsule"
                  leadingIcon={<Edit3 size={13} />}
                  href={`/studio/articles/${encodeURIComponent(art.publicCode)}`}
                  onClick={
                    onOpenWorkbench
                      ? e => {
                          e.preventDefault()
                          onOpenWorkbench(art.publicCode)
                        }
                      : undefined
                  }
                  testId={`studio-edit-draft-${art.publicCode}`}
                >
                  编辑独立草稿
                </Button>
              </div>
            </div>
          ))}
        </div>

        {/* Co-Author Collaboration Handshake Inbox */}
        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: '12px',
            padding: '18px 20px',
            borderRadius: 'var(--dkf-radius-lg)',
            backgroundColor: 'var(--dkf-surface-subtle)',
          }}
          data-testid="studio-collab-inbox"
        >
          <SectionHeader
            icon={<Users size={16} />}
            title={ta('articles.collabInboxTitle')}
            badge={pendingCollabs.length}
          />
          {collabInvites.map(inv => (
            <div
              key={inv.inviteId}
              style={{
                display: 'flex',
                flexWrap: 'wrap',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: '12px',
                padding: '12px 14px',
                borderRadius: 'var(--dkf-radius-card)',
                backgroundColor: 'var(--dkf-inset-bg)',
              }}
            >
              <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                  <Badge tone="soft">{inv.roleLabel}</Badge>
                  <span style={{ fontSize: '12.5px', color: 'var(--dkf-text-3)' }}>
                    @{inv.inviterName} · {inv.publicCode}
                  </span>
                </div>
                <strong style={{ fontSize: '14px', color: 'var(--dkf-text-1)' }}>{inv.articleTitle}</strong>
              </div>

              {inv.status === 'pending' ? (
                <div style={{ display: 'inline-flex', gap: '8px' }}>
                  <Button
                    size="sm"
                    variant="secondary"
                    shape="capsule"
                    testId={`collab-decline-${inv.inviteId}`}
                    onClick={() => handleRespondCollab(inv, 'declined')}
                  >
                    {ta('articles.collabDecline')}
                  </Button>
                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    leadingIcon={<CheckCircle2 size={14} />}
                    testId={`collab-accept-${inv.inviteId}`}
                    onClick={() => handleRespondCollab(inv, 'accepted')}
                  >
                    {ta('articles.collabAccept')}
                  </Button>
                </div>
              ) : (
                <Badge tone={inv.status === 'accepted' ? 'success' : 'neutral'}>
                  {inv.status === 'accepted' ? ta('articles.collabAccept') : ta('articles.collabDecline')}
                </Badge>
              )}
            </div>
          ))}
        </div>

        {/* Reader Errata Inbox */}
        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: '12px',
            padding: '18px 20px',
            borderRadius: 'var(--dkf-radius-lg)',
            backgroundColor: 'var(--dkf-surface-subtle)',
          }}
          data-testid="studio-errata-inbox"
        >
          <SectionHeader
            icon={<Inbox size={16} />}
            title={ta('articles.errataInboxTitle')}
            badge={pendingErrata.length}
          />
          {errataInbox.map(err => (
            <div
              key={err.errataId}
              style={{
                display: 'flex',
                flexDirection: 'column',
                gap: '8px',
                padding: '14px',
                borderRadius: 'var(--dkf-radius-card)',
                backgroundColor: 'var(--dkf-inset-bg)',
              }}
            >
              <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
                <span style={{ fontSize: '12.5px', fontWeight: 680, color: 'var(--dkf-text-2)' }}>
                  @{err.proposerName} · {err.publicCode} ({err.blockId})
                </span>
                {err.status === 'pending' ? (
                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    leadingIcon={<CheckCircle2 size={14} />}
                    testId={`errata-accept-${err.errataId}`}
                    onClick={() => handleAcceptErrata(err)}
                  >
                    {ta('articles.errataAcceptMint')}
                  </Button>
                ) : (
                  <Badge tone="success">已采纳升版</Badge>
                )}
              </div>
              <div style={{ fontSize: '13px', color: 'var(--dkf-text-3)' }}>
                <del>{err.originalText}</del> →{' '}
                <strong style={{ color: 'var(--dkf-text-1)' }}>{err.suggestedText}</strong>
              </div>
              <div style={{ fontSize: '12.5px', color: 'var(--dkf-text-2)' }}>{err.reason}</div>
            </div>
          ))}
        </div>
      </section>
    )
  }

  return (
    <section
      data-testid={testId}
      style={{ display: 'flex', flexDirection: 'column', gap: '18px' }}
    >
      {/* Community Stage Header Strip */}
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: '14px',
          padding: '20px 22px',
          borderRadius: 'var(--dkf-radius-lg)',
          backgroundColor: 'var(--dkf-surface-subtle)',
        }}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', maxWidth: '68ch' }}>
          <SectionHeader
            size="lg"
            icon={<BookOpen size={18} />}
            title={ta('articles.feedTitle')}
            watermark="COMMUNITY"
            badge={filteredDiscover.length}
          />
          <p style={{ margin: 0, fontSize: '13.5px', color: 'var(--dkf-text-2)', lineHeight: 1.6 }}>
            {ta('articles.feedSubtitle')}
          </p>
        </div>

        <div style={{ display: 'inline-flex', flexWrap: 'wrap', gap: '8px' }}>
          <Button
            size="sm"
            variant="secondary"
            shape="capsule"
            leadingIcon={<PenTool size={14} />}
            href="/studio/articles"
            onClick={
              onOpenWorkbench
                ? e => {
                    e.preventDefault()
                    onOpenWorkbench()
                  }
                : undefined
            }
            testId="community-open-workbench-btn"
          >
            {ta('articles.newArticleBtn')}
          </Button>
          <Button
            size="sm"
            variant="primary"
            shape="capsule"
            leadingIcon={<MessageSquarePlus size={14} />}
            testId="community-open-quick-post-btn"
            onClick={() => onOpenQuickPost?.()}
          >
            圈内 20 秒快帖
          </Button>
        </div>
      </div>

      {/* Facet Filter Pills & 3-Way Sort */}
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: '12px',
        }}
      >
        <PillSwitcher<CommunityArticleFilterId>
          size="sm"
          tone="soft"
          ariaLabel={ta('articles.feedTitle')}
          value={facet}
          onValueChange={nextFacet => {
            runFluidTransition(() => {
              setFacet(nextFacet)
            }, 'dkf-fluid-reorder')
          }}
          testId="community-feed-facet-pills"
          options={[
            { id: 'all', label: ta('articles.filterAll') },
            { id: 'circle', label: ta('articles.filterCircle') },
            { id: 'standalone', label: ta('articles.filterStandalone') },
            { id: 'math', label: ta('articles.filterMath') },
            { id: 'code', label: ta('articles.filterCode') },
            { id: 'attachments', label: ta('articles.filterAttachments') },
          ]}
        />

        <Segmented<CommunityArticleSortId>
          size="sm"
          ariaLabel="Community articles sort"
          value={sortBy}
          onValueChange={nextSort => {
            runFluidTransition(() => {
              setSortBy(nextSort)
            }, 'dkf-fluid-reorder')
          }}
          testId="community-feed-sort-segmented"
          options={[
            { id: 'last_replied', label: ta('articles.sortLastReplied') },
            { id: 'hot', label: ta('articles.sortHot') },
            { id: 'newest', label: ta('articles.sortNewest') },
          ]}
        />
      </div>

      {filteredDiscover.length > 0 ? (
        <FluidCollection scopeId="community-discover-articles">
          <div
            style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}
            data-testid="community-editorial-feed-list"
          >
            {filteredDiscover.map((art, idx) => renderEditorialCard(art, idx))}
          </div>
        </FluidCollection>
      ) : (
        <EmptyState
          variant="search"
          title={ta('articles.feedTitle')}
          description={ta('articles.feedSubtitle')}
          onClearFilters={() => setFacet('all')}
        />
      )}
    </section>
  )
}
