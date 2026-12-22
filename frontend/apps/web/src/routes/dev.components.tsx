import { Skeleton, SkeletonThumbCard } from '@dokidoki/design-system'
import { createFileRoute, notFound } from '@tanstack/react-router'
import { createServerFn } from '@tanstack/react-start'
import { Suspense, lazy } from 'react'

const getDevComponentsGate = createServerFn({ method: 'GET' }).handler(async () => {
  const enabled =
    import.meta.env.DEV ||
    process.env.NODE_ENV !== 'production' ||
    process.env.DOKIDOKI_ENABLE_DEV_COMPONENTS === 'true' ||
    process.env.VITE_ENABLE_DEV_COMPONENTS === 'true'
  return { enabled }
})

const LazyComponentPlayground = lazy(
  () => import('../features/dev-components/ComponentPlayground.tsx'),
)

export const Route = createFileRoute('/dev/components')({
  loader: async () => {
    const { enabled } = await getDevComponentsGate()
    if (!enabled) {
      throw notFound()
    }
    return { enabled }
  },
  head: () => ({
    meta: [{ title: 'DokiDoki · UI Components Playground' }],
  }),
  component: DevComponentsRoute,
})

function DevComponentsRoute() {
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
      <LazyComponentPlayground />
    </Suspense>
  )
}
