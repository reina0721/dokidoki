import {
  createFileRoute,
  Link,
  Navigate,
  redirect,
  useRouter,
} from '@tanstack/react-router'
import { ApiError, requestErrorMessage } from '@/lib/api'
import { sessionOptions, useSession } from '@/lib/session'
import { Button } from '@/components/ui/button'
import { AuthenticatedLayout } from '@/components/layout/authenticated-layout'

export const Route = createFileRoute('/_authenticated')({
  beforeLoad: async ({ context, location }) => {
    try {
      const session = await context.queryClient.fetchQuery(sessionOptions)
      if (session) return
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) throw error
    }
    throw redirect({
      to: '/sign-in',
      search: { redirect: location.href },
      replace: true,
    })
  },
  errorComponent: ({ error }) => <SessionFailure error={error} />,
  component: ProtectedLayout,
})

function ProtectedLayout() {
  const session = useSession()
  if (session.isError) return <SessionFailure error={session.error} />
  if (session.data === null)
    return (
      <Navigate
        to='/sign-in'
        search={{ redirect: location.pathname + location.search }}
        replace
      />
    )
  return session.data ? (
    <AuthenticatedLayout key={session.data.sessionId} />
  ) : null
}

function SessionFailure({ error }: { error: unknown }) {
  const router = useRouter()
  return (
    <main className='mx-auto grid min-h-svh max-w-sm content-center gap-4 p-6'>
      <h1 className='text-xl font-semibold'>无法读取会话</h1>
      <p role='alert' className='text-muted-foreground text-sm'>
        {requestErrorMessage(error)}
      </p>
      <Button onClick={() => void router.invalidate()}>重试</Button>
      <Button asChild variant='outline'>
        <Link to='/design'>查看设计样板</Link>
      </Button>
    </main>
  )
}
