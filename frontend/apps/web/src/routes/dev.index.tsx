import { Skeleton, SkeletonThumbCard } from '@dokidoki/design-system'
import { createFileRoute, notFound } from '@tanstack/react-router'
import { createServerFn } from '@tanstack/react-start'
import { Suspense, lazy } from 'react'

const getDevHubGate = createServerFn({ method: 'GET' }).handler(async () => {
  const enabled =
    import.meta.env.DEV ||
    process.env.NODE_ENV !== 'production' ||
    process.env.DOKIDOKI_ENABLE_DEV_COMPONENTS === 'true' ||
    process.env.VITE_ENABLE_DEV_COMPONENTS === 'true'
  return { enabled }
})

const LazyDeveloperHub = lazy(() => import('../features/dev-hub/DeveloperHub.tsx'))

export const Route = createFileRoute('/dev/')({
  loader: async () => {
    const { enabled } = await getDevHubGate()
    if (!enabled) {
      throw notFound()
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
        <div style={{ maxWidth: '1360px', margin: '0 auto', padding: '88px 24px', display: 'grid', gap: '20px' }}>
          <Skeleton height={56} radius="var(--dkf-radius-lg)" />
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))', gap: '20px' }}>
            <SkeletonThumbCard />
            <SkeletonThumbCard />
            <SkeletonThumbCard />
          </div>
        </div>
      }
    >
      <LazyDeveloperHub />
    </Suspense>
  )
}
