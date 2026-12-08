import { topoSortDeterministic } from './graph.ts'

export type CapabilityRef = `${string}@${number}`

export interface KernelExtensionRecord {
  readonly id: string
  readonly version: string
  readonly hosts: readonly string[]
  readonly requiresCapabilities?: readonly CapabilityRef[]
  readonly providesCapabilities?: readonly CapabilityRef[]
  readonly setup?: (ctx: KernelSetupContext) => void | Promise<void>
}

export interface KernelSetupContext {
  readonly extensionId: string
  readonly registerDisposer: (name: string, dispose: () => void | Promise<void>) => void
  readonly registerSlotContribution: (contribution: RegisteredSlotContribution) => void
}

export interface ExtensionPointSpec {
  readonly id: `${string}@${number}`
  readonly owner: string
  readonly description: string
}

export interface RegisteredSlotContribution<TComponent = unknown> {
  readonly id: string
  readonly owner: string
  readonly pointId: `${string}@${number}`
  readonly order: number
  readonly titleKey?: string
  readonly permissionPredicate?: () => boolean
  readonly component: () => Promise<{ default: TComponent }>
  readonly when?: (context: Readonly<Record<string, unknown>>) => boolean
}

export type ExtensionRuntimeState = 'registered' | 'ready' | 'degraded' | 'disposed'

export interface ExtensionDiagnosticEntry {
  readonly id: string
  readonly version: string
  readonly state: ExtensionRuntimeState
  readonly errorSummary?: string
  readonly provides: readonly CapabilityRef[]
  readonly requires: readonly CapabilityRef[]
}

export interface KernelDiagnosticsSnapshot {
  readonly hostProfile: string
  readonly state: 'bound' | 'ready' | 'degraded' | 'stopped'
  readonly initOrder: readonly string[]
  readonly extensions: readonly ExtensionDiagnosticEntry[]
  readonly extensionPoints: readonly {
    readonly id: string
    readonly owner: string
    readonly contributionCount: number
  }[]
  readonly degradedSlots: readonly {
    readonly pointId: string
    readonly contributionId: string
    readonly owner: string
    readonly errorSummary: string
  }[]
}

export class KernelResolutionError extends Error {
  readonly code: 'DUPLICATE_EXTENSION' | 'HOST_MISMATCH' | 'DUPLICATE_CAPABILITY' | 'MISSING_CAPABILITY' | 'CYCLE_DETECTED'

  constructor(code: KernelResolutionError['code'], message: string) {
    super(message)
    this.name = 'KernelResolutionError'
    this.code = code
  }
}

export class ExtensionPointEngine {
  readonly #points = new Map<string, ExtensionPointSpec>()
  readonly #contributions = new Map<string, RegisteredSlotContribution[]>()
  readonly #degradedSlots = new Map<string, { pointId: string; contributionId: string; owner: string; errorSummary: string }>()

  definePoint(spec: ExtensionPointSpec): void {
    if (!this.#points.has(spec.id)) {
      this.#points.set(spec.id, spec)
    }
  }

  registerContribution(contribution: RegisteredSlotContribution): void {
    const list = this.#contributions.get(contribution.pointId) ?? []
    if (list.some(item => item.id === contribution.id)) {
      return
    }
    list.push(contribution)
    list.sort((a, b) => (a.order !== b.order ? a.order - b.order : a.id.localeCompare(b.id)))
    this.#contributions.set(contribution.pointId, list)
  }

  resolveContributions<TComponent = unknown>(
    pointId: `${string}@${number}`,
    context: Readonly<Record<string, unknown>> = {},
    isAllowed?: (contribution: RegisteredSlotContribution<TComponent>) => boolean,
  ): readonly RegisteredSlotContribution<TComponent>[] {
    const raw = (this.#contributions.get(pointId) ?? []) as RegisteredSlotContribution<TComponent>[]
    const frozenCtx = Object.freeze({ ...context })
    return raw.filter((item) => {
      if (item.permissionPredicate && !item.permissionPredicate()) return false
      if (isAllowed && !isAllowed(item)) return false
      if (item.when) {
        try {
          return item.when(frozenCtx)
        } catch (err) {
          this.reportSlotFault(pointId, item.id, item.owner, err)
          return false
        }
      }
      return true
    })
  }

  reportSlotFault(pointId: string, contributionId: string, owner: string, err: unknown): void {
    const summary = err instanceof Error ? err.message : String(err)
    this.#degradedSlots.set(`${pointId}::${contributionId}`, {
      pointId,
      contributionId,
      owner,
      errorSummary: summary.slice(0, 240),
    })
  }

  clearSlotFault(pointId: string, contributionId: string): void {
    this.#degradedSlots.delete(`${pointId}::${contributionId}`)
  }

  snapshot(): {
    points: readonly { id: string; owner: string; contributionCount: number }[]
    degradedSlots: readonly { pointId: string; contributionId: string; owner: string; errorSummary: string }[]
  } {
    const allIds = new Set<string>([...this.#points.keys(), ...this.#contributions.keys()])
    const points = [...allIds].sort().map(id => ({
      id,
      owner: this.#points.get(id)?.owner ?? 'unregistered',
      contributionCount: this.#contributions.get(id)?.length ?? 0,
    }))
    return {
      points,
      degradedSlots: [...this.#degradedSlots.values()],
    }
  }
}

interface RegisteredDisposer {
  readonly extensionId: string
  readonly name: string
  readonly dispose: () => void | Promise<void>
}

export class KernelHost {
  readonly hostProfile: string
  readonly slots = new ExtensionPointEngine()
  readonly #extensions = new Map<string, KernelExtensionRecord>()
  readonly #states = new Map<string, ExtensionRuntimeState>()
  readonly #errors = new Map<string, string>()
  readonly #disposers: RegisteredDisposer[] = []
  #initOrder: string[] = []
  #hostState: 'bound' | 'ready' | 'degraded' | 'stopped' = 'bound'

  constructor(hostProfile: string) {
    this.hostProfile = hostProfile
  }

  register(ext: KernelExtensionRecord): void {
    if (this.#extensions.has(ext.id)) {
      throw new KernelResolutionError('DUPLICATE_EXTENSION', `Duplicate extension id "${ext.id}"`)
    }
    if (!ext.hosts.includes(this.hostProfile)) {
      throw new KernelResolutionError(
        'HOST_MISMATCH',
        `Extension "${ext.id}" targets hosts [${ext.hosts.join(', ')}] and cannot mount on "${this.hostProfile}"`,
      )
    }
    this.#extensions.set(ext.id, ext)
    this.#states.set(ext.id, 'registered')
  }

  resolveOrder(): readonly string[] {
    const capProvider = new Map<CapabilityRef, string>()
    for (const ext of this.#extensions.values()) {
      for (const cap of ext.providesCapabilities ?? []) {
        const existing = capProvider.get(cap)
        if (existing) {
          throw new KernelResolutionError(
            'DUPLICATE_CAPABILITY',
            `Capability "${cap}" provided by both "${existing}" and "${ext.id}"`,
          )
        }
        capProvider.set(cap, ext.id)
      }
    }

    const graphNodes = [...this.#extensions.values()].map((ext) => {
      const deps: string[] = []
      for (const req of ext.requiresCapabilities ?? []) {
        const provider = capProvider.get(req)
        if (!provider) {
          throw new KernelResolutionError(
            'MISSING_CAPABILITY',
            `Extension "${ext.id}" requires missing capability "${req}"`,
          )
        }
        if (provider !== ext.id) {
          deps.push(provider)
        }
      }
      return { id: ext.id, dependencies: deps }
    })

    const sorted = topoSortDeterministic(graphNodes)
    if (sorted.cycle) {
      throw new KernelResolutionError(
        'CYCLE_DETECTED',
        `Extension dependency cycle detected: ${sorted.cycle.join(' -> ')}`,
      )
    }
    return sorted.order
  }

  async start(): Promise<void> {
    const order = [...this.resolveOrder()]
    this.#initOrder = order
    let anyDegraded = false

    for (const id of order) {
      const ext = this.#extensions.get(id)
      if (!ext) continue
      if (!ext.setup) {
        this.#states.set(id, 'ready')
        continue
      }
      try {
        await ext.setup({
          extensionId: id,
          registerDisposer: (name, dispose) => {
            this.#disposers.push({ extensionId: id, name, dispose })
          },
          registerSlotContribution: (contribution) => {
            this.slots.registerContribution(contribution)
          },
        })
        this.#states.set(id, 'ready')
      } catch (err) {
        anyDegraded = true
        this.#states.set(id, 'degraded')
        const summary = err instanceof Error ? err.message : String(err)
        this.#errors.set(id, summary.slice(0, 240))
      }
    }

    this.#hostState = anyDegraded ? 'degraded' : 'ready'
  }

  async dispose(): Promise<readonly { extensionId: string; name: string; error: string }[]> {
    const failures: { extensionId: string; name: string; error: string }[] = []
    // Strict LIFO disposal in reverse acquisition order
    while (this.#disposers.length > 0) {
      const item = this.#disposers.pop()!
      try {
        await item.dispose()
      } catch (err) {
        failures.push({
          extensionId: item.extensionId,
          name: item.name,
          error: err instanceof Error ? err.message : String(err),
        })
      }
    }
    for (const id of this.#extensions.keys()) {
      this.#states.set(id, 'disposed')
    }
    this.#hostState = 'stopped'
    return failures
  }

  getDiagnosticsSnapshot(): KernelDiagnosticsSnapshot {
    const slotSnap = this.slots.snapshot()
    const extensions: ExtensionDiagnosticEntry[] = [...this.#extensions.values()]
      .sort((a, b) => a.id.localeCompare(b.id))
      .map(ext => ({
        id: ext.id,
        version: ext.version,
        state: this.#states.get(ext.id) ?? 'registered',
        errorSummary: this.#errors.get(ext.id),
        provides: ext.providesCapabilities ?? [],
        requires: ext.requiresCapabilities ?? [],
      }))

    return Object.freeze({
      hostProfile: this.hostProfile,
      state: this.#hostState,
      initOrder: [...this.#initOrder],
      extensions,
      extensionPoints: slotSnap.points,
      degradedSlots: slotSnap.degradedSlots,
    })
  }
}
