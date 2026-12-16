import { onAuthReauthenticated, onAuthSessionCleared, onHighSecElevated } from '~/platform/auth'
import { onConsoleLocaleChanged } from '~/platform/i18n'
import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query'

export default defineNuxtPlugin((nuxtApp) => {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        gcTime: 300_000,
        retry: false,
        refetchOnWindowFocus: false,
      },
      mutations: {
        retry: false,
      },
    },
  })

  nuxtApp.vueApp.use(VueQueryPlugin, { queryClient })
  nuxtApp.vueApp.onUnmount(onAuthSessionCleared(() => {
    queryClient.clear()
  }))
  nuxtApp.vueApp.onUnmount(onAuthReauthenticated(() => {
    void queryClient.refetchQueries({ type: 'active' })
  }))
  nuxtApp.vueApp.onUnmount(onHighSecElevated(() => {
    void queryClient.refetchQueries({ type: 'active' })
    void queryClient.invalidateQueries({
      type: 'inactive',
      predicate: query => query.state.status === 'error',
    })
  }))
  nuxtApp.vueApp.onUnmount(onConsoleLocaleChanged(() => {
    void queryClient.invalidateQueries()
  }))
})
