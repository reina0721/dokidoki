import { CommunityAppShell } from '@dokidoki/app-shell'
import { AnthologyReaderStage, resolveSeedAnthology } from '@dokidoki/domain-articles'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'

export const Route = createFileRoute('/anthologies/$anthologyId')({
  head: ({ params }) => {
    const matched = resolveSeedAnthology(params.anthologyId)
    return {
      meta: [
        {
          title: matched ? `${matched.title} · DokiDoki 连载文集` : 'DokiDoki · 连载文集',
        },
      ],
    }
  },
  component: AnthologyDetailRoute,
})

function AnthologyDetailRoute() {
  const { anthologyId } = Route.useParams()
  const router = useRouter()
  const isRouteLoading = useRouterState({ select: s => s.isLoading })

  return (
    <CommunityAppShell
      activeNav="library"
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
      <AnthologyReaderStage
        key={anthologyId}
        anthologyId={anthologyId}
        onOpenArticle={code => {
          void router.navigate({ href: `/articles/${encodeURIComponent(code)}` })
        }}
      />
    </CommunityAppShell>
  )
}
