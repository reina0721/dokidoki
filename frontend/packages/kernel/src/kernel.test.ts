import { describe, expect, it } from 'vitest'
import { KernelHost, KernelResolutionError, topoSortDeterministic } from './index.ts'

describe('@dokidoki/kernel', () => {
  it('produces identical deterministic topological order regardless of registration order', () => {
    const a = topoSortDeterministic([
      { id: 'domain.video', dependencies: ['platform.shell', 'platform.data'] },
      { id: 'platform.shell', dependencies: [] },
      { id: 'platform.data', dependencies: [] },
      { id: 'domain.identity', dependencies: ['platform.shell'] },
    ])
    const b = topoSortDeterministic([
      { id: 'domain.identity', dependencies: ['platform.shell'] },
      { id: 'platform.data', dependencies: [] },
      { id: 'domain.video', dependencies: ['platform.data', 'platform.shell'] },
      { id: 'platform.shell', dependencies: [] },
    ])
    expect(a.cycle).toBeNull()
    expect(a.order).toEqual(b.order)
    expect(a.order).toEqual(['platform.data', 'platform.shell', 'domain.identity', 'domain.video'])
  })

  it('detects dependency cycles with closed path evidence', () => {
    const res = topoSortDeterministic([
      { id: 'a', dependencies: ['b'] },
      { id: 'b', dependencies: ['c'] },
      { id: 'c', dependencies: ['a'] },
    ])
    expect(res.order).toEqual([])
    expect(res.cycle).toEqual(['a', 'b', 'c', 'a'])
  })

  it('isolates extension setup faults, enforces host profile, and disposes in LIFO order', async () => {
    const host = new KernelHost('console')
    const disposed: string[] = []

    expect(() =>
      host.register({ id: 'domain.webonly', version: '1.0.0', hosts: ['web'] }),
    ).toThrowError(KernelResolutionError)

    host.register({
      id: 'domain.base',
      version: '1.0.0',
      hosts: ['console'],
      providesCapabilities: ['base.ready@1'],
      setup(ctx) {
        ctx.registerDisposer('first', () => {
          disposed.push('base:first')
        })
        ctx.registerDisposer('second', () => {
          disposed.push('base:second')
        })
      },
    })

    host.register({
      id: 'domain.broken',
      version: '1.0.0',
      hosts: ['console'],
      requiresCapabilities: ['base.ready@1'],
      setup() {
        throw new Error('simulated init failure')
      },
    })

    host.register({
      id: 'domain.healthy',
      version: '1.0.0',
      hosts: ['console'],
      requiresCapabilities: ['base.ready@1'],
      setup(ctx) {
        ctx.registerDisposer('cleanup', () => {
          disposed.push('healthy:cleanup')
        })
        ctx.registerSlotContribution({
          id: 'healthy.tab',
          owner: 'domain.healthy',
          pointId: 'identity.user-detail.tabs@1',
          order: 10,
          component: async () => ({ default: {} }),
        })
      },
    })

    await host.start()
    const snap = host.getDiagnosticsSnapshot()
    expect(snap.state).toBe('degraded')
    expect(snap.extensions.find(e => e.id === 'domain.healthy')?.state).toBe('ready')
    expect(snap.extensions.find(e => e.id === 'domain.broken')?.state).toBe('degraded')
    expect(host.slots.resolveContributions('identity.user-detail.tabs@1')).toHaveLength(1)

    const failures = await host.dispose()
    expect(failures).toEqual([])
    expect(disposed).toEqual(['healthy:cleanup', 'base:second', 'base:first'])
    expect(host.getDiagnosticsSnapshot().state).toBe('stopped')
  })
})
