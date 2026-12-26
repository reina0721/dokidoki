import { CommunityAppShell } from '@dokidoki/app-shell'
import { ArticleStudioWorkbench } from '@dokidoki/domain-articles'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'
import { useEffect, useState } from 'react'

export const Route = createFileRoute('/studio/articles/$articleId')({
  head: ({ params }) => ({
    meta: [{ title: `编辑草稿 ${params.articleId} · DokiDoki 写作台` }],
  }),
  component: StudioEditArticleRoute,
})

function StudioEditArticleRoute() {
  const { articleId } = Route.useParams()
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
        label: '正在装载独立工作草稿⋯⋯',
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
        key={articleId}
        articleIdOrRef={articleId}
        consumeHandoff={false}
        onPublished={publicCode => {
          void router.navigate({ href: `/articles/${encodeURIComponent(publicCode)}` })
        }}
      />
    </CommunityAppShell>
  )
}
