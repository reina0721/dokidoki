import type { EntityRef } from '@dokidoki/contracts'
import { useToast } from '@dokidoki/ui'
import { useRouter } from 'vue-router'
import { resolveEntityPath } from './useConsoleKernel.ts'

export function useEntityNavigator() {
  const router = useRouter()
  const toast = useToast()

  async function navigateToEntity(ref: EntityRef): Promise<boolean> {
    const path = resolveEntityPath(ref)
    if (!path) {
      toast.info(`Domain for "${ref.kind}" is not mounted in this console build.`)
      return false
    }
    await router.push(path)
    return true
  }

  async function navigateQuickJump(rawQuery: string): Promise<boolean> {
    const q = rawQuery.trim()
    const uidMatch = /^uid:(\d+)$/i.exec(q)
    if (uidMatch?.[1]) {
      return navigateToEntity({ kind: 'account', uid: Number.parseInt(uidMatch[1], 10) })
    }
    const videoMatch = /^(DK\d+)$/i.exec(q)
    if (videoMatch?.[1]) {
      return navigateToEntity({ kind: 'video', videoUuid: '', shortCode: videoMatch[1].toUpperCase() })
    }
    const caseMatch = /^case:([a-zA-Z0-9_-]+)$/i.exec(q)
    if (caseMatch?.[1]) {
      return navigateToEntity({ kind: 'moderation_case', caseId: caseMatch[1] })
    }
    return false
  }

  return {
    resolveEntityPath,
    navigateToEntity,
    navigateQuickJump,
  }
}
