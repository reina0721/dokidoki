import type { CommunityClient, components } from '@dokidoki/contracts-sdk'

type Schemas = components['schemas']

export type ArticleSummary = Schemas['ArticlesSummary']
export type ArticleDetail = Schemas['ArticlesDetail']
export type ArticleWorkingDraft = Schemas['ArticlesWorkingDraft']
export type ArticleASTBlock = Schemas['ArticlesASTBlock']
export type ArticleAttachment = Schemas['ArticlesAttachment']
export type ArticleAttachmentDownloadGrant = Schemas['ArticlesAttachmentDownloadGrant']
export type ArticleCollaborator = Schemas['ArticlesCollaborator']
export type ArticleCollaborationInviteItem = Schemas['ArticlesCollaborationInviteItem']
export type ArticleRevisionSummary = Schemas['ArticlesRevisionSummary']
export type ArticleRevisionDiff = Schemas['ArticlesRevisionDiff']
export type ArticleErrata = Schemas['ArticlesErrata']
export type ArticleAnthology = Schemas['ArticlesAnthology']
export type ArticleAccessGate = Schemas['ArticlesAccessGate']
export type ArticleCircleBadge = Schemas['ArticlesCircleBadge']
export type ArticleVisibility = ArticleSummary['visibility']

const enc = (val: string) => encodeURIComponent(val.trim())

export function createArticlesDomainApi(client: CommunityClient) {
  return {
    listPublicArticles(
      query: {
        readonly page?: number
        readonly pageSize?: number
        readonly sortBy?: 'createdAt' | 'viewCount' | 'updatedAt' | 'hotScore' | 'lastRepliedAt'
        readonly sortOrder?: 'asc' | 'desc'
        readonly partition?: string
        readonly circleId?: string
        readonly flairId?: string
        readonly venue?: 'all' | 'circle' | 'standalone'
        readonly hasMath?: boolean
        readonly hasCode?: boolean
        readonly hasAttachments?: boolean
        readonly tag?: string
        readonly q?: string
      } = {},
      signal?: AbortSignal,
    ) {
      return client.requestList<ArticleSummary>('/api/v1/articles', {
        query,
        signal,
      })
    },

    listMyArticles(
      query: {
        readonly status?: 'all' | 'draft' | 'pending' | 'published' | 'rejected' | 'archived'
        readonly page?: number
        readonly pageSize?: number
      } = {},
      signal?: AbortSignal,
    ) {
      return client.requestList<ArticleSummary>('/api/v1/me/articles', {
        query,
        signal,
      })
    },

    getArticle(
      articleRef: string,
      options: { readonly unlockToken?: string; readonly signal?: AbortSignal } = {},
    ) {
      return client.requestData<ArticleDetail>(`/api/v1/articles/${enc(articleRef)}`, {
        headers: options.unlockToken ? { 'X-Article-Unlock-Token': options.unlockToken } : undefined,
        signal: options.signal,
      })
    },

    unlockArticle(articleId: string, password: string) {
      return client.requestData<Schemas['ArticlesUnlockResponse']>(
        `/api/v1/articles/${enc(articleId)}/unlock`,
        {
          method: 'POST',
          body: { password },
        },
      )
    },

    recordView(articleId: string) {
      return client.requestData<Schemas['ArticlesRecordViewResponse']>(
        `/api/v1/articles/${enc(articleId)}/views`,
        { method: 'POST' },
      )
    },

    createWorkingDraft(body?: Schemas['ArticlesCreateDraftRequest']) {
      return client.requestData<ArticleWorkingDraft>('/api/v1/articles/drafts', {
        method: 'POST',
        body: body ?? {},
      })
    },

    getWorkingDraft(articleId: string, signal?: AbortSignal) {
      return client.requestData<ArticleWorkingDraft>(
        `/api/v1/articles/${enc(articleId)}/working-draft`,
        { signal },
      )
    },

    saveWorkingDraft(articleId: string, body: Schemas['ArticlesSaveWorkingDraftRequest']) {
      return client.requestData<ArticleWorkingDraft>(
        `/api/v1/articles/${enc(articleId)}/working-draft`,
        {
          method: 'PUT',
          body,
        },
      )
    },

    discardWorkingDraft(articleId: string) {
      return client.requestData<ArticleDetail>(
        `/api/v1/articles/${enc(articleId)}/working-draft`,
        { method: 'DELETE' },
      )
    },

    publishWorkingDraft(articleId: string, body?: Schemas['ArticlesPublishWorkingDraftRequest']) {
      return client.requestData<ArticleDetail>(`/api/v1/articles/${enc(articleId)}/publish`, {
        method: 'POST',
        body: body ?? {},
      })
    },

    createAttachmentUploadSession(body: Schemas['ArticlesAttachmentUploadSessionRequest']) {
      return client.requestData<Schemas['ArticlesAttachmentUploadGrant']>(
        '/api/v1/articles/attachment-upload-sessions',
        {
          method: 'POST',
          body,
        },
      )
    },

    bindAttachment(articleId: string, body: Schemas['ArticlesBindAttachmentRequest']) {
      return client.requestData<ArticleAttachment>(
        `/api/v1/articles/${enc(articleId)}/attachments`,
        {
          method: 'POST',
          body,
        },
      )
    },

    downloadAttachment(articleId: string, attachmentId: string, unlockToken?: string) {
      return client.requestData<ArticleAttachmentDownloadGrant>(
        `/api/v1/articles/${enc(articleId)}/attachments/${enc(attachmentId)}/download`,
        {
          method: 'POST',
          headers: unlockToken ? { 'X-Article-Unlock-Token': unlockToken } : undefined,
        },
      )
    },

    listMyCollaborationInvites(signal?: AbortSignal) {
      return client.requestList<ArticleCollaborationInviteItem>(
        '/api/v1/me/article-collaborations',
        { signal },
      )
    },

    inviteCollaborator(articleId: string, body: Schemas['ArticlesInviteCollaboratorRequest']) {
      return client.requestData<ArticleCollaborator>(
        `/api/v1/articles/${enc(articleId)}/collaborators`,
        {
          method: 'POST',
          body,
        },
      )
    },

    respondCollaborator(articleId: string, action: 'accept' | 'decline') {
      return client.requestData<ArticleCollaborator>(
        `/api/v1/articles/${enc(articleId)}/collaborators/${action}`,
        { method: 'POST' },
      )
    },

    mountToCircle(articleId: string, body: Schemas['ArticlesCircleMountRequest']) {
      return client.requestData<ArticleDetail>(
        `/api/v1/articles/${enc(articleId)}/circle-mount`,
        {
          method: 'PUT',
          body,
        },
      )
    },

    unmountFromCircle(articleId: string, reason?: string) {
      return client.requestData<ArticleDetail>(
        `/api/v1/articles/${enc(articleId)}/circle-mount`,
        {
          method: 'DELETE',
          body: reason ? { reason } : undefined,
        },
      )
    },

    listRevisions(articleId: string, signal?: AbortSignal) {
      return client.requestList<ArticleRevisionSummary>(
        `/api/v1/articles/${enc(articleId)}/revisions`,
        { signal },
      )
    },

    diffRevisions(articleId: string, fromRev: number, toRev: number, signal?: AbortSignal) {
      return client.requestData<ArticleRevisionDiff>(
        `/api/v1/articles/${enc(articleId)}/revisions/${fromRev}/diff/${toRev}`,
        { signal },
      )
    },

    listErrata(articleId: string, signal?: AbortSignal) {
      return client.requestList<ArticleErrata>(
        `/api/v1/articles/${enc(articleId)}/errata`,
        { signal },
      )
    },

    proposeErrata(articleId: string, body: Schemas['ArticlesCreateErrataRequest']) {
      return client.requestData<ArticleErrata>(
        `/api/v1/articles/${enc(articleId)}/errata`,
        {
          method: 'POST',
          body,
        },
      )
    },

    acceptErrata(articleId: string, errataId: string, body?: Schemas['ArticlesAcceptErrataRequest']) {
      return client.requestData<Schemas['ArticlesAcceptErrataResponse']>(
        `/api/v1/articles/${enc(articleId)}/errata/${enc(errataId)}/accept`,
        {
          method: 'POST',
          body: body ?? { apply: true },
        },
      )
    },

    getAnthology(anthologyId: string, signal?: AbortSignal) {
      return client.requestData<ArticleAnthology>(
        `/api/v1/anthologies/${enc(anthologyId)}`,
        { signal },
      )
    },

    subscribeAnthology(anthologyId: string, subscribed: boolean) {
      return client.requestData<Schemas['ArticlesSubscriptionStatus']>(
        `/api/v1/anthologies/${enc(anthologyId)}/subscription`,
        {
          method: subscribed ? 'PUT' : 'DELETE',
        },
      )
    },
  }
}

export type ArticlesDomainApi = ReturnType<typeof createArticlesDomainApi>
