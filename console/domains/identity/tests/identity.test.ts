import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import type { DokiDokiClient, RequestOptions } from '~/sdk'
import { describe, expect, it } from 'vitest'
import {
  HighSecCancelledError,
  IDENTITY_ADMIN_ENDPOINTS,
  IDENTITY_HIGHSEC_ENDPOINTS,
  createIdentityApi,
  normalizeInvitationCode,
} from '../api/identityApi.ts'
import manifest from '../extension.manifest.ts'

interface RecordedCall {
  kind: 'request' | 'requestData' | 'requestList'
  method: string
  path: string
  query?: Record<string, unknown>
  body?: unknown
  highSec: boolean
}

function createMockClient() {
  const calls: RecordedCall[] = []

  const client: DokiDokiClient = {
    async request<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'request',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
        highSec: Boolean(options.highSec),
      })
      return { data: undefined as T }
    },
    async requestData<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'requestData',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
        highSec: Boolean(options.highSec),
      })
      return {} as T
    },
    async requestList<T>(reqPath: string, options: RequestOptions = {}) {
      calls.push({
        kind: 'requestList',
        method: options.method ?? 'GET',
        path: reqPath,
        query: options.query,
        body: options.body,
        highSec: Boolean(options.highSec),
      })
      return {
        items: [] as T[],
        page: 1,
        pageSize: 20,
        total: 0,
        hasMore: false,
      }
    },
    async requestRaw<T>() {
      return {} as T
    },
    async downloadVerifiedStream() {
      throw new Error('not used')
    },
  }

  return { client, calls }
}

function flattenKeys(obj: Record<string, unknown>, prefix = '', out: Record<string, string> = {}): Record<string, string> {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (typeof v === 'string') out[key] = v
    else if (v && typeof v === 'object' && !Array.isArray(v)) flattenKeys(v as Record<string, unknown>, key, out)
  }
  return out
}

function normalizeRoute(c: RecordedCall): string {
  return `${c.method} ${c.path}`
    .replace(/\/users\/42(?=\/|$)/, '/users/{uid}')
    .replace('/permissions/perm-uuid-1', '/permissions/{permissionId}')
    .replace('/roles/role-uuid-1', '/roles/{roleId}')
    .replace('/applications/app-uuid-1', '/applications/{applicationId}')
    .replace('/catalog/sakura_frame', '/catalog/{itemId}')
    .replace('/decorations/sakura_frame', '/decorations/{itemId}')
    .replace('/invitations/ABCD-EFGH-JKLM', '/invitations/{code}')
}

describe('@dokidoki/domain-identity manifest & contributions', () => {
  it('declares console host, capabilities, entityRoutes, 6 nav items, and 6 commands', async () => {
    expect(manifest.id).toBe('domain.identity')
    expect(manifest.hosts).toEqual(['console'])
    expect(manifest.providesCapabilities).toEqual(['identity.users@1', 'identity.rbac@1'])

    const navs = (await manifest.contributions?.nav?.()) ?? []
    const cmds = (await manifest.contributions?.commands?.()) ?? []

    expect(navs.map(n => n.to)).toEqual([
      '/identity/users',
      '/identity/rbac',
      '/identity/admission',
      '/identity/badges',
      '/identity/decorations',
      '/identity/invitations',
    ])
    expect(navs.every(n => n.group === 'identity')).toBe(true)

    expect(cmds).toHaveLength(6)
    expect(cmds.map(c => c.to)).toEqual(navs.map(n => n.to))
  })

  it('resolves account EntityRef to /identity/users?uid={uid} and rejects invalid refs', () => {
    const accountRoute = manifest.entityRoutes?.find(r => r.kind === 'account')
    expect(accountRoute).toBeDefined()
    expect(accountRoute!.resolve({ kind: 'account', uid: 1001 })).toBe('/identity/users?uid=1001')
    expect(accountRoute!.resolve({ kind: 'account', uid: 0 })).toBeNull()
    expect(accountRoute!.resolve({ kind: 'account', uid: -5 })).toBeNull()
    expect(accountRoute!.resolve({ kind: 'video', videoUuid: 'abc' })).toBeNull()
  })

  it('has every referenced identity.* i18n key defined in locales/en.json', () => {
    const testDir = path.dirname(fileURLToPath(import.meta.url))
    const domainDir = path.resolve(testDir, '..')
    const enJson = JSON.parse(
      fs.readFileSync(path.join(domainDir, 'locales', 'en.json'), 'utf8'),
    ) as Record<string, unknown>
    const enKeys = flattenKeys(enJson)

    const sourceFiles: string[] = []
    const walk = (dir: string) => {
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        if (entry.name === 'tests' || entry.name === 'locales' || entry.name === 'node_modules') continue
        const full = path.join(dir, entry.name)
        if (entry.isDirectory()) walk(full)
        else if (entry.name.endsWith('.vue') || entry.name.endsWith('.ts')) sourceFiles.push(full)
      }
    }
    walk(domainDir)

    const missing: string[] = []
    for (const file of sourceFiles) {
      const content = fs.readFileSync(file, 'utf8')
      for (const m of content.matchAll(/t\(\s*['"](identity\.[a-zA-Z0-9_.]+)['"]/g)) {
        const key = m[1]
        if (key && !(key in enKeys)) {
          missing.push(`${path.relative(domainDir, file)} -> ${key}`)
        }
      }
    }
    expect(missing).toEqual([])

    const drawerSrc = fs.readFileSync(
      path.join(domainDir, 'components', 'UserDetailDrawer.vue'),
      'utf8',
    )
    expect(drawerSrc).toContain("activeTab === 'extensions'")
    expect(drawerSrc).toContain('layout="tabs"')
    expect(drawerSrc).not.toContain('layout="stack"')
  })
})

describe('@dokidoki/domain-identity 32-route admin API coverage', () => {
  it('wires all 32 backend admin endpoints with exact HTTP methods, paths, and payloads', async () => {
    expect(IDENTITY_ADMIN_ENDPOINTS).toHaveLength(32)

    const { client, calls } = createMockClient()
    const api = createIdentityApi(client)

    // 1. Profiles (5)
    await api.listAdminUsers({ page: 1, pageSize: 20, sortBy: 'uid', sortOrder: 'asc', pendingOnly: true, uid: 42, q: 'rin' })
    await api.listBlockedUsers({ page: 2, pageSize: 50, sortBy: 'updatedAt', sortOrder: 'desc', q: 'spam' })
    expect(calls[0]?.query?.q).toBe('rin')
    expect(calls[1]?.query?.q).toBe('spam')
    await api.patchAdminUserProfile(42, { nickname: 'Rin', signature: 'Hello' })
    await api.approveAdminUserProfile(42)
    await api.clearAdminUserProfile(42)

    // 2. Accounts (7)
    await api.setUserRestriction(42, { state: 'muted', durationSeconds: 3600, reason: 'spam' })
    await api.clearUserRestriction(42)
    await api.memorializeUser(42, { reason: 'family request', commentPolicy: 'closed' })
    await api.unmemorializeUser(42)
    await api.updateRegistrationPolicy('quiz_pass')
    await api.updateEntranceQuiz([
      { questionId: 'q1', prompt: '1+1=?', options: ['1', '2'], correctIndex: 1, active: true },
    ])
    await api.getGovernancePolicy()

    // 3. RBAC (9)
    await api.listRbacPermissions({ query: 'users', category: 'admin', page: 1, pageSize: 50 })
    await api.createRbacPermission({ code: 'admin.users.audit', category: 'admin', color: '#FF6699' })
    await api.deleteRbacPermission('perm-uuid-1')
    await api.listRbacRoles({ query: 'mod', category: 'staff', page: 1, pageSize: 50 })
    await api.createRbacRole({ name: 'moderator', category: 'staff', color: '#6366F1' })
    await api.deleteRbacRole('role-uuid-1')
    await api.setRbacRolePermissions('role-uuid-1', ['admin.users.read'])
    await api.getUserRoles(42)
    await api.setUserRoles(42, ['moderator'])

    // 4. Badges / Official Verifications (5)
    await api.listVerificationApplications({ status: 'pending', page: 1, pageSize: 20 })
    await api.approveVerificationApplication('app-uuid-1', { reviewNote: 'verified' })
    await api.rejectVerificationApplication('app-uuid-1', { reviewNote: 'missing proof' })
    await api.grantUserVerification(42, { tier: 'creator_yellow', title: 'Featured Creator' })
    await api.revokeUserVerification(42)

    // 5. Decorations (4)
    await api.upsertDecorationCatalogItem({
      itemId: 'sakura_frame',
      slot: 'avatar_frame',
      name: 'Sakura Frame',
      freeForAll: false,
      active: true,
    })
    await api.deleteDecorationCatalogItem('sakura_frame')
    await api.grantUserDecoration(42, { itemId: 'sakura_frame', source: 'admin_grant' })
    await api.revokeUserDecoration(42, 'sakura_frame')

    // 6. Invitations (2)
    await api.inspectAdminInvitation(' abcd-efgh-jklm ')
    await api.disableAdminInvitation('abcd-efgh-jklm')

    expect(calls).toHaveLength(32)

    const invoked = calls.map(normalizeRoute)
    expect(invoked).toEqual([...IDENTITY_ADMIN_ENDPOINTS])

    // Spot-check critical query & body formatting
    expect(calls[0]?.query).toMatchObject({ pendingOnly: 'true', uid: 42 })
    expect(calls[9]?.body).toEqual({ mode: 'quiz_pass' })
    expect(calls[30]?.path).toBe('/api/v1/admin/invitations/ABCD-EFGH-JKLM')
    expect(normalizeInvitationCode(' ab12-cd34-ef56 ')).toBe('AB12-CD34-EF56')

    // Verify all 6 RBAC mutation routes travel over High-Sec BFF Bearer proxy
    const highSecInvoked = calls.filter(c => c.highSec).map(normalizeRoute).toSorted()
    expect(highSecInvoked).toEqual([...IDENTITY_HIGHSEC_ENDPOINTS].toSorted())

    const deniedApi = createIdentityApi(client, async () => false)
    await expect(deniedApi.setUserRoles(42, ['moderator'])).rejects.toBeInstanceOf(HighSecCancelledError)
  })
})
