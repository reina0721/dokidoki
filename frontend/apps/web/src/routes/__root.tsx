import { AppShellProvider, CommunityAppShell, useAppShell } from '@dokidoki/app-shell'
import { Button, StatusStage, getThemeBootInlineScript } from '@dokidoki/design-system'
import { createWebHostPorts } from '@dokidoki/host-ports'
import { negotiateAcceptLanguage, resolveTextDirection, type SupportedLocale } from '@dokidoki/i18n'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { HeadContent, Outlet, Scripts, createRootRoute } from '@tanstack/react-router'
import { createServerFn } from '@tanstack/react-start'
import { getRequestHeader } from '@tanstack/react-start/server'
import { useState, type ReactNode } from 'react'
import appCss from '../styles.css?url'

const getBootstrapRequestContext = createServerFn({ method: 'GET' }).handler(async () => {
  const acceptLanguage = getRequestHeader('accept-language')
  const cookieHeader = getRequestHeader('cookie') || ''
  const defaultLocale = process.env.DOKIDOKI_DEFAULT_LOCALE || 'zh-Hans'
  const locale = negotiateAcceptLanguage(
    acceptLanguage,
    negotiateAcceptLanguage(defaultLocale, 'zh-Hans'),
  )
  const hasSessionCookie = /(?:^|;\s*)dokidoki_session=/.test(cookieHeader)
  return {
    locale,
    dir: resolveTextDirection(locale),
    hasSessionCookie,
  }
})

export const Route = createRootRoute({
  loader: () => getBootstrapRequestContext(),
  head: () => ({
    meta: [
      { charSet: 'utf-8' },
      { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' },
      { title: 'DokiDoki' },
    ],
    links: [{ rel: 'stylesheet', href: appCss }],
  }),
  notFoundComponent: RootNotFound,
  component: RootComponent,
})

function RootNotFound() {
  const { t } = useAppShell()
  return (
    <CommunityAppShell>
      <div style={{ paddingTop: '28px' }}>
        <StatusStage
          code={404}
          testId="root-not-found"
          title={t('status.404.title')}
          description={t('status.404.desc')}
          action={
            <Button variant="primary" shape="capsule" href="/">
              {t('status.backHome')}
            </Button>
          }
        />
      </div>
    </CommunityAppShell>
  )
}

function RootComponent() {
  const { locale, dir } = Route.useLoaderData()
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 30_000,
            retry: 1,
          },
        },
      }),
  )
  const [ports] = useState(() => createWebHostPorts())

  return (
    <RootDocument locale={locale} dir={dir}>
      <QueryClientProvider client={queryClient}>
        <AppShellProvider ports={ports} initialLocale={locale}>
          <Outlet />
        </AppShellProvider>
      </QueryClientProvider>
    </RootDocument>
  )
}

function RootDocument({
  locale,
  dir,
  children,
}: Readonly<{ locale: SupportedLocale; dir: 'ltr' | 'rtl'; children: ReactNode }>) {
  return (
    <html lang={locale} dir={dir} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: getThemeBootInlineScript() }} />
        <HeadContent />
      </head>
      <body>
        {children}
        <Scripts />
      </body>
    </html>
  )
}
