import { CommunityAppShell } from '@dokidoki/app-shell'
import { CircleHubStage, findSeedCircle, type CircleBoardSort } from '@dokidoki/domain-circles'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'

interface CircleHubSearch {
  readonly flair?: string
  readonly sort?: CircleBoardSort
}

const VALID_CIRCLE_SORTS = new Set<CircleBoardSort>(['last_replied', 'hot', 'latest', 'essence'])

export const Route = createFileRoute('/circles/$circleRef')({
  validateSearch: (raw: Record<string, unknown>): CircleHubSearch => ({
    flair: typeof raw.flair === 'string' && raw.flair.trim() ? raw.flair.trim() : undefined,
    sort:
      typeof raw.sort === 'string' && VALID_CIRCLE_SORTS.has(raw.sort as CircleBoardSort)
        ? (raw.sort as CircleBoardSort)
        : undefined,
  }),
  head: ({ params }) => {
    const circle = findSeedCircle(params.circleRef)
    return {
      meta: [{ title: circle ? `${circle.name} · DokiDoki 圈子` : 'DokiDoki · 同好圈子' }],
    }
  },
  component: CircleDetailRoute,
})

function CircleDetailRoute() {
  const { circleRef } = Route.useParams()
  const search = Route.useSearch()
  const router = useRouter()
  const isRouteLoading = useRouterState({ select: s => s.isLoading })

  return (
    <CommunityAppShell
      activeNav="partitions"
      stageMode="community"
      routeLoading={isRouteLoading}
      onStageModeChange={next => {
        void router.navigate({ href: next === 'media' ? '/' : '/?stage=community' })
      }}
      onSelectNav={nav => {
        void router.navigate({
          href: nav === 'discover' ? '/?stage=community' : `/?stage=community&tab=${nav}`,
        })
      }}
      onDirectJump={target => {
        void router.navigate({ href: target.href })
      }}
      onSearchSubmit={q => {
        void router.navigate({ href: `/?stage=community&q=${encodeURIComponent(q)}` })
      }}
    >
      <CircleHubStage
        key={circleRef}
        circleRef={circleRef}
        initialFlairId={search.flair ?? 'all'}
        initialSort={search.sort ?? 'last_replied'}
        onOpenArticle={articleCode => {
          void router.navigate({ href: `/articles/${encodeURIComponent(articleCode)}` })
        }}
        onUpgradeToWorkbench={() => {
          void router.navigate({ href: '/studio/articles?handoff=1' })
        }}
      />
    </CommunityAppShell>
  )
}
