import type { PermissionRequirement } from '@dokidoki/contracts'
import { bootstrapAuthSession, fetchSetupStatus } from '../composables/useAuth.ts'
import { usePermission } from '../composables/usePermission.ts'

export default defineNuxtRouteMiddleware(async (to) => {
  if (to.path === '/setup') {
    const authed = await bootstrapAuthSession()
    if (authed) {
      return navigateTo('/')
    }
    const status = await fetchSetupStatus(true)
    if (!status.unreachable && status.initialized) {
      return navigateTo('/login')
    }
    return
  }

  if (to.path === '/login') {
    const authed = await bootstrapAuthSession()
    if (authed) {
      return navigateTo('/')
    }
    const status = await fetchSetupStatus()
    if (!status.initialized) {
      return navigateTo('/setup')
    }
    return
  }

  const authed = await bootstrapAuthSession()
  if (!authed) {
    const status = await fetchSetupStatus()
    if (!status.initialized) {
      return navigateTo('/setup')
    }
    return navigateTo({
      path: '/login',
      query: to.fullPath && to.fullPath !== '/' ? { redirect: to.fullPath } : undefined,
    })
  }

  const req = to.meta?.permissions as PermissionRequirement | undefined
  if (req) {
    const { can } = usePermission()
    if (!can(req)) {
      return navigateTo('/?denied=1')
    }
  }
})
