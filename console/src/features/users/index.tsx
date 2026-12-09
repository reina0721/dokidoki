import { useQuery } from '@tanstack/react-query'
import { getRouteApi, Link } from '@tanstack/react-router'
import { ExternalLink, RefreshCw, ShieldAlert } from 'lucide-react'
import { ApiError, apiEnvelope, requestErrorMessage } from '@/lib/api'
import { useSession } from '@/lib/session'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Header } from '@/components/layout/header'
import { Main } from '@/components/layout/main'
import { ThemeSwitch } from '@/components/theme-switch'
import { canReadUsers } from './permissions'
import { type UsersSearch } from './search'
import { type UserProfile, UsersTable } from './users-table'

const route = getRouteApi('/_authenticated/users/')

export function Users() {
  const search = route.useSearch()
  const navigate = route.useNavigate()
  const { data: session } = useSession()
  const {
    page = 1,
    pageSize = 20,
    pendingOnly = false,
    sortBy = 'uid',
    sortOrder = 'asc',
    uid,
  } = search
  const params = new URLSearchParams({
    page: String(page),
    pageSize: String(pageSize),
    sortBy,
    sortOrder,
  })
  if (pendingOnly) params.set('pendingOnly', 'true')
  if (uid) params.set('uid', uid)
  const path = '/api/v1/admin/users?' + params.toString()
  const allowed = session && canReadUsers(session.permissions)
  const query = useQuery({
    queryKey: ['users', session?.sessionId, uid, pendingOnly, path],
    queryFn: ({ signal }) => apiEnvelope<UserProfile[]>(path, { signal }),
    placeholderData: (previous, previousQuery) => {
      const key = previousQuery?.queryKey
      if (
        previous &&
        key?.[1] === session?.sessionId &&
        key?.[2] === uid &&
        key?.[3] === pendingOnly
      ) {
        return { meta: previous.meta, data: [] }
      }
    },
    enabled: Boolean(session && allowed),
    networkMode: 'always',
    retry: false,
  })
  const status =
    query.error instanceof ApiError ? query.error.status : undefined
  const denied = Boolean(session && !allowed) || status === 403

  function update(changes: Partial<UsersSearch>) {
    void navigate({ search: { ...search, ...changes } })
  }

  return (
    <>
      <Header fixed>
        <span className='text-sm font-medium'>用户管理</span>
        <div className='ms-auto'>
          <ThemeSwitch />
        </div>
      </Header>
      <Main className='flex min-w-0 flex-1 flex-col gap-5'>
        <div className='flex flex-wrap items-center justify-between gap-3'>
          <div>
            <h1 className='text-2xl font-bold tracking-tight'>用户目录</h1>
            <p className='text-muted-foreground mt-1 text-sm'>
              按 UID 查找用户，查看资料审核状态。
            </p>
          </div>
          <div className='flex flex-wrap items-center gap-2'>
            <Button variant='outline' size='sm' asChild>
              <a
                href='/examples/users'
                target='_blank'
                rel='noopener noreferrer'
              >
                对照原版
                <ExternalLink aria-hidden='true' />
              </a>
            </Button>
            {allowed && !denied && (
              <Button
                variant='outline'
                disabled={query.isFetching}
                onClick={() => void query.refetch()}
              >
                <RefreshCw
                  className={query.isFetching ? 'animate-spin' : undefined}
                />
                刷新
              </Button>
            )}
          </div>
        </div>
        {denied ? (
          <Alert>
            <ShieldAlert aria-hidden='true' />
            <AlertDescription>
              当前账号没有查看用户目录的权限。
            </AlertDescription>
          </Alert>
        ) : (
          <UsersTable
            users={query.data?.data ?? []}
            meta={query.data?.meta?.page}
            search={search}
            onChange={update}
            status={
              query.isError ? (
                <Alert variant='destructive'>
                  <ShieldAlert aria-hidden='true' />
                  <AlertDescription className='gap-3'>
                    <p>
                      {status === 401
                        ? '登录已过期，请重新登录。'
                        : requestErrorMessage(query.error)}
                    </p>
                    {status === 401 ? (
                      <Button asChild variant='outline'>
                        <Link
                          to='/sign-in'
                          search={{
                            redirect:
                              window.location.pathname + window.location.search,
                          }}
                        >
                          重新登录
                        </Link>
                      </Button>
                    ) : (
                      <Button
                        variant='outline'
                        onClick={() => void query.refetch()}
                      >
                        重试
                      </Button>
                    )}
                  </AlertDescription>
                </Alert>
              ) : query.isPending || query.isPlaceholderData ? (
                <div role='status' className='grid gap-3'>
                  <p className='text-muted-foreground text-sm'>
                    正在读取用户目录…
                  </p>
                  <Skeleton aria-hidden='true' className='h-24 w-full' />
                </div>
              ) : undefined
            }
          />
        )}
      </Main>
    </>
  )
}
