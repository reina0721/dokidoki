import {
  CONSOLE_EXTENSION_POINTS,
  type CommandContribution,
  type EntityRef,
  type EntityRouteContribution,
  type ExtensionManifest,
  type NavContribution,
  type PermissionRequirement,
} from '@dokidoki/contracts'
import { KernelHost, type KernelDiagnosticsSnapshot } from '@dokidoki/kernel'
import { markRaw, reactive } from 'vue'

export interface ConsoleKernelRuntime {
  readonly host: KernelHost
  readonly navItems: NavContribution[]
  readonly commands: CommandContribution[]
  readonly entityRoutes: EntityRouteContribution[]
  readonly slotPermissions: Map<string, PermissionRequirement>
  initialized: boolean
}

const kernelHostInstance = markRaw(new KernelHost('console'))

const runtime: ConsoleKernelRuntime = reactive({
  host: kernelHostInstance,
  navItems: [] as NavContribution[],
  commands: [] as CommandContribution[],
  entityRoutes: [] as EntityRouteContribution[],
  slotPermissions: markRaw(new Map<string, PermissionRequirement>()),
  initialized: false,
}) as ConsoleKernelRuntime

export async function bootConsoleKernel(manifests: readonly ExtensionManifest[]): Promise<ConsoleKernelRuntime> {
  if (runtime.initialized) return runtime

  for (const point of Object.values(CONSOLE_EXTENSION_POINTS)) {
    runtime.host.slots.definePoint(point)
  }

  for (const manifest of manifests) {
    runtime.host.register({
      id: manifest.id,
      version: manifest.version,
      hosts: manifest.hosts,
      requiresCapabilities: manifest.requiresCapabilities,
      providesCapabilities: manifest.providesCapabilities,
      setup: async (ctx) => {
        if (manifest.entityRoutes) {
          runtime.entityRoutes.push(...manifest.entityRoutes)
        }
        if (manifest.contributions?.nav) {
          const items = await manifest.contributions.nav()
          runtime.navItems.push(...items)
        }
        if (manifest.contributions?.commands) {
          const cmds = await manifest.contributions.commands()
          runtime.commands.push(...cmds)
        }
        if (manifest.contributions?.widgets) {
          const widgets = await manifest.contributions.widgets()
          for (const w of widgets) {
            if (w.permissions) {
              runtime.slotPermissions.set(w.id, w.permissions)
            }
            ctx.registerSlotContribution({
              id: w.id,
              owner: manifest.id,
              pointId: w.slot,
              order: w.order,
              component: w.component,
            })
          }
        }
        if (manifest.contributions?.slots) {
          const slots = await manifest.contributions.slots()
          for (const s of slots) {
            if (s.permissions) {
              runtime.slotPermissions.set(s.id, s.permissions)
            }
            ctx.registerSlotContribution({
              id: s.id,
              owner: manifest.id,
              pointId: s.pointId,
              order: s.order,
              titleKey: s.titleKey,
              component: s.component,
              when: s.when,
            })
          }
        }
      },
    })
  }

  await runtime.host.start()

  runtime.navItems.sort((a, b) => (a.order !== b.order ? a.order - b.order : a.id.localeCompare(b.id)))
  runtime.initialized = true
  return runtime
}

export function resolveEntityPath(ref: EntityRef): string | null {
  for (const route of runtime.entityRoutes) {
    if (route.kind === ref.kind) {
      const resolved = route.resolve(ref)
      if (resolved) return resolved
    }
  }
  return null
}

export function getKernelDiagnostics(): KernelDiagnosticsSnapshot {
  return runtime.host.getDiagnosticsSnapshot()
}

export function useConsoleKernel() {
  return {
    runtime,
    host: runtime.host,
    navItems: runtime.navItems,
    commands: runtime.commands,
    slotPermissions: runtime.slotPermissions,
    resolveEntityPath,
    getDiagnostics: getKernelDiagnostics,
  }
}
