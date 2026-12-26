import { CommunityAppShell } from '@dokidoki/app-shell'
import { ArticleReaderStage, resolveSeedArticle } from '@dokidoki/domain-articles'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'

export const Route = createFileRoute('/articles/$articleRef')({
  head: ({ params }) => {
    const matched = resolveSeedArticle(params.articleRef)
    return {
      meta: [
        {
          title: matched
            ? `${matched.title} (${matched.publicCode}) · DokiDoki`
            : `专栏 ${params.articleRef} · DokiDoki`,
        },
      ],
    }
  },
  component: ArticleDetailRoute,
})

function ArticleDetailRoute() {
  const { articleRef } = Route.useParams()
  const router = useRouter()
  const isRouteLoading = useRouterState({ select: s => s.isLoading })

  return (
    <CommunityAppShell
      activeNav="discover"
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
      <ArticleReaderStage
        key={articleRef}
        articleRef={articleRef}
        onOpenCircle={slug => {
          void router.navigate({ href: `/circles/${encodeURIComponent(slug)}` })
        }}
        onOpenArticle={nextRef => {
          void router.navigate({ href: `/articles/${encodeURIComponent(nextRef)}` })
        }}
        onOpenAnthology={anthId => {
          void router.navigate({ href: `/anthologies/${encodeURIComponent(anthId)}` })
        }}
        onEditInWorkbench={code => {
          void router.navigate({ href: `/studio/articles/${encodeURIComponent(code)}` })
        }}
      />
    </CommunityAppShell>
  )
}
