import { CommunityAppShell } from '@dokidoki/app-shell'
import {
  SkeletonSpotlightStage,
  SkeletonThumbCard,
  createLazyPreloadable,
} from '@dokidoki/design-system'
import { createFileRoute, notFound } from '@tanstack/react-router'
import { createServerFn } from '@tanstack/react-start'
import { Suspense } from 'react'

const getDevHubGate = createServerFn({ method: 'GET' }).handler(async () => {
  const enabled =
    import.meta.env.DEV ||
    process.env.NODE_ENV !== 'production' ||
    process.env.DOKIDOKI_ENABLE_DEV_COMPONENTS === 'true' ||
    process.env.VITE_ENABLE_DEV_COMPONENTS === 'true'
  return { enabled }
})

const LazyDeveloperHub = createLazyPreloadable(
  () => import('../features/dev-hub/DeveloperHub.tsx'),
)

export const Route = createFileRoute('/dev/')({
  loader: async () => {
    const { enabled } = await getDevHubGate()
    if (!enabled) {
      throw notFound()
    }
    if (typeof window !== 'undefined') {
      void LazyDeveloperHub.preload()
    }
    return { enabled }
  },
  head: () => ({
    meta: [{ title: 'DokiDoki · 开发测试页面' }],
  }),
  component: DevHubRoute,
})

function DevHubRoute() {
  return (
    <Suspense
      fallback={
        <CommunityAppShell routeLoading>
          <div className="dkf-pg">
            <SkeletonSpotlightStage />
            <div className="dkf-video-grid">
              <SkeletonThumbCard waveIndex={0} />
              <SkeletonThumbCard waveIndex={1} />
              <SkeletonThumbCard waveIndex={2} />
            </div>
          </div>
        </CommunityAppShell>
      }
    >
      <LazyDeveloperHub />
    </Suspense>
  )
}
