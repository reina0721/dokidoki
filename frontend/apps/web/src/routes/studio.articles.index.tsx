import { CommunityAppShell } from '@dokidoki/app-shell'
import { ArticleStudioWorkbench } from '@dokidoki/domain-articles'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'
import { useEffect, useState } from 'react'

interface StudioNewArticleSearch {
  readonly circle?: string
  readonly handoff?: string
}

export const Route = createFileRoute('/studio/articles/')({
  validateSearch: (raw: Record<string, unknown>): StudioNewArticleSearch => ({
    circle: typeof raw.circle === 'string' && raw.circle.trim() ? raw.circle.trim() : undefined,
    handoff: typeof raw.handoff === 'string' ? raw.handoff : undefined,
  }),
  head: () => ({
    meta: [{ title: 'DokiDoki · 富文档双模写作台' }],
  }),
  component: StudioNewArticleRoute,
})

function StudioNewArticleRoute() {
  const search = Route.useSearch()
  const router = useRouter()
  const isRouteLoading = useRouterState({ select: s => s.isLoading })
  const [bootReady, setBootReady] = useState(false)

  useEffect(() => {
    setBootReady(true)
  }, [])

  return (
    <CommunityAppShell
      activeNav="studio"
      stageMode="community"
      layout="wide"
      routeLoading={isRouteLoading}
      bootVeil={{
        ready: bootReady,
        label: '正在装载富文档双模写作台⋯⋯',
        minDwellMs: 120,
      }}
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
      <ArticleStudioWorkbench
        initialCircleSlug={search.circle}
        consumeHandoff
        onPublished={publicCode => {
          void router.navigate({ href: `/articles/${encodeURIComponent(publicCode)}` })
        }}
      />
    </CommunityAppShell>
  )
}
