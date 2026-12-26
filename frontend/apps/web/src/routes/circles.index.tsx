import { CommunityAppShell } from '@dokidoki/app-shell'
import { CircleQuickPostDrawer, CirclesDirectoryStage } from '@dokidoki/domain-circles'
import { createFileRoute, useRouter, useRouterState } from '@tanstack/react-router'
import { useState } from 'react'

export const Route = createFileRoute('/circles/')({
  head: () => ({
    meta: [{ title: 'DokiDoki · 同好圈子广场' }],
  }),
  component: CirclesIndexRoute,
})

function CirclesIndexRoute() {
  const router = useRouter()
  const isRouteLoading = useRouterState({ select: s => s.isLoading })
  const [quickOpen, setQuickOpen] = useState(false)
  const [quickSlug, setQuickSlug] = useState<string | undefined>(undefined)

  return (
    <CommunityAppShell
      activeNav="partitions"
      stageMode="community"
      routeLoading={isRouteLoading}
      onStageModeChange={next => {
        if (next === 'media') {
          void router.navigate({ href: '/' })
        }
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
      <CirclesDirectoryStage
        onOpenCircle={slug => {
          void router.navigate({ href: `/circles/${encodeURIComponent(slug)}` })
        }}
        onOpenQuickPost={slug => {
          setQuickSlug(slug)
          setQuickOpen(true)
        }}
        onOpenFullWorkbench={() => {
          void router.navigate({ href: '/studio/articles' })
        }}
      />

      <CircleQuickPostDrawer
        open={quickOpen}
        onOpenChange={setQuickOpen}
        defaultCircleRef={quickSlug}
        onCreated={created => {
          void router.navigate({ href: `/circles/${encodeURIComponent(created.circleSlug)}` })
        }}
        onUpgradeToWorkbench={() => {
          void router.navigate({ href: '/studio/articles?handoff=1' })
        }}
      />
    </CommunityAppShell>
  )
}
