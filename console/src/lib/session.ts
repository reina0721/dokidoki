import { queryOptions, useQuery } from '@tanstack/react-query'
import { apiData, ApiError } from './api'
import type { components } from './contract.gen'

type Schema = components['schemas']
export const sessionOptions = queryOptions({
  queryKey: ['session'],
  queryFn: async ({ signal }) => {
    const session = await apiData<Schema['AccountsSessionStatusData']>(
      '/api/v1/auth/session',
      { signal }
    )
    if (!session.authenticated) return null
    const grants = await apiData<Schema['RbacMyPermissionsData']>(
      '/api/v1/me/permissions',
      { signal }
    )
    if (
      !session.sessionId ||
      session.accountId !== grants.accountId ||
      session.uid !== grants.uid
    ) {
      throw new ApiError(409, '会话已变更，请重新载入。')
    }
    return { ...grants, sessionId: session.sessionId }
  },
  staleTime: 10_000,
  networkMode: 'always',
  retry: false,
})

export function useSession() {
  return useQuery(sessionOptions)
}

export function loginTarget(redirect?: string): string {
  const target = redirect ?? ''
  if (/^\/users\/?(?:\?|$)/.test(target)) return target
  return '/users'
}

let sessionChannel: BroadcastChannel | undefined

export function announceSessionChange() {
  sessionChannel?.postMessage('changed')
}

export function listenForSessionChanges(refresh: () => void): () => void {
  if (typeof BroadcastChannel === 'undefined') return () => {}
  const channel = new BroadcastChannel('dokidoki-reference-session')
  sessionChannel = channel
  channel.onmessage = (message) => {
    if (message.data === 'changed') refresh()
  }
  return () => {
    channel.close()
    sessionChannel = undefined
  }
}
