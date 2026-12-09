import { StrictMode } from 'react'
import ReactDOM from 'react-dom/client'
import {
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from '@tanstack/react-query'
import { RouterProvider, createRouter } from '@tanstack/react-router'
import { toast } from 'sonner'
import { ApiError } from '@/lib/api'
import { listenForSessionChanges } from '@/lib/session'
import { DirectionProvider } from './context/direction-provider'
import { FontProvider } from './context/font-provider'
import { ThemeProvider } from './context/theme-provider'
import { routeTree } from './routeTree.gen'
import './styles/index.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failures, cause) =>
        failures < 1 && !(cause instanceof ApiError && cause.status < 500),
      staleTime: 10_000,
    },
  },
  queryCache: new QueryCache({
    onError: (error) => {
      if (
        error instanceof ApiError &&
        error.status === 401 &&
        window.location.pathname.startsWith('/users')
      ) {
        const redirect = window.location.pathname + window.location.search
        queryClient.clear()
        toast.error('会话已失效，请重新登录。')
        void router.navigate({
          to: '/sign-in',
          search: { redirect },
          replace: true,
        })
      }
    },
  }),
})

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: 'intent',
  defaultPreloadStaleTime: 0,
})

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router
  }
}

const unsubscribe = listenForSessionChanges(() => {
  queryClient.clear()
  void router.invalidate()
})
if (import.meta.hot) import.meta.hot.dispose(unsubscribe)

const root = ReactDOM.createRoot(document.getElementById('root')!)
root.render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <FontProvider>
          <DirectionProvider>
            <RouterProvider router={router} />
          </DirectionProvider>
        </FontProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>
)
