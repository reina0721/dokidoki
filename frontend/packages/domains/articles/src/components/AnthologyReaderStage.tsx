import { useAppShell } from '@dokidoki/app-shell'
import {
  Avatar,
  Badge,
  BookOpen,
  Button,
  COVER_SCENE_ACCENT_HEX,
  CopyButton,
  CoverAtmosphereScope,
  CoverSceneArt,
  EditorialPostCard,
  RollingNumber,
  SectionHeader,
  ShadingIcon,
  Sparkles,
  StatusStage,
} from '@dokidoki/design-system'
import { useMemo, useState } from 'react'
import {
  SEED_ANTHOLOGIES,
  resolveSeedAnthology,
  resolveSeedArticle,
  type SeedArticleBundle,
} from '../data/seed-articles.ts'
import { useArticlesI18n } from '../i18n.ts'

export interface AnthologyReaderStageProps {
  readonly anthologyId: string
  readonly onOpenArticle?: (publicCode: string) => void
  readonly testId?: string
}

export function AnthologyReaderStage({
  anthologyId,
  onOpenArticle,
  testId = 'anthology-reader-stage',
}: AnthologyReaderStageProps) {
  const { isDark, effectiveSeedHex, pushToast } = useAppShell()
  const { ta } = useArticlesI18n()

  const anthology = useMemo(
    () => resolveSeedAnthology(anthologyId) ?? SEED_ANTHOLOGIES[0],
    [anthologyId],
  )
  const [subscribed, setSubscribed] = useState(false)
  const [subCount, setSubCount] = useState(() => anthology?.subscriberCount ?? 0)

  const chapters = useMemo<readonly SeedArticleBundle[]>(() => {
    if (!anthology) return []
    return anthology.chapterRefs
      .map(ref => resolveSeedArticle(ref))
      .filter((x): x is SeedArticleBundle => Boolean(x))
  }, [anthology])

  if (!anthology) {
    return (
      <StatusStage
        code={404}
        title="未找到该连载文集"
        description="该文集可能已被作者归档或尚未发布公开章节。"
        action={
          <Button variant="primary" shape="capsule" href="/?stage=community">
            返回社区专栏流
          </Button>
        }
      />
    )
  }

  const rssFeedUrl = `https://dokidoki.moe/api/v1/anthologies/${anthology.anthologyId}/feed.json`

  return (
    <div
      data-testid={testId}
      style={{ display: 'flex', flexDirection: 'column', gap: '20px', paddingBottom: '32px' }}
    >
      <CoverAtmosphereScope
        coverHex={COVER_SCENE_ACCENT_HEX[anthology.scene]}
        dark={isDark}
        fallbackSeedHex={effectiveSeedHex}
        testId={`${testId}-hero`}
        style={{ padding: '24px 26px' }}
      >
        <ShadingIcon preset="sparkles" position="bottom-right" size={118} motion="elastic-steps" />
        <div
          style={{
            position: 'relative',
            zIndex: 1,
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: '18px',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: '16px', flex: '1 1 320px', minWidth: 0 }}>
            <div
              style={{
                width: '74px',
                height: '74px',
                borderRadius: '20px',
                overflow: 'clip',
                flexShrink: 0,
                boxShadow: 'var(--dkf-shadow-air)',
              }}
            >
              <CoverSceneArt scene={anthology.scene} />
            </div>

            <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', minWidth: 0 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <Badge tone="soft">
                  <BookOpen size={11} aria-hidden="true" />
                  <span>{ta('articles.anthologyNavLabel')}</span>
                </Badge>
                <span style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                  共 {chapters.length} 章 · 更新于 {anthology.updatedAt}
                </span>
              </div>
              <h1 style={{ margin: 0, fontSize: '22px', fontWeight: 840, color: 'var(--dkf-text-1)' }}>
                {anthology.title}
              </h1>
              <p style={{ margin: 0, fontSize: '13.5px', color: 'var(--dkf-text-2)', maxWidth: '68ch' }}>
                {anthology.description}
              </p>
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: '8px', fontSize: '12.5px', color: 'var(--dkf-text-3)' }}>
                <Avatar size="xs" fallback={anthology.authorName.slice(0, 1)} illustrationSeed={anthology.authorSeed} />
                <span>@{anthology.authorName}</span>
                <span>·</span>
                <span className="dkf-tabular">
                  <RollingNumber value={subCount} /> 订阅读者
                </span>
              </div>
            </div>
          </div>

          <div style={{ display: 'inline-flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px' }}>
            <CopyButton
              size="sm"
              text={rssFeedUrl}
              label={ta('articles.copyRssBtn')}
              testId="anthology-copy-feed-btn"
            />
            <Button
              size="sm"
              variant={subscribed ? 'secondary' : 'primary'}
              shape="capsule"
              leadingIcon={<Sparkles size={14} />}
              testId="anthology-subscribe-btn"
              onClick={() => {
                const next = !subscribed
                setSubscribed(next)
                setSubCount(c => (next ? c + 1 : Math.max(0, c - 1)))
                pushToast(
                  next ? ta('articles.anthologySubscribed') : ta('articles.anthologySubscribe'),
                  'success',
                )
              }}
            >
              {subscribed ? ta('articles.anthologySubscribed') : ta('articles.anthologySubscribe')}
            </Button>
          </div>
        </div>
      </CoverAtmosphereScope>

      <SectionHeader
        size="lg"
        icon={<BookOpen size={18} />}
        title="连载章节目录"
        badge={chapters.length}
      />

      <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }} data-testid="anthology-chapters-list">
        {chapters.map((chap, idx) => (
          <EditorialPostCard
            key={chap.articleId}
            testId={`anthology-chapter-${chap.publicCode}`}
            flairLabel={`Chapter ${String(idx + 1).padStart(2, '0')}`}
            title={chap.title}
            subtitle={chap.subtitle}
            excerpt={chap.summary}
            publicCode={chap.publicCode}
            wordCountText={`${chap.wordCount.toLocaleString('en-US')} 字`}
            readTimeText={`约 ${chap.readingMinutes} 分钟`}
            hasMath={chap.hasMath}
            hasCode={chap.hasCode}
            attachmentCount={chap.attachments.length}
            authorName={chap.author.nickname}
            replyCount={chap.replyCount}
            likeCount={chap.likeCount}
            viewCount={chap.viewCount}
            href={`/articles/${encodeURIComponent(chap.publicCode)}`}
            onClick={
              onOpenArticle
                ? e => {
                    e.preventDefault()
                    onOpenArticle(chap.publicCode)
                  }
                : undefined
            }
          />
        ))}
      </div>
    </div>
  )
}
