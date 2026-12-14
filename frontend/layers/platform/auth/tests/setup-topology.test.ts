import { describe, expect, it } from 'vitest'
import {
  buildSetupEndpointInput,
  composeUriFromStructured,
  createDefaultDrafts,
  hydrateStructuredFromUri,
  isLoopbackRemoteDraft,
  shouldDefaultS3PathStyle,
} from '../app/composables/setupTopology.ts'

describe('First-Run Setup Wizard topology helpers', () => {
  it('includes unlocked config, search, and ratelimit role drafts', () => {
    const drafts = createDefaultDrafts()
    expect(Object.keys(drafts).toSorted()).toEqual([
      'audit',
      'blob',
      'cache',
      'config',
      'default',
      'jobs',
      'pubsub',
      'ratelimit',
      'search',
    ])
    expect(drafts.config.driver).toBe('sqlite')
    expect(drafts.search.driver).toBe('embedded')
    expect(drafts.ratelimit.driver).toBe('memory')
  })

  it('synchronizes split Host/Port/DB/Credentials fields and URI round-trip cleanly', () => {
    const drafts = createDefaultDrafts()
    drafts.config.driver = 'postgres'
    drafts.config.inputMode = 'structured'
    drafts.config.host = 'pg.prod.internal'
    drafts.config.port = '5432'
    drafts.config.database = 'dokidoki_cfg'
    drafts.config.username = 'cfg_admin'
    drafts.config.password = 's3cr3t!'
    drafts.config.sslMode = 'verify-full'
    drafts.config.tlsCa = '-----BEGIN CERTIFICATE-----'
    drafts.config.maxPoolSize = '24'

    const uri = composeUriFromStructured(drafts.config)
    expect(uri).toBe('postgres://cfg_admin:s3cr3t!@pg.prod.internal:5432/dokidoki_cfg?sslmode=verify-full')

    const endpoint = buildSetupEndpointInput(drafts.config, 'datastore', true)
    expect(endpoint).toMatchObject({
      id: 'setup_config',
      driver: 'postgres',
      kind: 'relational',
      locality: 'network_shared',
      uri,
      database: 'dokidoki_cfg',
      username: 'cfg_admin',
      password: 's3cr3t!',
      tlsCa: '-----BEGIN CERTIFICATE-----',
      maxPoolSize: 24,
    })

    const hydrated = hydrateStructuredFromUri({
      ...createDefaultDrafts().default,
      driver: 'mongodb',
      uri: 'mongodb://mongo_user:pass123@mongo-rs.internal:27018/dokidoki_main',
    })
    expect(hydrated.host).toBe('mongo-rs.internal')
    expect(hydrated.port).toBe('27018')
    expect(hydrated.username).toBe('mongo_user')
    expect(hydrated.password).toBe('pass123')
    expect(hydrated.database).toBe('dokidoki_main')
  })

  it('detects container loopback addresses only on remote network drivers', () => {
    const drafts = createDefaultDrafts()
    expect(isLoopbackRemoteDraft(drafts.config)).toBe(false)
    expect(isLoopbackRemoteDraft(drafts.cache)).toBe(false)

    drafts.default.driver = 'postgres'
    drafts.default.inputMode = 'structured'
    drafts.default.host = '127.0.0.1'
    expect(isLoopbackRemoteDraft(drafts.default)).toBe(true)

    drafts.default.host = 'postgres'
    expect(isLoopbackRemoteDraft(drafts.default)).toBe(false)
  })

  it('auto-enables pathStyle, autoCreateBucket, and auto uploadMode for custom S3/RustFS endpoints', () => {
    expect(shouldDefaultS3PathStyle('s3', 'http://nat1.materiallib.com:9000')).toBe(true)
    expect(shouldDefaultS3PathStyle('s3', 'https://s3.us-east-1.amazonaws.com')).toBe(false)
    expect(shouldDefaultS3PathStyle('r2', 'https://acct.r2.cloudflarestorage.com')).toBe(false)

    const drafts = createDefaultDrafts()
    drafts.blob.driver = 's3'
    drafts.blob.uri = 'http://nat1.materiallib.com:9000'
    drafts.blob.database = 'dokidoki'
    drafts.blob.region = 'auto'
    drafts.blob.username = 'xto57To91U3MUvmlcqmL'
    drafts.blob.password = 'secret123'

    const payload = buildSetupEndpointInput(drafts.blob, 'blob', true)
    expect(payload).toMatchObject({
      id: 'setup_blob',
      driver: 's3',
      kind: 'blob',
      locality: 'network_shared',
      uri: 'http://nat1.materiallib.com:9000',
      database: 'dokidoki',
      username: 'xto57To91U3MUvmlcqmL',
      password: 'secret123',
      options: {
        bucket: 'dokidoki',
        region: 'auto',
        accessKeyId: 'xto57To91U3MUvmlcqmL',
        pathStyle: 'true',
        autoCreateBucket: 'true',
        uploadMode: 'auto',
      },
    })
  })
})
