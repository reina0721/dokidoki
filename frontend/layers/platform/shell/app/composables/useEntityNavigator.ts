import { parseEntityQuickJump, type EntityRef } from '@dokidoki/contracts'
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
    const entity = parseEntityQuickJump(rawQuery)
    return entity ? navigateToEntity(entity) : false
  }

  return {
    resolveEntityPath,
    navigateToEntity,
    navigateQuickJump,
  }
}
