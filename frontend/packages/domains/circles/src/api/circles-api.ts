import type { CommunityClient, components } from '@dokidoki/contracts-sdk'

type Schemas = components['schemas']

export type CircleSummary = Schemas['CirclesSummary']
export type CircleDetail = Schemas['CirclesDetail']
export type CircleFlair = Schemas['CirclesFlair']
export type CircleTemplateField = Schemas['CirclesTemplateField']
export type CirclePost = Schemas['CirclesPost']
export type CircleModLog = Schemas['CirclesModLog']
export type CircleCheckinResult = Schemas['CirclesCheckinResult']
export type CircleJoinResult = Schemas['CirclesJoinResult']
export type CircleMyStanding = Schemas['CirclesMyCircle']
export type CircleCreatePostInput = Schemas['CirclesCreatePostRequest']
export type CircleJoinMode = CircleSummary['joinMode']

export type CircleBoardSort = 'last_replied' | 'hot' | 'latest' | 'essence'

const enc = (val: string) => encodeURIComponent(val.trim())

export function createCirclesDomainApi(client: CommunityClient) {
  return {
    listCircles(
      query: {
        readonly category?: string
        readonly q?: string
        readonly sort?: 'popular' | 'latest'
        readonly page?: number
        readonly pageSize?: number
      } = {},
      signal?: AbortSignal,
    ) {
      return client.requestList<CircleSummary>('/api/v1/circles', {
        query,
        signal,
      })
    },

    listMyCircles(
      query: { readonly page?: number; readonly pageSize?: number } = {},
      signal?: AbortSignal,
    ) {
      return client.requestList<CircleMyStanding>('/api/v1/me/circles', {
        query,
        signal,
      })
    },

    getCircle(circleRef: string, signal?: AbortSignal) {
      return client.requestData<CircleDetail>(`/api/v1/circles/${enc(circleRef)}`, { signal })
    },

    joinCircle(
      circleId: string,
      body: {
        readonly answers?: readonly string[]
        readonly reason?: string
        readonly inviteCode?: string
      } = {},
    ) {
      return client.requestData<CircleJoinResult>(`/api/v1/circles/${enc(circleId)}/join`, {
        method: 'POST',
        body,
      })
    },

    async leaveCircle(circleId: string): Promise<void> {
      await client.request<void>(`/api/v1/circles/${enc(circleId)}/leave`, {
        method: 'POST',
      })
    },

    checkinCircle(circleId: string) {
      return client.requestData<CircleCheckinResult>(`/api/v1/circles/${enc(circleId)}/checkin`, {
        method: 'POST',
      })
    },

    listFlairs(circleId: string, signal?: AbortSignal) {
      return client.requestData<readonly CircleFlair[]>(`/api/v1/circles/${enc(circleId)}/flairs`, {
        signal,
      })
    },

    listCirclePosts(
      circleId: string,
      query: {
        readonly sort?: CircleBoardSort
        readonly flairId?: string
        readonly page?: number
        readonly pageSize?: number
      } = {},
      signal?: AbortSignal,
    ) {
      if (query.sort === 'essence') {
        return client
          .requestData<Schemas['CirclesEssenceLibrary']>(`/api/v1/circles/${enc(circleId)}/essence`, {
            query: { flairId: query.flairId },
            signal,
          })
          .then(lib => ({
            items: [...lib.items],
            page: 1,
            pageSize: lib.items.length || 20,
            total: lib.items.length,
            hasMore: false,
          }))
      }
      return client.requestList<CirclePost>(`/api/v1/circles/${enc(circleId)}/posts`, {
        query: {
          sort: query.sort ?? 'last_replied',
          flairId: query.flairId || undefined,
          page: query.page ?? 1,
          pageSize: query.pageSize ?? 20,
        },
        signal,
      })
    },

    createCirclePost(circleId: string, body: CircleCreatePostInput) {
      return client.requestData<CirclePost>(`/api/v1/circles/${enc(circleId)}/posts`, {
        method: 'POST',
        body,
      })
    },

    pinCirclePost(circleId: string, postId: string, pinned: boolean, reason?: string) {
      return client.requestData<CirclePost>(
        `/api/v1/circles/${enc(circleId)}/posts/${enc(postId)}/${pinned ? 'pin' : 'unpin'}`,
        {
          method: 'POST',
          body: reason ? { reason } : undefined,
        },
      )
    },

    essenceCirclePost(
      circleId: string,
      postId: string,
      essence: boolean,
      category?: string,
      reason?: string,
    ) {
      return client.requestData<CirclePost>(
        `/api/v1/circles/${enc(circleId)}/posts/${enc(postId)}/${essence ? 'essence' : 'unessence'}`,
        {
          method: 'POST',
          body: { category, reason },
        },
      )
    },

    /**
     * Non-Destructive Circle Moderator Ejection:
     * Detaches the mounted article from this circle and writes an immutable `circle-mod-logs`
     * record without deleting the author's underlying article.
     */
    async ejectPostFromCircle(circleId: string, postId: string, reason?: string): Promise<void> {
      await client.request<void>(
        `/api/v1/circles/${enc(circleId)}/posts/${enc(postId)}/remove`,
        {
          method: 'POST',
          body: reason ? { reason } : undefined,
        },
      )
    },

    listModLogs(
      circleId: string,
      query: { readonly page?: number; readonly pageSize?: number } = {},
      signal?: AbortSignal,
    ) {
      return client.requestList<CircleModLog>(`/api/v1/circles/${enc(circleId)}/mod-logs`, {
        query,
        signal,
      })
    },
  }
}

export type CirclesDomainApi = ReturnType<typeof createCirclesDomainApi>
