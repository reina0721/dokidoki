import {
  Badge,
  Button,
  CoverSceneArt,
  EmptyState,
  Lock,
  MessageSquarePlus,
  PenTool,
  PillSwitcher,
  RollingNumber,
  Search,
  SectionHeader,
  TextField,
  Users,
} from '@dokidoki/design-system'
import { useMemo, useState } from 'react'
import { SEED_CIRCLES, type SeedCircleBundle } from '../data/seed-circles.ts'
import { useCirclesI18n } from '../i18n.ts'

export type CircleCategoryFilter = 'all' | 'game' | 'tech' | 'anime' | 'music' | 'art'

export interface CirclesDirectoryStageProps {
  readonly circles?: readonly SeedCircleBundle[]
  readonly joinedSlugs?: readonly string[]
  readonly onOpenCircle?: (slug: string) => void
  readonly onOpenQuickPost?: (circleSlug?: string) => void
  readonly onOpenFullWorkbench?: () => void
  readonly testId?: string
}

export function CirclesDirectoryStage({
  circles = SEED_CIRCLES,
  joinedSlugs = ['godot-atelier', 'anime-sakuga-study'],
  onOpenCircle,
  onOpenQuickPost,
  onOpenFullWorkbench,
  testId = 'circles-directory-stage',
}: CirclesDirectoryStageProps) {
  const { tc } = useCirclesI18n()
  const [category, setCategory] = useState<CircleCategoryFilter>('all')
  const [query, setQuery] = useState('')

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    return circles.filter(c => {
      if (category !== 'all' && c.category !== category) return false
      if (!q) return true
      return (
        c.name.toLowerCase().includes(q) ||
        c.slug.toLowerCase().includes(q) ||
        c.description.toLowerCase().includes(q)
      )
    })
  }, [category, circles, query])

  return (
    <section
      data-testid={testId}
      style={{ display: 'flex', flexDirection: 'column', gap: '20px' }}
    >
      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'flex-start',
          justifyContent: 'space-between',
          gap: '14px',
          padding: '22px 24px',
          borderRadius: 'var(--dkf-radius-lg)',
          backgroundColor: 'var(--dkf-surface-subtle)',
        }}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: '6px', maxWidth: '68ch' }}>
          <SectionHeader
            size="lg"
            icon={<Users size={18} />}
            title={tc('circles.directoryTitle')}
            watermark="CIRCLES"
            badge={circles.length}
          />
          <p style={{ margin: 0, fontSize: '13.5px', color: 'var(--dkf-text-2)', lineHeight: 1.6 }}>
            {tc('circles.directorySubtitle')}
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
              onOpenFullWorkbench
                ? e => {
                    e.preventDefault()
                    onOpenFullWorkbench()
                  }
                : undefined
            }
            testId={`${testId}-open-workbench`}
          >
            {tc('circles.fullWorkbenchBtn')}
          </Button>
          <Button
            size="sm"
            variant="primary"
            shape="capsule"
            leadingIcon={<MessageSquarePlus size={14} />}
            testId={`${testId}-quick-post-btn`}
            onClick={() => onOpenQuickPost?.()}
          >
            {tc('circles.quickPostBtn')}
          </Button>
        </div>
      </div>

      <div
        style={{
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: '12px',
        }}
      >
        <PillSwitcher<CircleCategoryFilter>
          size="sm"
          tone="soft"
          ariaLabel={tc('circles.directoryTitle')}
          value={category}
          onValueChange={setCategory}
          testId={`${testId}-category-pills`}
          options={[
            { id: 'all', label: tc('circles.catAll') },
            { id: 'game', label: tc('circles.catGame') },
            { id: 'tech', label: tc('circles.catTech') },
            { id: 'anime', label: tc('circles.catAnime') },
            { id: 'music', label: tc('circles.catMusic') },
            { id: 'art', label: tc('circles.catArt') },
          ]}
        />

        <div style={{ width: 'min(320px, 100%)' }}>
          <TextField
            size="sm"
            value={query}
            onValueChange={setQuery}
            placeholder={tc('circles.searchPlaceholder')}
            leadingIcon={<Search size={14} />}
            testId={`${testId}-search-input`}
          />
        </div>
      </div>

      {filtered.length > 0 ? (
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fill, minmax(300px, 1fr))',
            gap: '16px',
          }}
          data-testid={`${testId}-grid`}
        >
          {filtered.map(circle => {
            const isJoined = joinedSlugs.includes(circle.slug)
            return (
              <div
                key={circle.circleId}
                data-testid={`circle-card-${circle.slug}`}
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
                <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                    <div
                      style={{
                        width: '54px',
                        height: '54px',
                        borderRadius: '16px',
                        overflow: 'clip',
                        flexShrink: 0,
                        boxShadow: 'var(--dkf-shadow-air)',
                      }}
                    >
                      <CoverSceneArt scene={circle.scene} />
                    </div>
                    <div style={{ minWidth: 0, flex: '1 1 auto' }}>
                      <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '6px' }}>
                        <h3 style={{ margin: 0, fontSize: '16px', fontWeight: 780, color: 'var(--dkf-text-1)' }}>
                          {circle.name}
                        </h3>
                        {isJoined ? <Badge tone="soft">{tc('circles.joinedBadge')}</Badge> : null}
                        {circle.joinMode === 'invite_private' ? (
                          <Badge tone="warning">
                            <Lock size={10} aria-hidden="true" />
                            <span>Invite</span>
                          </Badge>
                        ) : null}
                      </div>
                      <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }}>
                        c/{circle.slug}
                      </div>
                    </div>
                  </div>

                  <p style={{ margin: 0, fontSize: '13px', lineHeight: 1.6, color: 'var(--dkf-text-2)' }}>
                    {circle.description}
                  </p>

                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
                    {circle.flairs.map(flair => (
                      <Badge key={flair.flairId} tone="neutral">
                        {flair.name}
                      </Badge>
                    ))}
                  </div>
                </div>

                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: '10px',
                  }}
                >
                  <div style={{ fontSize: '12px', color: 'var(--dkf-text-3)' }} className="dkf-tabular">
                    <RollingNumber value={circle.memberCount} /> · <RollingNumber value={circle.postCount} />
                  </div>

                  <Button
                    size="sm"
                    variant="primary"
                    shape="capsule"
                    href={`/circles/${encodeURIComponent(circle.slug)}`}
                    onClick={
                      onOpenCircle
                        ? e => {
                            e.preventDefault()
                            onOpenCircle(circle.slug)
                          }
                        : undefined
                    }
                    testId={`enter-circle-btn-${circle.slug}`}
                  >
                    {tc('circles.enterCircle')}
                  </Button>
                </div>
              </div>
            )
          })}
        </div>
      ) : (
        <EmptyState
          variant="search"
          title={tc('circles.emptyPostsTitle')}
          description={tc('circles.emptyPostsDesc')}
          onClearFilters={() => {
            setCategory('all')
            setQuery('')
          }}
        />
      )}
    </section>
  )
}
